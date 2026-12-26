package application

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strings"
	"unicode/utf8"

	"guard-care/internal/shared/kernel/actor"
	"guard-care/internal/shared/kernel/clock"
	"guard-care/internal/shared/kernel/errs"
	"guard-care/internal/shared/kernel/id"
	httptransport "guard-care/internal/shared/transport/http"
)

// Audit actions registered in docs/工程规范与约定.md §7.4 (STAFF / caregiver_credential).
const (
	auditCredentialRegister = "CAREGIVER_CREDENTIAL_REGISTER"
	auditCredentialVerify   = "CAREGIVER_CREDENTIAL_VERIFY"
)

// ErrCredentialFileTaken is what the repo returns when the insert hits
// uq_credentials_caregiver_file: the same photo is already in this caregiver's review queue. The
// sentinel keeps the pgconn error type inside the infrastructure layer (same shape as partner's
// ErrHospitalDuplicate).
var ErrCredentialFileTaken = errors.New("credential file already registered")

// credentialExpiringWindowMs is the "即将到期" horizon of the console (same 30 天口径 as
// GET /admin/compliance/expiring and 数据库设计 §2.4 的证照提醒).
const credentialExpiringWindowMs = int64(30 * 24 * 60 * 60 * 1000)

// AuditEntry / AuditRecorder are this module's own audit port (AGENTS.md §3.1 依赖方向: the caregiver
// module never imports another module's application package; internal/bootstrap/adapters.go converts).
type AuditEntry struct {
	Actor      actor.Actor
	Action     string
	Resource   string
	ResourceID string
	CountyID   string
	RequestID  string
	IP         string
	Detail     map[string]any
}

type AuditRecorder interface {
	Record(ctx context.Context, entry AuditEntry) error
}

// PhoneCipher is the credential-number / phone masking port, satisfied by iam/infrastructure.Security
// through the assembly layer (same port shape the order module declares as PhoneDecryptor).
type PhoneCipher interface {
	Encrypt(plain string) (string, error)
	Decrypt(enc string) (string, error)
	MaskPhone(phone string) string
}

// AdminCaregiverRecord is the row set the console profile needs, including the linked login account.
type AdminCaregiverRecord struct {
	ID              string
	Name            string
	CountyID        string
	Status          string
	Rating          int
	CompletedOrders int
	PhoneEnc        string
	CreatedAt       int64
	// AccountStatus / LastLoginAt come from caregiver_accounts; a caregiver without an account is
	// legal (onboarding before first login), so both stay empty/0 instead of failing the read.
	AccountStatus string
	LastLoginAt   int64
}

// AdminCredentialRecord is one caregiver_credentials row in its full admin shape (number_enc stays
// encrypted here; only numberMasked leaves the service).
type AdminCredentialRecord struct {
	ID         string
	Type       string
	NumberEnc  string
	Issuer     string
	Level      string
	Note       string
	FileID     string
	Verified   bool
	VerifiedAt int64
	VerifiedBy string
	ExpiresAt  int64
	CreatedAt  int64
	UpdatedAt  int64
}

// VerifyStamp is the review verdict written by a conditional UPDATE, so two reviewers cannot both
// "first-approve" the same row.
type VerifyStamp struct {
	Approved   bool
	ExpiresAt  int64
	VerifiedBy string
	Now        int64
}

type AdminCaregiverRepo interface {
	Caregiver(ctx context.Context, caregiverID string) (*AdminCaregiverRecord, error)
	CredentialRecords(ctx context.Context, caregiverID string) ([]AdminCredentialRecord, error)
	FindCredential(ctx context.Context, caregiverID, credentialID string) (*AdminCredentialRecord, error)
	InsertCredential(ctx context.Context, caregiverID string, row *AdminCredentialRecord) error
	ApplyVerify(ctx context.Context, caregiverID, credentialID string, u VerifyStamp) (bool, error)
}

type RequestMeta struct {
	IP        string
	RequestID string
}

// AdminCaregiverService is the console-side caregiver slice: 档案详情、证照补录、资质人审（PRE-20）。
type AdminCaregiverService struct {
	repo   AdminCaregiverRepo
	audit  AuditRecorder
	cipher PhoneCipher
	now    func() int64
}

func NewAdminCaregiverService(repo AdminCaregiverRepo, audit AuditRecorder, cipher PhoneCipher) *AdminCaregiverService {
	return &AdminCaregiverService{repo: repo, audit: audit, cipher: cipher, now: clock.NowMillis}
}

func adminValidation(message, name, reason string) error {
	return errs.New(errs.CodeValidation, http.StatusUnprocessableEntity, message, map[string]any{
		"fields": []map[string]string{{"field": name, "reason": reason}},
	})
}

// staffScope is the hard gate the brief names: 资质人审只能由后台管理身份发起。Casbin already keeps a
// CAREGIVER/CUSTOMER token off the /admin routes, and this check makes the use case refuse the same way
// if it is ever wired to another group — the reviewer identity is always the session principal, never a
// body field (verifiedBy is not accepted as input).
func (s *AdminCaregiverService) staffScope(p httptransport.Principal, caregiverID string) (string, error) {
	if p.ActorType != actor.TypeStaff {
		return "", errs.Forbidden(errs.CodeForbidden, "资质登记与人审仅限后台管理身份")
	}
	countyScope, err := httptransport.ResolveCountyScope(p, "")
	if err != nil {
		return "", err
	}
	if caregiverID == "" {
		return "", errs.NotFound("陪护员不存在")
	}
	return countyScope, nil
}

// loadCaregiver resolves the row and applies the county DataScope; the profile route answers 403 per
// 《API契约》§2.7.1 (the console is expected to know its own caregivers).
func (s *AdminCaregiverService) loadCaregiver(ctx context.Context, countyScope, caregiverID string) (*AdminCaregiverRecord, error) {
	rec, err := s.repo.Caregiver(ctx, strings.TrimSpace(caregiverID))
	if err != nil {
		return nil, err
	}
	if rec == nil {
		return nil, errs.NotFound("陪护员不存在")
	}
	if countyScope != "" && rec.CountyID != countyScope {
		return nil, errs.Forbidden(errs.CodeForbidden, "无权访问其他县区的数据")
	}
	return rec, nil
}

// credentialStatus is the same three-value vocabulary the接单端 sees (credentials.go), so a review that
// lands on the console flips the caregiver-facing label without a second state machine.
func credentialStatus(row *AdminCredentialRecord, now int64) string {
	switch {
	case !row.Verified:
		return credStatusPending
	case row.ExpiresAt > 0 && row.ExpiresAt <= now:
		return credStatusExpired
	default:
		return credStatusVerified
	}
}

// AdminCredentialItem is one credential as the console sees it (number is masked, never plaintext).
type AdminCredentialItem struct {
	ID           string `json:"id"`
	Type         string `json:"type"`
	NumberMasked string `json:"numberMasked,omitempty"`
	Issuer       string `json:"issuer,omitempty"`
	Level        string `json:"level,omitempty"`
	FileID       string `json:"fileId,omitempty"`
	Note         string `json:"note"`
	Verified     bool   `json:"verified"`
	VerifiedAt   int64  `json:"verifiedAt"`
	VerifiedBy   string `json:"verifiedBy,omitempty"`
	ExpiresAt    int64  `json:"expiresAt"`
	Status       string `json:"status"`
}

// AdminCaregiverAccount is the linked login account summary of the profile payload.
type AdminCaregiverAccount struct {
	Status      string `json:"status"`
	LastLoginAt int64  `json:"lastLoginAt"`
}

// AdminCaregiverProfile is the GET /api/v1/admin/caregivers/:id body.
type AdminCaregiverProfile struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	PhoneMasked     string `json:"phoneMasked"`
	CountyID        string `json:"countyId"`
	Status          string `json:"status"`
	Rating          int    `json:"rating"`
	CompletedOrders int    `json:"completedOrders"`
	// skills/trainings/penalties have no table yet (数据库设计 §3.4 预留 000011，本批未落). They stay in
	// the payload as empty arrays so the drawer contract does not change when those slices land.
	Skills      []string              `json:"skills"`
	Trainings   []string              `json:"trainings"`
	Credentials []AdminCredentialItem `json:"credentials"`
	Penalties   []string              `json:"penalties"`
	Account     AdminCaregiverAccount `json:"account"`
	CreatedAt   int64                 `json:"createdAt"`
}

func (s *AdminCaregiverService) toItem(row *AdminCredentialRecord, now int64) AdminCredentialItem {
	item := AdminCredentialItem{
		ID: row.ID, Type: row.Type, Issuer: row.Issuer, Level: row.Level,
		FileID: row.FileID, Note: row.Note, Verified: row.Verified, VerifiedAt: row.VerifiedAt,
		VerifiedBy: row.VerifiedBy, ExpiresAt: row.ExpiresAt, Status: credentialStatus(row, now),
	}
	if row.NumberEnc != "" && s.cipher != nil {
		// A row the current key cannot open (rotated key, hand-inserted data) must not fail the whole
		// profile: the reviewer still sees type/validity, only the masked number is dropped.
		if plain, err := s.cipher.Decrypt(row.NumberEnc); err == nil && plain != "" {
			item.NumberMasked = maskTail(plain)
		}
	}
	return item
}

// maskTail keeps the last four characters, which is all the console needs to tell two certificates
// apart; the full number stays encrypted at rest.
func maskTail(v string) string {
	v = strings.TrimSpace(v)
	r := []rune(v)
	if len(r) == 0 {
		return ""
	}
	if len(r) <= 4 {
		return "****"
	}
	return "****" + string(r[len(r)-4:])
}

// Detail implements GET /api/v1/admin/caregivers/:id.
func (s *AdminCaregiverService) Detail(ctx context.Context, p httptransport.Principal, caregiverID string) (*AdminCaregiverProfile, error) {
	countyScope, err := s.staffScope(p, strings.TrimSpace(caregiverID))
	if err != nil {
		return nil, err
	}
	rec, err := s.loadCaregiver(ctx, countyScope, caregiverID)
	if err != nil {
		return nil, err
	}
	rows, err := s.repo.CredentialRecords(ctx, rec.ID)
	if err != nil {
		return nil, err
	}
	now := s.now()
	items := make([]AdminCredentialItem, 0, len(rows))
	for i := range rows {
		items = append(items, s.toItem(&rows[i], now))
	}
	phone := ""
	if rec.PhoneEnc != "" && s.cipher != nil {
		if plain, derr := s.cipher.Decrypt(rec.PhoneEnc); derr == nil && plain != "" {
			phone = s.cipher.MaskPhone(plain)
		}
	}
	return &AdminCaregiverProfile{
		ID: rec.ID, Name: rec.Name, PhoneMasked: phone, CountyID: rec.CountyID, Status: rec.Status,
		Rating: rec.Rating, CompletedOrders: rec.CompletedOrders,
		Skills: []string{}, Trainings: []string{}, Credentials: items, Penalties: []string{},
		Account:   AdminCaregiverAccount{Status: rec.AccountStatus, LastLoginAt: rec.LastLoginAt},
		CreatedAt: rec.CreatedAt,
	}, nil
}

// AdminCredentialInput is the POST /api/v1/admin/caregivers/:id/credentials body.
// There is no verified/verifiedBy field: the verdict belongs to the review endpoint, not to录入.
type AdminCredentialInput struct {
	Type      string `json:"type"`
	Number    string `json:"number"`
	Issuer    string `json:"issuer"`
	Level     string `json:"level"`
	FileID    string `json:"fileId"`
	Note      string `json:"note"`
	ExpiresAt int64  `json:"expiresAt"`
}

// RegisterCredential implements POST /api/v1/admin/caregivers/:id/credentials: 后台补录证照.
// The row always lands as PENDING_REVIEW (verified=false, verified_at=0) even when the operator knows
// the expiry date, so the资质门禁 cannot be fed by an unreviewed entry.
func (s *AdminCaregiverService) RegisterCredential(
	ctx context.Context, p httptransport.Principal, caregiverID string, in AdminCredentialInput, meta RequestMeta,
) (*AdminCredentialItem, error) {
	countyScope, err := s.staffScope(p, strings.TrimSpace(caregiverID))
	if err != nil {
		return nil, err
	}
	rec, err := s.loadCaregiver(ctx, countyScope, caregiverID)
	if err != nil {
		return nil, err
	}
	typ := strings.ToUpper(strings.TrimSpace(in.Type))
	if !credentialTypes[typ] {
		return nil, adminValidation("不支持的资质类型", "type", "unknown credential type")
	}
	note := strings.TrimSpace(in.Note)
	if utf8.RuneCountInString(note) > maxCredentialNoteRunes {
		return nil, adminValidation("备注过长（最多 500 字）", "note", "too long")
	}
	issuer := strings.TrimSpace(in.Issuer)
	if utf8.RuneCountInString(issuer) > 128 {
		return nil, adminValidation("发证机构过长（最多 128 字）", "issuer", "too long")
	}
	level := strings.TrimSpace(in.Level)
	if utf8.RuneCountInString(level) > 32 {
		return nil, adminValidation("等级过长（最多 32 字）", "level", "too long")
	}
	expiresAt := in.ExpiresAt
	if expiresAt < 0 {
		return nil, adminValidation("有效期不合法", "expiresAt", "must be a positive unix millisecond timestamp")
	}
	number := strings.TrimSpace(in.Number)
	if utf8.RuneCountInString(number) > 64 {
		return nil, adminValidation("证件编号过长（最多 64 字）", "number", "too long")
	}
	numberEnc := ""
	if number != "" {
		if s.cipher == nil {
			return nil, errs.Internal("证件编号加密未配置")
		}
		enc, cerr := s.cipher.Encrypt(number)
		if cerr != nil {
			return nil, errs.Internal("证件编号加密失败")
		}
		numberEnc = enc
	}
	now := s.now()
	row := &AdminCredentialRecord{
		ID: id.New(), Type: typ, NumberEnc: numberEnc, Issuer: issuer, Level: level,
		Note: note, FileID: strings.TrimSpace(in.FileID),
		Verified: false, VerifiedAt: 0, ExpiresAt: expiresAt, CreatedAt: now, UpdatedAt: now,
	}
	if err := s.repo.InsertCredential(ctx, rec.ID, row); err != nil {
		if errors.Is(err, ErrCredentialFileTaken) || errs.IsUniqueViolation(err) {
			// uq_credentials_caregiver_file (000009): the same photo is already in the review queue.
			return nil, errs.Conflict("该资质照片已登记，请勿重复提交")
		}
		return nil, err
	}
	item := s.toItem(row, now)
	// resource_id is the credential row (resource = caregiver_credential); §7.4 keeps the
	// caregiver in detail.caregiverId.
	s.auditRecord(ctx, p, auditCredentialRegister, rec.CountyID, row.ID, map[string]any{
		"caregiverId": rec.ID,
		"type":        typ,
		"expiresAt":   expiresAt,
	}, meta)
	return &item, nil
}

// CredentialVerifyInput is the POST .../credentials/:credentialId/verify body (PRE-20 closure).
type CredentialVerifyInput struct {
	Decision  string `json:"decision"`
	ExpiresAt int64  `json:"expiresAt"`
	Reason    string `json:"reason"`
}

// VerifyCredential implements the human review. Both verdicts stamp verified_at/verified_by with the
// session principal; only APPROVE flips verified and records the expiry, only REJECT keeps a reason.
// Re-reviewing an approved row is a 40900 conflict, decided by the conditional UPDATE so two open
// drawers cannot both report success.
func (s *AdminCaregiverService) VerifyCredential(
	ctx context.Context, p httptransport.Principal, caregiverID, credentialID string,
	in CredentialVerifyInput, meta RequestMeta,
) (*AdminCredentialItem, error) {
	countyScope, err := s.staffScope(p, strings.TrimSpace(caregiverID))
	if err != nil {
		return nil, err
	}
	rec, err := s.loadCaregiver(ctx, countyScope, caregiverID)
	if err != nil {
		return nil, err
	}
	decision := strings.ToUpper(strings.TrimSpace(in.Decision))
	if decision != "APPROVE" && decision != "REJECT" {
		return nil, adminValidation("请选择审核结论（通过 / 驳回）", "decision", "unknown decision")
	}
	reason := strings.TrimSpace(in.Reason)
	if decision == "REJECT" && reason == "" {
		return nil, adminValidation("驳回时必须填写原因", "reason", "required")
	}
	if utf8.RuneCountInString(reason) > maxCredentialNoteRunes {
		return nil, adminValidation("原因过长（最多 500 字）", "reason", "too long")
	}
	row, err := s.repo.FindCredential(ctx, rec.ID, strings.TrimSpace(credentialID))
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, errs.NotFound("资质记录不存在")
	}
	if row.Verified {
		return nil, errs.Conflict("该资质已核验通过，无需重复审核")
	}
	now := s.now()
	stamp := VerifyStamp{Approved: decision == "APPROVE", VerifiedBy: strings.TrimSpace(p.UserID), Now: now}
	if stamp.Approved {
		if in.ExpiresAt <= now {
			return nil, adminValidation("通过时必须填写晚于当前时间的有效期", "expiresAt", "must be in the future")
		}
		stamp.ExpiresAt = in.ExpiresAt
	} else {
		// A rejection keeps the stored expiry visible (0 for a fresh submission) instead of silently
		// rewriting it; the row stays unverified either way.
		stamp.ExpiresAt = row.ExpiresAt
	}
	if stamp.VerifiedBy == "" {
		return nil, errs.Unauthorized(errs.CodeUnauthorized, "登录状态异常，请重新登录")
	}
	ok, err := s.repo.ApplyVerify(ctx, rec.ID, row.ID, stamp)
	if err != nil {
		return nil, err
	}
	if !ok {
		// Someone else's review landed between the read and this statement.
		return nil, errs.Conflict("该资质已被审核，请刷新后查看")
	}
	row.Verified = stamp.Approved
	row.VerifiedAt = now
	row.VerifiedBy = stamp.VerifiedBy
	row.ExpiresAt = stamp.ExpiresAt
	row.UpdatedAt = now
	item := s.toItem(row, now)
	s.auditRecord(ctx, p, auditCredentialVerify, rec.CountyID, row.ID, map[string]any{
		"caregiverId": rec.ID,
		"type":        row.Type,
		"decision":    decision,
		"reason":      reason,
		"expiresAt":   stamp.ExpiresAt,
	}, meta)
	return &item, nil
}

func (s *AdminCaregiverService) auditRecord(
	ctx context.Context, p httptransport.Principal, action, countyID, resourceID string,
	detail map[string]any, meta RequestMeta,
) {
	if s.audit == nil {
		return
	}
	err := s.audit.Record(ctx, AuditEntry{
		Actor: actor.Actor{
			Type: actor.TypeStaff, ID: p.UserID, Name: p.Name, RoleCode: p.RoleCode,
			CountyID: p.CountyID, Channel: "admin",
		},
		Action: action, Resource: "caregiver_credential", ResourceID: resourceID,
		CountyID: countyID, RequestID: meta.RequestID, IP: meta.IP, Detail: detail,
	})
	if err != nil {
		log.Printf("[audit] record %s failed: %v", action, err)
	}
}
