package application

import "context"

// CaregiverAccountStore is the write surface of caregiver_accounts (owned by IAM). The caregiver
// module never writes this table directly: it calls CaregiverAccountProvisioner (its own port),
// which the bootstrap adapter binds to this use case.
type CaregiverAccountStore interface {
	InsertPendingAccount(ctx context.Context, id, caregiverID, phoneHash, phoneEnc string, now int64) error
	UpdateStatusByCaregiver(ctx context.Context, caregiverID, status string, now int64) error
}

// CaregiverAccountProvisioner provisions the login account row created when the console adds a
// caregiver, and mirrors caregiver status changes (SUSPEND/RESUME/BLACKLIST) onto the account row.
type CaregiverAccountProvisioner struct {
	store CaregiverAccountStore
}

func NewCaregiverAccountProvisioner(store CaregiverAccountStore) *CaregiverAccountProvisioner {
	return &CaregiverAccountProvisioner{store: store}
}

// ProvisionPendingAccount inserts a PENDING_ACTIVATION account row (no password yet; the caregiver
// activates it through POST /caregiver/auth/activate with the phone-bound SMS code).
func (p *CaregiverAccountProvisioner) ProvisionPendingAccount(ctx context.Context, accountID, caregiverID, phoneHash, phoneEnc string, now int64) error {
	return p.store.InsertPendingAccount(ctx, accountID, caregiverID, phoneHash, phoneEnc, now)
}

// SetAccountStatus mirrors a console status change to the login account.
func (p *CaregiverAccountProvisioner) SetAccountStatus(ctx context.Context, caregiverID, status string, now int64) error {
	return p.store.UpdateStatusByCaregiver(ctx, caregiverID, status, now)
}
