package application

import (
	"context"
	"net/http"
	"strings"
	"time"

	"guard-care/internal/modules/iam/domain"
	"guard-care/internal/shared/kernel/actor"
	"guard-care/internal/shared/kernel/clock"
	"guard-care/internal/shared/kernel/errs"
	"guard-care/internal/shared/kernel/id"
	httptransport "guard-care/internal/shared/transport/http"
)

// CustomerAuthService authenticates CUSTOMER accounts (users table) for the /app channel.
// It shares refresh tokens, login logs and JWT signing with the admin auth slice.
type CustomerAuthService struct {
	users      domain.CustomerUserRepository
	refresh    domain.RefreshTokenRepository
	loginLogs  domain.LoginLogRepository
	hasher     PasswordHasher
	cipher     Cipher
	tokens     TokenService
	roles      RoleStore
	refreshTTL time.Duration
}

func NewCustomerAuthService(
	users domain.CustomerUserRepository,
	refresh domain.RefreshTokenRepository,
	loginLogs domain.LoginLogRepository,
	hasher PasswordHasher,
	cipher Cipher,
	tokens TokenService,
	roles RoleStore,
	refreshTTL time.Duration,
) *CustomerAuthService {
	return &CustomerAuthService{
		users: users, refresh: refresh, loginLogs: loginLogs, hasher: hasher, cipher: cipher,
		tokens: tokens, roles: roles, refreshTTL: refreshTTL,
	}
}

func (s *CustomerAuthService) appendLoginLog(ctx context.Context, u *domain.CustomerUser, success bool, meta RequestMeta) {
	if s.loginLogs == nil {
		return
	}
	subjectID := ""
	if u != nil {
		subjectID = u.ID
	}
	if len(meta.UserAgent) > 255 {
		meta.UserAgent = meta.UserAgent[:255]
	}
	_ = s.loginLogs.Append(ctx, &domain.LoginLog{
		ID: id.New(), SubjectType: string(actor.TypeCustomer), SubjectID: subjectID,
		Channel: "app", IP: meta.IP, UserAgent: meta.UserAgent, Success: success, CreatedAt: clock.NowMillis(),
	})
}

func invalidCustomerCredentials() error {
	return errs.New(errs.CodeInvalidCredentials, http.StatusUnauthorized, "邮箱或密码错误", nil)
}

func customerAccountLocked() error {
	return errs.New(errs.CodeAccountLocked, http.StatusForbidden, "账号连续登录失败已锁定，请稍后重试", nil)
}

func invalidCustomerSession() error {
	return errs.New(errs.CodeRefreshTokenInvalid, http.StatusUnauthorized, "登录已失效，请重新登录", nil)
}

// EmailLogin implements POST /api/v1/app/auth/email/login.
// Email format errors return 42200; wrong credentials 20001; 5 consecutive failures lock for 15 minutes (20003).
func (s *CustomerAuthService) EmailLogin(ctx context.Context, in CustomerEmailLoginInput, meta RequestMeta) (*CustomerTokenResult, error) {
	email := domain.NormalizeEmail(in.Email)
	if email == "" || !domain.ValidCustomerEmail(email) {
		return nil, errs.Validation("邮箱格式不正确", nil)
	}
	if in.Password == "" {
		return nil, errs.Validation("请输入密码", nil)
	}
	u, err := s.users.FindByEmail(ctx, email)
	if err != nil {
		return nil, err
	}
	if u == nil {
		s.appendLoginLog(ctx, nil, false, meta)
		return nil, invalidCustomerCredentials()
	}
	if u.Status != domain.CustomerActive {
		s.appendLoginLog(ctx, u, false, meta)
		return nil, errs.New(errs.CodeAccountDisabled, http.StatusForbidden, "账号已停用，请联系客服", nil)
	}
	now := clock.NowMillis()
	// Lock window has elapsed: clear the previous failure streak before counting new attempts.
	if u.LockedUntil > 0 && u.LockedUntil <= now {
		u.LockedUntil = 0
		u.FailedAttempts = 0
		u.UpdatedAt = now
		if err := s.users.Update(ctx, u); err != nil {
			return nil, err
		}
	}
	if u.LockedUntil > now {
		return nil, customerAccountLocked()
	}
	if u.PasswordHash == "" || !s.hasher.Compare(u.PasswordHash, in.Password) {
		u.FailedAttempts++
		if u.FailedAttempts >= maxFailedAttempts {
			u.LockedUntil = now + lockDurationMs
		}
		u.UpdatedAt = now
		if err := s.users.Update(ctx, u); err != nil {
			return nil, err
		}
		s.appendLoginLog(ctx, u, false, meta)
		if u.LockedUntil > now {
			return nil, customerAccountLocked()
		}
		return nil, invalidCustomerCredentials()
	}
	u.FailedAttempts = 0
	u.LockedUntil = 0
	u.LastLoginAt = now
	u.UpdatedAt = now
	if err := s.users.Update(ctx, u); err != nil {
		return nil, err
	}
	// Bind role:customer so Casbin allows /api/v1/app/* (idempotent for repeat logins).
	if err := s.roles.EnsureRole(u.ID, domain.RoleCustomer); err != nil {
		return nil, err
	}
	s.appendLoginLog(ctx, u, true, meta)
	return s.issueCustomerSession(ctx, u, meta, now)
}

func (s *CustomerAuthService) issueCustomerSession(ctx context.Context, u *domain.CustomerUser, meta RequestMeta, now int64) (*CustomerTokenResult, error) {
	access, accessExp, err := s.tokens.IssueCustomerAccess(u.ID, "")
	if err != nil {
		return nil, err
	}
	raw, hash, err := s.tokens.NewRefreshToken()
	if err != nil {
		return nil, err
	}
	if len(meta.UserAgent) > 255 {
		meta.UserAgent = meta.UserAgent[:255]
	}
	row := &domain.RefreshToken{
		SubjectType: string(actor.TypeCustomer), SubjectID: u.ID, TokenHash: hash,
		ExpiresAt: now + s.refreshTTL.Milliseconds(), IP: meta.IP, UserAgent: meta.UserAgent, CreatedAt: now,
	}
	if err := s.refresh.Create(ctx, row); err != nil {
		return nil, err
	}
	return &CustomerTokenResult{
		AccessToken: access, RefreshToken: raw,
		AccessExpiresAt: accessExp, RefreshExpiresAt: row.ExpiresAt,
	}, nil
}

// Refresh implements POST /api/v1/app/auth/refresh with one-time rotation and replay revocation.
func (s *CustomerAuthService) Refresh(ctx context.Context, raw string, meta RequestMeta) (*CustomerTokenResult, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, invalidCustomerSession()
	}
	now := clock.NowMillis()
	row, err := s.refresh.FindByHash(ctx, s.tokens.HashRefresh(raw))
	if err != nil {
		return nil, err
	}
	if row == nil || row.SubjectType != string(actor.TypeCustomer) {
		return nil, invalidCustomerSession()
	}
	if row.RevokedAt != 0 {
		// A rotated token that shows up again means replay: revoke the whole session family.
		if row.ReplacedByID != "" {
			_ = s.refresh.RevokeAllForSubject(ctx, row.SubjectType, row.SubjectID, now)
		}
		return nil, invalidCustomerSession()
	}
	if row.ExpiresAt <= now {
		return nil, invalidCustomerSession()
	}
	u, err := s.users.FindByID(ctx, row.SubjectID)
	if err != nil {
		return nil, err
	}
	if u == nil || u.Status != domain.CustomerActive {
		return nil, invalidCustomerSession()
	}
	newRaw, newHash, err := s.tokens.NewRefreshToken()
	if err != nil {
		return nil, err
	}
	if len(meta.UserAgent) > 255 {
		meta.UserAgent = meta.UserAgent[:255]
	}
	newRow := &domain.RefreshToken{
		ID: id.New(), SubjectType: row.SubjectType, SubjectID: row.SubjectID, TokenHash: newHash,
		ExpiresAt: now + s.refreshTTL.Milliseconds(), IP: meta.IP, UserAgent: meta.UserAgent, CreatedAt: now,
	}
	if err := s.refresh.Create(ctx, newRow); err != nil {
		return nil, err
	}
	rotated, err := s.refresh.MarkRotated(ctx, row.ID, now, newRow.ID)
	if err != nil {
		return nil, err
	}
	if !rotated {
		// Lost a concurrent rotation race: discard the new token and revoke the family.
		_ = s.refresh.Revoke(ctx, newRow.ID, now, "")
		_ = s.refresh.RevokeAllForSubject(ctx, row.SubjectType, row.SubjectID, now)
		return nil, invalidCustomerSession()
	}
	access, accessExp, err := s.tokens.IssueCustomerAccess(u.ID, "")
	if err != nil {
		return nil, err
	}
	return &CustomerTokenResult{
		AccessToken: access, RefreshToken: newRaw,
		AccessExpiresAt: accessExp, RefreshExpiresAt: newRow.ExpiresAt,
	}, nil
}

// Me implements GET /api/v1/app/me for the authenticated customer.
func (s *CustomerAuthService) Me(ctx context.Context, principal httptransport.Principal) (*CustomerProfileDTO, error) {
	u, err := s.users.FindByID(ctx, principal.UserID)
	if err != nil {
		return nil, err
	}
	if u == nil || u.Status != domain.CustomerActive {
		return nil, errs.Unauthorized(errs.CodeUnauthorized, "未登录或登录已失效")
	}
	profile, err := s.users.FindProfile(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	dto := &CustomerProfileDTO{
		ID:            u.ID,
		EmailMasked:   domain.MaskEmail(u.Email),
		RelationLabel: "家属",
	}
	if profile != nil {
		dto.Name = strings.TrimSpace(profile.Name)
		dto.CountyID = profile.CountyID
		dto.CountyName = profile.CountyName
	}
	if dto.Name == "" {
		if at := strings.Index(u.Email, "@"); at > 0 {
			dto.Name = u.Email[:at]
		} else {
			dto.Name = "委托人"
		}
	}
	dto.AvatarText = string([]rune(dto.Name)[:1])
	if u.PhoneEnc != "" {
		if phone, derr := s.cipher.Decrypt(u.PhoneEnc); derr == nil && phone != "" {
			dto.PhoneMasked = s.cipher.MaskPhone(phone)
		}
	}
	return dto, nil
}
