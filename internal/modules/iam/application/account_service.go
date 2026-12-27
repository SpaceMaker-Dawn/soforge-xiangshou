package application

import (
	"context"
	"log"
	"regexp"
	"strings"

	"guard-care/internal/modules/iam/domain"
	"guard-care/internal/shared/kernel/actor"
	"guard-care/internal/shared/kernel/clock"
	"guard-care/internal/shared/kernel/errs"
	appctx "guard-care/internal/shared/kernel/appctx"
)

var (
	usernameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{2,31}$`)
	phoneRe    = regexp.MustCompile(`^1[0-9]{10}$`)
)

type AccountService struct {
	staff   domain.StaffRepository
	roles   RoleStore
	hasher  PasswordHasher
	cipher  Cipher
	audit   AuditRecorder
	refresh domain.RefreshTokenRepository
}

func NewAccountService(staff domain.StaffRepository, roles RoleStore, hasher PasswordHasher, cipher Cipher, audit AuditRecorder) *AccountService {
	return &AccountService{staff: staff, roles: roles, hasher: hasher, cipher: cipher, audit: audit}
}

// SetRefreshTokens wires the refresh-token repository so disabling an account revokes every
// session family at once (PRE-10). Optional: when nil the status change still takes effect on the
// next request because Auth re-reads staff_users on every request.
func (s *AccountService) SetRefreshTokens(refresh domain.RefreshTokenRepository) {
	s.refresh = refresh
}

// ChangeStatus implements PATCH /api/v1/admin/staff-users/:id/status (PRE-10):
// SUSPENDED / DISABLED stop the account from logging in or calling APIs (Auth session resolution
// requires ACTIVE); ACTIVE restores it. Rules:
//   - the built-in super admin (is_builtin) cannot be suspended/disabled;
//   - an operator cannot disable their own account;
//   - leaving ACTIVE revokes every refresh token of the target (subject_type=STAFF);
//   - a reason is required and the change is audited (STAFF_STATUS_CHANGE).
func (s *AccountService) ChangeStatus(ctx context.Context, op appctx.Principal, targetID string, in ChangeStatusInput, meta RequestMeta) (*StaffItem, error) {
	status, ok := parseStaffStatus(in.Status)
	if !ok {
		return nil, errs.Validation("账号状态不合法（可选：ACTIVE / SUSPENDED / DISABLED）", nil)
	}
	reason := strings.TrimSpace(in.Reason)
	if reason == "" {
		return nil, errs.Validation("请填写状态变更原因", nil)
	}
	target, err := s.staff.FindByID(ctx, targetID)
	if err != nil {
		return nil, err
	}
	if target == nil {
		return nil, errs.NotFound("账号不存在")
	}
	if target.IsBuiltin && status != domain.StaffActive {
		return nil, errs.Forbidden(errs.CodeForbidden, "内置超管账号受保护，禁止停用")
	}
	if status != domain.StaffActive && target.ID == op.UserID {
		return nil, errs.Forbidden(errs.CodeForbidden, "不能停用当前登录账号")
	}
	if target.Status == status {
		item := s.toItem(ctx, target)
		return &item, nil
	}
	now := clock.NowMillis()
	affected, err := s.staff.SetStatus(ctx, target.ID, status, now)
	if err != nil {
		return nil, err
	}
	if !affected {
		return nil, errs.NotFound("账号不存在")
	}
	// Leaving ACTIVE must invalidate every live session family of the target immediately; a
	// refresh-token revocation failure should not mask the status change, but is logged.
	if status != domain.StaffActive && s.refresh != nil {
		if rerr := s.refresh.RevokeAllForSubject(ctx, string(actor.TypeStaff), target.ID, now); rerr != nil {
			log.Printf("[iam] revoke refresh tokens for staff %s failed: %v", target.ID, rerr)
		}
	}
	s.auditOperator(ctx, op, "STAFF_STATUS_CHANGE", target.ID, target.CountyID, meta.RequestID, meta.IP, map[string]any{
		"fromStatus": string(target.Status), "toStatus": string(status), "reason": reason,
	})
	target.Status = status
	item := s.toItem(ctx, target)
	return &item, nil
}

func parseStaffStatus(raw string) (domain.StaffStatus, bool) {
	switch domain.StaffStatus(strings.ToUpper(strings.TrimSpace(raw))) {
	case domain.StaffActive:
		return domain.StaffActive, true
	case domain.StaffSuspended:
		return domain.StaffSuspended, true
	case domain.StaffDisabled:
		return domain.StaffDisabled, true
	}
	return "", false
}

func (s *AccountService) auditOperator(ctx context.Context, op appctx.Principal, action, resourceID, countyID, requestID, ip string, detail map[string]any) {
	if s.audit == nil {
		return
	}
	_ = s.audit.Record(ctx, AuditEntry{
		Actor: actor.Actor{
			Type: actor.TypeStaff, ID: op.UserID, Name: op.Name, RoleCode: op.RoleCode,
			CountyID: op.CountyID, Channel: "admin",
		},
		Action: action, Resource: "staff_user", ResourceID: resourceID,
		CountyID: countyID, RequestID: requestID, IP: ip, Detail: detail,
	})
}

func (s *AccountService) toItem(ctx context.Context, u *domain.StaffUser) StaffItem {
	role, _ := s.roles.GetRole(u.ID)
	return StaffItem{
		ID: u.ID, Username: u.Username, Email: u.Email, Name: u.Name,
		RoleCode: role, RoleName: domain.RoleLabel(role), CountyID: u.CountyID,
		MFAEnabled: u.MFAEnabled, MFABoundAt: u.MFABoundAt, LastLoginAt: u.LastLoginAt,
		Status: string(u.Status), IsBuiltin: u.IsBuiltin,
		MustChangePassword: u.MustChangePassword, CreatedAt: u.CreatedAt,
	}
}

func (s *AccountService) ListStaff(ctx context.Context, cursor string, limit int) (*ListStaffResult, error) {
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	rows, nextCursor, hasMore, err := s.staff.List(ctx, cursor, limit)
	if err != nil {
		return nil, err
	}
	items := make([]StaffItem, 0, len(rows))
	for _, u := range rows {
		items = append(items, s.toItem(ctx, u))
	}
	return &ListStaffResult{Items: items, NextCursor: nextCursor, HasMore: hasMore}, nil
}

func (s *AccountService) CreateStaff(ctx context.Context, op appctx.Principal, in CreateStaffInput, meta RequestMeta) (*StaffItem, error) {
	username := domain.NormalizeUsername(in.Username)
	if !usernameRe.MatchString(username) {
		return nil, errs.Validation("用户名需为 3–32 位小写字母、数字、点、下划线或短横线，且以字母或数字开头", nil)
	}
	email := domain.NormalizeEmail(in.Email)
	if !domain.ValidEmail(email) {
		return nil, errs.Validation("请填写正确的员工邮箱", nil)
	}
	name := strings.TrimSpace(in.Name)
	if name == "" || len([]rune(name)) > 32 {
		return nil, errs.Validation("请填写 1–32 位姓名", nil)
	}
	phone := strings.TrimSpace(in.Phone)
	if !phoneRe.MatchString(phone) {
		return nil, errs.Validation("请输入 11 位手机号", nil)
	}
	role := domain.NormalizeRole(in.RoleCode)
	if !domain.IsAssignableRole(role) {
		return nil, errs.Validation("管理身份角色不合法（可选：超管 / 经理 / 运营 / 客服 / 财务）", nil)
	}
	countyID := strings.TrimSpace(in.CountyID)
	if domain.RoleRequiresCounty(role) {
		if countyID == "" {
			return nil, errs.Validation("经理 / 运营 / 客服 / 财务须指定所属县区", nil)
		}
	} else {
		countyID = ""
	}
	if msg := domain.PasswordPolicyError(in.InitialPassword); msg != "" {
		return nil, errs.New(errs.CodePasswordPolicy, 422, msg, nil)
	}
	if existing, err := s.staff.FindByUsername(ctx, username); err != nil {
		return nil, err
	} else if existing != nil {
		return nil, errs.Conflict("用户名已存在")
	}
	if existing, err := s.staff.FindByEmail(ctx, email); err != nil {
		return nil, err
	} else if existing != nil {
		return nil, errs.Conflict("邮箱已绑定其他账号")
	}
	phoneHash := s.cipher.PhoneHash(phone)
	if existing, err := s.staff.FindByPhoneHash(ctx, phoneHash); err != nil {
		return nil, err
	} else if existing != nil {
		return nil, errs.Conflict("手机号已绑定其他账号")
	}
	hash, err := s.hasher.Hash(in.InitialPassword)
	if err != nil {
		return nil, err
	}
	phoneEnc, err := s.cipher.Encrypt(phone)
	if err != nil {
		return nil, err
	}
	u := &domain.StaffUser{
		Username: username, Email: email, PasswordHash: hash, Name: name, PhoneEnc: phoneEnc, PhoneHash: phoneHash,
		CountyID: countyID, MFAEnabled: false, IsBuiltin: false, MustChangePassword: true,
		Status: domain.StaffActive,
	}
	if err := s.staff.Create(ctx, u); err != nil {
		if errs.IsUniqueViolation(err) {
			return nil, errs.Conflict("用户名、邮箱或手机号已存在")
		}
		return nil, err
	}
	if err := s.roles.SetRole(u.ID, role); err != nil {
		// Compensate: never leave an account without a role binding behind.
		_ = s.staff.SoftDelete(ctx, u.ID, clock.NowMillis())
		if errs.IsUniqueViolation(err) {
			return nil, errs.Conflict("角色绑定冲突，请重试")
		}
		return nil, err
	}
	s.auditOperator(ctx, op, "STAFF_CREATE", u.ID, countyID, meta.RequestID, meta.IP, map[string]any{
		"username": username, "email": email, "roleCode": role, "countyId": countyID,
	})
	item := s.toItem(ctx, u)
	return &item, nil
}

func (s *AccountService) ChangeRole(ctx context.Context, op appctx.Principal, targetID string, in ChangeRoleInput, meta RequestMeta) (*StaffItem, error) {
	role := domain.NormalizeRole(in.RoleCode)
	if !domain.IsAssignableRole(role) {
		return nil, errs.Validation("管理身份角色不合法（可选：超管 / 经理 / 运营 / 客服 / 财务）", nil)
	}
	reason := strings.TrimSpace(in.Reason)
	if reason == "" {
		return nil, errs.Validation("请填写调整原因", nil)
	}
	target, err := s.staff.FindByID(ctx, targetID)
	if err != nil {
		return nil, err
	}
	if target == nil {
		return nil, errs.NotFound("账号不存在")
	}
	if target.IsBuiltin {
		return nil, errs.Forbidden(errs.CodeForbidden, "内置超管账号受保护，禁止调整角色")
	}
	oldRole, err := s.roles.GetRole(target.ID)
	if err != nil {
		return nil, err
	}
	if oldRole == role {
		item := s.toItem(ctx, target)
		return &item, nil
	}
	if err := s.roles.SetRole(target.ID, role); err != nil {
		return nil, err
	}
	if err := s.roles.ReloadPolicy(); err != nil {
		log.Printf("[iam] reload casbin policy after role change failed: %v", err)
	}
	s.auditOperator(ctx, op, "STAFF_ROLE_CHANGE", target.ID, target.CountyID, meta.RequestID, meta.IP, map[string]any{
		"oldRoleCode": oldRole, "newRoleCode": role, "reason": reason,
	})
	item := s.toItem(ctx, target)
	return &item, nil
}
