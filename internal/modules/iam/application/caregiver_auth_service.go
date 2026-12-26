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
	tokens     TokenService
	roles      RoleStore
	sms        SMSService
	refreshTTL time.Duration
}

func NewCaregiverAuthService(
	accounts domain.CaregiverAccountRepository,
	refresh domain.RefreshTokenRepository,
	loginLogs domain.LoginLogRepository,
	cipher Cipher,
	tokens TokenService,
	roles RoleStore,
	sms SMSService,
	refreshTTL time.Duration,
) *CaregiverAuthService {
	return &CaregiverAuthService{
		accounts: accounts, refresh: refresh, loginLogs: loginLogs, cipher: cipher,
		tokens: tokens, roles: roles, sms: sms, refreshTTL: refreshTTL,
	}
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
	name, err := s.caregiverName(ctx, a)
	if err != nil {
		return nil, err
	}
	now := clock.NowMillis()
	if err := s.accounts.TouchLogin(ctx, a.ID, now); err != nil {
		return nil, err
	}
	// Bind role:caregiver so Casbin allows /api/v1/caregiver/* (idempotent for repeat logins).
	if err := s.roles.EnsureRole(a.ID, domain.RoleCaregiver); err != nil {
		return nil, err
	}
	s.appendLoginLog(ctx, a.ID, true, meta)
	return s.issueCaregiverSession(ctx, a.ID, name, meta, now)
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
