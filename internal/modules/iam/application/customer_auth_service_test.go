package application

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"
	"time"

	"guard-care/internal/modules/iam/domain"
	"guard-care/internal/shared/kernel/actor"
	"guard-care/internal/shared/kernel/clock"
	"guard-care/internal/shared/kernel/errs"
	httptransport "guard-care/internal/shared/transport/http"
)

func wantAppError(t *testing.T, err error, code, status int) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected AppError(%d), got nil", code)
	}
	var ae *errs.AppError
	if !errors.As(err, &ae) {
		t.Fatalf("expected AppError(%d), got %T: %v", code, err, err)
	}
	if ae.Code != code || ae.HTTPStatus != status {
		t.Fatalf("got AppError code=%d status=%d, want code=%d status=%d", ae.Code, ae.HTTPStatus, code, status)
	}
}

type fakeCustomerRepo struct {
	users   map[string]*domain.CustomerUser
	profile map[string]*domain.CustomerProfile
	updates int
}

func (f *fakeCustomerRepo) FindByEmail(_ context.Context, email string) (*domain.CustomerUser, error) {
	for _, u := range f.users {
		if u.Email == email && u.DeletedAt == 0 {
			c := *u
			return &c, nil
		}
	}
	return nil, nil
}

func (f *fakeCustomerRepo) FindByPhoneHash(_ context.Context, phoneHash string) (*domain.CustomerUser, error) {
	for _, u := range f.users {
		if u.PhoneHash == phoneHash && phoneHash != "" && u.DeletedAt == 0 {
			c := *u
			return &c, nil
		}
	}
	return nil, nil
}

func (f *fakeCustomerRepo) Create(_ context.Context, u *domain.CustomerUser) error {
	c := *u
	f.users[u.ID] = &c
	return nil
}

func (f *fakeCustomerRepo) FindByID(_ context.Context, id string) (*domain.CustomerUser, error) {
	u, ok := f.users[id]
	if !ok || u.DeletedAt != 0 {
		return nil, nil
	}
	c := *u
	return &c, nil
}

func (f *fakeCustomerRepo) Update(_ context.Context, u *domain.CustomerUser) error {
	f.updates++
	c := *u
	f.users[u.ID] = &c
	return nil
}

func (f *fakeCustomerRepo) FindProfile(_ context.Context, userID string) (*domain.CustomerProfile, error) {
	if p, ok := f.profile[userID]; ok {
		c := *p
		return &c, nil
	}
	return nil, nil
}

type fakeRefreshRepo struct {
	rows      map[string]*domain.RefreshToken
	byHash    map[string]string
	seq       int
	revokeAll int
}

func newFakeRefreshRepo() *fakeRefreshRepo {
	return &fakeRefreshRepo{rows: map[string]*domain.RefreshToken{}, byHash: map[string]string{}}
}

func (f *fakeRefreshRepo) Create(_ context.Context, t *domain.RefreshToken) error {
	if t.ID == "" {
		f.seq++
		t.ID = fmt.Sprintf("rt-%d", f.seq)
	}
	c := *t
	f.rows[t.ID] = &c
	f.byHash[t.TokenHash] = t.ID
	return nil
}

func (f *fakeRefreshRepo) FindByHash(_ context.Context, hash string) (*domain.RefreshToken, error) {
	id, ok := f.byHash[hash]
	if !ok {
		return nil, nil
	}
	c := *f.rows[id]
	return &c, nil
}

func (f *fakeRefreshRepo) Revoke(_ context.Context, id string, revokedAt int64, replacedByID string) error {
	if r, ok := f.rows[id]; ok && r.RevokedAt == 0 {
		r.RevokedAt = revokedAt
		if replacedByID != "" {
			r.ReplacedByID = replacedByID
		}
	}
	return nil
}

func (f *fakeRefreshRepo) MarkRotated(_ context.Context, id string, rotatedAt int64, replacedByID string) (bool, error) {
	r, ok := f.rows[id]
	if !ok || r.RevokedAt != 0 {
		return false, nil
	}
	r.RevokedAt = rotatedAt
	r.ReplacedByID = replacedByID
	return true, nil
}

func (f *fakeRefreshRepo) RevokeAllForSubject(_ context.Context, subjectType, subjectID string, nowMs int64) error {
	f.revokeAll++
	for _, r := range f.rows {
		if r.SubjectType == subjectType && r.SubjectID == subjectID && r.RevokedAt == 0 {
			r.RevokedAt = nowMs
		}
	}
	return nil
}

type fakeLoginLogs struct{ logs []*domain.LoginLog }

func (f *fakeLoginLogs) Append(_ context.Context, l *domain.LoginLog) error {
	c := *l
	f.logs = append(f.logs, &c)
	return nil
}

type fakeHasher struct{}

func (fakeHasher) Hash(password string) (string, error) { return "pw:" + password, nil }
func (fakeHasher) Compare(hash, password string) bool   { return hash == "pw:"+password }

type fakeCipher struct{}

func (fakeCipher) Encrypt(plain string) (string, error) { return "enc:" + plain, nil }
func (fakeCipher) Decrypt(enc string) (string, error) {
	if len(enc) > 4 && enc[:4] == "enc:" {
		return enc[4:], nil
	}
	return "", errors.New("bad cipher")
}
func (fakeCipher) PhoneHash(phone string) string { return "hash:" + phone }
func (fakeCipher) MaskPhone(phone string) string {
	if len(phone) == 11 {
		return phone[:3] + "****" + phone[7:]
	}
	return phone
}

type fakeTokens struct {
	seq int
}

func (f *fakeTokens) IssueMFAChallenge(string) (string, string, int64, error) { return "", "", 0, nil }
func (f *fakeTokens) ParseMFAChallenge(string) (string, string, error)        { return "", "", nil }
func (f *fakeTokens) IssueResetToken(string) (string, string, int64, error)   { return "", "", 0, nil }
func (f *fakeTokens) ParseResetToken(string) (string, string, error)          { return "", "", nil }
func (f *fakeTokens) IssueAccess(string, string, string, string, string, bool) (string, int64, error) {
	return "", 0, nil
}
func (f *fakeTokens) IssueCustomerAccess(userID, _ string) (string, int64, error) {
	return "access-" + userID, clock.NowMillis() + int64(time.Hour/time.Millisecond), nil
}
func (f *fakeTokens) IssueCaregiverAccess(userID, _ string) (string, int64, error) {
	return "cg-access-" + userID, clock.NowMillis() + int64(time.Hour/time.Millisecond), nil
}
func (f *fakeTokens) VerifyAccess(string) (httptransport.Principal, error) {
	return httptransport.Principal{}, errors.New("not used")
}
func (f *fakeTokens) NewRefreshToken() (string, string, error) {
	f.seq++
	raw := fmt.Sprintf("refresh-%d", f.seq)
	return raw, "hash:" + raw, nil
}
func (f *fakeTokens) HashRefresh(raw string) string { return "hash:" + raw }

type fakeRoles struct {
	ensured []string
}

type fakeSMS struct {
	codes          map[string]string
	caregiverCodes map[string]string
	sends          int
	cgSends        int
	devEcho        bool
}

func newFakeSMS() *fakeSMS {
	return &fakeSMS{codes: map[string]string{}, caregiverCodes: map[string]string{}}
}

func (f *fakeSMS) SendForgotCode(context.Context, string, string) (string, error) {
	return "654321", nil
}
func (f *fakeSMS) VerifyForgotCode(context.Context, string, string) bool { return false }
func (f *fakeSMS) SendAppCode(_ context.Context, phoneHash, _ string) (string, error) {
	f.sends++
	f.codes[phoneHash] = "654321"
	return "654321", nil
}
func (f *fakeSMS) VerifyAppCode(_ context.Context, phoneHash, code string) bool {
	if f.codes[phoneHash] != "" && f.codes[phoneHash] == code {
		delete(f.codes, phoneHash)
		return true
	}
	return false
}
func (f *fakeSMS) SendCaregiverCode(_ context.Context, phoneHash, _ string) (string, error) {
	f.cgSends++
	f.caregiverCodes[phoneHash] = "246813"
	return "246813", nil
}
func (f *fakeSMS) VerifyCaregiverCode(_ context.Context, phoneHash, code string) bool {
	if f.caregiverCodes[phoneHash] != "" && f.caregiverCodes[phoneHash] == code {
		delete(f.caregiverCodes, phoneHash)
		return true
	}
	return false
}
func (f *fakeSMS) SendPatientCode(_ context.Context, phoneHash, _ , scene string) (string, error) {
	code := "654321"
	f.codes[phoneHash] = code
	return code, nil
}
func (f *fakeSMS) VerifyPatientCode(_ context.Context, phoneHash, scene, code string) bool {
	return f.codes[phoneHash] == code && code != ""
}
func (f *fakeSMS) DevEcho() bool { return f.devEcho }

func (f *fakeRoles) GetRole(string) (string, error) { return "", nil }
func (f *fakeRoles) SetRole(string, string) error   { return nil }
func (f *fakeRoles) EnsureRole(userID, roleCode string) error {
	f.ensured = append(f.ensured, userID+":"+roleCode)
	return nil
}
func (f *fakeRoles) ReloadPolicy() error { return nil }

type customerFixture struct {
	svc     *CustomerAuthService
	users   *fakeCustomerRepo
	refresh *fakeRefreshRepo
	logs    *fakeLoginLogs
	roles   *fakeRoles
	sms     *fakeSMS
	now     *time.Time
	userID  string
}

func newCustomerFixture(t *testing.T) *customerFixture {
	t.Helper()
	base := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	now := base
	clock.SetForTest(func() time.Time { return now })
	t.Cleanup(func() { clock.SetForTest(func() time.Time { return time.Now() }) })

	const userID = "01CUSTOMER0000000000000001"
	users := &fakeCustomerRepo{
		users: map[string]*domain.CustomerUser{
			userID: {
				ID: userID, Email: "chen.xiaoyan@example.com", PasswordHash: "pw:Guard1234",
				PhoneEnc: "enc:13800138000", PhoneHash: "hash:13800138000", Status: domain.CustomerActive,
			},
		},
		profile: map[string]*domain.CustomerProfile{},
	}
	refresh := newFakeRefreshRepo()
	logs := &fakeLoginLogs{}
	roles := &fakeRoles{}
	sms := newFakeSMS()
	svc := NewCustomerAuthService(users, refresh, logs, fakeHasher{}, fakeCipher{}, &fakeTokens{}, roles, sms, time.Hour)
	return &customerFixture{svc: svc, users: users, refresh: refresh, logs: logs, roles: roles, sms: sms, now: &now, userID: userID}
}

var testMeta = RequestMeta{IP: "127.0.0.1", UserAgent: "guardcare-test"}

func TestCustomerEmailLoginValidation(t *testing.T) {
	f := newCustomerFixture(t)
	ctx := context.Background()

	_, err := f.svc.EmailLogin(ctx, CustomerEmailLoginInput{Email: "not-an-email", Password: "x"}, testMeta)
	wantAppError(t, err, errs.CodeValidation, http.StatusUnprocessableEntity)

	_, err = f.svc.EmailLogin(ctx, CustomerEmailLoginInput{Email: "", Password: "x"}, testMeta)
	wantAppError(t, err, errs.CodeValidation, http.StatusUnprocessableEntity)

	_, err = f.svc.EmailLogin(ctx, CustomerEmailLoginInput{Email: "chen.xiaoyan@example.com", Password: ""}, testMeta)
	wantAppError(t, err, errs.CodeValidation, http.StatusUnprocessableEntity)

	if len(f.logs.logs) != 0 {
		t.Fatalf("validation failures should not write login logs, got %d", len(f.logs.logs))
	}
}

func TestCustomerEmailLoginUnknownEmail(t *testing.T) {
	f := newCustomerFixture(t)
	_, err := f.svc.EmailLogin(context.Background(), CustomerEmailLoginInput{Email: "nobody@example.com", Password: "Guard1234"}, testMeta)
	wantAppError(t, err, errs.CodeInvalidCredentials, http.StatusUnauthorized)
	if len(f.logs.logs) != 1 || f.logs.logs[0].Success || f.logs.logs[0].SubjectID != "" {
		t.Fatalf("expected one failed login log without subject, got %+v", f.logs.logs)
	}
}

func TestCustomerEmailLoginLockAfterFiveFailures(t *testing.T) {
	f := newCustomerFixture(t)
	ctx := context.Background()
	bad := CustomerEmailLoginInput{Email: "chen.xiaoyan@example.com", Password: "wrong"}
	for i := 1; i <= 4; i++ {
		_, err := f.svc.EmailLogin(ctx, bad, testMeta)
		wantAppError(t, err, errs.CodeInvalidCredentials, http.StatusUnauthorized)
	}
	// 5th consecutive failure locks the account (15 minutes).
	_, err := f.svc.EmailLogin(ctx, bad, testMeta)
	wantAppError(t, err, errs.CodeAccountLocked, http.StatusForbidden)
	u := f.users.users[f.userID]
	if u.FailedAttempts != 5 || u.LockedUntil != f.now.UnixMilli()+lockDurationMs {
		t.Fatalf("unexpected lock state: attempts=%d lockedUntil=%d", u.FailedAttempts, u.LockedUntil)
	}
	// Correct password while locked is still rejected with 20003.
	_, err = f.svc.EmailLogin(ctx, CustomerEmailLoginInput{Email: "chen.xiaoyan@example.com", Password: "Guard1234"}, testMeta)
	wantAppError(t, err, errs.CodeAccountLocked, http.StatusForbidden)

	// Lock expires after 15 minutes: login succeeds and resets counters.
	*f.now = f.now.Add(16 * time.Minute)
	res, err := f.svc.EmailLogin(ctx, CustomerEmailLoginInput{Email: " Chen.XiaoYan@Example.com ", Password: "Guard1234"}, RequestMeta{IP: "127.0.0.1"})
	if err != nil {
		t.Fatalf("login after lock expiry failed: %v", err)
	}
	if res.AccessToken != "access-"+f.userID || res.RefreshToken == "" {
		t.Fatalf("unexpected token result: %+v", res)
	}
	u = f.users.users[f.userID]
	if u.FailedAttempts != 0 || u.LockedUntil != 0 || u.LastLoginAt != f.now.UnixMilli() {
		t.Fatalf("auth state not reset after success: %+v", u)
	}
}

func TestCustomerEmailLoginDisabledAccount(t *testing.T) {
	f := newCustomerFixture(t)
	u := f.users.users[f.userID]
	u.Status = domain.CustomerDisabled
	_, err := f.svc.EmailLogin(context.Background(), CustomerEmailLoginInput{Email: u.Email, Password: "Guard1234"}, testMeta)
	wantAppError(t, err, errs.CodeAccountDisabled, http.StatusForbidden)
	if len(f.logs.logs) != 1 || f.logs.logs[0].Success {
		t.Fatalf("expected failed login log for disabled account, got %+v", f.logs.logs)
	}
}

func TestCustomerEmailLoginSuccessAndRefreshRotation(t *testing.T) {
	f := newCustomerFixture(t)
	ctx := context.Background()
	res, err := f.svc.EmailLogin(ctx, CustomerEmailLoginInput{Email: "chen.xiaoyan@example.com", Password: "Guard1234"}, testMeta)
	if err != nil {
		t.Fatalf("login failed: %v", err)
	}
	if res.AccessToken != "access-"+f.userID || res.RefreshToken == "" {
		t.Fatalf("unexpected token result: %+v", res)
	}
	if res.RefreshExpiresAt != f.now.UnixMilli()+int64(time.Hour/time.Millisecond) {
		t.Fatalf("refreshExpiresAt = %d", res.RefreshExpiresAt)
	}
	if len(f.roles.ensured) != 1 || f.roles.ensured[0] != f.userID+":"+domain.RoleCustomer {
		t.Fatalf("expected role:customer binding, got %v", f.roles.ensured)
	}
	if len(f.logs.logs) != 1 || !f.logs.logs[0].Success || f.logs.logs[0].SubjectType != string(actor.TypeCustomer) || f.logs.logs[0].Channel != "app" {
		t.Fatalf("unexpected success login log: %+v", f.logs.logs)
	}
	oldRow := f.refresh.rows["rt-1"]
	if oldRow == nil || oldRow.SubjectType != string(actor.TypeCustomer) || oldRow.SubjectID != f.userID {
		t.Fatalf("unexpected refresh row: %+v", oldRow)
	}

	// Rotation: refresh issues a new pair and revokes the old token.
	rot, err := f.svc.Refresh(ctx, res.RefreshToken, testMeta)
	if err != nil {
		t.Fatalf("refresh failed: %v", err)
	}
	if rot.RefreshToken == res.RefreshToken || rot.AccessToken != res.AccessToken {
		t.Fatalf("expected rotated refresh token and fresh access token: %+v", rot)
	}
	newRow := f.refresh.rows[f.refresh.byHash["hash:"+rot.RefreshToken]]
	if newRow == nil {
		t.Fatalf("rotated refresh row not stored")
	}
	if f.refresh.rows["rt-1"].RevokedAt == 0 || f.refresh.rows["rt-1"].ReplacedByID != newRow.ID {
		t.Fatalf("old token not marked rotated: %+v (new row %s)", f.refresh.rows["rt-1"], newRow.ID)
	}

	// Replaying the rotated token invalidates the whole session family.
	_, err = f.svc.Refresh(ctx, res.RefreshToken, testMeta)
	wantAppError(t, err, errs.CodeRefreshTokenInvalid, http.StatusUnauthorized)
	if f.refresh.revokeAll != 1 {
		t.Fatalf("expected RevokeAllForSubject on replay, got %d", f.refresh.revokeAll)
	}
	if f.refresh.rows[newRow.ID].RevokedAt == 0 {
		t.Fatalf("new token should be revoked after family revocation")
	}
	// The new token is now invalid too.
	_, err = f.svc.Refresh(ctx, rot.RefreshToken, testMeta)
	wantAppError(t, err, errs.CodeRefreshTokenInvalid, http.StatusUnauthorized)
}

func TestCustomerRefreshRejectsStaffTokenAndExpiredToken(t *testing.T) {
	f := newCustomerFixture(t)
	ctx := context.Background()
	_ = f.refresh.Create(ctx, &domain.RefreshToken{
		SubjectType: string(actor.TypeStaff), SubjectID: "staff-1", TokenHash: "hash:staff-raw",
		ExpiresAt: f.now.UnixMilli() + 1000,
	})
	_, err := f.svc.Refresh(ctx, "staff-raw", testMeta)
	wantAppError(t, err, errs.CodeRefreshTokenInvalid, http.StatusUnauthorized)

	_ = f.refresh.Create(ctx, &domain.RefreshToken{
		SubjectType: string(actor.TypeCustomer), SubjectID: f.userID, TokenHash: "hash:expired-raw",
		ExpiresAt: f.now.UnixMilli() - 1,
	})
	_, err = f.svc.Refresh(ctx, "expired-raw", testMeta)
	wantAppError(t, err, errs.CodeRefreshTokenInvalid, http.StatusUnauthorized)

	_, err = f.svc.Refresh(ctx, "   ", testMeta)
	wantAppError(t, err, errs.CodeRefreshTokenInvalid, http.StatusUnauthorized)
}

func TestCustomerMeProfile(t *testing.T) {
	f := newCustomerFixture(t)
	ctx := context.Background()
	principal := httptransport.Principal{UserID: f.userID, ActorType: actor.TypeCustomer, RoleCode: domain.RoleCustomer, Channel: "app"}

	// No customer record: falls back to email local part as display name.
	dto, err := f.svc.Me(ctx, principal)
	if err != nil {
		t.Fatalf("Me failed: %v", err)
	}
	if dto.ID != f.userID || dto.Name != "chen.xiaoyan" || dto.AvatarText != "c" ||
		dto.PhoneMasked != "138****8000" || dto.EmailMasked != "ch***@example.com" ||
		dto.RelationLabel != "家属" || dto.CountyID != "" || dto.CityLine != "" {
		t.Fatalf("unexpected fallback profile: %+v", dto)
	}

	f.users.profile[f.userID] = &domain.CustomerProfile{
		UserID: f.userID, Name: "陈晓梅", Email: "chen.xiaoyan@example.com",
		CountyID: "01COUNTY000000000000000001", CountyName: "示范县",
	}
	dto, err = f.svc.Me(ctx, principal)
	if err != nil {
		t.Fatalf("Me with profile failed: %v", err)
	}
	if dto.Name != "陈晓梅" || dto.AvatarText != "陈" || dto.CountyID != "01COUNTY000000000000000001" || dto.CountyName != "示范县" {
		t.Fatalf("unexpected profile: %+v", dto)
	}

	// Suspended account: /app/me rejects with 40100.
	f.users.users[f.userID].Status = domain.CustomerSuspended
	_, err = f.svc.Me(ctx, principal)
	wantAppError(t, err, errs.CodeUnauthorized, http.StatusUnauthorized)
}

func TestCustomerPhoneNormalizeAndValidate(t *testing.T) {
	cases := map[string]string{
		" 138 0013 8000 ":   "13800138000",
		"+86 138-0013-8000": "13800138000",
		"8613800138000":     "13800138000",
	}
	for in, want := range cases {
		if got := domain.NormalizePhone(in); got != want {
			t.Fatalf("NormalizePhone(%q) = %q, want %q", in, got, want)
		}
		if !domain.ValidCustomerPhone(want) {
			t.Fatalf("expected %q to be valid", want)
		}
	}
	for _, bad := range []string{"", "12800138000", "1380013800", "138001380001", "abcdefghijk"} {
		if domain.ValidCustomerPhone(domain.NormalizePhone(bad)) {
			t.Fatalf("expected %q to be invalid", bad)
		}
	}
}

func TestCustomerSendSmsCode(t *testing.T) {
	f := newCustomerFixture(t)
	ctx := context.Background()
	_, err := f.svc.SendSmsCode(ctx, CustomerSendSmsInput{Phone: "12345"})
	wantAppError(t, err, errs.CodeValidation, http.StatusUnprocessableEntity)
	if f.sms.sends != 0 {
		t.Fatalf("invalid phone should not send sms")
	}
	res, err := f.svc.SendSmsCode(ctx, CustomerSendSmsInput{Phone: "+86 138-0013-8000"})
	if err != nil {
		t.Fatalf("send sms failed: %v", err)
	}
	if !res.Sent || res.RetryAfterSeconds != 60 || res.DevCode != "" {
		t.Fatalf("unexpected sms result: %+v", res)
	}
	f.sms.devEcho = true
	res, err = f.svc.SendSmsCode(ctx, CustomerSendSmsInput{Phone: "13800138000"})
	if err != nil || res.DevCode != "654321" {
		t.Fatalf("expected dev code echo, got %+v err=%v", res, err)
	}
}

func TestCustomerSmsVerifyAutoRegistersAccount(t *testing.T) {
	f := newCustomerFixture(t)
	ctx := context.Background()
	phone := "13900139000"
	if _, err := f.svc.SendSmsCode(ctx, CustomerSendSmsInput{Phone: phone}); err != nil {
		t.Fatalf("send failed: %v", err)
	}
	_, err := f.svc.VerifySmsCode(ctx, CustomerSmsVerifyInput{Phone: phone, Code: "000000"}, testMeta)
	wantAppError(t, err, errs.CodeSMSCodeInvalid, http.StatusBadRequest)

	// The wrong code above must not consume the stored code.
	res, err := f.svc.VerifySmsCode(ctx, CustomerSmsVerifyInput{Phone: phone, Code: "654321"}, testMeta)
	if err != nil {
		t.Fatalf("verify failed: %v", err)
	}
	u, _ := f.users.FindByPhoneHash(ctx, "hash:"+phone)
	if u == nil || u.PhoneEnc != "enc:"+phone || u.Status != domain.CustomerActive || u.LastLoginAt != f.now.UnixMilli() {
		t.Fatalf("expected auto-registered user, got %+v", u)
	}
	if res.AccessToken != "access-"+u.ID || res.RefreshToken == "" {
		t.Fatalf("unexpected session: %+v", res)
	}
	if len(f.roles.ensured) != 1 || f.roles.ensured[0] != u.ID+":"+domain.RoleCustomer {
		t.Fatalf("expected role binding, got %v", f.roles.ensured)
	}
	if len(f.logs.logs) != 1 || !f.logs.logs[0].Success || f.logs.logs[0].SubjectID != u.ID {
		t.Fatalf("unexpected login logs: %+v", f.logs.logs)
	}
}

func TestCustomerPasswordLoginByPhone(t *testing.T) {
	f := newCustomerFixture(t)
	ctx := context.Background()
	_, err := f.svc.PasswordLogin(ctx, CustomerPasswordLoginInput{Phone: "13800138000", Password: "wrong"}, testMeta)
	wantAppError(t, err, errs.CodeInvalidCredentials, http.StatusUnauthorized)
	res, err := f.svc.PasswordLogin(ctx, CustomerPasswordLoginInput{Phone: "+86 138 0013 8000", Password: "Guard1234"}, testMeta)
	if err != nil {
		t.Fatalf("phone login failed: %v", err)
	}
	if res.AccessToken != "access-"+f.userID {
		t.Fatalf("unexpected session: %+v", res)
	}
}

func TestCustomerPasswordReset(t *testing.T) {
	f := newCustomerFixture(t)
	ctx := context.Background()
	// Seed an existing session to verify reset revokes all customer refresh tokens.
	_ = f.refresh.Create(ctx, &domain.RefreshToken{SubjectType: string(actor.TypeCustomer), SubjectID: f.userID, TokenHash: "hash:existing", ExpiresAt: f.now.UnixMilli() + 1000})
	if _, err := f.svc.SendSmsCode(ctx, CustomerSendSmsInput{Phone: "13800138000"}); err != nil {
		t.Fatalf("send failed: %v", err)
	}
	_, err := f.svc.ResetPassword(ctx, CustomerPasswordResetInput{Phone: "13800138000", Code: "654321", NewPassword: "short"})
	wantAppError(t, err, errs.CodePasswordPolicy, http.StatusUnprocessableEntity)
	// Code still valid after policy rejection.
	_, err = f.svc.ResetPassword(ctx, CustomerPasswordResetInput{Phone: "13800138000", Code: "654321", NewPassword: "NewPass1234"})
	if err != nil {
		t.Fatalf("reset failed: %v", err)
	}
	u := f.users.users[f.userID]
	if u.PasswordHash != "pw:NewPass1234" || u.FailedAttempts != 0 || u.LockedUntil != 0 {
		t.Fatalf("password not reset: %+v", u)
	}
	if f.refresh.revokeAll != 1 {
		t.Fatalf("expected refresh tokens revoked, got %d", f.refresh.revokeAll)
	}
	if f.refresh.rows[f.refresh.byHash["hash:existing"]].RevokedAt == 0 {
		t.Fatalf("existing refresh token should be revoked")
	}
	// Code is single-use.
	_, err = f.svc.ResetPassword(ctx, CustomerPasswordResetInput{Phone: "13800138000", Code: "654321", NewPassword: "Another1234"})
	wantAppError(t, err, errs.CodeSMSCodeInvalid, http.StatusBadRequest)
	// New password works for login.
	if _, err := f.svc.PasswordLogin(ctx, CustomerPasswordLoginInput{Phone: "13800138000", Password: "NewPass1234"}, testMeta); err != nil {
		t.Fatalf("login with new password failed: %v", err)
	}
}
