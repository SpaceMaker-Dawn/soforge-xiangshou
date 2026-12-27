package application

import (
	"context"
	"net/http"
	"strings"
	"time"

	"guard-care/internal/modules/iam/domain"
	"guard-care/internal/shared/kernel/actor"
	appctx "guard-care/internal/shared/kernel/appctx"
	"guard-care/internal/shared/kernel/clock"
	"guard-care/internal/shared/kernel/errs"
	"guard-care/internal/shared/kernel/id"
)

// CaregiverAuthService authenticates CAREGIVER accounts (caregiver_accounts) for the /caregiver channel.
// It reuses the shared SMS code store, refresh_tokens table, login_logs table and JWT signer used by the
// admin and app channels; only the SMS namespace ("caregiver") and the token audience differ.
// The channel has no self-registration: an account must already exist (county-station onboarding).
type CaregiverAuthService struct {
	accounts   domain.CaregiverAccountRepository
	refresh    domain.RefreshTokenRepository
	loginLogs  domain.LoginLogRepository
	cipher     Cipher
	hasher     PasswordHasher
	tokens     TokenService
	roles      RoleStore
	sms        SMSService
	refreshTTL time.Duration
}

// Login failure policy for the caregiver channel mirrors the admin channel: 5 consecutive wrong
// passwords lock the account for 15 minutes.
const (
	caregiverMaxFailedAttempts = 5
	caregiverLockDurationMs    = int64(15 * 60 * 1000)
)

func invalidCaregiverPassword() error {
	return errs.New(errs.CodeInvalidCredentials, http.StatusBadRequest, "手机号或密码错误", nil)
}

func NewCaregiverAuthService(
	accounts domain.CaregiverAccountRepository,
	refresh domain.RefreshTokenRepository,
	loginLogs domain.LoginLogRepository,
	cipher Cipher,
	hasher PasswordHasher,
	tokens TokenService,
	roles RoleStore,
	sms SMSService,
	refreshTTL time.Duration,
) *CaregiverAuthService {
	return &CaregiverAuthService{
		accounts: accounts, refresh: refresh, loginLogs: loginLogs, cipher: cipher, hasher: hasher,
		tokens: tokens, roles: roles, sms: sms, refreshTTL: refreshTTL,
	}
}

// finishLogin runs the shared login-success tail: login log, role binding, last_login_at, session.
func (s *CaregiverAuthService) finishLogin(ctx context.Context, a *domain.CaregiverAccount, meta RequestMeta, now int64) (*CaregiverTokenResult, error) {
	name, err := s.caregiverName(ctx, a)
	if err != nil {
		return nil, err
	}
	if err := s.accounts.TouchLogin(ctx, a.ID, now); err != nil {
		return nil, err
	}
	if err := s.roles.EnsureRole(a.ID, domain.RoleCaregiver); err != nil {
		return nil, err
	}
	s.appendLoginLog(ctx, a.ID, true, meta)
	return s.issueCaregiverSession(ctx, a.ID, name, meta, now)
}

// PasswordLogin implements POST /api/v1/caregiver/auth/password/login. The account must be ACTIVE
// (PENDING_ACTIVATION must activate first); 5 consecutive wrong passwords lock for 15 minutes.
func (s *CaregiverAuthService) PasswordLogin(ctx context.Context, in CaregiverPasswordLoginInput, meta RequestMeta) (*CaregiverTokenResult, error) {
	phone := domain.NormalizePhone(in.Phone)
	if !domain.ValidCustomerPhone(phone) {
		return nil, errs.Validation("手机号格式不正确", nil)
	}
	if strings.TrimSpace(in.Password) == "" {
		return nil, errs.Validation("请输入密码", nil)
	}
	hash := s.cipher.PhoneHash(phone)
	a, err := s.accounts.FindByPhoneHash(ctx, hash)
	if err != nil {
		return nil, err
	}
	now := clock.NowMillis()
	if a == nil {
		s.appendLoginLog(ctx, "", false, meta)
		return nil, invalidCaregiverPassword()
	}
	if a.LockedUntil > now {
		s.appendLoginLog(ctx, a.ID, false, meta)
		return nil, errs.New(errs.CodeAccountLocked, http.StatusForbidden, "密码错误次数过多，请 15 分钟后再试", nil)
	}
	if a.LockedUntil > 0 && a.LockedUntil <= now {
		_ = s.accounts.ResetLoginFailure(ctx, a.ID, now)
		a.LockedUntil, a.FailedAttempts = 0, 0
	}
	if a.PasswordHash == "" || !s.hasher.Compare(a.PasswordHash, in.Password) {
		lockUntil := int64(0)
		if a.FailedAttempts+1 >= caregiverMaxFailedAttempts {
			lockUntil = now + caregiverLockDurationMs
		}
		_ = s.accounts.IncrementLoginFailure(ctx, a.ID, now, lockUntil)
		s.appendLoginLog(ctx, a.ID, false, meta)
		return nil, invalidCaregiverPassword()
	}
	if a.Status == domain.CaregiverAccountPending {
		return nil, caregiverAccountBlocked(a.Status)
	}
	if !a.IsActive() {
		return nil, caregiverAccountBlocked(a.Status)
	}
	if err := s.accounts.ResetLoginFailure(ctx, a.ID, now); err != nil {
		return nil, err
	}
	return s.finishLogin(ctx, a, meta, now)
}

// Activate implements POST /api/v1/caregiver/auth/activate: SMS code (caregiver namespace) + a
// first password moves PENDING_ACTIVATION -> ACTIVE. An already ACTIVE account is refused (40900).
func (s *CaregiverAuthService) Activate(ctx context.Context, in CaregiverActivateInput, meta RequestMeta) (*CaregiverTokenResult, error) {
	phone := domain.NormalizePhone(in.Phone)
	if !domain.ValidCustomerPhone(phone) {
		return nil, errs.Validation("手机号格式不正确", nil)
	}
	code := strings.TrimSpace(in.Code)
	if code == "" {
		return nil, errs.Validation("请输入验证码", nil)
	}
	if msg := domain.PasswordPolicyError(in.Password); msg != "" {
		return nil, errs.New(errs.CodePasswordPolicy, http.StatusUnprocessableEntity, msg, nil)
	}
	hash := s.cipher.PhoneHash(phone)
	if !s.sms.VerifyCaregiverCode(ctx, hash, code) {
		return nil, errs.New(errs.CodeSMSCodeInvalid, http.StatusBadRequest, "短信验证码错误或已过期", nil)
	}
	a, err := s.accounts.FindByPhoneHash(ctx, hash)
	if err != nil {
		return nil, err
	}
	if a == nil {
		s.appendLoginLog(ctx, "", false, meta)
		return nil, errs.New(errs.CodeInvalidCredentials, http.StatusUnauthorized, "该手机号未开通接单账号，请联系县站运营", nil)
	}
	if a.Status != domain.CaregiverAccountPending {
		return nil, errs.Conflict("账号已激活，请直接登录")
	}
	pwHash, err := s.hasher.Hash(in.Password)
	if err != nil {
		return nil, err
	}
	now := clock.NowMillis()
	if err := s.accounts.SetPasswordAndActivate(ctx, a.ID, pwHash, now, true); err != nil {
		return nil, err
	}
	a.Status = domain.CaregiverAccountActive
	return s.finishLogin(ctx, a, meta, now)
}

// ResetPassword implements POST /api/v1/caregiver/auth/password/reset: SMS code + new password for
// an existing active account. Unknown phones and wrong codes both answer 20001 / 20008 without
// revealing whether the account exists (the code itself proves phone ownership).
func (s *CaregiverAuthService) ResetPassword(ctx context.Context, in CaregiverResetInput) error {
	phone := domain.NormalizePhone(in.Phone)
	if !domain.ValidCustomerPhone(phone) {
		return errs.Validation("手机号格式不正确", nil)
	}
	code := strings.TrimSpace(in.Code)
	if code == "" {
		return errs.Validation("请输入验证码", nil)
	}
	if msg := domain.PasswordPolicyError(in.Password); msg != "" {
		return errs.New(errs.CodePasswordPolicy, http.StatusUnprocessableEntity, msg, nil)
	}
	hash := s.cipher.PhoneHash(phone)
	if !s.sms.VerifyCaregiverCode(ctx, hash, code) {
		return errs.New(errs.CodeSMSCodeInvalid, http.StatusBadRequest, "短信验证码错误或已过期", nil)
	}
	a, err := s.accounts.FindByPhoneHash(ctx, hash)
	if err != nil {
		return err
	}
	if a == nil || !a.IsActive() {
		return errs.New(errs.CodeInvalidCredentials, http.StatusUnauthorized, "该手机号未开通接单账号，请联系县站运营", nil)
	}
	pwHash, err := s.hasher.Hash(in.Password)
	if err != nil {
		return err
	}
	now := clock.NowMillis()
	if err := s.accounts.SetPasswordAndActivate(ctx, a.ID, pwHash, now, false); err != nil {
		return err
	}
	// Revoke every existing session family: a reset password must sign out old devices.
	return s.refresh.RevokeAllForSubject(ctx, string(actor.TypeCaregiver), a.ID, now)
}

// Logout implements POST /api/v1/caregiver/auth/logout (protected): revokes the presented refresh
// token, or every session family when revokeAll is set. Idempotent.
func (s *CaregiverAuthService) Logout(ctx context.Context, principal appctx.Principal, raw string, revokeAll bool) error {
	now := clock.NowMillis()
	if revokeAll {
		return s.refresh.RevokeAllForSubject(ctx, string(actor.TypeCaregiver), principal.UserID, now)
	}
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
	return s.refresh.Revoke(ctx, row.ID, now, "")
}

func (s *CaregiverAuthService) appendLoginLog(ctx context.Context, accountID string, success bool, meta RequestMeta) {
	if s.loginLogs == nil {
		return
	}
	if len(meta.UserAgent) > 255 {
		meta.UserAgent = meta.UserAgent[:255]
	}
	_ = s.loginLogs.Append(ctx, &domain.LoginLog{
		ID: id.New(), SubjectType: string(actor.TypeCaregiver), SubjectID: accountID,
		Channel: "caregiver", IP: meta.IP, UserAgent: meta.UserAgent, Success: success, CreatedAt: clock.NowMillis(),
	})
}

func invalidCaregiverSession() error {
	return errs.New(errs.CodeRefreshTokenInvalid, http.StatusUnauthorized, "登录已失效，请重新登录", nil)
}

func caregiverAccountBlocked(status string) error {
	message := "账号已停用，请联系县站运营"
	switch status {
	case domain.CaregiverAccountPending:
		message = "账号尚未激活，请联系县站运营完成开通"
	case domain.CaregiverAccountSuspend:
		message = "账号已被暂停接单，请联系县站运营"
	}
	return errs.New(errs.CodeAccountDisabled, http.StatusForbidden, message, nil)
}

// SendSmsCode implements POST /api/v1/caregiver/auth/sms/send.
// The code is issued without checking whether the phone has an account: answering "no such caregiver"
// here would turn the login page into a phone-number oracle. Unknown numbers fail at verify (20001).
func (s *CaregiverAuthService) SendSmsCode(ctx context.Context, in CaregiverSendSmsInput) (*CaregiverSmsCodeResult, error) {
	phone := domain.NormalizePhone(in.Phone)
	if !domain.ValidCustomerPhone(phone) {
		return nil, errs.Validation("手机号格式不正确", nil)
	}
	code, err := s.sms.SendCaregiverCode(ctx, s.cipher.PhoneHash(phone), phone)
	if err != nil {
		return nil, err
	}
	res := &CaregiverSmsCodeResult{Sent: true, RetryAfterSeconds: 60}
	if s.sms.DevEcho() {
		res.DevCode = code
	}
	return res, nil
}

// VerifySmsCode implements POST /api/v1/caregiver/auth/sms/verify (login only, no auto-registration).
func (s *CaregiverAuthService) VerifySmsCode(ctx context.Context, in CaregiverSmsVerifyInput, meta RequestMeta) (*CaregiverTokenResult, error) {
	phone := domain.NormalizePhone(in.Phone)
	if !domain.ValidCustomerPhone(phone) {
		return nil, errs.Validation("手机号格式不正确", nil)
	}
	code := strings.TrimSpace(in.Code)
	if code == "" {
		return nil, errs.Validation("请输入验证码", nil)
	}
	hash := s.cipher.PhoneHash(phone)
	if !s.sms.VerifyCaregiverCode(ctx, hash, code) {
		return nil, errs.New(errs.CodeSMSCodeInvalid, http.StatusBadRequest, "短信验证码错误或已过期", nil)
	}
	a, err := s.accounts.FindByPhoneHash(ctx, hash)
	if err != nil {
		return nil, err
	}
	if a == nil {
		s.appendLoginLog(ctx, "", false, meta)
		return nil, errs.New(errs.CodeInvalidCredentials, http.StatusUnauthorized, "该手机号未开通接单账号，请联系县站运营", nil)
	}
	if !a.IsActive() {
		s.appendLoginLog(ctx, a.ID, false, meta)
		return nil, caregiverAccountBlocked(a.Status)
	}
	now := clock.NowMillis()
	return s.finishLogin(ctx, a, meta, now)
}

// caregiverName snapshots the display name from the linked caregiver archive, falling back to the
// masked phone when the archive row is missing (the session resolver rejects such accounts on use).
func (s *CaregiverAuthService) caregiverName(ctx context.Context, a *domain.CaregiverAccount) (string, error) {
	profile, err := s.accounts.FindProfile(ctx, a.ID)
	if err != nil {
		return "", err
	}
	if profile != nil && strings.TrimSpace(profile.Name) != "" {
		return strings.TrimSpace(profile.Name), nil
	}
	return "陪护员", nil
}

// Refresh implements POST /api/v1/caregiver/auth/refresh with the shared one-time rotation
// and replay-revocation policy used by /app/auth/refresh.
func (s *CaregiverAuthService) Refresh(ctx context.Context, raw string, meta RequestMeta) (*CaregiverTokenResult, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, invalidCaregiverSession()
	}
	now := clock.NowMillis()
	row, err := s.refresh.FindByHash(ctx, s.tokens.HashRefresh(raw))
	if err != nil {
		return nil, err
	}
	if row == nil || row.SubjectType != string(actor.TypeCaregiver) {
		return nil, invalidCaregiverSession()
	}
	if row.RevokedAt != 0 {
		// A rotated token that shows up again means replay: revoke the whole session family.
		if row.ReplacedByID != "" {
			_ = s.refresh.RevokeAllForSubject(ctx, row.SubjectType, row.SubjectID, now)
		}
		return nil, invalidCaregiverSession()
	}
	if row.ExpiresAt <= now {
		return nil, invalidCaregiverSession()
	}
	a, err := s.accounts.FindByID(ctx, row.SubjectID)
	if err != nil {
		return nil, err
	}
	if !a.IsActive() {
		return nil, invalidCaregiverSession()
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
		return nil, invalidCaregiverSession()
	}
	name, err := s.caregiverName(ctx, a)
	if err != nil {
		return nil, err
	}
	access, accessExp, err := s.tokens.IssueCaregiverAccess(a.ID, name)
	if err != nil {
		return nil, err
	}
	return &CaregiverTokenResult{
		AccessToken: access, RefreshToken: newRaw,
		AccessExpiresAt: accessExp, RefreshExpiresAt: newRow.ExpiresAt,
	}, nil
}

func (s *CaregiverAuthService) issueCaregiverSession(ctx context.Context, accountID, name string, meta RequestMeta, now int64) (*CaregiverTokenResult, error) {
	access, accessExp, err := s.tokens.IssueCaregiverAccess(accountID, name)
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
		SubjectType: string(actor.TypeCaregiver), SubjectID: accountID, TokenHash: hash,
		ExpiresAt: now + s.refreshTTL.Milliseconds(), IP: meta.IP, UserAgent: meta.UserAgent, CreatedAt: now,
	}
	if err := s.refresh.Create(ctx, row); err != nil {
		return nil, err
	}
	return &CaregiverTokenResult{
		AccessToken: access, RefreshToken: raw,
		AccessExpiresAt: accessExp, RefreshExpiresAt: row.ExpiresAt,
	}, nil
}
