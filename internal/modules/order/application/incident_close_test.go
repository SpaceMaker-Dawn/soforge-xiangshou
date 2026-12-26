package application

import (
	"context"
	"errors"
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
}

func newCloseRepo() *closeRepo { return &closeRepo{status: "INVESTIGATING"} }

func (r *closeRepo) List(context.Context, IncidentAdminFilter) ([]AdminIncidentItem, string, bool, error) {
	panic("unused")
}

func (r *closeRepo) Get(context.Context, string) (*AdminIncidentDetail, error) {
	seen := r.status
	if r.raceMode {
		seen = "INVESTIGATING" // 并发对手手里那份过期快照
	}
	return &AdminIncidentDetail{AdminIncidentItem: AdminIncidentItem{
		ID: "inc-1", OrderID: "order-1", CountyID: "county-A", Status: seen, FrozenCents: 9000,
	}}, nil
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
