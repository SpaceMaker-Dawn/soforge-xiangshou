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
	httptransport "guard-care/internal/shared/transport/http"
)

type CaregiverAdminRepo interface {
	CountyExists(ctx context.Context, countyID string) (bool, error)
	PhoneExists(ctx context.Context, phoneHash string) (bool, error)
	CreateCaregiver(ctx context.Context, caregiverID, accountID, name, countyID, phoneEnc, phoneHash string, now int64) error
	RequiredCredentialsValid(ctx context.Context, caregiverID string, now int64) (bool, error)
	SetCaregiverStatus(ctx context.Context, caregiverID, status, accountStatus string, now int64) (bool, error)
	CurrentStatus(ctx context.Context, caregiverID string) (string, string, string, error) // caregiver status, account status, county
}

type CaregiverAdminService struct {
	repo   CaregiverAdminRepo
	audit  AuditRecorder
	cipher PhoneCipher
	now    func() int64
}

func NewCaregiverAdminService(repo CaregiverAdminRepo, audit AuditRecorder, cipher PhoneCipher) *CaregiverAdminService {
	return &CaregiverAdminService{repo: repo, audit: audit, cipher: cipher, now: clock.NowMillis}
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

func (s *CaregiverAdminService) record(ctx context.Context, p httptransport.Principal, action, resource, resourceID, countyID string, detail map[string]any, meta RequestMeta) {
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

func (s *CaregiverAdminService) Create(ctx context.Context, p httptransport.Principal, in CaregiverCreateInput, meta RequestMeta) (map[string]any, error) {
	scope, err := httptransport.ResolveCountyScope(p, in.CountyID)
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
	caregiverID, accountID := id.New(), id.New()
	if err := s.repo.CreateCaregiver(ctx, caregiverID, accountID, name, scope, phoneEnc, phoneHash, now); err != nil {
		if errs.IsUniqueViolation(err) {
			return nil, errs.Conflict("该手机号已存在陪护员或登录账号")
		}
		return nil, err
	}
	s.record(ctx, p, "CAREGIVER_CREATE", "caregiver", caregiverID, scope, map[string]any{"countyId": scope, "name": name}, meta)
	return map[string]any{"id": caregiverID, "name": name, "countyId": scope, "status": "ONBOARDING"}, nil
}

func (s *CaregiverAdminService) Verify(ctx context.Context, p httptransport.Principal, caregiverID string, in CaregiverVerifyInput, meta RequestMeta) (map[string]any, error) {
	scope, err := httptransport.ResolveCountyScope(p, "")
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
		if _, err := s.repo.SetCaregiverStatus(ctx, caregiverID, "ACTIVE", "", now); err != nil {
			return nil, err
		}
	}
	s.record(ctx, p, "CAREGIVER_VERIFY", "caregiver", caregiverID, countyID, map[string]any{"decision": decision, "reason": strings.TrimSpace(in.Reason)}, meta)
	return map[string]any{"id": caregiverID, "decision": decision}, nil
}

func (s *CaregiverAdminService) Suspend(ctx context.Context, p httptransport.Principal, caregiverID string, in CaregiverSuspendInput, meta RequestMeta) (map[string]any, error) {
	scope, err := httptransport.ResolveCountyScope(p, "")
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
		if _, err := s.repo.SetCaregiverStatus(ctx, caregiverID, "SUSPENDED", "SUSPENDED", now); err != nil {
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
		if _, err := s.repo.SetCaregiverStatus(ctx, caregiverID, "ACTIVE", acct, now); err != nil {
			return nil, err
		}
	case "BLACKLIST":
		if status == "BLACKLISTED" {
			return nil, errs.Conflict("该陪护员已列入黑名单")
		}
		if _, err := s.repo.SetCaregiverStatus(ctx, caregiverID, "BLACKLISTED", "DISABLED", now); err != nil {
			return nil, err
		}
	default:
		return nil, adminValidation("操作不合法（SUSPEND / RESUME / BLACKLIST）", "action", "invalid")
	}
	s.record(ctx, p, "CAREGIVER_SUSPEND", "caregiver", caregiverID, countyID, map[string]any{"action": action, "reason": reason}, meta)
	return map[string]any{"id": caregiverID, "action": action}, nil
}
