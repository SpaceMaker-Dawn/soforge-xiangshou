package application

import (
	"context"
	"log"
	"net/http"
	"strings"
	"time"

	"guard-care/internal/modules/iam/domain"
	"guard-care/internal/shared/kernel/actor"
	"guard-care/internal/shared/kernel/clock"
	"guard-care/internal/shared/kernel/errs"
	"guard-care/internal/shared/kernel/id"
	appctx "guard-care/internal/shared/kernel/appctx"
)

const (
	maxFailedAttempts = 5
	lockDurationMs    = int64(15 * time.Minute / time.Millisecond)
	maxMFAFailures    = 5
	totpReplayTTL     = 90 * time.Second
)

type AuthService struct {
	staff      domain.StaffRepository
	refresh    domain.RefreshTokenRepository
	loginLogs  domain.LoginLogRepository
	hasher     PasswordHasher
	cipher     Cipher
	tokens     TokenService
	roles      RoleStore
	captcha    CaptchaService
	sms        SMSService
	guard      OneTimeAuthStore
	audit      AuditRecorder
	issuer     string
	refreshTTL time.Duration
	env        string
}

func NewAuthService(
	staff domain.StaffRepository,
	refresh domain.RefreshTokenRepository,
	loginLogs domain.LoginLogRepository,
	hasher PasswordHasher,
	cipher Cipher,
	tokens TokenService,
	roles RoleStore,
	captcha CaptchaService,
	sms SMSService,
	guard OneTimeAuthStore,
	audit AuditRecorder,
	issuer string,
	refreshTTL time.Duration,
	env string,
) *AuthService {
	return &AuthService{
		staff: staff, refresh: refresh, loginLogs: loginLogs, hasher: hasher, cipher: cipher,
		tokens: tokens, roles: roles, captcha: captcha, sms: sms, guard: guard, audit: audit,
		issuer: issuer, refreshTTL: refreshTTL, env: env,
	}
}

func ttlFromExpiry(expiresAtMs int64, fallback time.Duration) time.Duration {
	ttl := time.Duration(expiresAtMs-clock.NowMillis()) * time.Millisecond
	if ttl <= 0 {
		return fallback
	}
	return ttl
}

func (s *AuthService) Captcha(ctx context.Context) (*CaptchaResult, error) {
	cid, dataURL, exp, err := s.captcha.Issue(ctx)
	if err != nil {
		return nil, err
	}
	return &CaptchaResult{CaptchaID: cid, ImageDataURL: dataURL, ExpiresAt: exp}, nil
}

func (s *AuthService) appendLoginLog(ctx context.Context, u *domain.StaffUser, success bool, meta RequestMeta) {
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
		ID: id.New(), SubjectType: string(actor.TypeStaff), SubjectID: subjectID,
		Channel: "admin", IP: meta.IP, UserAgent: meta.UserAgent, Success: success, CreatedAt: clock.NowMillis(),
	})
}

func (s *AuthService) auditSelf(ctx context.Context, u *domain.StaffUser, role, action, requestID, ip string, detail map[string]any) {
	if s.audit == nil {
		return
	}
	err := s.audit.Record(ctx, AuditEntry{
		Actor: actor.Actor{
			Type: actor.TypeStaff, ID: u.ID, Name: u.Name, RoleCode: role,
			CountyID: u.CountyID, Channel: "admin",
		},
		Action: action, Resource: "staff_user", ResourceID: u.ID,
		CountyID: u.CountyID, RequestID: requestID, IP: ip, Detail: detail,
	})
	if err != nil {
		log.Printf("[audit] record %s failed: %v", action, err)
	}
}

// resolveStaffByIdentifier finds a staff account by username or email (contains @).
// Email format errors return 42200; unknown accounts return (nil, nil).
func (s *AuthService) resolveStaffByIdentifier(ctx context.Context, identifier string) (*domain.StaffUser, error) {
	id := strings.ToLower(strings.TrimSpace(identifier))
	if id == "" {
		return nil, nil
	}
	if domain.LooksLikeEmail(id) {
		if !domain.ValidEmail(id) {
			return nil, errs.Validation("邮箱格式不正确", nil)
		}
		return s.staff.FindByEmail(ctx, id)
	}
	return s.staff.FindByUsername(ctx, domain.NormalizeUsername(id))
}

func (s *AuthService) Login(ctx context.Context, in LoginInput, meta RequestMeta) (*LoginResult, error) {
	identifier := strings.ToLower(strings.TrimSpace(in.Username))
	if identifier == "" || in.Password == "" || in.CaptchaID == "" || strings.TrimSpace(in.CaptchaCode) == "" {
		return nil, errs.Validation("请填写账号、密码与图形验证码", nil)
	}
	if !s.captcha.VerifyAndConsume(ctx, in.CaptchaID, in.CaptchaCode) {
		return nil, errs.New(errs.CodeCaptchaInvalid, http.StatusBadRequest, "图形验证码错误或已过期", nil)
	}
	u, err := s.resolveStaffByIdentifier(ctx, identifier)
	if err != nil {
		if _, ok := errs.As(err); ok {
			return nil, err
		}
		return nil, err
	}
	if u == nil {
		s.appendLoginLog(ctx, nil, false, meta)
		return nil, errs.New(errs.CodeInvalidCredentials, http.StatusUnauthorized, "账号或密码错误", nil)
	}
	if u.Status != domain.StaffActive {
		return nil, errs.New(errs.CodeAccountDisabled, http.StatusForbidden, "账号已停用，请联系管理员", nil)
	}
	now := clock.NowMillis()
	// Lock window has elapsed: clear the previous failure streak before counting new attempts.
	if u.LockedUntil > 0 && u.LockedUntil <= now {
		u.LockedUntil = 0
		u.FailedAttempts = 0
		u.UpdatedAt = now
		if err := s.staff.Update(ctx, u); err != nil {
			return nil, err
		}
	}
	if u.LockedUntil > now {
		return nil, errs.New(errs.CodeAccountLocked, http.StatusForbidden, "账号连续登录失败已锁定，请稍后重试或联系负责人解锁", nil)
	}
	if !s.hasher.Compare(u.PasswordHash, in.Password) {
		u.FailedAttempts++
		if u.FailedAttempts >= maxFailedAttempts {
			u.LockedUntil = now + lockDurationMs
		}
		u.UpdatedAt = now
		if err := s.staff.Update(ctx, u); err != nil {
			return nil, err
		}
		s.appendLoginLog(ctx, u, false, meta)
		if u.LockedUntil > now {
			return nil, errs.New(errs.CodeAccountLocked, http.StatusForbidden, "账号连续登录失败已锁定，请稍后重试或联系负责人解锁", nil)
		}
		return nil, errs.New(errs.CodeInvalidCredentials, http.StatusUnauthorized, "账号或密码错误", nil)
	}
	if u.FailedAttempts != 0 || u.LockedUntil != 0 {
		u.FailedAttempts = 0
		u.LockedUntil = 0
		u.UpdatedAt = now
		if err := s.staff.Update(ctx, u); err != nil {
			return nil, err
		}
	}

	res := &LoginResult{MFARequired: true}
	if !u.MFAEnabled || u.MFASecretEnc == "" {
		secret, err := domain.GenerateTOTPSecret()
		if err != nil {
			return nil, err
		}
		enc, err := s.cipher.Encrypt(secret)
		if err != nil {
			return nil, err
		}
		u.MFASecretEnc = enc
		u.MFABoundAt = 0
		u.MFAEnabled = false
		u.UpdatedAt = now
		if err := s.staff.Update(ctx, u); err != nil {
			return nil, err
		}
		res.MFABindRequired = true
		res.MFASecret = secret
		res.OtpauthURI = domain.OtpauthURI(s.issuer, u.Username, secret)
	}
	mfaToken, jti, exp, err := s.tokens.IssueMFAChallenge(u.ID)
	if err != nil {
		return nil, err
	}
	if err := s.guard.SaveMFAChallenge(ctx, jti, u.ID, ttlFromExpiry(exp, 5*time.Minute)); err != nil {
		return nil, err
	}
	res.MFAToken = mfaToken
	res.ExpiresAt = exp
	return res, nil
}

func (s *AuthService) VerifyMFA(ctx context.Context, in MFAVerifyInput, meta RequestMeta) (*TokenResult, error) {
	if strings.TrimSpace(in.MFAToken) == "" || strings.TrimSpace(in.Code) == "" {
		return nil, errs.Validation("请输入 6 位动态验证码", nil)
	}
	staffID, jti, err := s.tokens.ParseMFAChallenge(in.MFAToken)
	if err != nil {
		return nil, errs.New(errs.CodeMFATokenInvalid, http.StatusUnauthorized, "验证已过期，请重新登录", nil)
	}
	saved, err := s.guard.GetMFAChallenge(ctx, jti)
	if err != nil {
		return nil, err
	}
	if saved == "" || saved != staffID {
		return nil, errs.New(errs.CodeMFATokenInvalid, http.StatusUnauthorized, "验证已过期，请重新登录", nil)
	}
	u, err := s.staff.FindByID(ctx, staffID)
	if err != nil {
		return nil, err
	}
	if u == nil || u.Status != domain.StaffActive {
		return nil, errs.New(errs.CodeAccountDisabled, http.StatusForbidden, "账号已停用，请联系管理员", nil)
	}
	now := clock.NowMillis()
	if u.LockedUntil > now {
		return nil, errs.New(errs.CodeAccountLocked, http.StatusForbidden, "账号已锁定，请稍后重试或联系负责人解锁", nil)
	}
	secret, err := s.cipher.Decrypt(u.MFASecretEnc)
	if err != nil || secret == "" {
		return nil, errs.Internal("MFA 配置异常")
	}
	step, ok := domain.MatchTOTPStep(secret, in.Code, time.UnixMilli(now))
	if !ok {
		s.appendLoginLog(ctx, u, false, meta)
		n, ferr := s.guard.IncrMFAFailure(ctx, jti, 5*time.Minute)
		if ferr == nil && n >= maxMFAFailures {
			_ = s.guard.ClearMFAChallenge(ctx, jti)
		}
		return nil, errs.New(errs.CodeMFACodeInvalid, http.StatusBadRequest, "动态验证码错误", nil)
	}
	fresh, err := s.guard.MarkTOTPStep(ctx, u.ID, step, totpReplayTTL)
	if err != nil {
		return nil, err
	}
	if !fresh {
		s.appendLoginLog(ctx, u, false, meta)
		return nil, errs.New(errs.CodeMFACodeInvalid, http.StatusBadRequest, "动态验证码已使用，请等待下一个动态码", nil)
	}
	consumed, err := s.guard.ConsumeMFAChallenge(ctx, jti, staffID)
	if err != nil {
		return nil, err
	}
	if !consumed {
		return nil, errs.New(errs.CodeMFATokenInvalid, http.StatusUnauthorized, "验证已过期，请重新登录", nil)
	}
	_ = s.guard.ClearMFAChallenge(ctx, jti)

	role, err := s.roles.GetRole(u.ID)
	if err != nil {
		return nil, err
	}
	if role == "" {
		return nil, errs.Forbidden(errs.CodeForbidden, "账号未绑定管理身份角色，请联系管理员")
	}
	wasBound := u.MFAEnabled
	if !u.MFAEnabled {
		u.MFAEnabled = true
		u.MFABoundAt = now
	}
	u.LastLoginAt = now
	u.FailedAttempts = 0
	u.LockedUntil = 0
	u.UpdatedAt = now
	if err := s.staff.Update(ctx, u); err != nil {
		return nil, err
	}
	if !wasBound {
		s.auditSelf(ctx, u, role, "STAFF_MFA_BOUND", meta.RequestID, meta.IP, map[string]any{"mfaEnabled": true})
	}
	s.appendLoginLog(ctx, u, true, meta)
	return s.issueSession(ctx, u, role, meta, now)
}

func (s *AuthService) issueSession(ctx context.Context, u *domain.StaffUser, role string, meta RequestMeta, now int64) (*TokenResult, error) {
	access, accessExp, err := s.tokens.IssueAccess(u.ID, string(actor.TypeStaff), u.Name, role, u.CountyID, u.MustChangePassword)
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
		SubjectType: string(actor.TypeStaff), SubjectID: u.ID, TokenHash: hash,
		ExpiresAt: now + s.refreshTTL.Milliseconds(), IP: meta.IP, UserAgent: meta.UserAgent, CreatedAt: now,
	}
	if err := s.refresh.Create(ctx, row); err != nil {
		return nil, err
	}
	return &TokenResult{
		AccessToken: access, RefreshToken: raw,
		AccessExpiresAt: accessExp, RefreshExpiresAt: row.ExpiresAt,
		MustChangePassword: u.MustChangePassword,
		User: UserDTO{
			ID: u.ID, Username: u.Username, Email: u.Email, Name: u.Name, ActorType: string(actor.TypeStaff),
			RoleCode: role, RoleName: domain.RoleLabel(role), CountyID: u.CountyID,
			MFAEnabled: u.MFAEnabled, MustChangePassword: u.MustChangePassword,
		},
	}, nil
}

func (s *AuthService) Refresh(ctx context.Context, raw string, meta RequestMeta) (*TokenResult, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, errs.New(errs.CodeRefreshTokenInvalid, http.StatusUnauthorized, "登录已失效，请重新登录", nil)
	}
	now := clock.NowMillis()
	row, err := s.refresh.FindByHash(ctx, s.tokens.HashRefresh(raw))
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, errs.New(errs.CodeRefreshTokenInvalid, http.StatusUnauthorized, "登录已失效，请重新登录", nil)
	}
	if row.RevokedAt != 0 {
		// A rotated token that shows up again means replay: revoke the whole session family.
		if row.ReplacedByID != "" {
			_ = s.refresh.RevokeAllForSubject(ctx, row.SubjectType, row.SubjectID, now)
		}
		return nil, errs.New(errs.CodeRefreshTokenInvalid, http.StatusUnauthorized, "登录已失效，请重新登录", nil)
	}
	if row.ExpiresAt <= now {
		return nil, errs.New(errs.CodeRefreshTokenInvalid, http.StatusUnauthorized, "登录已失效，请重新登录", nil)
	}
	u, err := s.staff.FindByID(ctx, row.SubjectID)
	if err != nil {
		return nil, err
	}
	if u == nil || u.Status != domain.StaffActive {
		return nil, errs.New(errs.CodeRefreshTokenInvalid, http.StatusUnauthorized, "登录已失效，请重新登录", nil)
	}
	role, err := s.roles.GetRole(u.ID)
	if err != nil {
		return nil, err
	}
	if role == "" {
		return nil, errs.Forbidden(errs.CodeForbidden, "账号未绑定管理身份角色，请联系管理员")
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
		return nil, errs.New(errs.CodeRefreshTokenInvalid, http.StatusUnauthorized, "登录已失效，请重新登录", nil)
	}
	access, accessExp, err := s.tokens.IssueAccess(u.ID, string(actor.TypeStaff), u.Name, role, u.CountyID, u.MustChangePassword)
	if err != nil {
		return nil, err
	}
	return &TokenResult{
		AccessToken: access, RefreshToken: newRaw,
		AccessExpiresAt: accessExp, RefreshExpiresAt: newRow.ExpiresAt,
		MustChangePassword: u.MustChangePassword,
		User: UserDTO{
			ID: u.ID, Username: u.Username, Email: u.Email, Name: u.Name, ActorType: string(actor.TypeStaff),
			RoleCode: role, RoleName: domain.RoleLabel(role), CountyID: u.CountyID,
			MFAEnabled: u.MFAEnabled, MustChangePassword: u.MustChangePassword,
		},
	}, nil
}

func (s *AuthService) Logout(ctx context.Context, principal appctx.Principal, raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	row, err := s.refresh.FindByHash(ctx, s.tokens.HashRefresh(raw))
	if err != nil {
		return err
	}
	if row == nil || row.SubjectID != principal.UserID || row.RevokedAt != 0 {
		return nil
	}
	return s.refresh.Revoke(ctx, row.ID, clock.NowMillis(), "")
}

func (s *AuthService) buildUserDTO(ctx context.Context, u *domain.StaffUser) (*UserDTO, error) {
	role, err := s.roles.GetRole(u.ID)
	if err != nil {
		return nil, err
	}
	dto := &UserDTO{
		ID: u.ID, Username: u.Username, Email: u.Email, Name: u.Name, ActorType: string(actor.TypeStaff),
		RoleCode: role, RoleName: domain.RoleLabel(role), CountyID: u.CountyID,
		MFAEnabled: u.MFAEnabled, MustChangePassword: u.MustChangePassword,
	}
	if phone, err := s.cipher.Decrypt(u.PhoneEnc); err == nil && phone != "" {
		dto.PhoneMasked = s.cipher.MaskPhone(phone)
	}
	return dto, nil
}

func (s *AuthService) Me(ctx context.Context, principal appctx.Principal) (*UserDTO, error) {
	u, err := s.staff.FindByID(ctx, principal.UserID)
	if err != nil {
		return nil, err
	}
	if u == nil || u.Status != domain.StaffActive {
		return nil, errs.Unauthorized(errs.CodeUnauthorized, "未登录或登录已失效")
	}
	return s.buildUserDTO(ctx, u)
}

func (s *AuthService) ChangePassword(ctx context.Context, principal appctx.Principal, in ChangePasswordInput, meta RequestMeta) error {
	if in.OldPassword == "" || in.NewPassword == "" {
		return errs.Validation("请填写原密码与新密码", nil)
	}
	u, err := s.staff.FindByID(ctx, principal.UserID)
	if err != nil {
		return err
	}
	if u == nil {
		return errs.Unauthorized(errs.CodeUnauthorized, "未登录或登录已失效")
	}
	// Bound wrong old-password guesses: 5 failures inside 15 minutes lock further attempts until the
	// window expires. A stolen session must not turn into an unlimited oracle for the account password.
	if s.guard != nil {
		if fails, err := s.guard.PasswordChangeFailureCount(ctx, u.ID); err == nil && fails >= maxFailedAttempts {
			return errs.TooManyRequests(errs.CodeRateLimited, "原密码错误次数过多，请 15 分钟后再试")
		}
	}
	if !s.hasher.Compare(u.PasswordHash, in.OldPassword) {
		if s.guard != nil {
			_, _ = s.guard.IncrPasswordChangeFailure(ctx, u.ID, time.Duration(lockDurationMs)*time.Millisecond)
		}
		return errs.New(errs.CodeInvalidCredentials, http.StatusBadRequest, "原密码不正确", nil)
	}
	if s.guard != nil {
		_ = s.guard.ClearPasswordChangeFailure(ctx, u.ID)
	}
	if msg := domain.PasswordPolicyError(in.NewPassword); msg != "" {
		return errs.New(errs.CodePasswordPolicy, http.StatusUnprocessableEntity, msg, nil)
	}
	if in.NewPassword == in.OldPassword {
		return errs.New(errs.CodePasswordPolicy, http.StatusUnprocessableEntity, "新密码不能与原密码相同", nil)
	}
	hash, err := s.hasher.Hash(in.NewPassword)
	if err != nil {
		return err
	}
	now := clock.NowMillis()
	u.PasswordHash = hash
	u.MustChangePassword = false
	u.PasswordChangedAt = now
	u.UpdatedAt = now
	if err := s.staff.Update(ctx, u); err != nil {
		return err
	}
	if err := s.refresh.RevokeAllForSubject(ctx, string(actor.TypeStaff), u.ID, now); err != nil {
		return err
	}
	role, _ := s.roles.GetRole(u.ID)
	s.auditSelf(ctx, u, role, "STAFF_PASSWORD_CHANGE", meta.RequestID, meta.IP, nil)
	return nil
}

func (s *AuthService) ForgotSend(ctx context.Context, in ForgotSendInput) (*ForgotSendResult, error) {
	identifier := strings.ToLower(strings.TrimSpace(in.Username))
	if identifier == "" {
		return nil, errs.Validation("请输入账号或邮箱", nil)
	}
	u, err := s.resolveStaffByIdentifier(ctx, identifier)
	if err != nil {
		if _, ok := errs.As(err); ok {
			return nil, err
		}
		return nil, err
	}
	// Anti-enumeration: unknown account, disabled account and unlinked phone all answer the same
	// 200 shape as success (sent=true, maskedPhone="") without sending a code. The response must not
	// tell an anonymous caller whether a staff account exists or has a bound phone.
	if u == nil || u.Status != domain.StaffActive || s.sms == nil {
		return &ForgotSendResult{Sent: true}, nil
	}
	phone, err := s.cipher.Decrypt(u.PhoneEnc)
	if err != nil || phone == "" {
		return &ForgotSendResult{Sent: true}, nil
	}
	code, err := s.sms.SendForgotCode(ctx, u.Username, phone)
	if err != nil {
		return nil, err
	}
	res := &ForgotSendResult{MaskedPhone: s.cipher.MaskPhone(phone), Sent: true}
	if s.sms.DevEcho() {
		res.DevCode = code
	}
	return res, nil
}

func (s *AuthService) ForgotVerify(ctx context.Context, in ForgotVerifyInput) (*ForgotVerifyResult, error) {
	identifier := strings.ToLower(strings.TrimSpace(in.Username))
	if identifier == "" || strings.TrimSpace(in.Code) == "" {
		return nil, errs.Validation("请填写账号或邮箱与短信验证码", nil)
	}
	u, err := s.resolveStaffByIdentifier(ctx, identifier)
	if err != nil {
		if _, ok := errs.As(err); ok {
			return nil, err
		}
		return nil, err
	}
	if u == nil || u.Status != domain.StaffActive {
		return nil, errs.NotFound("账号不存在或已停用")
	}
	if !s.sms.VerifyForgotCode(ctx, u.Username, in.Code) {
		return nil, errs.New(errs.CodeSMSCodeInvalid, http.StatusBadRequest, "短信验证码错误或已过期", nil)
	}
	token, jti, exp, err := s.tokens.IssueResetToken(u.ID)
	if err != nil {
		return nil, err
	}
	if err := s.guard.SaveResetToken(ctx, jti, u.ID, ttlFromExpiry(exp, 10*time.Minute)); err != nil {
		return nil, err
	}
	return &ForgotVerifyResult{ResetToken: token, ExpiresAt: exp}, nil
}

func (s *AuthService) ForgotReset(ctx context.Context, in ForgotResetInput, meta RequestMeta) error {
	if strings.TrimSpace(in.ResetToken) == "" || in.NewPassword == "" {
		return errs.Validation("请填写新密码", nil)
	}
	staffID, jti, err := s.tokens.ParseResetToken(in.ResetToken)
	if err != nil {
		return errs.New(errs.CodeResetTokenInvalid, http.StatusBadRequest, "重置凭证无效或已过期，请重新验证", nil)
	}
	u, err := s.staff.FindByID(ctx, staffID)
	if err != nil {
		return err
	}
	if u == nil || u.Status != domain.StaffActive {
		return errs.New(errs.CodeResetTokenInvalid, http.StatusBadRequest, "重置凭证无效或已过期，请重新验证", nil)
	}
	if msg := domain.PasswordPolicyError(in.NewPassword); msg != "" {
		return errs.New(errs.CodePasswordPolicy, http.StatusUnprocessableEntity, msg, nil)
	}
	// Consume only after policy validation so a weak password does not burn the token.
	ok, err := s.guard.ConsumeResetToken(ctx, jti, staffID)
	if err != nil {
		return err
	}
	if !ok {
		return errs.New(errs.CodeResetTokenInvalid, http.StatusBadRequest, "重置凭证无效或已过期，请重新验证", nil)
	}
	hash, err := s.hasher.Hash(in.NewPassword)
	if err != nil {
		return err
	}
	now := clock.NowMillis()
	u.PasswordHash = hash
	u.MustChangePassword = false
	u.PasswordChangedAt = now
	u.FailedAttempts = 0
	u.LockedUntil = 0
	u.UpdatedAt = now
	if err := s.staff.Update(ctx, u); err != nil {
		return err
	}
	if err := s.refresh.RevokeAllForSubject(ctx, string(actor.TypeStaff), u.ID, now); err != nil {
		return err
	}
	role, _ := s.roles.GetRole(u.ID)
	s.auditSelf(ctx, u, role, "STAFF_PASSWORD_RESET", meta.RequestID, meta.IP, nil)
	return nil
}
