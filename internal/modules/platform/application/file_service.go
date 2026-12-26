// Package application holds the platform (cross-actor) slices. The file slice implements the
// registered presign -> direct PUT -> complete flow (docs/API契约与接口清单.md §2.6,
// docs/数据库设计.md §3.7, docs/工程规范与约定.md §3.6): the object never transits the API process,
// the server only mints a PUT URL and later verifies what actually landed in the private bucket.
package application

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"guard-care/internal/shared/kernel/actor"
	"guard-care/internal/shared/kernel/clock"
	"guard-care/internal/shared/kernel/errs"
	"guard-care/internal/shared/kernel/id"
	httptransport "guard-care/internal/shared/transport/http"
)

// Purposes the server can actually mint and verify. Adding a purpose means adding the endpoint that
// produces it, so this list and the CHECK constraint in migrations/000009_caregiver_files.up.sql stay
// one-to-one (docs/数据库设计.md §3.7).
const (
	PurposeCaregiverCredential = "CAREGIVER_CREDENTIAL"
)

// File row statuses (docs/数据库设计.md §3.7). PENDING is the only writable state at presign time;
// every transition happens in complete, and a terminal row is never reused — the client presigns again.
const (
	StatusPending  = "PENDING"
	StatusActive   = "ACTIVE"
	StatusRejected = "REJECTED"
	StatusExpired  = "EXPIRED"
)

// objectKeyPrefix bounds each purpose to its own key namespace so a leaked URL cannot be guessed
// into another purpose's area, and ops can read a key's intent without a join.
var objectKeyPrefix = map[string]string{
	PurposeCaregiverCredential: "caregiver-credential",
}

// imageTypes is the credential-photo allow list: what a phone camera and the console viewer both
// handle. heic/heif are accepted because iOS defaults to them; the bucket keeps the original bytes.
var imageTypes = map[string]string{
	"image/jpeg": "jpg",
	"image/jpg":  "jpg",
	"image/png":  "png",
	"image/webp": "webp",
	"image/heic": "heic",
	"image/heif": "heif",
}

// FileRow is the files table as the service sees it. SizeBytes carries the client's declared claim
// while the row is PENDING and the verified actual after complete — never a value the server has not
// either been told or measured (docs/数据库设计.md §3.7).
type FileRow struct {
	ID             string
	ObjectKey      string
	Purpose        string
	OwnerActorType string
	OwnerID        string
	ContentType    string
	SizeBytes      int64
	Verified       bool
	Status         string
	ExpiresAt      int64
	CreatedAt      int64
	UpdatedAt      int64
}

// FileRepo is the files persistence port, implemented by platform/infrastructure.
type FileRepo interface {
	Insert(ctx context.Context, row *FileRow) error
	FindByID(ctx context.Context, id string) (*FileRow, error)
	// MarkActive completes the registration under a status guard: only a PENDING row may turn ACTIVE,
	// so two concurrent completes produce one winner and the loser reports the stored outcome.
	MarkActive(ctx context.Context, fileID string, sizeBytes int64, contentType string, nowMs int64) (bool, error)
	// MarkState records a terminal refusal (REJECTED / EXPIRED) on a still-PENDING row.
	MarkState(ctx context.Context, fileID, status string, nowMs int64) (bool, error)
}

// ObjectStorage is the bucket port satisfied by internal/shared/integration/rustfs.
type ObjectStorage interface {
	PresignPut(ctx context.Context, objectKey string, ttl time.Duration) (string, error)
	StatObject(ctx context.Context, objectKey string) (sizeBytes int64, contentType string, exists bool, err error)
}

type Limits struct {
	// MaxImageBytes comes from config storage.maxImageBytes; 0 falls back to defaultMaxImageBytes so a
	// missing key cannot turn into "unlimited".
	MaxImageBytes int64
	PresignTTL    time.Duration
}

const (
	defaultMaxImageBytes = int64(20 * 1024 * 1024)
	defaultPresignTTL    = 5 * time.Minute
	maxPresignTTL        = 15 * time.Minute
)

type FileService struct {
	repo  FileRepo
	store ObjectStorage
	now   func() int64
	lim   Limits
}

func NewFileService(repo FileRepo, store ObjectStorage, lim Limits) *FileService {
	ttl := lim.PresignTTL
	if ttl <= 0 || ttl > maxPresignTTL {
		ttl = defaultPresignTTL
	}
	maxBytes := lim.MaxImageBytes
	if maxBytes <= 0 {
		maxBytes = defaultMaxImageBytes
	}
	return &FileService{
		repo: repo, store: store, now: clock.NowMillis,
		lim: Limits{MaxImageBytes: maxBytes, PresignTTL: ttl},
	}
}

func validationField(message, field, reason string) error {
	return errs.New(errs.CodeValidation, http.StatusUnprocessableEntity, message, map[string]any{
		"fields": []map[string]string{{"field": field, "reason": reason}},
	})
}

func storageUnavailable() error {
	return errs.Internal("文件存储暂不可用，请稍后重试")
}

// notFoundFile hides "no such file" and "someone else's file" behind one answer, mirroring the order
// slice's ownership rule (越权不泄露存在性).
func notFoundFile() error {
	return errs.NotFound("文件登记不存在或不属于你")
}

// PresignInput is POST /api/v1/caregiver/files/presign.
type PresignInput struct {
	Purpose     string `json:"purpose"`
	ContentType string `json:"contentType"`
	SizeBytes   int64  `json:"sizeBytes"`
}

// PresignResult is the success body: the client PUTs raw bytes to uploadUrl with the exact
// requiredContentType header, then calls complete with the same fileId.
type PresignResult struct {
	FileID              string `json:"fileId"`
	UploadURL           string `json:"uploadUrl"`
	ObjectKey           string `json:"objectKey"`
	Method              string `json:"method"`
	ExpiresAt           int64  `json:"expiresAt"`
	MaxSizeBytes        int64  `json:"maxSizeBytes"`
	RequiredContentType string `json:"requiredContentType"`
}

// FileDTO is the complete response (and the shape other slices read back).
type FileDTO struct {
	FileID      string `json:"fileId"`
	Status      string `json:"status"`
	Verified    bool   `json:"verified"`
	SizeBytes   int64  `json:"sizeBytes"`
	ContentType string `json:"contentType"`
	Purpose     string `json:"purpose"`
	ExpiresAt   int64  `json:"expiresAt"`
}

func (r *FileRow) dto() FileDTO {
	return FileDTO{
		FileID: r.ID, Status: r.Status, Verified: r.Verified,
		SizeBytes: r.SizeBytes, ContentType: r.ContentType, Purpose: r.Purpose, ExpiresAt: r.ExpiresAt,
	}
}

// caregiverOwner resolves the ownership pair for a caregiver-channel principal. owner_id follows the
// actor rule in 《工程规范与约定》§7.1 (认证主体账号 ID), not caregivers.id.
func caregiverOwner(p httptransport.Principal) (string, error) {
	if p.ActorType != actor.TypeCaregiver {
		return "", errs.Unauthorized(errs.CodeUnauthorized, "该接口仅接单端账号可用")
	}
	ownerID := strings.TrimSpace(p.UserID)
	if ownerID == "" {
		return "", errs.Unauthorized(errs.CodeUnauthorized, "未登录或登录已失效")
	}
	return ownerID, nil
}

// Presign registers a file row and returns a PUT URL. The declared content type and size are stored as
// a claim; complete compares them against the bucket, so a client cannot decide the verdict.
func (s *FileService) Presign(ctx context.Context, p httptransport.Principal, in PresignInput) (*PresignResult, error) {
	ownerID, err := caregiverOwner(p)
	if err != nil {
		return nil, err
	}
	purpose := strings.ToUpper(strings.TrimSpace(in.Purpose))
	if _, ok := objectKeyPrefix[purpose]; !ok {
		return nil, validationField("不支持的文件用途", "purpose", "unknown purpose")
	}
	if purpose != PurposeCaregiverCredential {
		// Only the caregiver slice may register its own credentials; a future purpose needs its own rule.
		return nil, validationField("不支持的文件用途", "purpose", "purpose not open on this channel")
	}
	contentType := strings.ToLower(strings.TrimSpace(in.ContentType))
	ext, ok := imageTypes[contentType]
	if !ok {
		return nil, validationField("资质照片仅支持 JPG / PNG / WebP / HEIC", "contentType", "unsupported content type")
	}
	if in.SizeBytes <= 0 {
		return nil, validationField("请填写文件大小后再上传", "sizeBytes", "must be positive")
	}
	if in.SizeBytes > s.lim.MaxImageBytes {
		return nil, validationField(
			fmt.Sprintf("单个文件不能超过 %d MB", s.lim.MaxImageBytes/1024/1024), "sizeBytes", "exceeds size limit")
	}
	if s.store == nil || s.repo == nil {
		return nil, storageUnavailable()
	}
	now := s.now()
	fileID := id.New()
	objectKey := fmt.Sprintf("%s/%s/%s.%s", objectKeyPrefix[purpose], ownerID, fileID, ext)
	expiresAt := now + s.lim.PresignTTL.Milliseconds()
	row := &FileRow{
		ID: fileID, ObjectKey: objectKey, Purpose: purpose,
		OwnerActorType: string(actor.TypeCaregiver), OwnerID: ownerID,
		ContentType: contentType, SizeBytes: in.SizeBytes,
		Verified: false, Status: StatusPending, ExpiresAt: expiresAt,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := s.repo.Insert(ctx, row); err != nil {
		return nil, err
	}
	url, err := s.store.PresignPut(ctx, objectKey, s.lim.PresignTTL)
	if err != nil {
		// The row stays PENDING and will answer EXPIRED/pending on complete; deleting it here would
		// erase the evidence that an upload was attempted.
		return nil, storageUnavailable()
	}
	return &PresignResult{
		FileID: fileID, UploadURL: url, ObjectKey: objectKey, Method: http.MethodPut,
		ExpiresAt: expiresAt, MaxSizeBytes: s.lim.MaxImageBytes, RequiredContentType: contentType,
	}, nil
}

// CompleteInput is POST /api/v1/caregiver/files/complete. SizeBytes is optional; when sent it must
// agree with the bucket, which is what the registered contract asks for.
type CompleteInput struct {
	FileID    string `json:"fileId"`
	SizeBytes int64  `json:"sizeBytes"`
}

// Complete verifies the object exists and matches the registration, then stamps the row ACTIVE.
// Refusals are split by whether retrying can help: a missing object keeps the row PENDING (the PUT may
// still be in flight), a size/type mismatch or an empty object is terminal REJECTED, and a late call
// past the presign deadline is terminal EXPIRED.
func (s *FileService) Complete(ctx context.Context, p httptransport.Principal, in CompleteInput) (*FileDTO, error) {
	ownerID, err := caregiverOwner(p)
	if err != nil {
		return nil, err
	}
	fileID := strings.TrimSpace(in.FileID)
	if fileID == "" {
		return nil, validationField("缺少文件标识", "fileId", "required")
	}
	if s.store == nil || s.repo == nil {
		return nil, storageUnavailable()
	}
	row, err := s.repo.FindByID(ctx, fileID)
	if err != nil {
		return nil, err
	}
	if row == nil || row.OwnerActorType != string(actor.TypeCaregiver) || row.OwnerID != ownerID {
		return nil, notFoundFile()
	}
	if row.Status == StatusActive {
		// Replaying complete is idempotent: the object was already verified once.
		out := row.dto()
		return &out, nil
	}
	if row.Status != StatusPending {
		return nil, errs.Conflict("该文件登记已终结，请重新申请上传")
	}
	now := s.now()
	if row.ExpiresAt > 0 && row.ExpiresAt <= now {
		if _, err := s.repo.MarkState(ctx, row.ID, StatusExpired, now); err != nil {
			return nil, err
		}
		return nil, errs.Conflict("预签名已过期，请重新申请上传")
	}
	sizeBytes, contentType, exists, err := s.store.StatObject(ctx, row.ObjectKey)
	if err != nil {
		// A bucket failure is not the client's fault: the row stays PENDING so complete can be retried.
		return nil, storageUnavailable()
	}
	if !exists {
		return nil, errs.Conflict("尚未检测到已上传的文件，请确认上传完成后再试")
	}
	if in.SizeBytes > 0 && in.SizeBytes != sizeBytes {
		return nil, validationField("上报的文件大小与实际上传不一致，请重新上传", "sizeBytes", "size mismatch")
	}
	if sizeBytes <= 0 {
		return s.reject(ctx, row.ID, now, "上传的文件是空的，请重新上传", "empty object")
	}
	if sizeBytes > s.lim.MaxImageBytes {
		return s.reject(ctx, row.ID, now,
			fmt.Sprintf("上传的文件超过 %d MB 上限，请压缩后重试", s.lim.MaxImageBytes/1024/1024), "exceeds size limit")
	}
	// RustFS reports the Content-Type the PUT sent; an absent header means the client dropped it.
	actual := strings.ToLower(strings.TrimSpace(contentType))
	if idx := strings.Index(actual, ";"); idx >= 0 {
		actual = strings.TrimSpace(actual[:idx])
	}
	if _, ok := imageTypes[actual]; !ok {
		return s.reject(ctx, row.ID, now, "上传的文件类型不在允许范围内，请重新上传", "unsupported stored content type")
	}
	if actual != row.ContentType {
		return s.reject(ctx, row.ID, now, "上传的文件类型与申请时不一致，请重新上传", "stored type differs from declared type")
	}
	ok, err := s.repo.MarkActive(ctx, row.ID, sizeBytes, actual, now)
	if err != nil {
		return nil, err
	}
	if !ok {
		// Lost the race to a concurrent complete: report the winner's stored outcome.
		fresh, err := s.repo.FindByID(ctx, row.ID)
		if err != nil {
			return nil, err
		}
		if fresh == nil {
			return nil, notFoundFile()
		}
		out := fresh.dto()
		return &out, nil
	}
	row.Status = StatusActive
	row.Verified = true
	row.SizeBytes = sizeBytes
	row.ContentType = actual
	out := row.dto()
	return &out, nil
}

func (s *FileService) reject(ctx context.Context, fileID string, now int64, message, reason string) (*FileDTO, error) {
	if _, err := s.repo.MarkState(ctx, fileID, StatusRejected, now); err != nil {
		return nil, err
	}
	return nil, validationField(message, "fileId", reason)
}

// VerifiedCredentialFile is the port other slices use before storing a file_id: the row must exist,
// belong to this caller and carry the server's own verification verdict. A file that was only presigned
// (PENDING) never passes, so an un-uploaded document cannot enter the review queue.
func (s *FileService) VerifiedCredentialFile(ctx context.Context, fileID, ownerID string) (*FileRow, error) {
	fileID = strings.TrimSpace(fileID)
	if fileID == "" {
		return nil, nil
	}
	row, err := s.repo.FindByID(ctx, fileID)
	if err != nil {
		return nil, err
	}
	if row == nil || row.OwnerActorType != string(actor.TypeCaregiver) || row.OwnerID != ownerID {
		return nil, notFoundFile()
	}
	if row.Purpose != PurposeCaregiverCredential || !row.Verified || row.Status != StatusActive {
		return nil, errs.Conflict("资质照片尚未上传完成，请重新上传")
	}
	return row, nil
}
