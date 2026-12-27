package application

// PRE-37 locks (2026-12-27 裁决): the ledger freeze and the incident ticket are one unit of work.
//
// The defect: FreezeForIncident returned an error, the report path only logged it and carried on with
// frozenCents = 0, so the ticket was created "successfully". That is a money bug, not a log-level bug:
// the close gate refuses every deduction above the recorded freeze (`deduct > cur.FrozenCents` in
// incident_admin.go), so a ticket with frozen_cents = 0 can only ever be closed as 无责全额放行 — the
// freeze silently never protected anything, and neither the 委托人 nor 财务 could see it.
//
// Every case below watches the three things the fix has to hold together: what the caller gets back,
// whether an incidents row survived, and whether/with which arguments the ledger was rolled back.
// report() is called directly because Create() only adds the visibility check that other suites cover;
// passing a nil QueryService here is deliberate — the freeze rules must not depend on the read path.

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"guard-care/internal/shared/kernel/actor"
	"guard-care/internal/shared/kernel/errs"
)

// freezeStore is the incidents double. It records the attempted row even when the insert fails, because
// the compensation has to name that row id to the ledger (the insert may have timed out after Postgres
// committed it, so exceptID is what protects the ticket from being reported twice).
type freezeStore struct {
	stored    []IncidentRow
	attempted []IncidentRow
	insertErr error
	open      bool
	openErr   error
	openCalls int
}

func (f *freezeStore) InsertIncident(_ context.Context, row *IncidentRow) error {
	f.attempted = append(f.attempted, *row)
	if f.insertErr != nil {
		return f.insertErr
	}
	f.stored = append(f.stored, *row)
	return nil
}

func (f *freezeStore) HasOtherOpenIncident(context.Context, string, string) (bool, error) {
	f.openCalls++
	return f.open, f.openErr
}

// freezeRelease is one ReleaseForIncident call as the ledger saw it.
type freezeRelease struct {
	orderID, result, incidentID string
	deduct                      int64
}

// freezeLedger is the settlement ledger double: one knob per outcome the report path has to distinguish.
type freezeLedger struct {
	amount     int64
	freezeErr  error
	releaseErr error
	freezes    int
	releases   []freezeRelease
}

func (f *freezeLedger) FreezeForIncident(context.Context, string) (int64, error) {
	f.freezes++
	return f.amount, f.freezeErr
}

func (f *freezeLedger) ReleaseForIncident(_ context.Context, orderID, result string, deduct int64, incidentID string) error {
	f.releases = append(f.releases, freezeRelease{orderID: orderID, result: result, incidentID: incidentID, deduct: deduct})
	return f.releaseErr
}

// freezeAudit records the audit write so "no ticket, no audit trail" is provable.
type freezeAudit struct {
	calls int
	last  AuditEntry
}

func (a *freezeAudit) Record(_ context.Context, e AuditEntry) error {
	a.calls++
	a.last = e
	return nil
}

const (
	freezeOrderTotal = int64(12800) // 暂估 would be 9600; every ledger-amount case below uses a different number
	freezeOrderID    = "order-1"
)

func newFreezeSvc(store *freezeStore, ledger EarningFreezer, audit AuditRecorder) *IncidentService {
	svc := NewIncidentService(nil, store, audit)
	if ledger != nil {
		svc.SetFreezer(ledger)
	}
	return svc
}

func runFreezeReport(svc *IncidentService) (*IncidentTicket, error) {
	return svc.report(context.Background(),
		incidentTarget{OrderID: freezeOrderID, OrderNo: "NB-1", CountyID: "county-A", TotalCents: freezeOrderTotal},
		actor.Actor{Type: actor.TypeCaregiver, ID: "cg-1", Name: "王护工"},
		IncidentInput{Type: "身体不适", Level: "较大", Description: "患者头晕并呕吐不止", Sos: true},
		RequestMeta{RequestID: "req-1"})
}

// TestIncidentReportAbortsWhenFreezeFails is the core PRE-37 lock: the freeze failure becomes the call
// failure, before any row or audit entry exists.
func TestIncidentReportAbortsWhenFreezeFails(t *testing.T) {
	store := &freezeStore{}
	ledger := &freezeLedger{amount: 4200, freezeErr: errors.New("settlement db down")}
	audit := &freezeAudit{}

	ticket, err := runFreezeReport(newFreezeSvc(store, ledger, audit))
	if err == nil {
		t.Fatalf("a failed freeze must fail the report; got ticket %+v", ticket)
	}
	if ticket != nil {
		t.Fatalf("no ticket may be returned alongside the failure: %+v", ticket)
	}
	appErr, ok := errs.As(err)
	if !ok {
		t.Fatalf("the abort must be an AppError the transport can render, got %T: %v", err, err)
	}
	// 冻结失败是服务端依赖故障：复用 50000，客户端动作与通用 500 相同（重试），不新增无人消费的码。
	if appErr.Code != errs.CodeInternal || appErr.HTTPStatus != 500 {
		t.Fatalf("want 50000/500, got code=%d http=%d", appErr.Code, appErr.HTTPStatus)
	}
	// 不得返回含糊文案：既说明失败原因，也说明工单没有落库（否则委托人会以为已经报上去了）。
	if appErr.Message != "结算账本冻结失败，事故工单未提交，请稍后重试" {
		t.Fatalf("unexpected abort message: %q", appErr.Message)
	}
	if ledger.freezes != 1 {
		t.Fatalf("the ledger must be asked to freeze exactly once, got %d", ledger.freezes)
	}
	if len(store.attempted) != 0 || len(store.stored) != 0 {
		t.Fatalf("the abort happens before the ticket is built: attempted=%d stored=%d",
			len(store.attempted), len(store.stored))
	}
	if audit.calls != 0 {
		t.Fatalf("a failed report must leave no ORDER_INCIDENT audit trail, got %d", audit.calls)
	}
	// Nothing was frozen, so nothing may be "compensated": a release here would unfreeze an earning that
	// this request never touched (possibly one another open ticket is holding).
	if len(ledger.releases) != 0 {
		t.Fatalf("no rollback for a freeze that never happened: %+v", ledger.releases)
	}
}

// TestIncidentReportWithoutLedgerRowStillOpensTicket locks the other half of the ruling: a freeze that
// succeeds with amount 0 is NOT a failure. caregiver_earnings has no row while the order is still in
// service (it accrues on completion), and Accrue reads has_open_incident, so it lands FROZEN by itself.
// Treating (0, nil) as an error would block 报障 and SOS during service.
func TestIncidentReportWithoutLedgerRowStillOpensTicket(t *testing.T) {
	store := &freezeStore{}
	ledger := &freezeLedger{amount: 0}
	audit := &freezeAudit{}

	ticket, err := runFreezeReport(newFreezeSvc(store, ledger, audit))
	if err != nil {
		t.Fatalf("an empty ledger must not fail the report: %v", err)
	}
	if len(store.stored) != 1 {
		t.Fatalf("want one stored ticket, got %d", len(store.stored))
	}
	if store.stored[0].FrozenCents != 0 || ticket.FrozenCents != 0 {
		t.Fatalf("the ledger amount (0) must be recorded, not the 暂估: row=%d ticket=%d",
			store.stored[0].FrozenCents, ticket.FrozenCents)
	}
	if store.stored[0].Status != "OPEN" || !store.stored[0].Sos {
		t.Fatalf("ticket shape regressed: status=%q sos=%v", store.stored[0].Status, store.stored[0].Sos)
	}
	if len(ledger.releases) != 0 || store.openCalls != 0 {
		t.Fatalf("a successful report must not touch the compensation path: releases=%d openChecks=%d",
			len(ledger.releases), store.openCalls)
	}
	if audit.calls != 1 {
		t.Fatalf("want one audit entry, got %d", audit.calls)
	}
}

// TestIncidentReportRecordsTheLedgerAmountNotTheEstimate: frozen_cents is the number the close gate
// compares deductions against, so it must be what the ledger actually froze.
func TestIncidentReportRecordsTheLedgerAmountNotTheEstimate(t *testing.T) {
	store := &freezeStore{}
	ledger := &freezeLedger{amount: 3300}

	if _, err := runFreezeReport(newFreezeSvc(store, ledger, &freezeAudit{})); err != nil {
		t.Fatalf("report failed: %v", err)
	}
	if got := incidentFrozenCents(freezeOrderTotal); got != 9600 {
		t.Fatalf("fixture assumes a 暂估 of 9600, helper says %d", got)
	}
	if store.stored[0].FrozenCents != 3300 {
		t.Fatalf("want the ledger amount 3300, got %d (the 暂估 is 9600)", store.stored[0].FrozenCents)
	}
}

// TestIncidentReportRevertsFreezeWhenInsertFails locks the compensation itself: exactly one UNFREEZE of
// its own freeze, and the caller still gets the insert error.
func TestIncidentReportRevertsFreezeWhenInsertFails(t *testing.T) {
	insertErr := errors.New("incidents insert failed")
	store := &freezeStore{insertErr: insertErr}
	ledger := &freezeLedger{amount: 4200}

	ticket, err := runFreezeReport(newFreezeSvc(store, ledger, &freezeAudit{}))
	if !errors.Is(err, insertErr) {
		t.Fatalf("the insert error must reach the caller unchanged, got %v", err)
	}
	if ticket != nil {
		t.Fatalf("no ticket on a failed insert: %+v", ticket)
	}
	if len(ledger.releases) != 1 {
		t.Fatalf("want exactly one unfreeze compensation, got %+v", ledger.releases)
	}
	rel := ledger.releases[0]
	// deduct 0 is what makes the release harmless: UnfreezeOrDeduct skips ledger lines for Amount<=0,
	// so rolling back a freeze writes no 分录.
	if rel.orderID != freezeOrderID || rel.result != "UNFREEZE" || rel.deduct != 0 {
		t.Fatalf("compensation must be a plain unfreeze of the same order, got %+v", rel)
	}
	if len(store.attempted) != 1 || rel.incidentID != store.attempted[0].ID {
		t.Fatalf("the release must name the ticket it is rolling back: releases=%+v attempted=%d",
			ledger.releases, len(store.attempted))
	}
	if store.openCalls != 1 {
		t.Fatalf("the rollback must first check for other open tickets, got %d checks", store.openCalls)
	}
}

// TestIncidentReportKeepsFreezeWhenAnotherTicketIsOpen: the freeze belongs to the order, not to this
// ticket. Releasing it because my insert failed would hand money back while an open ticket still holds
// it — the放款-direction leak PRE-37 is about.
func TestIncidentReportKeepsFreezeWhenAnotherTicketIsOpen(t *testing.T) {
	store := &freezeStore{insertErr: errors.New("incidents insert failed"), open: true}
	ledger := &freezeLedger{amount: 4200}

	if _, err := runFreezeReport(newFreezeSvc(store, ledger, &freezeAudit{})); err == nil {
		t.Fatal("the insert failure must still surface")
	}
	if len(ledger.releases) != 0 {
		t.Fatalf("another open ticket holds this freeze, releases=%+v", ledger.releases)
	}
}

// TestIncidentReportKeepsFreezeWhenOpenCheckFails: when the guard itself errors, the safe side is the
// visible one. A stuck FROZEN earning shows on the 后台应得 list and can be released by hand; a wrongly
// released one is silent.
func TestIncidentReportKeepsFreezeWhenOpenCheckFails(t *testing.T) {
	store := &freezeStore{insertErr: errors.New("incidents insert failed"), openErr: errors.New("read failed")}
	ledger := &freezeLedger{amount: 4200}

	if _, err := runFreezeReport(newFreezeSvc(store, ledger, &freezeAudit{})); err == nil {
		t.Fatal("the insert failure must still surface")
	}
	if store.openCalls != 1 {
		t.Fatalf("want one guard read, got %d", store.openCalls)
	}
	if len(ledger.releases) != 0 {
		t.Fatalf("an unreadable guard must keep the freeze, releases=%+v", ledger.releases)
	}
}

// TestIncidentReportWithoutFreezerKeepsEstimate locks the deployment back-compat the port doc promises:
// with no ledger wired, the 暂估 still fills frozen_cents and the ticket still opens.
func TestIncidentReportWithoutFreezerKeepsEstimate(t *testing.T) {
	store := &freezeStore{}
	audit := &freezeAudit{}

	ticket, err := runFreezeReport(newFreezeSvc(store, nil, audit))
	if err != nil {
		t.Fatalf("report failed: %v", err)
	}
	if want := incidentFrozenCents(freezeOrderTotal); ticket.FrozenCents != want || store.stored[0].FrozenCents != want {
		t.Fatalf("without a freezer the 暂估 must stay: ticket=%d row=%d want=%d",
			ticket.FrozenCents, store.stored[0].FrozenCents, want)
	}
	if store.openCalls != 0 {
		t.Fatalf("there is nothing to compensate without a freezer, openChecks=%d", store.openCalls)
	}
}

// TestIncidentReportReturnsInsertErrorWhenCompensationFails: the compensation is best-effort. A failed
// unfreeze is logged for the operator; it must not replace the real cause or turn the call into a success.
func TestIncidentReportReturnsInsertErrorWhenCompensationFails(t *testing.T) {
	insertErr := errors.New("incidents insert failed")
	store := &freezeStore{insertErr: insertErr}
	ledger := &freezeLedger{amount: 4200, releaseErr: errors.New("unfreeze failed")}

	_, err := runFreezeReport(newFreezeSvc(store, ledger, &freezeAudit{}))
	if !errors.Is(err, insertErr) {
		t.Fatalf("want the insert error, got %v", err)
	}
	if appErr, ok := errs.As(err); ok {
		t.Fatalf("a plain repo failure must not be dressed up as an AppError: %v", appErr)
	}
	if len(ledger.releases) != 1 {
		t.Fatalf("the compensation is attempted once regardless of its own failure, got %+v", ledger.releases)
	}
}

// TestIncidentReportSourceNeverSwallowsFreezeError is the shape lock on the fix: the defect was a
// specific statement (zero the amount and continue), so the lock is that statement's absence plus the
// presence of both exits. Static because a fake-driven test can be re-written along with the code, and
// the pre-ledger wording this function used to carry is what hid the bug for two review rounds.
func TestIncidentReportSourceNeverSwallowsFreezeError(t *testing.T) {
	raw, err := os.ReadFile("incident_service.go")
	if err != nil {
		t.Fatalf("required file is missing/unreadable: incident_service.go (%v)", err)
	}
	src := strings.ReplaceAll(string(raw), "\r\n", "\n")
	for _, banned := range []string{"frozen = 0", "frozenCents = 0"} {
		if got := strings.Count(src, banned); got != 0 {
			t.Errorf("%q is the PRE-37 swallow-the-error shape, found %d in incident_service.go", banned, got)
		}
	}
	for _, want := range []string{
		`return nil, errs.Internal("结算账本冻结失败`, // freeze failure aborts the report
		"s.compensateFreeze(",   // insert failure rolls the freeze back
		"HasOtherOpenIncident(", // ... only when no other ticket holds it
	} {
		if got := strings.Count(src, want); got != 1 {
			t.Errorf("%q must appear exactly once in incident_service.go, found %d", want, got)
		}
	}
}
