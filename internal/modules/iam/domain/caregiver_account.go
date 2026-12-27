package domain

import "context"

// Caregiver account statuses (must match chk_caregiver_accounts_status in 000001_init).
const (
	CaregiverAccountPending = "PENDING_ACTIVATION"
	CaregiverAccountActive  = "ACTIVE"
	CaregiverAccountSuspend = "SUSPENDED"
	CaregiverAccountDisable = "DISABLED"
)

// RoleCaregiver is the Casbin role bound to a caregiver login account (policy.csv: role:caregiver).
const RoleCaregiver = "caregiver"

// CaregiverAccount is the login identity of a caregiver (caregiver_accounts).
// actor_type=CAREGIVER and actor_id = this row's id; it is 1:1 with caregivers.
// Caregiver accounts are created by county-station onboarding: the channel has no self-registration.
type CaregiverAccount struct {
	ID           string
	CaregiverID  string
	PasswordHash string
	PhoneEnc     string
	PhoneHash    string
	Status       string
	ActivatedAt    int64
	LastLoginAt    int64
	FailedAttempts int
	LockedUntil    int64
	CreatedAt      int64
	UpdatedAt      int64
	DeletedAt      int64
}

// IsActive is the only status allowed to obtain a caregiver session.
func (a *CaregiverAccount) IsActive() bool {
	return a != nil && a.Status == CaregiverAccountActive
}

// CaregiverAccountRepository reads the caregiver login identity. A段 needs no writes except
// last_login_at: accounts (and their password_hash) are created by the onboarding/activation slice.
type CaregiverAccountRepository interface {
	FindByPhoneHash(ctx context.Context, phoneHash string) (*CaregiverAccount, error)
	FindByID(ctx context.Context, id string) (*CaregiverAccount, error)
	TouchLogin(ctx context.Context, accountID string, nowMs int64) error
	// FindProfile reads the linked caregiver archive (name/county/status) for the live session.
	FindProfile(ctx context.Context, accountID string) (*CaregiverProfile, error)
	// IncrementLoginFailure bumps failed_attempts and sets locked_until when the threshold is reached.
	IncrementLoginFailure(ctx context.Context, accountID string, now, lockUntil int64) error
	// ResetLoginFailure clears the failure streak and lock after a successful login.
	ResetLoginFailure(ctx context.Context, accountID string, now int64) error
	// SetPasswordAndActivate stores a password hash and moves PENDING_ACTIVATION -> ACTIVE
	// (activation) or overwrites the hash of an ACTIVE account (password reset).
	SetPasswordAndActivate(ctx context.Context, accountID, passwordHash string, now int64, activate bool) error
}

// CaregiverProfile is the non-secret archive summary joined through caregiver_accounts.caregiver_id.
type CaregiverProfile struct {
	AccountID   string
	CaregiverID string
	Name        string
	CountyID    string
	CountyName  string
	// CaregiverStatus is caregivers.status (ONBOARDING/ACTIVE/SUSPENDED/BLACKLISTED).
	CaregiverStatus string
	CaregiverDelAt  int64
}
