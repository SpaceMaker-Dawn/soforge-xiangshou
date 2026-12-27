package application

import (
	"context"
	"time"

	"guard-care/internal/shared/kernel/actor"
	appctx "guard-care/internal/shared/kernel/appctx"
)

type PasswordHasher interface {
	Hash(password string) (string, error)
	Compare(hash, password string) bool
}

type Cipher interface {
	Encrypt(plain string) (string, error)
	Decrypt(enc string) (string, error)
	PhoneHash(phone string) string
	MaskPhone(phone string) string
}

type TokenService interface {
	IssueMFAChallenge(staffID string) (token, jti string, expiresAt int64, err error)
	ParseMFAChallenge(raw string) (staffID, jti string, err error)
	IssueResetToken(staffID string) (token, jti string, expiresAt int64, err error)
	ParseResetToken(raw string) (staffID, jti string, err error)
	IssueAccess(userID, actorType, name, roleCode, countyID string, mustChange bool) (token string, expiresAt int64, err error)
	IssueCustomerAccess(userID, name string) (token string, expiresAt int64, err error)
	IssueCaregiverAccess(userID, name string) (token string, expiresAt int64, err error)
	VerifyAccess(raw string) (appctx.Principal, error)
	NewRefreshToken() (raw string, hash string, err error)
	HashRefresh(raw string) string
}

// OneTimeAuthStore holds short-lived, single-use auth artifacts in Redis:
// MFA challenge tokens (single use), MFA failure counters, used TOTP steps and password reset tokens.
type OneTimeAuthStore interface {
	SaveMFAChallenge(ctx context.Context, jti, staffID string, ttl time.Duration) error
	GetMFAChallenge(ctx context.Context, jti string) (staffID string, err error)
	IncrMFAFailure(ctx context.Context, jti string, ttl time.Duration) (int64, error)
	ConsumeMFAChallenge(ctx context.Context, jti, staffID string) (bool, error)
	ClearMFAChallenge(ctx context.Context, jti string) error
	MarkTOTPStep(ctx context.Context, staffID string, step int64, ttl time.Duration) (bool, error)
	SaveResetToken(ctx context.Context, jti, staffID string, ttl time.Duration) error
	ConsumeResetToken(ctx context.Context, jti, staffID string) (bool, error)

	// PasswordChangeFailureCount / IncrPasswordChangeFailure / ClearPasswordChangeFailure bound
	// wrong old-password attempts on PUT /admin/auth/password/change (5 failures per 15 minutes).
	PasswordChangeFailureCount(ctx context.Context, staffID string) (int64, error)
	IncrPasswordChangeFailure(ctx context.Context, staffID string, ttl time.Duration) (int64, error)
	ClearPasswordChangeFailure(ctx context.Context, staffID string) error
}

type CaptchaService interface {
	Issue(ctx context.Context) (captchaID string, imageDataURL string, expiresAt int64, err error)
	VerifyAndConsume(ctx context.Context, captchaID, code string) bool
}

type SMSService interface {
	SendForgotCode(ctx context.Context, username, phone string) (code string, err error)
	VerifyForgotCode(ctx context.Context, username, code string) bool
	SendAppCode(ctx context.Context, phoneHash, phone string) (code string, err error)
	VerifyAppCode(ctx context.Context, phoneHash, code string) bool
	SendCaregiverCode(ctx context.Context, phoneHash, phone string) (code string, err error)
	VerifyCaregiverCode(ctx context.Context, phoneHash, code string) bool
	// SendPatientCode / VerifyPatientCode serve the patient_sensitive scenes (REVEAL / UPDATE) in a
	// Redis namespace of their own, isolated from every login code.
	SendPatientCode(ctx context.Context, phoneHash, phone, scene string) (code string, err error)
	VerifyPatientCode(ctx context.Context, phoneHash, scene, code string) bool
	DevEcho() bool
}

type RoleStore interface {
	GetRole(userID string) (string, error)
	SetRole(userID, roleCode string) error
	EnsureRole(userID, roleCode string) error
	// ReloadPolicy re-reads casbin_rule into the in-memory enforcer after a runtime strategy write
	// (used when casbin.autoLoadPolicy is off; an implementation may no-op if auto-load is on).
	ReloadPolicy() error
}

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

type RequestMeta struct {
	IP        string
	UserAgent string
	RequestID string
}
