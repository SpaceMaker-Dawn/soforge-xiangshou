package bootstrap

import (
	"context"

	caregiverapp "guard-care/internal/modules/caregiver/application"
	iamapp "guard-care/internal/modules/iam/application"
)

// caregiverAccountAdapter binds the caregiver module's account port to the IAM-owned provisioner,
// so the caregiver module never writes caregiver_accounts directly and IAM keeps sole ownership of
// that table (DDD rule: no cross-module table writes).
type caregiverAccountAdapter struct {
	svc *iamapp.CaregiverAccountProvisioner
}

var _ caregiverapp.CaregiverAccountProvisioner = (*caregiverAccountAdapter)(nil)

func (a *caregiverAccountAdapter) ProvisionPendingAccount(ctx context.Context, accountID, caregiverID, phoneHash, phoneEnc string, now int64) error {
	return a.svc.ProvisionPendingAccount(ctx, accountID, caregiverID, phoneHash, phoneEnc, now)
}

func (a *caregiverAccountAdapter) SetAccountStatus(ctx context.Context, caregiverID, status string, now int64) error {
	return a.svc.SetAccountStatus(ctx, caregiverID, status, now)
}
