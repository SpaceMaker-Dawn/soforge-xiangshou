package application

import (
	"context"
	"net/http"
	"testing"
	"time"

	"guard-care/internal/modules/iam/domain"
	"guard-care/internal/shared/kernel/actor"
	"guard-care/internal/shared/kernel/clock"
	"guard-care/internal/shared/kernel/errs"
)

type fakeCaregiverRepo struct {
	accounts map[string]*domain.CaregiverAccount
	profile  map[string]*domain.CaregiverProfile
	touches  map[string]int64
}

func (f *fakeCaregiverRepo) FindByPhoneHash(_ context.Context, phoneHash string) (*domain.CaregiverAccount, error) {
	if phoneHash == "" {
		return nil, nil
	}
	for _, a := range f.accounts {
		if a.PhoneHash == phoneHash && a.DeletedAt == 0 {
			c := *a
			return &c, nil
		}
	}
	return nil, nil
}

func (f *fakeCaregiverRepo) FindByID(_ context.Context, id string) (*domain.CaregiverAccount, error) {
	a, ok := f.accounts[id]
	if !ok || a.DeletedAt != 0 {
		return nil, nil
	}
	c := *a
	return &c, nil
}

func (f *fakeCaregiverRepo) TouchLogin(_ context.Context, accountID string, nowMs int64) error {
	f.touches[accountID] = nowMs
	return nil
}

func (f *fakeCaregiverRepo) IncrementLoginFailure(_ context.Context, accountID string, now, lockUntil int64) error {
	if a, ok := f.accounts[accountID]; ok {
		a.FailedAttempts++
		if lockUntil > 0 {
			a.LockedUntil = lockUntil
		}
	}
	return nil
}

func (f *fakeCaregiverRepo) ResetLoginFailure(_ context.Context, accountID string, now int64) error {
	if a, ok := f.accounts[accountID]; ok {
		a.FailedAttempts = 0
		a.LockedUntil = 0
	}
	return nil
}

func (f *fakeCaregiverRepo) SetPasswordAndActivate(_ context.Context, accountID, passwordHash string, now int64, activate bool) error {
	if a, ok := f.accounts[accountID]; ok {
		a.PasswordHash = passwordHash
		if activate {
			a.Status = domain.CaregiverAccountActive
			a.ActivatedAt = now
		}
	}
	return nil
}

func (f *fakeCaregiverRepo) FindProfile(_ context.Context, accountID string) (*domain.CaregiverProfile, error) {
	if p, ok := f.profile[accountID]; ok {
		c := *p
		return &c, nil
	}
	return nil, nil
}

const caregiverAccountID = "01CAREGIVER00000000000001"

type caregiverFixture struct {
	svc      *CaregiverAuthService
	accounts *fakeCaregiverRepo
	refresh  *fakeRefreshRepo
	logs     *fakeLoginLogs
	roles    *fakeRoles
	sms      *fakeSMS
}

// refreshRow resolves a raw refresh token through the fake repo's hash index.
func (f *caregiverFixture) refreshRow(t *testing.T, raw string) *domain.RefreshToken {
	t.Helper()
	id, ok := f.refresh.byHash["hash:"+raw]
	if !ok {
		t.Fatalf("no refresh token row for %q", raw)
	}
	return f.refresh.rows[id]
}

func newCaregiverFixture(t *testing.T, status string) *caregiverFixture {
	t.Helper()
	base := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	now := base
	clock.SetForTest(func() time.Time { return now })
	t.Cleanup(func() { clock.SetForTest(func() time.Time { return time.Now() }) })

	accounts := &fakeCaregiverRepo{
		accounts: map[string]*domain.CaregiverAccount{
			caregiverAccountID: {
				ID: caregiverAccountID, CaregiverID: "01CAREGIVERARCHIVE0000000001",
				PhoneHash: "hash:13900139000", PhoneEnc: "enc:13900139000", Status: status,
			},
		},
		profile: map[string]*domain.CaregiverProfile{
			caregiverAccountID: {
				AccountID: caregiverAccountID, CaregiverID: "01CAREGIVERARCHIVE0000000001",
				Name: "张守兰", CountyID: "01COUNTY0000000000000001", CaregiverStatus: "ACTIVE",
			},
		},
		touches: map[string]int64{},
	}
	refresh := newFakeRefreshRepo()
	logs := &fakeLoginLogs{}
	roles := &fakeRoles{}
	sms := newFakeSMS()
	svc := NewCaregiverAuthService(accounts, refresh, logs, fakeCipher{}, fakeHasher{}, &fakeTokens{}, roles, sms, 7*time.Hour)
	return &caregiverFixture{svc: svc, accounts: accounts, refresh: refresh, logs: logs, roles: roles, sms: sms}
}

func TestCaregiverSendSmsCodeValidation(t *testing.T) {
	f := newCaregiverFixture(t, domain.CaregiverAccountActive)
	ctx := context.Background()

	_, err := f.svc.SendSmsCode(ctx, CaregiverSendSmsInput{Phone: "1390013"})
	wantAppError(t, err, errs.CodeValidation, http.StatusUnprocessableEntity)
	if f.sms.cgSends != 0 {
		t.Fatalf("invalid phone must not send, got %d sends", f.sms.cgSends)
	}

	res, err := f.svc.SendSmsCode(ctx, CaregiverSendSmsInput{Phone: "+86 139-0013-9000"})
	if err != nil {
		t.Fatalf("send failed: %v", err)
	}
	// Anti-enumeration: the reply is identical for a phone with no caregiver account.
	if !res.Sent || res.RetryAfterSeconds != 60 || res.DevCode != "" {
		t.Fatalf("unexpected payload: %+v", res)
	}
	if f.sms.cgSends != 1 {
		t.Fatalf("want 1 send, got %d", f.sms.cgSends)
	}
}

// The caregiver channel must not share the app channel's code slot for the same phone hash.
func TestCaregiverSmsCodeNamespaceIsIndependentFromApp(t *testing.T) {
	f := newCaregiverFixture(t, domain.CaregiverAccountActive)
	ctx := context.Background()
	const phoneHash = "hash:13900139000"

	if _, err := f.svc.SendSmsCode(ctx, CaregiverSendSmsInput{Phone: "13900139000"}); err != nil {
		t.Fatalf("send failed: %v", err)
	}
	f.sms.codes[phoneHash] = "654321" // an outstanding app-channel code for the same phone

	if f.sms.codes[phoneHash] != "654321" {
		t.Fatalf("caregiver send overwrote the app code: %q", f.sms.codes[phoneHash])
	}
	if f.sms.caregiverCodes[phoneHash] != "246813" {
		t.Fatalf("caregiver code not stored under the caregiver namespace: %q", f.sms.caregiverCodes[phoneHash])
	}
	_, err := f.svc.VerifySmsCode(ctx, CaregiverSmsVerifyInput{Phone: "13900139000", Code: "654321"}, testMeta)
	wantAppError(t, err, errs.CodeSMSCodeInvalid, http.StatusBadRequest)
	if f.sms.codes[phoneHash] != "654321" {
		t.Fatalf("app code was consumed by a caregiver verify: %q", f.sms.codes[phoneHash])
	}
}

func TestCaregiverVerifySmsCode(t *testing.T) {
	ctx := context.Background()

	t.Run("wrong code", func(t *testing.T) {
		f := newCaregiverFixture(t, domain.CaregiverAccountActive)
		if _, err := f.svc.SendSmsCode(ctx, CaregiverSendSmsInput{Phone: "13900139000"}); err != nil {
			t.Fatalf("send failed: %v", err)
		}
		_, err := f.svc.VerifySmsCode(ctx, CaregiverSmsVerifyInput{Phone: "13900139000", Code: "000000"}, testMeta)
		wantAppError(t, err, errs.CodeSMSCodeInvalid, http.StatusBadRequest)
		if len(f.logs.logs) != 0 {
			t.Fatalf("a bad code is not a login attempt on an account, got %d logs", len(f.logs.logs))
		}
	})

	t.Run("empty code", func(t *testing.T) {
		f := newCaregiverFixture(t, domain.CaregiverAccountActive)
		_, err := f.svc.VerifySmsCode(ctx, CaregiverSmsVerifyInput{Phone: "13900139000", Code: "  "}, testMeta)
		wantAppError(t, err, errs.CodeValidation, http.StatusUnprocessableEntity)
	})

	t.Run("no account", func(t *testing.T) {
		f := newCaregiverFixture(t, domain.CaregiverAccountActive)
		f.sms.caregiverCodes["hash:13900139001"] = "246813"
		_, err := f.svc.VerifySmsCode(ctx, CaregiverSmsVerifyInput{Phone: "13900139001", Code: "246813"}, testMeta)
		wantAppError(t, err, errs.CodeInvalidCredentials, http.StatusUnauthorized)
		if len(f.logs.logs) != 1 || f.logs.logs[0].Success || f.logs.logs[0].SubjectID != "" {
			t.Fatalf("want one failed login log without subject, got %+v", f.logs.logs)
		}
	})

	t.Run("suspended account", func(t *testing.T) {
		f := newCaregiverFixture(t, domain.CaregiverAccountSuspend)
		if _, err := f.svc.SendSmsCode(ctx, CaregiverSendSmsInput{Phone: "13900139000"}); err != nil {
			t.Fatalf("send failed: %v", err)
		}
		_, err := f.svc.VerifySmsCode(ctx, CaregiverSmsVerifyInput{Phone: "13900139000", Code: "246813"}, testMeta)
		wantAppError(t, err, errs.CodeAccountDisabled, http.StatusForbidden)
	})

	t.Run("pending activation", func(t *testing.T) {
		f := newCaregiverFixture(t, domain.CaregiverAccountPending)
		if _, err := f.svc.SendSmsCode(ctx, CaregiverSendSmsInput{Phone: "13900139000"}); err != nil {
			t.Fatalf("send failed: %v", err)
		}
		_, err := f.svc.VerifySmsCode(ctx, CaregiverSmsVerifyInput{Phone: "13900139000", Code: "246813"}, testMeta)
		wantAppError(t, err, errs.CodeAccountDisabled, http.StatusForbidden)
		if len(f.logs.logs) != 1 || f.logs.logs[0].Success {
			t.Fatalf("blocked login must be logged, got %+v", f.logs.logs)
		}
	})
}

func TestCaregiverVerifySmsCodeSuccess(t *testing.T) {
	f := newCaregiverFixture(t, domain.CaregiverAccountActive)
	ctx := context.Background()
	if _, err := f.svc.SendSmsCode(ctx, CaregiverSendSmsInput{Phone: "13900139000"}); err != nil {
		t.Fatalf("send failed: %v", err)
	}
	res, err := f.svc.VerifySmsCode(ctx, CaregiverSmsVerifyInput{Phone: "13900139000", Code: "246813"}, testMeta)
	if err != nil {
		t.Fatalf("verify failed: %v", err)
	}
	if res.AccessToken != "cg-access-"+caregiverAccountID {
		t.Fatalf("want caregiver-channel access token, got %q", res.AccessToken)
	}
	if res.RefreshToken == "" || res.AccessExpiresAt <= clock.NowMillis() {
		t.Fatalf("unexpected session: %+v", res)
	}
	wantRefreshExpiry := clock.NowMillis() + (7 * time.Hour).Milliseconds()
	if res.RefreshExpiresAt != wantRefreshExpiry {
		t.Fatalf("refresh expiry %d, want %d", res.RefreshExpiresAt, wantRefreshExpiry)
	}
	row := f.refreshRow(t, res.RefreshToken)
	if row.SubjectType != string(actor.TypeCaregiver) || row.SubjectID != caregiverAccountID {
		t.Fatalf("refresh token subject mismatch: %+v", row)
	}
	if got := f.accounts.touches[caregiverAccountID]; got != clock.NowMillis() {
		t.Fatalf("last_login touch = %d, want %d", got, clock.NowMillis())
	}
	if len(f.roles.ensured) != 1 || f.roles.ensured[0] != caregiverAccountID+":caregiver" {
		t.Fatalf("want role:caregiver binding, got %v", f.roles.ensured)
	}
	if len(f.logs.logs) != 1 || !f.logs.logs[0].Success {
		t.Fatalf("want one successful login log, got %+v", f.logs.logs)
	}
	if f.logs.logs[0].SubjectType != string(actor.TypeCaregiver) || f.logs.logs[0].Channel != "caregiver" {
		t.Fatalf("login log identity mismatch: %+v", f.logs.logs[0])
	}
}

// A code is single use: replaying it after a successful login must fail.
func TestCaregiverVerifySmsCodeIsSingleUse(t *testing.T) {
	f := newCaregiverFixture(t, domain.CaregiverAccountActive)
	ctx := context.Background()
	if _, err := f.svc.SendSmsCode(ctx, CaregiverSendSmsInput{Phone: "13900139000"}); err != nil {
		t.Fatalf("send failed: %v", err)
	}
	if _, err := f.svc.VerifySmsCode(ctx, CaregiverSmsVerifyInput{Phone: "13900139000", Code: "246813"}, testMeta); err != nil {
		t.Fatalf("first verify failed: %v", err)
	}
	_, err := f.svc.VerifySmsCode(ctx, CaregiverSmsVerifyInput{Phone: "13900139000", Code: "246813"}, testMeta)
	wantAppError(t, err, errs.CodeSMSCodeInvalid, http.StatusBadRequest)
}

func TestCaregiverRefreshRotatesAndRejectsReplay(t *testing.T) {
	f := newCaregiverFixture(t, domain.CaregiverAccountActive)
	ctx := context.Background()
	if _, err := f.svc.SendSmsCode(ctx, CaregiverSendSmsInput{Phone: "13900139000"}); err != nil {
		t.Fatalf("send failed: %v", err)
	}
	first, err := f.svc.VerifySmsCode(ctx, CaregiverSmsVerifyInput{Phone: "13900139000", Code: "246813"}, testMeta)
	if err != nil {
		t.Fatalf("verify failed: %v", err)
	}

	_, err = f.svc.Refresh(ctx, "  ", testMeta)
	wantAppError(t, err, errs.CodeRefreshTokenInvalid, http.StatusUnauthorized)
	_, err = f.svc.Refresh(ctx, "never-issued", testMeta)
	wantAppError(t, err, errs.CodeRefreshTokenInvalid, http.StatusUnauthorized)

	second, err := f.svc.Refresh(ctx, first.RefreshToken, testMeta)
	if err != nil {
		t.Fatalf("refresh failed: %v", err)
	}
	if second.RefreshToken == first.RefreshToken {
		t.Fatalf("refresh must rotate the token")
	}
	if second.AccessToken != "cg-access-"+caregiverAccountID {
		t.Fatalf("want caregiver access token, got %q", second.AccessToken)
	}

	// Replay of the rotated token revokes the whole family.
	_, err = f.svc.Refresh(ctx, first.RefreshToken, testMeta)
	wantAppError(t, err, errs.CodeRefreshTokenInvalid, http.StatusUnauthorized)
	if f.refresh.revokeAll < 1 {
		t.Fatalf("replay must revoke all sessions, revokeAll=%d", f.refresh.revokeAll)
	}
	_, err = f.svc.Refresh(ctx, second.RefreshToken, testMeta)
	wantAppError(t, err, errs.CodeRefreshTokenInvalid, http.StatusUnauthorized)
}

// A suspended caregiver must not be able to renew an already-issued session.
func TestCaregiverRefreshBlockedWhenAccountInactive(t *testing.T) {
	f := newCaregiverFixture(t, domain.CaregiverAccountActive)
	ctx := context.Background()
	if _, err := f.svc.SendSmsCode(ctx, CaregiverSendSmsInput{Phone: "13900139000"}); err != nil {
		t.Fatalf("send failed: %v", err)
	}
	session, err := f.svc.VerifySmsCode(ctx, CaregiverSmsVerifyInput{Phone: "13900139000", Code: "246813"}, testMeta)
	if err != nil {
		t.Fatalf("verify failed: %v", err)
	}
	f.accounts.accounts[caregiverAccountID].Status = domain.CaregiverAccountDisable
	_, err = f.svc.Refresh(ctx, session.RefreshToken, testMeta)
	wantAppError(t, err, errs.CodeRefreshTokenInvalid, http.StatusUnauthorized)
}

// A customer refresh token must never be accepted on the caregiver channel (and vice versa).
func TestCaregiverRefreshRejectsOtherSubjectType(t *testing.T) {
	f := newCaregiverFixture(t, domain.CaregiverAccountActive)
	ctx := context.Background()
	now := clock.NowMillis()
	if err := f.refresh.Create(ctx, &domain.RefreshToken{
		ID: "rt-app", SubjectType: string(actor.TypeCustomer), SubjectID: "01CUSTOMER0000000000000001",
		TokenHash: "hash:refresh-app", ExpiresAt: now + 3600_000, CreatedAt: now,
	}); err != nil {
		t.Fatalf("seed refresh token: %v", err)
	}
	_, err := f.svc.Refresh(ctx, "refresh-app", testMeta)
	wantAppError(t, err, errs.CodeRefreshTokenInvalid, http.StatusUnauthorized)
}
