package application

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"guard-care/internal/shared/kernel/actor"
	"guard-care/internal/shared/kernel/errs"
	httptransport "guard-care/internal/shared/transport/http"
)

// adminCgStore is one row set shared by the admin port and the接单端 CredentialRepo port, so a test can
// prove the console review really lands on the rows the caregiver reads back (PRE-20 跨端口径).
type adminCgStore struct {
	mu sync.Mutex

	caregiver     *AdminCaregiverRecord
	records       []AdminCredentialRecord
	nextSeq       int
	duplicateFile bool

	applies  int
	inserts  int
	between  chan struct{} // parked inside FindCredential
	arrived  chan struct{}
	release  chan struct{}
}

func newAdminCgStore() *adminCgStore {
	return &adminCgStore{caregiver: &AdminCaregiverRecord{
		ID: "01CG", Name: "李守护", CountyID: "cnt-1", Status: "ACTIVE", Rating: 480,
		CompletedOrders: 12, PhoneEnc: "enc:13800001234", CreatedAt: 1700000000000,
		AccountStatus: "ACTIVE", LastLoginAt: 1798000000000,
	}}
}

// nextID mints a sortable fake id (insertion order is what the ordering assertion checks against).
func (f *adminCgStore) nextID() string {
	f.nextSeq++
	return fmt.Sprintf("cred-%02d", f.nextSeq)
}

func (f *adminCgStore) Caregiver(context.Context, string) (*AdminCaregiverRecord, error) {
	if f.caregiver == nil {
		return nil, nil
	}
	cp := *f.caregiver
	return &cp, nil
}

func (f *adminCgStore) CredentialRecords(_ context.Context, caregiverID string) ([]AdminCredentialRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	rows := append([]AdminCredentialRecord(nil), f.records...)
	// The real repo orders created_at DESC, id DESC; the fake must too, or a test that relies on
	// "newest first" would pass on insertion order by accident.
	for i := 1; i < len(rows); i++ {
		for j := i; j > 0; j-- {
			a, b := rows[j], rows[j-1]
			if a.CreatedAt < b.CreatedAt || (a.CreatedAt == b.CreatedAt && a.ID < b.ID) {
				break
			}
			rows[j], rows[j-1] = rows[j-1], rows[j]
		}
	}
	return rows, nil
}

func (f *adminCgStore) FindCredential(_ context.Context, caregiverID, credentialID string) (*AdminCredentialRecord, error) {
	f.mu.Lock()
	var found *AdminCredentialRecord
	for i := range f.records {
		if f.records[i].ID == credentialID {
			cp := f.records[i]
			found = &cp
			break
		}
	}
	f.mu.Unlock()

	if f.between != nil {
		select {
		case f.arrived <- struct{}{}:
		default:
		}
		<-f.release
	}
	_ = caregiverID
	return found, nil
}

func (f *adminCgStore) InsertCredential(_ context.Context, caregiverID string, row *AdminCredentialRecord) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.inserts++
	if f.duplicateFile && row.FileID != "" {
		for _, r := range f.records {
			if r.FileID == row.FileID {
				return ErrCredentialFileTaken
			}
		}
	}
	cp := *row
	f.records = append(f.records, cp)
	_ = caregiverID
	return nil
}

// ApplyVerify replicates the guard of the real statement (AND verified = FALSE): the first writer to
// reach it wins, every later one affects 0 rows.
func (f *adminCgStore) ApplyVerify(_ context.Context, caregiverID, credentialID string, u VerifyStamp) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.applies++
	for i := range f.records {
		if f.records[i].ID != credentialID {
			continue
		}
		if f.records[i].Verified {
			return false, nil
		}
		f.records[i].Verified = u.Approved
		f.records[i].VerifiedAt = u.Now
		f.records[i].VerifiedBy = u.VerifiedBy
		f.records[i].ExpiresAt = u.ExpiresAt
		f.records[i].UpdatedAt = u.Now
		_ = caregiverID
		return true, nil
	}
	return false, nil
}

// The same store answers the self-view port, so the cross-end test needs no second fixture.
func (f *adminCgStore) ListByCaregiver(ctx context.Context, caregiverID string) ([]CredentialRow, error) {
	rows, err := f.CredentialRecords(ctx, caregiverID)
	if err != nil {
		return nil, err
	}
	out := make([]CredentialRow, 0, len(rows))
	for _, r := range rows {
		out = append(out, CredentialRow{
			ID: r.ID, Type: r.Type, Issuer: r.Issuer, Level: r.Level, Note: r.Note, FileID: r.FileID,
			Verified: r.Verified, VerifiedAt: r.VerifiedAt, ExpiresAt: r.ExpiresAt,
			CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
		})
	}
	return out, nil
}

func (f *adminCgStore) FindByFile(_ context.Context, caregiverID, fileID string) (*CredentialRow, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, r := range f.records {
		if r.FileID != "" && r.FileID == fileID {
			return &CredentialRow{ID: r.ID, Type: r.Type, FileID: r.FileID, Verified: r.Verified}, nil
		}
	}
	_ = caregiverID
	return nil, nil
}

func (f *adminCgStore) Insert(ctx context.Context, caregiverID string, row *CredentialRow) error {
	return f.InsertCredential(ctx, caregiverID, &AdminCredentialRecord{
		ID: row.ID, Type: row.Type, Note: row.Note, FileID: row.FileID,
		Verified: row.Verified, VerifiedAt: row.VerifiedAt, ExpiresAt: row.ExpiresAt,
		CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	})
}

type adminCipherFake struct{ encrypts, decrypts int }

func (a *adminCipherFake) Encrypt(plain string) (string, error) { a.encrypts++; return "enc:" + plain, nil }
func (a *adminCipherFake) Decrypt(enc string) (string, error) {
	a.decrypts++
	if !strings.HasPrefix(enc, "enc:") {
		return "", fmt.Errorf("ciphertext not produced by this key: %q", enc)
	}
	return strings.TrimPrefix(enc, "enc:"), nil
}
func (a *adminCipherFake) MaskPhone(phone string) string {
	if len(phone) < 7 {
		return phone
	}
	return phone[:3] + "****" + phone[len(phone)-4:]
}

type adminAuditFake struct {
	mu      sync.Mutex
	entries []AuditEntry
}

func (a *adminAuditFake) Record(_ context.Context, e AuditEntry) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.entries = append(a.entries, e)
	return nil
}

func (a *adminAuditFake) snapshot() []AuditEntry {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]AuditEntry(nil), a.entries...)
}

func (a *adminAuditFake) byAction(action string) []AuditEntry {
	out := make([]AuditEntry, 0, 1)
	for _, e := range a.snapshot() {
		if e.Action == action {
			out = append(out, e)
		}
	}
	return out
}

func adminStaff(id, name, role, countyID string) httptransport.Principal {
	return httptransport.Principal{
		UserID: id, ActorType: actor.TypeStaff, Name: name, RoleCode: role, CountyID: countyID, Channel: "admin",
	}
}

// newAdminCgFixture wires the service at a fixed clock: 2026-12-26 12:00 CST.
func newAdminCgFixture(t *testing.T) (*AdminCaregiverService, *adminCgStore, *adminAuditFake, *adminCipherFake) {
	t.Helper()
	store := newAdminCgStore()
	audit := &adminAuditFake{}
	cipher := &adminCipherFake{}
	svc := NewAdminCaregiverService(store, audit, cipher)
	svc.now = func() int64 { return time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC).UnixMilli() }
	return svc, store, audit, cipher
}

func wantAdminCode(t *testing.T, err error, code int) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected code %d, got nil", code)
	}
	ae, ok := errs.As(err)
	if !ok {
		t.Fatalf("expected *errs.AppError, got %T %v", err, err)
	}
	if ae.Code != code {
		t.Fatalf("want code %d, got %d (%v)", code, ae.Code, err)
	}
}

func futureMs(svc *AdminCaregiverService) int64 { return svc.now() + 90*24*60*60*1000 }

func TestAdminRegisterCredentialLandsPendingReview(t *testing.T) {
	svc, store, audit, cipher := newAdminCgFixture(t)
	item, err := svc.RegisterCredential(context.Background(),
		adminStaff("01STAFF", "王县站", "county_manager", "cnt-1"), "01CG",
		AdminCredentialInput{
			Type: "health_cert", Number: "HC2026123456", Issuer: "县卫健委", Level: "  ",
			FileID: "file-1", Note: "后台补录", ExpiresAt: futureMs(svc),
		}, RequestMeta{IP: "10.0.0.9", RequestID: "req-cg-1"})
	if err != nil {
		t.Fatalf("register failed: %v", err)
	}
	if item.Status != credStatusPending || item.Verified || item.VerifiedAt != 0 || item.VerifiedBy != "" {
		t.Fatalf("a后台登记 must land as PENDING_REVIEW with no reviewer: %+v", item)
	}
	if item.Type != "HEALTH_CERT" {
		t.Fatalf("type must be upper-cased to the stored enum: %+v", item)
	}
	if item.NumberMasked != "****3456" {
		t.Fatalf("number must surface masked only, got %q", item.NumberMasked)
	}
	if cipher.encrypts != 1 {
		t.Fatalf("the number must be encrypted before it is stored, encrypts=%d", cipher.encrypts)
	}
	if len(store.records) != 1 || store.records[0].NumberEnc != "enc:HC2026123456" {
		t.Fatalf("stored row must carry ciphertext, got %+v", store.records)
	}
	raw, err := json.Marshal(item)
	if err != nil {
		t.Fatalf("marshal item: %v", err)
	}
	if strings.Contains(string(raw), "HC2026123456") {
		t.Fatalf("the plaintext credential number must never leave the service: %s", raw)
	}

	entries := audit.byAction(auditCredentialRegister)
	if len(entries) != 1 {
		t.Fatalf("one登记 must stamp one audit, got %d: %+v", len(entries), audit.snapshot())
	}
	e := entries[0]
	if e.Actor.Type != actor.TypeStaff || e.Actor.ID != "01STAFF" || e.Actor.Channel != "admin" {
		t.Fatalf("audit actor must be the staff session principal: %+v", e.Actor)
	}
	if e.Resource != "caregiver_credential" || e.ResourceID != item.ID || e.CountyID != "cnt-1" {
		t.Fatalf("audit resource mismatch: %+v", e)
	}
	keys := make([]string, 0, len(e.Detail))
	for k := range e.Detail {
		keys = append(keys, k)
	}
	if strings.Join(sortedCopy(keys), ",") != "caregiverId,expiresAt,type" {
		t.Fatalf("detail keys must match §7.4 registration, got %v", keys)
	}
	if e.RequestID != "req-cg-1" || e.IP != "10.0.0.9" {
		t.Fatalf("audit request context mismatch: %+v", e)
	}
}

func TestAdminRegisterCredentialRejections(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name  string
		staff httptransport.Principal
		cgID  string
		in    AdminCredentialInput
		code  int
	}{
		{"unknown type", adminStaff("s1", "王县站", "county_manager", "cnt-1"), "01CG",
			AdminCredentialInput{Type: "DRIVING_LICENSE"}, errs.CodeValidation},
		{"note too long", adminStaff("s1", "王县站", "county_manager", "cnt-1"), "01CG",
			AdminCredentialInput{Type: "HEALTH_CERT", Note: strings.Repeat("注", 501)}, errs.CodeValidation},
		{"issuer too long", adminStaff("s1", "王县站", "county_manager", "cnt-1"), "01CG",
			AdminCredentialInput{Type: "HEALTH_CERT", Issuer: strings.Repeat("机", 129)}, errs.CodeValidation},
		{"number too long", adminStaff("s1", "王县站", "county_manager", "cnt-1"), "01CG",
			AdminCredentialInput{Type: "HEALTH_CERT", Number: strings.Repeat("A", 65)}, errs.CodeValidation},
		{"negative expiry", adminStaff("s1", "王县站", "county_manager", "cnt-1"), "01CG",
			AdminCredentialInput{Type: "HEALTH_CERT", ExpiresAt: -1}, errs.CodeValidation},
		{"foreign county", adminStaff("s1", "王县站", "county_manager", "cnt-1"), "01CG-OTHER",
			AdminCredentialInput{Type: "HEALTH_CERT"}, errs.CodeForbidden},
		{"missing caregiver", adminStaff("s1", "王县站", "county_manager", "cnt-1"), "",
			AdminCredentialInput{Type: "HEALTH_CERT"}, errs.CodeNotFound},
		{"caregiver self-service is refused", cgPrincipal(), "01CG",
			AdminCredentialInput{Type: "HEALTH_CERT"}, errs.CodeForbidden},
		{"customer token is refused", httptransport.Principal{UserID: "cu1", ActorType: actor.TypeCustomer}, "01CG",
			AdminCredentialInput{Type: "HEALTH_CERT"}, errs.CodeForbidden},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, store, audit, _ := newAdminCgFixture(t)
			if tc.cgID == "01CG-OTHER" {
				store.caregiver.CountyID = "cnt-2"
			}
			if tc.cgID == "" {
				store.caregiver = nil
			}
			_, err := svc.RegisterCredential(ctx, tc.staff, tc.cgID, tc.in, RequestMeta{})
			wantAdminCode(t, err, tc.code)
			if store.inserts != 0 {
				t.Fatalf("a rejected登记 must insert nothing, got %d", store.inserts)
			}
			if len(audit.snapshot()) != 0 {
				t.Fatalf("a rejected登记 must not stamp an audit: %+v", audit.snapshot())
			}
		})
	}
}

func TestAdminRegisterDuplicateFileConflicts(t *testing.T) {
	svc, store, audit, _ := newAdminCgFixture(t)
	store.duplicateFile = true
	p := adminStaff("s1", "王县站", "county_manager", "cnt-1")
	adminRegister(t, svc, p, AdminCredentialInput{Type: "HEALTH_CERT", FileID: "file-1"})
	_, err := svc.RegisterCredential(context.Background(), p, "01CG",
		AdminCredentialInput{Type: "TRAINING_PASS", FileID: "file-1"}, RequestMeta{})
	wantAdminCode(t, err, errs.CodeConflict)
	if len(store.records) != 1 {
		t.Fatalf("the duplicate must not add a row, records=%d", len(store.records))
	}
	// Only the accepted登记 is audited; a rejected one leaves no trace.
	if got := len(audit.byAction(auditCredentialRegister)); got != 1 {
		t.Fatalf("want 1 audit entry, got %d", got)
	}
}

func TestAdminVerifyApproveStampsReviewer(t *testing.T) {
	svc, _, audit, _ := newAdminCgFixture(t)
	p := adminStaff("01REVIEWER", "王县站", "county_manager", "cnt-1")
	credID := adminRegister(t, svc, p, AdminCredentialInput{Type: "HEALTH_CERT", Note: "待审"})
	exp := futureMs(svc)
	item, err := svc.VerifyCredential(context.Background(), p, "01CG", credID,
		CredentialVerifyInput{Decision: "approve", ExpiresAt: exp}, RequestMeta{RequestID: "req-v"})
	if err != nil {
		t.Fatalf("approve failed: %v", err)
	}
	if !item.Verified || item.Status != credStatusVerified || item.ExpiresAt != exp {
		t.Fatalf("approve must grant validity: %+v", item)
	}
	if item.VerifiedAt != svc.now() {
		t.Fatalf("verified_at must be the service clock, got %d", item.VerifiedAt)
	}
	// PRE-20 hard rule: verified_by is the session principal, never a client field.
	if item.VerifiedBy != "01REVIEWER" {
		t.Fatalf("verified_by must come from the session, got %q", item.VerifiedBy)
	}
	entries := audit.byAction(auditCredentialVerify)
	if len(entries) != 1 {
		t.Fatalf("one review must stamp one audit, got %d", len(entries))
	}
	keys := make([]string, 0, len(entries[0].Detail))
	for k := range entries[0].Detail {
		keys = append(keys, k)
	}
	if strings.Join(sortedCopy(keys), ",") != "caregiverId,decision,expiresAt,reason,type" {
		t.Fatalf("detail keys must match §7.4 registration, got %v", keys)
	}
	if entries[0].Detail["decision"] != "APPROVE" {
		t.Fatalf("decision must be upper-cased: %+v", entries[0].Detail)
	}
}

func TestAdminVerifyGuardrailCodes(t *testing.T) {
	ctx := context.Background()
	p := adminStaff("01REVIEWER", "王县站", "county_manager", "cnt-1")

	// APPROVE without a future expiry is refused (an immediately expired cert is not a pass).
	svc, store, audit, _ := newAdminCgFixture(t)
	credID := adminRegister(t, svc, p, AdminCredentialInput{Type: "HEALTH_CERT"})
	for _, exp := range []int64{0, svc.now(), svc.now() - 1} {
		wantAdminCode(t, errOf(svc.VerifyCredential(ctx, p, "01CG", credID,
			CredentialVerifyInput{Decision: "APPROVE", ExpiresAt: exp}, RequestMeta{})), errs.CodeValidation)
	}
	if store.applies != 0 {
		t.Fatalf("a refused approve must not touch the row, applies=%d", store.applies)
	}
	// Unknown decision, and REJECT without a reason, are both input errors.
	wantAdminCode(t, errOf(svc.VerifyCredential(ctx, p, "01CG", credID,
		CredentialVerifyInput{Decision: "MAYBE"}, RequestMeta{})), errs.CodeValidation)
	wantAdminCode(t, errOf(svc.VerifyCredential(ctx, p, "01CG", credID,
		CredentialVerifyInput{Decision: "REJECT"}, RequestMeta{})), errs.CodeValidation)
	// A credential id of another caregiver must not be reviewable through this path.
	wantAdminCode(t, errOf(svc.VerifyCredential(ctx, p, "01CG", "no-such-row",
		CredentialVerifyInput{Decision: "REJECT", Reason: "照片模糊"}, RequestMeta{})), errs.CodeNotFound)
	// A caregiver reviewing their own file is refused even before the row is read.
	wantAdminCode(t, errOf(svc.VerifyCredential(ctx, cgPrincipal(), "01CG", credID,
		CredentialVerifyInput{Decision: "APPROVE", ExpiresAt: futureMs(svc)}, RequestMeta{})), errs.CodeForbidden)
	if len(audit.byAction(auditCredentialVerify)) != 0 {
		t.Fatalf("no refused review may stamp an audit: %+v", audit.snapshot())
	}
	if store.applies != 0 {
		t.Fatalf("no refused review may write: applies=%d", store.applies)
	}
}

func TestAdminVerifyRejectKeepsRowUnverified(t *testing.T) {
	svc, _, audit, _ := newAdminCgFixture(t)
	p := adminStaff("01REVIEWER", "王县站", "county_manager", "cnt-1")
	credID := adminRegister(t, svc, p, AdminCredentialInput{Type: "INSURANCE", ExpiresAt: futureMs(svc)})
	item, err := svc.VerifyCredential(context.Background(), p, "01CG", credID,
		CredentialVerifyInput{Decision: "REJECT", Reason: " 证件已过期，请重新上传 "}, RequestMeta{})
	if err != nil {
		t.Fatalf("reject failed: %v", err)
	}
	if item.Verified || item.Status != credStatusPending {
		t.Fatalf("a rejection must leave the row unverified: %+v", item)
	}
	if item.VerifiedAt != svc.now() || item.VerifiedBy != "01REVIEWER" {
		t.Fatalf("a rejection must still record who reviewed it and when: %+v", item)
	}
	// REJECT does not rewrite the expiry the operator entered at登记 time.
	if item.ExpiresAt != futureMs(svc) {
		t.Fatalf("reject must not clear expiresAt, got %d", item.ExpiresAt)
	}
	entries := audit.byAction(auditCredentialVerify)
	if len(entries) != 1 || entries[0].Detail["reason"] != "证件已过期，请重新上传" {
		t.Fatalf("the trimmed reason must reach the audit: %+v", entries)
	}
}

func TestAdminApprovedRowCannotBeReReviewed(t *testing.T) {
	svc, store, audit, _ := newAdminCgFixture(t)
	p := adminStaff("01REVIEWER", "王县站", "county_manager", "cnt-1")
	credID := adminRegister(t, svc, p, AdminCredentialInput{Type: "CARE_AIDE_LEVEL"})
	if _, err := svc.VerifyCredential(context.Background(), p, "01CG", credID,
		CredentialVerifyInput{Decision: "APPROVE", ExpiresAt: futureMs(svc)}, RequestMeta{}); err != nil {
		t.Fatalf("approve failed: %v", err)
	}
	before := store.records[0]
	wantAdminCode(t, errOf(svc.VerifyCredential(context.Background(), p, "01CG", credID,
		CredentialVerifyInput{Decision: "REJECT", Reason: "改主意了"}, RequestMeta{})), errs.CodeConflict)
	if store.records[0] != before {
		t.Fatalf("a re-review must not mutate the approved row: %+v -> %+v", before, store.records[0])
	}
	if got := len(audit.byAction(auditCredentialVerify)); got != 1 {
		t.Fatalf("only the accepted review is audited, got %d", got)
	}
}

// TestAdminConcurrentReviewsHaveOneWinner parks two reviewers after their shared read and releases them
// together. The fake applies "AND verified = FALSE" at statement time, so exactly one writer may claim
// the row — this is the single-winner proof of the conditional update, not a data-race proof
// (go test -race is unavailable on this machine: no gcc/cgo).
func TestAdminConcurrentReviewsHaveOneWinner(t *testing.T) {
	svc, store, audit, _ := newAdminCgFixture(t)
	reviewerA := adminStaff("01REVA", "甲审核", "county_manager", "cnt-1")
	reviewerB := adminStaff("01REVB", "乙审核", "county_manager", "cnt-1")
	credID := adminRegister(t, svc, reviewerA, AdminCredentialInput{Type: "HEALTH_CERT"})
	exp := futureMs(svc)

	store.arrived = make(chan struct{}, 2)
	store.release = make(chan struct{})
	store.between = make(chan struct{})

	var wg sync.WaitGroup
	errsOut := make([]error, 2)
	principals := []httptransport.Principal{reviewerA, reviewerB}
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, err := svc.VerifyCredential(context.Background(), principals[i], "01CG", credID,
				CredentialVerifyInput{Decision: "APPROVE", ExpiresAt: exp}, RequestMeta{})
			errsOut[i] = err
		}(i)
	}
	for i := 0; i < 2; i++ {
		select {
		case <-store.arrived:
		case <-time.After(5 * time.Second):
			close(store.release)
			t.Fatalf("only %d reviewers reached the read window", i)
		}
	}
	close(store.release)
	wg.Wait()

	wins := 0
	for _, err := range errsOut {
		if err == nil {
			wins++
			continue
		}
		wantAdminCode(t, err, errs.CodeConflict)
	}
	if wins != 1 {
		t.Fatalf("exactly one review may win, got %d (errs=%v)", wins, errsOut)
	}
	if store.applies != 2 {
		t.Fatalf("both writes must reach the guard, applies=%d", store.applies)
	}
	if got := len(audit.byAction(auditCredentialVerify)); got != 1 {
		t.Fatalf("only the winner may stamp an audit, got %d", got)
	}
	if !store.records[0].Verified || store.records[0].ExpiresAt != exp {
		t.Fatalf("row state after the race is wrong: %+v", store.records[0])
	}
	// verified_by must name the winner, not the loser of the race.
	if store.records[0].VerifiedBy != "01REVA" && store.records[0].VerifiedBy != "01REVB" {
		t.Fatalf("verified_by must be one of the two reviewers, got %q", store.records[0].VerifiedBy)
	}
	if errsOut[0] == nil && store.records[0].VerifiedBy != reviewerA.UserID {
		t.Fatalf("winner identity mismatch: err[0]=nil but verified_by=%s", store.records[0].VerifiedBy)
	}
	if errsOut[1] == nil && store.records[0].VerifiedBy != reviewerB.UserID {
		t.Fatalf("winner identity mismatch: err[1]=nil but verified_by=%s", store.records[0].VerifiedBy)
	}
}

// TestAdminReviewFlipsCaregiverVisibleStatus is the cross-end half of PRE-20: the console verdict must
// actually change GET /api/v1/caregiver/credentials, which is what the caregiver sees.
func TestAdminReviewFlipsCaregiverVisibleStatus(t *testing.T) {
	ctx := context.Background()
	store := newAdminCgStore()
	audit := &adminAuditFake{}
	cipher := &adminCipherFake{}
	adminSvc := NewAdminCaregiverService(store, audit, cipher)
	stamp := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC).UnixMilli()
	adminSvc.now = func() int64 { return stamp }
	selfSvc := NewCredentialService(store, &fileVerifierFake{file: &CredentialFile{ID: "file-1"}})
	selfSvc.now = func() int64 { return stamp }

	reviewer := adminStaff("01REVIEWER", "王县站", "county_manager", "cnt-1")
	credID := adminRegister(t, adminSvc, reviewer, AdminCredentialInput{Type: "HEALTH_CERT", FileID: "file-1"})

	before, err := selfSvc.List(ctx, cgPrincipal())
	if err != nil {
		t.Fatalf("self list failed: %v", err)
	}
	if len(before) != 1 || before[0].Status != credStatusPending || before[0].StatusLabel != "待审核" || before[0].Valid {
		t.Fatalf("a fresh登记 must read as 待审核 on the接单端: %+v", before)
	}

	if _, err := adminSvc.VerifyCredential(ctx, reviewer, "01CG", credID,
		CredentialVerifyInput{Decision: "APPROVE", ExpiresAt: stamp + 90*24*3600*1000}, RequestMeta{}); err != nil {
		t.Fatalf("approve failed: %v", err)
	}
	after, err := selfSvc.List(ctx, cgPrincipal())
	if err != nil {
		t.Fatalf("self list after review failed: %v", err)
	}
	if len(after) != 1 || after[0].Status != credStatusVerified || !after[0].Valid {
		t.Fatalf("the console verdict must be visible to the caregiver: %+v", after[0])
	}
	if !strings.Contains(after[0].Detail, "县站已核验") || after[0].ExpiresOn == "" {
		t.Fatalf("the verified row must state the validity window: %+v", after[0])
	}

	// The expiry the console wrote is the same field the派单资格 reads (ValidCredentialTypes compares
	// expires_at > now), so a 90-day approval must survive a read at the review instant.
	if after[0].ExpiresOn == "" {
		t.Fatalf("the approval must carry an expiry date for the caregiver: %+v", after[0])
	}
}

func TestAdminProfilePayloadShape(t *testing.T) {
	svc, store, _, cipher := newAdminCgFixture(t)
	p := adminStaff("01REVIEWER", "王县站", "ops_read", "cnt-1")
	for i, typ := range []string{"HEALTH_CERT", "TRAINING_PASS"} {
		if err := adminRegisterErr(svc, p, AdminCredentialInput{Type: typ, Number: fmt.Sprintf("NO-%d-7788", i), FileID: fmt.Sprintf("f-%d", i)}); err != nil {
			t.Fatalf("register %s failed: %v", typ, err)
		}
	}
	profile, err := svc.Detail(context.Background(), p, "01CG")
	if err != nil {
		t.Fatalf("detail failed: %v", err)
	}
	if profile.PhoneMasked != "138****1234" {
		t.Fatalf("phone must be decrypted then masked, got %q", profile.PhoneMasked)
	}
	if profile.Account.Status != "ACTIVE" || profile.Account.LastLoginAt != 1798000000000 {
		t.Fatalf("account summary must come from caregiver_accounts: %+v", profile.Account)
	}
	// skills/trainings/penalties have no table in this batch: they must serialize as [] not null.
	raw, err := json.Marshal(profile)
	if err != nil {
		t.Fatalf("marshal profile: %v", err)
	}
	for _, want := range []string{`"skills":[]`, `"trainings":[]`, `"penalties":[]`, `"credentials":[{`} {
		if !strings.Contains(string(raw), want) {
			t.Fatalf("payload must carry %s, got %s", want, raw)
		}
	}
	if strings.Contains(string(raw), "NO-0") || strings.Contains(string(raw), "13800001234") {
		t.Fatalf("profile must not leak plaintext number/phone: %s", raw)
	}
	// Newest first, matching the repo's ORDER BY created_at DESC, id DESC.
	// ULIDs are minted in order, so the row registered second is the head of created_at DESC, id DESC.
	if len(profile.Credentials) != 2 || profile.Credentials[0].Type != "TRAINING_PASS" || profile.Credentials[1].Type != "HEALTH_CERT" {
		t.Fatalf("credentials must be listed newest first: %+v", profile.Credentials)
	}
	if cipher.decrypts < 3 {
		t.Fatalf("profile must decrypt phone + 2 numbers, got %d", cipher.decrypts)
	}
	// A readable number surfaces as a masked tail only.
	if profile.Credentials[0].NumberMasked != "****7788" {
		t.Fatalf("number must surface as ****+tail, got %q", profile.Credentials[0].NumberMasked)
	}
	// A row the key cannot open (rotated key, hand-inserted data) must not fail the whole profile:
	// records[0] is the oldest row (HEALTH_CERT), which the newest-first list puts last.
	store.records[0].NumberEnc = "not-our-ciphertext"
	again2, err := svc.Detail(context.Background(), p, "01CG")
	if err != nil {
		t.Fatalf("detail with an undecryptable number failed: %v", err)
	}
	if again2.Credentials[1].Type != "HEALTH_CERT" || again2.Credentials[1].NumberMasked != "" {
		t.Fatalf("an unreadable number must be dropped, got %+v", again2.Credentials[1])
	}
	if again2.Credentials[0].NumberMasked != "****7788" {
		t.Fatalf("the readable row must still show its tail, got %q", again2.Credentials[0].NumberMasked)
	}
}

func errOf(_ *AdminCredentialItem, err error) error { return err }

// adminRegister registers one credential and returns its server-minted id.
func adminRegister(t *testing.T, svc *AdminCaregiverService, p httptransport.Principal, in AdminCredentialInput) string {
	t.Helper()
	item, err := svc.RegisterCredential(context.Background(), p, "01CG", in, RequestMeta{})
	if err != nil {
		t.Fatalf("register failed: %v", err)
	}
	return item.ID
}

func adminRegisterErr(svc *AdminCaregiverService, p httptransport.Principal, in AdminCredentialInput) error {
	_, err := svc.RegisterCredential(context.Background(), p, "01CG", in, RequestMeta{})
	return err
}


func sortedCopy(in []string) []string {
	out := append([]string(nil), in...)
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j] < out[j-1]; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}
