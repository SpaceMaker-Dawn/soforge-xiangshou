package application

import (
	"context"
	"errors"
	"strings"
	"testing"

	"guard-care/internal/shared/kernel/actor"
	"guard-care/internal/shared/kernel/errs"
	httptransport "guard-care/internal/shared/transport/http"
)

// closeRepo is an incidents double that enforces the same conditional gate as Repo.CloseIncident
// (UPDATE ... WHERE status = 'INVESTIGATING'), so the service ordering is what the test observes.
type closeRepo struct {
	status     string
	closedBy   string
	closeCalls int
	reopenRun  int
	// raceMode 复现真实并发：两个 worker 先各自读到 INVESTIGATING 快照，再同时打条件 UPDATE。
	// 没有这个模式时，服务层的读前校验会先把第二笔挡掉，「先落钱还是先过闸」的顺序差异就测不出来
	// （把 ReleaseForIncident 挪回 Close 之前，用例仍然全绿）。
	raceMode bool
	// PRE-49: 结案闸门现在要区分两种 frozen_cents = 0，所以账本状态与冻结额都得由用例决定。
	// 默认值沿用既有用例的形态：冻结 9000、账本状态为空（无行时 incident_admin_repo.go 的
	// COALESCE(e.status, '') 也返回空串）。
	earningStatus string
	frozenCents   int64
}

func newCloseRepo() *closeRepo { return &closeRepo{status: "INVESTIGATING", frozenCents: 9000} }

func (r *closeRepo) List(context.Context, IncidentAdminFilter) ([]AdminIncidentItem, string, bool, error) {
	panic("unused")
}

func (r *closeRepo) Get(context.Context, string) (*AdminIncidentDetail, error) {
	seen := r.status
	if r.raceMode {
		seen = "INVESTIGATING" // 并发对手手里那份过期快照
	}
	return &AdminIncidentDetail{
		AdminIncidentItem: AdminIncidentItem{
			ID: "inc-1", OrderID: "order-1", CountyID: "county-A", Status: seen, FrozenCents: r.frozenCents,
		},
		EarningStatus: r.earningStatus,
	}, nil
}

func (r *closeRepo) StartInvestigate(context.Context, string, int64) (bool, error) { panic("unused") }

func (r *closeRepo) Close(_ context.Context, id, closedBy, _, _ string, _ int64, _ int64) (bool, error) {
	r.closeCalls++
	if id != "inc-1" || r.status != "INVESTIGATING" {
		return false, nil
	}
	r.status = "CLOSED"
	r.closedBy = closedBy
	return true, nil
}

func (r *closeRepo) Reopen(_ context.Context, id, closedBy string, _ int64) (bool, error) {
	if id != "inc-1" || r.status != "CLOSED" || r.closedBy != closedBy {
		return false, nil
	}
	r.status = "INVESTIGATING"
	r.closedBy = ""
	r.reopenRun++
	return true, nil
}

// closeAudit counts the INCIDENT_CLOSE rows the service writes.
type closeAudit struct{ actions []string }

func (a *closeAudit) Record(_ context.Context, e AuditEntry) error {
	a.actions = append(a.actions, e.Action)
	return nil
}

type releaserStub struct {
	calls  int
	amount int64
	err    error
}

func (s *releaserStub) ReleaseForIncident(_ context.Context, _, _ string, deduct int64, _ string) error {
	if s.err != nil {
		return s.err
	}
	s.calls++
	s.amount += deduct
	return nil
}

func closeAdminPrincipal(role, countyID string) httptransport.Principal {
	return httptransport.Principal{
		ActorType: actor.TypeStaff, UserID: "01STAFF", Name: "运营甲", RoleCode: role, CountyID: countyID,
	}
}

func closeInput() IncidentCloseInput {
	return IncidentCloseInput{Resolution: "核实为服务未完成", Result: "DEDUCT", DeductCents: 4000, Reason: "少服务 4 小时"}
}

// Review M6: two operators close the same investigating ticket. Only the one that wins the conditional
// gate may move money; before the fix ReleaseForIncident ran first, so both deductions landed and only
// afterwards did the loser see 工单状态已变化.
func TestIncidentCloseReleasesEarningOnlyForTheWinner(t *testing.T) {
	repo := newCloseRepo()
	repo.raceMode = true // 两笔都带着过期快照进来，只有条件 UPDATE 能分出胜负
	audit := &closeAudit{}
	rel := &releaserStub{}
	svc := NewAdminIncidentService(repo, audit, rel)

	if _, err := svc.Close(context.Background(), closeAdminPrincipal("platform_admin", ""), "inc-1", closeInput(), RequestMeta{}); err != nil {
		t.Fatalf("first close: %v", err)
	}
	second, err := svc.Close(context.Background(), closeAdminPrincipal("platform_admin", ""), "inc-1", closeInput(), RequestMeta{})
	ae, ok := errs.As(err)
	if !ok || ae.Code != errs.CodeIncidentStateInvalid {
		t.Fatalf("second concurrent close must be refused with 47001, got %v (%+v)", err, second)
	}
	if rel.calls != 1 {
		t.Fatalf("the earning may be released once per adjudication, releases=%d amount=%d", rel.calls, rel.amount)
	}
	if repo.closeCalls != 2 {
		t.Fatalf("the second close must reach the conditional gate (otherwise the stale read, not the ordering, is what refused it), closeCalls=%d", repo.closeCalls)
	}
	if rel.amount != 4000 {
		t.Fatalf("double deduction reached the ledger: %d cents", rel.amount)
	}
	if repo.status != "CLOSED" {
		t.Fatalf("winner's verdict must stand, status=%s", repo.status)
	}
	if len(audit.actions) != 1 {
		t.Fatalf("only the winner may write INCIDENT_CLOSE, actions=%v", audit.actions)
	}
}

// Review M6: when the release fails the verdict must not stand either (裁决与落款同成同败).
func TestIncidentCloseRevertsVerdictWhenReleaseFails(t *testing.T) {
	repo := newCloseRepo()
	audit := &closeAudit{}
	rel := &releaserStub{err: errors.New("settlement unavailable")}
	svc := NewAdminIncidentService(repo, audit, rel)

	if _, err := svc.Close(context.Background(), closeAdminPrincipal("platform_admin", ""), "inc-1", closeInput(), RequestMeta{}); err == nil {
		t.Fatal("a failed release must surface as an error")
	}
	if repo.status != "INVESTIGATING" {
		t.Fatalf("failed release must roll the ticket back to INVESTIGATING, status=%s", repo.status)
	}
	if repo.reopenRun != 1 {
		t.Fatalf("Reopen must run exactly once, got %d", repo.reopenRun)
	}
	if rel.calls != 0 {
		t.Fatalf("no successful release expected, got %d", rel.calls)
	}
	if len(audit.actions) != 0 {
		t.Fatalf("a reverted close must not write INCIDENT_CLOSE, actions=%v", audit.actions)
	}
}

// settledRepo is an investigating ticket whose order has nothing to deduct: the 建单 froze 0 cents
// because the earning row is already SETTLED (a batch paid it, or an earlier 扣减 exhausted it).
func settledRepo() *closeRepo {
	repo := newCloseRepo()
	repo.frozenCents = 0
	repo.earningStatus = "SETTLED"
	return repo
}

// PRE-49 (2026-12-27 裁决「建单放行 + 扣减改指退款」). FreezeEarning only matches ACCRUED/FROZEN rows, so
// reporting an order whose earning is already SETTLED freezes 0 cents and the close gate then refuses
// every positive deduction. That refusal is correct — Repo.UnfreezeOrDeduct no-ops on a SETTLED row, so a
// registered deduction would silently move no money — but it used to be worded exactly like the other
// zero-frozen shape (账本里没有这一单的应得行), which left 运营 to close the ticket 无责. The lock keeps
// the refusal and its code, and demands that the message name where the money can still be recovered.
func TestIncidentCloseOnSettledEarningPointsToRefund(t *testing.T) {
	repo := settledRepo()
	audit := &closeAudit{}
	rel := &releaserStub{}
	svc := NewAdminIncidentService(repo, audit, rel)

	detail, err := svc.Close(context.Background(), closeAdminPrincipal("platform_admin", ""), "inc-1", closeInput(), RequestMeta{})
	ae, ok := errs.As(err)
	if !ok {
		t.Fatalf("a deduction on a settled earning must stay refused, got %v (%+v)", err, detail)
	}
	if ae.Code != errs.CodeValidation {
		t.Fatalf("PRE-49 must reuse the existing 42200 refusal, got code %d", ae.Code)
	}
	for _, want := range []string{"SETTLED", "退款", "线下追偿"} {
		if !strings.Contains(ae.Message, want) {
			t.Fatalf("the refusal must point the operator at 退款/线下追偿, missing %q in %q", want, ae.Message)
		}
	}
	if rel.calls != 0 || repo.closeCalls != 0 || len(audit.actions) != 0 {
		t.Fatalf("a refused adjudication may not move money or write anything: releases=%d closes=%d audit=%v", rel.calls, repo.closeCalls, audit.actions)
	}
	if repo.status != "INVESTIGATING" {
		t.Fatalf("the ticket stays open for another verdict, status=%s", repo.status)
	}
}

// PRE-49 locks the other half of the same sentence: 无账本行 must keep behaving exactly as before —
// generic amount refusal for a deduction, and UNFREEZE still closes the ticket. The 建单 side of this is
// locked by TestIncidentReportWithoutLedgerRowStillOpensTicket; nothing in PRE-49 may turn either of them
// into a refusal, because the ruling was 建单放行.
func TestIncidentCloseWithoutLedgerRowIsUnchanged(t *testing.T) {
	repo := newCloseRepo()
	repo.frozenCents = 0
	repo.earningStatus = "" // incident_admin_repo.go reads COALESCE(e.status, '') when no earning row exists
	audit := &closeAudit{}
	rel := &releaserStub{}
	svc := NewAdminIncidentService(repo, audit, rel)

	_, err := svc.Close(context.Background(), closeAdminPrincipal("platform_admin", ""), "inc-1", closeInput(), RequestMeta{})
	ae, ok := errs.As(err)
	if !ok {
		t.Fatalf("a deduction with nothing frozen must stay refused, got %v", err)
	}
	if ae.Code != errs.CodeValidation || ae.Message != "扣减金额必须大于 0 且不超过冻结金额" {
		t.Fatalf("the no-ledger-row case keeps the pre-PRE-49 wording, got %d/%q", ae.Code, ae.Message)
	}

	unfreeze := IncidentCloseInput{Resolution: "核实为无责", Result: "UNFREEZE", Reason: "无需扣减"}
	if _, err := svc.Close(context.Background(), closeAdminPrincipal("platform_admin", ""), "inc-1", unfreeze, RequestMeta{}); err != nil {
		t.Fatalf("an incident on an order without a ledger row still closes 无责: %v", err)
	}
	if repo.status != "CLOSED" || rel.calls != 1 || rel.amount != 0 {
		t.Fatalf("UNFREEZE must go through untouched, status=%s releases=%d amount=%d", repo.status, rel.calls, rel.amount)
	}
}

// Boundary of the same discriminator: an earning that was settled while this ticket still holds a frozen
// amount is an ordinary out-of-range figure, not a 已结清 case. Without the frozenCents guard the new
// wording would swallow every deduction that merely overshoots.
func TestIncidentCloseKeepsTheAmountRefusalWhenSomethingWasFrozen(t *testing.T) {
	repo := newCloseRepo()
	repo.earningStatus = "SETTLED" // 冻结 9000 仍在，扣 12000 是越界，不是「无可扣减」
	audit := &closeAudit{}
	rel := &releaserStub{}
	svc := NewAdminIncidentService(repo, audit, rel)

	in := IncidentCloseInput{Resolution: "少服务", Result: "DEDUCT", DeductCents: 12000, Reason: "超出冻结额"}
	_, err := svc.Close(context.Background(), closeAdminPrincipal("platform_admin", ""), "inc-1", in, RequestMeta{})
	ae, ok := errs.As(err)
	if !ok {
		t.Fatalf("an overshooting deduction must be refused, got %v", err)
	}
	if strings.Contains(ae.Message, "退款") || ae.Message != "扣减金额必须大于 0 且不超过冻结金额" {
		t.Fatalf("only the zero-frozen settled case may be redirected to 退款, got %q", ae.Message)
	}
	if rel.calls != 0 || repo.closeCalls != 0 {
		t.Fatalf("a refused close may not move money, releases=%d closes=%d", rel.calls, repo.closeCalls)
	}
}
