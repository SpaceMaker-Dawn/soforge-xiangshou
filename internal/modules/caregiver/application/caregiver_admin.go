package application

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"log"
	"net/http"
	"strings"
	"unicode/utf8"

	"guard-care/internal/shared/kernel/actor"
	"guard-care/internal/shared/kernel/clock"
	"guard-care/internal/shared/kernel/errs"
	"guard-care/internal/shared/kernel/id"
	appctx "guard-care/internal/shared/kernel/appctx"
)

type CaregiverAdminRepo interface {
	CountyExists(ctx context.Context, countyID string) (bool, error)
	PhoneExists(ctx context.Context, phoneHash string) (bool, error)
	CreateCaregiver(ctx context.Context, caregiverID, name, countyID, phoneEnc, phoneHash string, now int64) error
	SoftDeleteCaregiver(ctx context.Context, caregiverID string, now int64) error
	RequiredCredentialsValid(ctx context.Context, caregiverID string, now int64) (bool, error)
	SetCaregiverStatus(ctx context.Context, caregiverID, status string, now int64) (bool, error)
	CurrentStatus(ctx context.Context, caregiverID string) (string, string, string, error) // caregiver status, account status, county
}

// CaregiverAccountProvisioner owns every write to caregiver_accounts. That table belongs to the IAM
// module; the caregiver module reaches it through this port (implemented by iam/application and wired
// in bootstrap) instead of issuing INSERT/UPDATE against another module's table.
type CaregiverAccountProvisioner interface {
	ProvisionPendingAccount(ctx context.Context, accountID, caregiverID, phoneHash, phoneEnc string, now int64) error
	SetAccountStatus(ctx context.Context, caregiverID, status string, now int64) error
}

type CaregiverAdminService struct {
	repo     CaregiverAdminRepo
	audit    AuditRecorder
	cipher   PhoneCipher
	accounts CaregiverAccountProvisioner
	now      func() int64
}

func NewCaregiverAdminService(repo CaregiverAdminRepo, audit AuditRecorder, cipher PhoneCipher, accounts CaregiverAccountProvisioner) *CaregiverAdminService {
	return &CaregiverAdminService{repo: repo, audit: audit, cipher: cipher, accounts: accounts, now: clock.NowMillis}
}

type CaregiverCreateInput struct {
	Name     string `json:"name"`
	Phone    string `json:"phone"`
	CountyID string `json:"countyId"`
	Note     string `json:"note"`
}

type CaregiverVerifyInput struct {
	Decision string `json:"decision"`
	Reason   string `json:"reason"`
}

type CaregiverSuspendInput struct {
	Action string `json:"action"`
	Reason string `json:"reason"`
}

func (s *CaregiverAdminService) record(ctx context.Context, p appctx.Principal, action, resource, resourceID, countyID string, detail map[string]any, meta RequestMeta) {
	if s.audit == nil {
		return
	}
	if err := s.audit.Record(ctx, AuditEntry{
		Actor: actor.Actor{Type: actor.TypeStaff, ID: p.UserID, Name: p.Name, RoleCode: p.RoleCode, CountyID: p.CountyID, Channel: "admin"},
		Action: action, Resource: resource, ResourceID: resourceID, CountyID: countyID,
		RequestID: meta.RequestID, IP: meta.IP, Detail: detail,
	}); err != nil {
		log.Printf("[audit] record %s failed: %v", action, err)
	}
}

func (s *CaregiverAdminService) Create(ctx context.Context, p appctx.Principal, in CaregiverCreateInput, meta RequestMeta) (map[string]any, error) {
	scope, err := appctx.ResolveCountyScope(p, in.CountyID)
	if err != nil {
		return nil, err
	}
	if scope == "" {
		return nil, adminValidation("请选择所属县区", "countyId", "required")
	}
	exists, err := s.repo.CountyExists(ctx, scope)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, adminValidation("县区不存在", "countyId", "unknown county")
	}
	name := strings.TrimSpace(in.Name)
	if name == "" || utf8.RuneCountInString(name) > 64 {
		return nil, adminValidation("请填写陪护员姓名（最多 64 字）", "name", "required or too long")
	}
	phone := strings.TrimSpace(in.Phone)
	if len(phone) < 6 || len(phone) > 20 {
		return nil, adminValidation("请填写正确的手机号", "phone", "invalid")
	}
	if s.cipher == nil {
		return nil, errs.Internal("手机号加密未配置")
	}
	sum := sha256.Sum256([]byte(phone))
	phoneHash := hex.EncodeToString(sum[:])
	dup, err := s.repo.PhoneExists(ctx, phoneHash)
	if err != nil {
		return nil, err
	}
	if dup {
		return nil, errs.Conflict("该手机号已存在陪护员或登录账号")
	}
	phoneEnc, err := s.cipher.Encrypt(phone)
	if err != nil {
		return nil, errs.Internal("手机号加密失败")
	}
	now := s.now()
	if s.accounts == nil {
		return nil, errs.Internal("陪护员账号开通端口未接入")
	}
	caregiverID, accountID := id.New(), id.New()
	if err := s.repo.CreateCaregiver(ctx, caregiverID, name, scope, phoneEnc, phoneHash, now); err != nil {
		if errs.IsUniqueViolation(err) {
			return nil, errs.Conflict("该手机号已存在陪护员或登录账号")
		}
		return nil, err
	}
	if err := s.accounts.ProvisionPendingAccount(ctx, accountID, caregiverID, phoneHash, phoneEnc, now); err != nil {
		// The two writes live in different modules (caregivers here, caregiver_accounts in IAM), so
		// the account write can no longer share the caregiver INSERT transaction. Compensate by
		// soft-deleting the caregiver row, otherwise the phone would stay blocked with no account.
		if derr := s.repo.SoftDeleteCaregiver(ctx, caregiverID, now); derr != nil {
			log.Printf("[caregiver] provision account failed and caregiver rollback failed: %v / %v", err, derr)
		}
		if errs.IsUniqueViolation(err) {
			return nil, errs.Conflict("该手机号已存在陪护员或登录账号")
		}
		return nil, err
	}
	s.record(ctx, p, "CAREGIVER_CREATE", "caregiver", caregiverID, scope, map[string]any{"countyId": scope, "name": name}, meta)
	return map[string]any{"id": caregiverID, "name": name, "countyId": scope, "status": "ONBOARDING"}, nil
}

// changeStatus updates the caregiver row and, when accountStatus is non-empty, the IAM account row
// through the provisioner port. If the account write fails the caregiver row is reverted to
// prevStatus so the two modules do not silently drift apart.
func (s *CaregiverAdminService) changeStatus(ctx context.Context, caregiverID, prevStatus, newStatus, accountStatus string, now int64) error {
	ok, err := s.repo.SetCaregiverStatus(ctx, caregiverID, newStatus, now)
	if err != nil {
		return err
	}
	if !ok {
		return errs.NotFound("陪护员不存在")
	}
	if accountStatus == "" {
		return nil
	}
	if s.accounts == nil {
		_, _ = s.repo.SetCaregiverStatus(ctx, caregiverID, prevStatus, now)
		return errs.Internal("陪护员账号端口未接入")
	}
	if err := s.accounts.SetAccountStatus(ctx, caregiverID, accountStatus, now); err != nil {
		if _, rerr := s.repo.SetCaregiverStatus(ctx, caregiverID, prevStatus, now); rerr != nil {
			log.Printf("[caregiver] account status sync failed and caregiver revert failed: %v / %v", err, rerr)
		}
		return err
	}
	return nil
}

func (s *CaregiverAdminService) Verify(ctx context.Context, p appctx.Principal, caregiverID string, in CaregiverVerifyInput, meta RequestMeta) (map[string]any, error) {
	scope, err := appctx.ResolveCountyScope(p, "")
	if err != nil {
		return nil, err
	}
	status, _, countyID, err := s.repo.CurrentStatus(ctx, strings.TrimSpace(caregiverID))
	if err != nil {
		return nil, err
	}
	if status == "" {
		return nil, errs.NotFound("陪护员不存在")
	}
	if scope != "" && countyID != scope {
		return nil, errs.Forbidden(errs.CodeForbidden, "无权访问其他县区的数据")
	}
	decision := strings.ToUpper(strings.TrimSpace(in.Decision))
	if decision != "APPROVE" && decision != "REJECT" {
		return nil, adminValidation("请选择审核结论（APPROVE / REJECT）", "decision", "invalid")
	}
	if status != "ONBOARDING" {
		return nil, errs.Conflict("仅待入驻审核（ONBOARDING）的陪护员可以审核")
	}
	now := s.now()
	if decision == "APPROVE" {
		ok, err := s.repo.RequiredCredentialsValid(ctx, caregiverID, now)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, errs.New(errs.CodeCaregiverCredentialIncomplete, http.StatusUnprocessableEntity, "必填证照未齐或已过期，不能通过入驻审核", nil)
		}
		if err := s.changeStatus(ctx, caregiverID, status, "ACTIVE", "", now); err != nil {
			return nil, err
		}
	}
	s.record(ctx, p, "CAREGIVER_VERIFY", "caregiver", caregiverID, countyID, map[string]any{"decision": decision, "reason": strings.TrimSpace(in.Reason)}, meta)
	return map[string]any{"id": caregiverID, "decision": decision}, nil
}

func (s *CaregiverAdminService) Suspend(ctx context.Context, p appctx.Principal, caregiverID string, in CaregiverSuspendInput, meta RequestMeta) (map[string]any, error) {
	scope, err := appctx.ResolveCountyScope(p, "")
	if err != nil {
		return nil, err
	}
	status, accountStatus, countyID, err := s.repo.CurrentStatus(ctx, strings.TrimSpace(caregiverID))
	if err != nil {
		return nil, err
	}
	if status == "" {
		return nil, errs.NotFound("陪护员不存在")
	}
	if scope != "" && countyID != scope {
		return nil, errs.Forbidden(errs.CodeForbidden, "无权访问其他县区的数据")
	}
	action := strings.ToUpper(strings.TrimSpace(in.Action))
	reason := strings.TrimSpace(in.Reason)
	if reason == "" {
		return nil, adminValidation("请填写操作原因", "reason", "required")
	}
	if utf8.RuneCountInString(reason) > 500 {
		return nil, adminValidation("原因过长（最多 500 字）", "reason", "too long")
	}
	now := s.now()
	switch action {
	case "SUSPEND":
		if status != "ACTIVE" {
			return nil, errs.Conflict("仅可接单（ACTIVE）的陪护员可以暂停")
		}
		if err := s.changeStatus(ctx, caregiverID, status, "SUSPENDED", "SUSPENDED", now); err != nil {
			return nil, err
		}
	case "RESUME":
		if status != "SUSPENDED" {
			return nil, errs.Conflict("仅已暂停（SUSPENDED）的陪护员可以恢复")
		}
		ok, err := s.repo.RequiredCredentialsValid(ctx, caregiverID, now)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, errs.New(errs.CodeCaregiverCredentialIncomplete, http.StatusUnprocessableEntity, "证照未齐或已过期，不能恢复接单", nil)
		}
		acct := accountStatus
		if acct == "DISABLED" || acct == "" {
			acct = "ACTIVE"
		}
		if err := s.changeStatus(ctx, caregiverID, status, "ACTIVE", acct, now); err != nil {
			return nil, err
		}
	case "BLACKLIST":
		if status == "BLACKLISTED" {
			return nil, errs.Conflict("该陪护员已列入黑名单")
		}
		if err := s.changeStatus(ctx, caregiverID, status, "BLACKLISTED", "DISABLED", now); err != nil {
			return nil, err
		}
	default:
		return nil, adminValidation("操作不合法（SUSPEND / RESUME / BLACKLIST）", "action", "invalid")
	}
	s.record(ctx, p, "CAREGIVER_SUSPEND", "caregiver", caregiverID, countyID, map[string]any{"action": action, "reason": reason}, meta)
	return map[string]any{"id": caregiverID, "action": action}, nil
}
