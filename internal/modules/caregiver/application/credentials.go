package application

import (
	"context"
	"net/http"
	"strings"
	"unicode/utf8"

	"guard-care/internal/shared/kernel/actor"
	"guard-care/internal/shared/kernel/clock"
	"guard-care/internal/shared/kernel/errs"
	"guard-care/internal/shared/kernel/id"
	httptransport "guard-care/internal/shared/transport/http"
)

// CredentialRow is one caregiver_credentials row as the接单端 sees it. `number_enc` never leaves the
// repository: the credential number is encrypted at rest and only the县站 reviewer opens it.
type CredentialRow struct {
	ID         string
	Type       string
	Issuer     string
	Level      string
	Note       string
	FileID     string
	Verified   bool
	VerifiedAt int64
	ExpiresAt  int64
	CreatedAt  int64
	UpdatedAt  int64
}

// CredentialFile is the file fact the credential slice requires before accepting a submission. It is a
// local port type (the platform file row never crosses module boundaries), wired in bootstrap/adapters.go.
type CredentialFile struct {
	ID          string
	SizeBytes   int64
	ContentType string
}

// FileVerifier verifies that a fileId belongs to this caregiver and passed the server-side upload
// check. A nil return means "no fileId was supplied".
type FileVerifier interface {
	VerifyCredentialFile(ctx context.Context, fileID, ownerID string) (*CredentialFile, error)
}

// CredentialRepo is the persistence port of the credential slice. caregiverID is passed to Insert
// separately from the row because it is the isolation key taken from the session, never from the body.
type CredentialRepo interface {
	ListByCaregiver(ctx context.Context, caregiverID string) ([]CredentialRow, error)
	FindByFile(ctx context.Context, caregiverID, fileID string) (*CredentialRow, error)
	Insert(ctx context.Context, caregiverID string, row *CredentialRow) error
}

// MessageResult is the Android ApiMessage payload ({message}), mirroring
// order/application.MessageResult for the same envelope shape.
type MessageResult struct {
	Message string `json:"message"`
}

// CredentialListItem is one item of GET /api/v1/caregiver/credentials (Android Credential).
type CredentialListItem struct {
	ID          string `json:"id"`
	Type        string `json:"type"`
	Title       string `json:"title"`
	Detail      string `json:"detail"`
	StatusLabel string `json:"statusLabel"`
	Status      string `json:"status"`
	Valid       bool   `json:"valid"`
	ExpiresOn   string `json:"expiresOn,omitempty"`
	SubmittedAt int64  `json:"submittedAt"`
	FileID      string `json:"fileId,omitempty"`
}

// CredentialSubmitInput is POST /api/v1/caregiver/credentials.
// There is deliberately no verified / verifiedAt / verifiedBy field the client can fill in: the
// review verdict is the console's, and a submission that tries to carry one is refused (AGENTS.md §2.5).
type CredentialSubmitInput struct {
	Type       string `json:"type"`
	FileID     string `json:"fileId"`
	Note       string `json:"note"`
	Verified   *bool  `json:"verified"`
	VerifiedAt *int64 `json:"verifiedAt"`
	VerifiedBy *string `json:"verifiedBy"`
}

// CredentialService is the caregiver-facing credential surface: the self list plus "submit for review".
type CredentialService struct {
	repo  CredentialRepo
	files FileVerifier
	now   func() int64
}

func NewCredentialService(repo CredentialRepo, files FileVerifier) *CredentialService {
	return &CredentialService{repo: repo, files: files, now: clock.NowMillis}
}

const (
	maxCredentialNoteRunes = 500
	credStatusPending      = "PENDING_REVIEW"
	credStatusVerified     = "VERIFIED"
	credStatusExpired      = "EXPIRED"
)

var credentialTypes = map[string]bool{
	CredHealthCert: true, CredTrainingPass: true, CredCareAideLevel: true, CredInsurance: true,
}

func credentialValidation(message, field, reason string) error {
	return errs.New(errs.CodeValidation, http.StatusUnprocessableEntity, message, map[string]any{
		"fields": []map[string]string{{"field": field, "reason": reason}},
	})
}

func (s *CredentialService) selfScope(p httptransport.Principal) (string, error) {
	if p.ActorType != actor.TypeCaregiver {
		return "", errs.Unauthorized(errs.CodeUnauthorized, "该接口仅接单端账号可用")
	}
	caregiverID := strings.TrimSpace(p.CaregiverID)
	if caregiverID == "" {
		// Same rule as Me(): the isolation key comes from the resolved session only.
		return "", errs.Unauthorized(errs.CodeUnauthorized, "未登录或登录已失效")
	}
	return caregiverID, nil
}

// List implements GET /api/v1/caregiver/credentials. It answers a bare array (the client model is
// ApiEnvelope<List<Credential>>, matching the offers route).
func (s *CredentialService) List(ctx context.Context, p httptransport.Principal) ([]CredentialListItem, error) {
	caregiverID, err := s.selfScope(p)
	if err != nil {
		return nil, err
	}
	rows, err := s.repo.ListByCaregiver(ctx, caregiverID)
	if err != nil {
		return nil, err
	}
	now := s.now()
	out := make([]CredentialListItem, 0, len(rows))
	for _, row := range rows {
		item := CredentialListItem{
			ID: row.ID, Type: row.Type, Title: selfCredentialTitles[row.Type],
			Status: credStatusPending, SubmittedAt: row.CreatedAt, FileID: row.FileID,
		}
		switch {
		case !row.Verified:
			item.StatusLabel = "待审核"
			item.Detail = "已提交，等待县站审核；审核通过前不计入接单资格"
			if row.Note != "" {
				item.Detail = item.Detail + "（备注：" + row.Note + "）"
			}
		case row.ExpiresAt > 0 && row.ExpiresAt <= now:
			item.Status = credStatusExpired
			item.StatusLabel = "已过期"
			item.Detail = "已于 " + formatExpiryDate(row.ExpiresAt) + " 过期，请重新提交"
			item.ExpiresOn = formatExpiryDate(row.ExpiresAt)
		default:
			item.Status = credStatusVerified
			item.StatusLabel = "已核验"
			item.Valid = true
			if on := formatExpiryDate(row.ExpiresAt); on != "" {
				item.Detail = "县站已核验，有效期至 " + on
				item.ExpiresOn = on
			} else {
				item.Detail = "县站已核验"
			}
		}
		// A type the platform no longer recognises still has to be shown (it exists in the table);
		// fall back to the raw code as the title so the list never renders an empty row.
		if item.Title == "" {
			item.Title = row.Type
		}
		out = append(out, item)
	}
	return out, nil
}

// Submit implements POST /api/v1/caregiver/credentials: every submission lands as 待人工审核.
// The same (caregiver, fileId) pair returns the existing row instead of duplicating a review item.
func (s *CredentialService) Submit(
	ctx context.Context, p httptransport.Principal, in CredentialSubmitInput,
) (*MessageResult, error) {
	caregiverID, err := s.selfScope(p)
	if err != nil {
		return nil, err
	}
	if in.Verified != nil || in.VerifiedAt != nil || in.VerifiedBy != nil {
		return nil, credentialValidation(
			"资质审核由县站在后台完成，接单端不能自行标记已核验", "verified", "review fields are server-owned")
	}
	typ := strings.ToUpper(strings.TrimSpace(in.Type))
	if !credentialTypes[typ] {
		return nil, credentialValidation("不支持的资质类型", "type", "unknown credential type")
	}
	fileID := strings.TrimSpace(in.FileID)
	if fileID == "" {
		return nil, credentialValidation("请先上传资质照片再提交", "fileId", "required")
	}
	note := strings.TrimSpace(in.Note)
	if utf8.RuneCountInString(note) > maxCredentialNoteRunes {
		return nil, credentialValidation("备注过长（最多 500 字）", "note", "too long")
	}
	if s.files == nil {
		return nil, errs.Internal("文件校验未配置")
	}
	file, err := s.files.VerifyCredentialFile(ctx, fileID, strings.TrimSpace(p.UserID))
	if err != nil {
		return nil, err
	}
	if file == nil {
		return nil, credentialValidation("资质照片校验失败，请重新上传", "fileId", "file not verified")
	}
	if existing, err := s.repo.FindByFile(ctx, caregiverID, fileID); err != nil {
		return nil, err
	} else if existing != nil {
		if existing.Type != typ {
			return nil, credentialValidation("该照片已用于其他资质类型，请重新上传", "fileId", "file already bound to another type")
		}
		return &MessageResult{Message: "该资质照片已提交，正在县站审核中"}, nil
	}
	now := s.now()
	// verified=false / verified_at=0 / expires_at=0 are the point of this endpoint: the caregiver can
	// submit evidence, never grant themselves validity. The 有效期 is entered by the reviewer.
	row := &CredentialRow{
		ID: id.New(), Type: typ, Note: note, FileID: fileID,
		Verified: false, VerifiedAt: 0, ExpiresAt: 0, CreatedAt: now, UpdatedAt: now,
	}
	if err := s.repo.Insert(ctx, caregiverID, row); err != nil {
		return nil, err
	}
	return &MessageResult{Message: "已提交，等待县站审核（审核通过后才会计入接单资格）"}, nil
}
