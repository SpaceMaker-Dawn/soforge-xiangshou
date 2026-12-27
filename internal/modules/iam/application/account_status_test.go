package application

import (
	"context"
	"errors"
	"testing"

	"guard-care/internal/modules/iam/domain"
	"guard-care/internal/shared/kernel/actor"
	appctx "guard-care/internal/shared/kernel/appctx"
	"guard-care/internal/shared/kernel/errs"
)

// fakeStaffRepo is a minimal in-memory StaffRepository for ChangeStatus tests.
type fakeStaffRepo struct {
	rows map[string]*domain.StaffUser
}

func newFakeStaffRepo() *fakeStaffRepo { return &fakeStaffRepo{rows: map[string]*domain.StaffUser{}} }

func (f *fakeStaffRepo) FindByID(_ context.Context, id string) (*domain.StaffUser, error) {
	if u, ok := f.rows[id]; ok {
		cp := *u
		return &cp, nil
	}
	return nil, nil
}
func (f *fakeStaffRepo) FindByUsername(context.Context, string) (*domain.StaffUser, error) {
	return nil, nil
}
func (f *fakeStaffRepo) FindByEmail(context.Context, string) (*domain.StaffUser, error) { return nil, nil }
func (f *fakeStaffRepo) FindByPhoneHash(context.Context, string) (*domain.StaffUser, error) {
	return nil, nil
}
func (f *fakeStaffRepo) FindBuiltin(context.Context) (*domain.StaffUser, error) { return nil, nil }
func (f *fakeStaffRepo) Create(_ context.Context, u *domain.StaffUser) error {
	f.rows[u.ID] = u
	return nil
}
func (f *fakeStaffRepo) Update(_ context.Context, u *domain.StaffUser) error {
	cp := *u
	f.rows[u.ID] = &cp
	return nil
}
func (f *fakeStaffRepo) SetStatus(_ context.Context, id string, status domain.StaffStatus, now int64) (bool, error) {
	u, ok := f.rows[id]
	if !ok || u.DeletedAt != 0 {
		return false, nil
	}
	u.Status = status
	u.UpdatedAt = now
	return true, nil
}
func (f *fakeStaffRepo) SoftDelete(_ context.Context, id string, now int64) error {
	if u, ok := f.rows[id]; ok {
		u.DeletedAt = now
	}
	return nil
}
func (f *fakeStaffRepo) List(context.Context, string, int) ([]*domain.StaffUser, string, bool, error) {
	return nil, "", false, nil
}
func (f *fakeStaffRepo) Count(context.Context) (int64, int64, error) { return 0, 0, nil }

// fakeRefreshRevoker records RevokeAllForSubject calls.
type fakeRefreshRevoker struct{ revoked []string }

func (f *fakeRefreshRevoker) Create(context.Context, *domain.RefreshToken) error { return nil }
func (f *fakeRefreshRevoker) FindByHash(context.Context, string) (*domain.RefreshToken, error) {
	return nil, nil
}
func (f *fakeRefreshRevoker) Revoke(context.Context, string, int64, string) error { return nil }
func (f *fakeRefreshRevoker) MarkRotated(context.Context, string, int64, string) (bool, error) {
	return true, nil
}
func (f *fakeRefreshRevoker) RevokeAllForSubject(_ context.Context, subjectType, subjectID string, _ int64) error {
	f.revoked = append(f.revoked, subjectType+":"+subjectID)
	return nil
}

type nopRoleStore struct{}

func (nopRoleStore) GetRole(string) (string, error)                   { return "", nil }
func (nopRoleStore) SetRole(string, string) error                     { return nil }
func (nopRoleStore) EnsureRole(string, string) error                  { return nil }
func (nopRoleStore) ReloadPolicy() error                                   { return nil }
func (nopRoleStore) ListRoles(map[string]struct{}) (map[string]string, error) { return map[string]string{}, nil }

func wantAppErrCode(t *testing.T, err error, code int) {
	t.Helper()
	var ae *errs.AppError
	if !errors.As(err, &ae) || ae.Code != code {
		t.Fatalf("want code %d, got %v", code, err)
	}
}

func TestChangeStatusRules(t *testing.T) {
	repo := newFakeStaffRepo()
	repo.rows["u-1"] = &domain.StaffUser{ID: "u-1", Username: "admin", IsBuiltin: true, Status: domain.StaffActive}
	repo.rows["u-2"] = &domain.StaffUser{ID: "u-2", Username: "manager", Status: domain.StaffActive}
	repo.rows["u-3"] = &domain.StaffUser{ID: "u-3", Username: "finance", Status: domain.StaffActive}
	revoker := &fakeRefreshRevoker{}
	svc := NewAccountService(repo, nopRoleStore{}, fakeHasher{}, nil, nil)
	svc.SetRefreshTokens(revoker)
	op := appctx.Principal{UserID: "u-2", ActorType: actor.TypeStaff, RoleCode: "platform_admin"}
	ctx := context.Background()

	// built-in super admin cannot be suspended
	_, err := svc.ChangeStatus(ctx, op, "u-1", ChangeStatusInput{Status: "SUSPENDED", Reason: "test"}, RequestMeta{})
	wantAppErrCode(t, err, errs.CodeForbidden)

	// cannot disable self
	_, err = svc.ChangeStatus(ctx, op, "u-2", ChangeStatusInput{Status: "DISABLED", Reason: "test"}, RequestMeta{})
	wantAppErrCode(t, err, errs.CodeForbidden)

	// invalid status / missing reason
	_, err = svc.ChangeStatus(ctx, op, "u-3", ChangeStatusInput{Status: "WHATEVER", Reason: "x"}, RequestMeta{})
	if err == nil {
		t.Fatalf("invalid status must fail")
	}
	_, err = svc.ChangeStatus(ctx, op, "u-3", ChangeStatusInput{Status: "SUSPENDED"}, RequestMeta{})
	if err == nil {
		t.Fatalf("missing reason must fail")
	}

	// suspend finance: status changes and refresh tokens revoked
	item, err := svc.ChangeStatus(ctx, op, "u-3", ChangeStatusInput{Status: "SUSPENDED", Reason: "休假"}, RequestMeta{RequestID: "r1"})
	if err != nil || item.Status != "SUSPENDED" {
		t.Fatalf("suspend = %+v %v", item, err)
	}
	if repo.rows["u-3"].Status != domain.StaffSuspended {
		t.Fatalf("repo status not updated")
	}
	if len(revoker.revoked) != 1 || revoker.revoked[0] != "STAFF:u-3" {
		t.Fatalf("revoked = %v", revoker.revoked)
	}

	// same status is an idempotent no-op (no extra revocation)
	item, err = svc.ChangeStatus(ctx, op, "u-3", ChangeStatusInput{Status: "SUSPENDED", Reason: "again"}, RequestMeta{})
	if err != nil || item.Status != "SUSPENDED" || len(revoker.revoked) != 1 {
		t.Fatalf("idempotent = %+v %v revoked=%v", item, err, revoker.revoked)
	}

	// restore to ACTIVE does not revoke tokens
	item, err = svc.ChangeStatus(ctx, op, "u-3", ChangeStatusInput{Status: "ACTIVE", Reason: "恢复"}, RequestMeta{})
	if err != nil || item.Status != "ACTIVE" || len(revoker.revoked) != 1 {
		t.Fatalf("restore = %+v %v revoked=%v", item, err, revoker.revoked)
	}

	// unknown target -> 404
	_, err = svc.ChangeStatus(ctx, op, "u-x", ChangeStatusInput{Status: "DISABLED", Reason: "x"}, RequestMeta{})
	wantAppErrCode(t, err, errs.CodeNotFound)
}
