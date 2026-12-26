package application

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"guard-care/internal/shared/kernel/actor"
	"guard-care/internal/shared/kernel/errs"
	"guard-care/internal/shared/kernel/fee"
	"guard-care/internal/shared/kernel/idem"
	httptransport "guard-care/internal/shared/transport/http"
)

// fakeRepo 只实现费率路径会碰到的方法，其余靠内嵌接口留空（被调用即 panic，测试不会走到）。
type fakeRepo struct{ Repo }

type fakeFees struct {
	live    *FeeSetting
	saved   []*FeeSetting
	prevIDs []string
	saveErr error
}

func (f *fakeFees) CurrentFee(context.Context) (*FeeSetting, error) {
	if f.live == nil {
		return nil, nil
	}
	cp := *f.live
	return &cp, nil
}

func (f *fakeFees) SaveFee(_ context.Context, next *FeeSetting, prevID string, _ int64) error {
	if f.saveErr != nil {
		return f.saveErr
	}
	f.saved = append(f.saved, next)
	f.prevIDs = append(f.prevIDs, prevID)
	f.live = next
	return nil
}

type fakeAudit struct{ entries []AuditEntry }

func (a *fakeAudit) Record(_ context.Context, e AuditEntry) error {
	a.entries = append(a.entries, e)
	return nil
}

// memIdem 是 idempotency_keys 的内存实现（shared/kernel/idem 端口）。
type memIdem struct{ m map[string]*idem.Record }

func (m *memIdem) FindIdempotency(_ context.Context, actorType, actorID, route, key string) (*idem.Record, error) {
	rec, ok := m.m[actorType+"|"+actorID+"|"+route+"|"+key]
	if !ok {
		return nil, nil
	}
	cp := *rec
	return &cp, nil
}

func (m *memIdem) InsertIdempotency(_ context.Context, rec *idem.Record) error {
	m.m[rec.ActorType+"|"+rec.ActorID+"|"+rec.Route+"|"+rec.IdemKey] = rec
	return nil
}

func (m *memIdem) UpdateIdempotencyResponse(_ context.Context, id string, status int, body []byte) error {
	for _, rec := range m.m {
		if rec.ID == id {
			rec.ResponseStatus = status
			rec.ResponseBody = append([]byte(nil), body...)
		}
	}
	return nil
}

func (m *memIdem) DeleteIdempotency(_ context.Context, id string) error {
	for k, rec := range m.m {
		if rec.ID == id {
			delete(m.m, k)
		}
	}
	return nil
}

// accrueRepo feeds Accrue: the facts row plus a capture of the inserted earning.
type accrueRepo struct {
	Repo
	facts  *OrderEarningFacts
	insert func(*EarningItem) error
}

func (r accrueRepo) FindEarningByOrder(context.Context, string) (*EarningItem, error) {
	return nil, nil
}

func (r accrueRepo) OrderFacts(context.Context, string) (*OrderEarningFacts, error) {
	return r.facts, nil
}

func (r accrueRepo) InsertEarning(_ context.Context, e *EarningItem) error {
	if r.insert == nil {
		return nil
	}
	return r.insert(e)
}

func staffPrincipal() httptransport.Principal {
	return httptransport.Principal{ActorType: actor.TypeStaff, UserID: "01STAFF", Name: "财务甲", RoleCode: "platform_admin"}
}

func newSvc(fees *fakeFees, audit *fakeAudit) *Service {
	return NewService(fakeRepo{}, audit, fees, &memIdem{m: map[string]*idem.Record{}}, 2000, 7)
}

func TestGetFeeConfigSourceConfigWhenNoRow(t *testing.T) {
	view, err := newSvc(&fakeFees{}, &fakeAudit{}).GetFeeConfig(context.Background(), staffPrincipal())
	if err != nil {
		t.Fatalf("GetFeeConfig: %v", err)
	}
	if view.Source != FeeSourceConfig || view.PlatformFeeBps != 2000 || view.UpdatedAt != 0 {
		t.Fatalf("expected CONFIG fallback 2000, got %+v", view)
	}
	if view.MinBps != fee.MinBps || view.MaxBps != fee.MaxBps || view.ConfigDefaultBps != 2000 {
		t.Fatalf("range/default fields not exposed: %+v", view)
	}
}

func TestGetFeeConfigSourceDB(t *testing.T) {
	fees := &fakeFees{live: &FeeSetting{ID: "01FEE", PlatformFeeBps: 3500, Note: "旺季调整", UpdatedBy: "01STAFF", UpdatedAt: 123}}
	view, err := newSvc(fees, &fakeAudit{}).GetFeeConfig(context.Background(), staffPrincipal())
	if err != nil {
		t.Fatalf("GetFeeConfig: %v", err)
	}
	if view.Source != FeeSourceDB || view.PlatformFeeBps != 3500 || view.PlatformFeePercent != "35" || view.Note != "旺季调整" {
		t.Fatalf("expected live row 3500/35%%, got %+v", view)
	}
	if view.UpdatedAt != 123 || view.UpdatedBy != "01STAFF" {
		t.Fatalf("audit trail fields missing: %+v", view)
	}
}

func TestFeeConfigRejectsNonStaff(t *testing.T) {
	svc := newSvc(&fakeFees{}, &fakeAudit{})
	p := httptransport.Principal{ActorType: actor.TypeCaregiver, UserID: "01CG"}
	if _, err := svc.GetFeeConfig(context.Background(), p); err == nil {
		t.Fatal("expected the reader guard to reject a CAREGIVER principal")
	} else if e, ok := errs.As(err); !ok || e.Code != errs.CodeForbidden || e.HTTPStatus != http.StatusForbidden {
		t.Fatalf("expected 403/40300, got %v", err)
	}
	if _, err := svc.UpdateFeeConfig(context.Background(), p, FeeConfigInput{PlatformFeeBps: 3500}, "k", "h", RequestMeta{}); err == nil {
		t.Fatal("expected the writer guard to reject a CAREGIVER principal")
	} else if e, ok := errs.As(err); !ok || e.Code != errs.CodeForbidden {
		t.Fatalf("expected 40300, got %v", err)
	}
}

// TestAccrueUsesStoredRateNotConfigDefault 是「单一真相」的正证：库里 3500bps、config 2000bps 时
// 必须按库内值计提。任何把读库改回读 defaultFeeBps/常量的注入都会在这里变红。
func TestAccrueUsesStoredRateNotConfigDefault(t *testing.T) {
	var got *EarningItem
	repo := accrueRepo{
		facts: &OrderEarningFacts{
			OrderID: "01ORDER", CountyID: "01COUNTY", CaregiverID: "01CG",
			TotalCents: 12800, PaidCents: 12800, ServiceCents: 12800, CompletedAt: 1700000000000,
		},
		insert: func(e *EarningItem) error { got = e; return nil },
	}
	fees := &fakeFees{live: &FeeSetting{ID: "01FEE", PlatformFeeBps: 3500}}
	svc := NewService(repo, &fakeAudit{}, fees, &memIdem{m: map[string]*idem.Record{}}, 2000, 7)
	if err := svc.Accrue(context.Background(), "01ORDER"); err != nil {
		t.Fatalf("Accrue: %v", err)
	}
	if got == nil {
		t.Fatal("no earning inserted")
	}
	// 12800 × 3500 / 10000 = 4480；若仍按 config 的 20% 会得到 2560。
	if got.PlatformFeeCents != 4480 || got.NetCents != 8320 || got.GrossCents != 12800 {
		t.Fatalf("accrual did not follow the stored rate: %+v", got)
	}
}

func TestAccrueFallsBackToConfigWhenNoRow(t *testing.T) {
	var got *EarningItem
	repo := accrueRepo{
		facts: &OrderEarningFacts{
			OrderID: "01ORDER", CountyID: "01COUNTY", CaregiverID: "01CG",
			TotalCents: 10000, PaidCents: 10000, ServiceCents: 10000, CompletedAt: 1700000000000,
		},
		insert: func(e *EarningItem) error { got = e; return nil },
	}
	svc := NewService(repo, &fakeAudit{}, &fakeFees{}, &memIdem{m: map[string]*idem.Record{}}, 2000, 7)
	if err := svc.Accrue(context.Background(), "01ORDER"); err != nil {
		t.Fatalf("Accrue: %v", err)
	}
	if got.PlatformFeeCents != 2000 {
		t.Fatalf("expected config default 2000, got %+v", got)
	}
}

// TestAccrueBaseMatchesKernelProration 锁住「基数只算一遍」： Accrue 的 gross 必须等于
// fee.AccrualBaseCents 对同一组订单事实的结果（未足额实收 + 部分退款）。
func TestAccrueBaseMatchesKernelProration(t *testing.T) {
	facts := &OrderEarningFacts{
		OrderID: "01ORDER", CountyID: "01COUNTY", CaregiverID: "01CG",
		TotalCents: 12800, PaidCents: 6400, RefundedCents: 1280, ServiceCents: 12800, CompletedAt: 1700000000000,
	}
	var got *EarningItem
	repo := accrueRepo{facts: facts, insert: func(e *EarningItem) error { got = e; return nil }}
	svc := NewService(repo, &fakeAudit{}, &fakeFees{live: &FeeSetting{PlatformFeeBps: 2000}},
		&memIdem{m: map[string]*idem.Record{}}, 2000, 7)
	if err := svc.Accrue(context.Background(), "01ORDER"); err != nil {
		t.Fatalf("Accrue: %v", err)
	}
	want := fee.AccrualBaseCents(facts.ServiceCents, facts.TotalCents, facts.PaidCents, facts.RefundedCents)
	if got.GrossCents != want {
		t.Fatalf("gross %d != kernel base %d", got.GrossCents, want)
	}
	// 12800 → 半额实收 6400 → 扣退 1280/12800 = 5760。
	if want != 5760 || got.PlatformFeeCents != fee.Cents(5760, 2000) {
		t.Fatalf("unexpected accrual chain: %+v", got)
	}
}

func TestAccrueRejectsDirtyStoredRate(t *testing.T) {
	inserted := false
	repo := accrueRepo{
		facts:  &OrderEarningFacts{OrderID: "01ORDER", CaregiverID: "01CG", CompletedAt: 1, TotalCents: 10000, PaidCents: 10000, ServiceCents: 10000},
		insert: func(*EarningItem) error { inserted = true; return nil },
	}
	svc := NewService(repo, &fakeAudit{}, &fakeFees{live: &FeeSetting{PlatformFeeBps: 60000}},
		&memIdem{m: map[string]*idem.Record{}}, 2000, 7)
	if err := svc.Accrue(context.Background(), "01ORDER"); err == nil {
		t.Fatal("expected an out-of-range stored rate to fail the accrual")
	}
	if inserted {
		t.Fatal("dirty rate must not write an earning row")
	}
}

func TestUpdateFeeConfigAppendsRowAndAudits(t *testing.T) {
	audit := &fakeAudit{}
	fees := &fakeFees{live: &FeeSetting{ID: "01OLD", PlatformFeeBps: 2000, Note: "初始", UpdatedBy: "01SYS"}}
	svc := newSvc(fees, audit)
	res, err := svc.UpdateFeeConfig(context.Background(), staffPrincipal(),
		FeeConfigInput{PlatformFeeBps: 3500, Note: " 旺季上调 "}, "k-1", "hash-1", RequestMeta{IP: "10.0.0.1", RequestID: "req-1"})
	if err != nil {
		t.Fatalf("UpdateFeeConfig: %v", err)
	}
	if len(fees.saved) != 1 || fees.prevIDs[0] != "01OLD" || fees.saved[0].PlatformFeeBps != 3500 {
		t.Fatalf("unexpected write: saved=%+v prev=%+v", fees.saved, fees.prevIDs)
	}
	if fees.saved[0].Note != "旺季上调" || fees.saved[0].UpdatedBy != "01STAFF" || fees.saved[0].ID == "01OLD" {
		t.Fatalf("note/actor/id not normalised: %+v", fees.saved[0])
	}
	if len(audit.entries) != 1 || audit.entries[0].Action != auditPlatformFeeUpdate {
		t.Fatalf("expected one PLATFORM_FEE_UPDATE entry, got %+v", audit.entries)
	}
	e := audit.entries[0]
	if e.Resource != "platform_fee" || e.ResourceID != fees.saved[0].ID || e.Actor.Type != actor.TypeStaff {
		t.Fatalf("audit shape: %+v", e)
	}
	if e.Detail["beforeBps"] != 2000 || e.Detail["afterBps"] != 3500 || e.Detail["sourceBefore"] != FeeSourceDB {
		t.Fatalf("audit detail: %+v", e.Detail)
	}
	if e.RequestID != "req-1" || e.IP != "10.0.0.1" {
		t.Fatalf("audit lost request meta: %+v", e)
	}
	var view FeeConfigView
	if err := json.Unmarshal(res, &view); err != nil {
		t.Fatalf("response body: %v (%s)", err, res)
	}
	if view.Source != FeeSourceDB || view.PlatformFeePercent != "35" || view.UpdatedByName != "财务甲" {
		t.Fatalf("response view: %+v", view)
	}
}

func TestUpdateFeeConfigReplaysSameKey(t *testing.T) {
	audit := &fakeAudit{}
	fees := &fakeFees{live: &FeeSetting{ID: "01OLD", PlatformFeeBps: 2000}}
	svc := newSvc(fees, audit)
	in := FeeConfigInput{PlatformFeeBps: 3500, Note: "同一把 key"}
	first, err := svc.UpdateFeeConfig(context.Background(), staffPrincipal(), in, "k-replay", "hash-1", RequestMeta{})
	if err != nil {
		t.Fatalf("first call: %v", err)
	}
	second, err := svc.UpdateFeeConfig(context.Background(), staffPrincipal(), in, "k-replay", "hash-1", RequestMeta{})
	if err != nil {
		t.Fatalf("replay call: %v", err)
	}
	if string(first) != string(second) {
		t.Fatalf("replay body differs: %s vs %s", first, second)
	}
	if len(fees.saved) != 1 || len(audit.entries) != 1 {
		t.Fatalf("replay must not append a second row/audit: rows=%d audit=%d", len(fees.saved), len(audit.entries))
	}
}

func TestUpdateFeeConfigDifferentHashConflicts(t *testing.T) {
	fees := &fakeFees{live: &FeeSetting{ID: "01OLD", PlatformFeeBps: 2000}}
	svc := newSvc(fees, &fakeAudit{})
	if _, err := svc.UpdateFeeConfig(context.Background(), staffPrincipal(),
		FeeConfigInput{PlatformFeeBps: 3500}, "k-2", "hash-a", RequestMeta{}); err != nil {
		t.Fatalf("first call: %v", err)
	}
	_, err := svc.UpdateFeeConfig(context.Background(), staffPrincipal(),
		FeeConfigInput{PlatformFeeBps: 4000}, "k-2", "hash-b", RequestMeta{})
	e, ok := errs.As(err)
	if !ok || e.HTTPStatus != http.StatusConflict || e.Code != errs.CodeConflict {
		t.Fatalf("expected 409 on a reused key, got %v", err)
	}
	if len(fees.saved) != 1 {
		t.Fatalf("conflicting replay must not write: %+v", fees.saved)
	}
}

func TestUpdateFeeConfigRequiresKey(t *testing.T) {
	svc := newSvc(&fakeFees{}, &fakeAudit{})
	_, err := svc.UpdateFeeConfig(context.Background(), staffPrincipal(),
		FeeConfigInput{PlatformFeeBps: 3500}, "", "hash", RequestMeta{})
	e, ok := errs.As(err)
	if !ok || e.Code != errs.CodeValidation {
		t.Fatalf("expected 42200 without Idempotency-Key, got %v", err)
	}
	if !strings.Contains(e.Message, "Idempotency-Key") {
		t.Fatalf("message should name the header: %q", e.Message)
	}
	if _, err := svc.UpdateFeeConfig(context.Background(), staffPrincipal(),
		FeeConfigInput{PlatformFeeBps: 3500}, strings.Repeat("k", idem.MaxKeyLen+1), "hash", RequestMeta{}); err == nil {
		t.Fatal("over-long key accepted")
	}
}

func TestUpdateFeeConfigValidatesRangeAndNote(t *testing.T) {
	svc := newSvc(&fakeFees{}, &fakeAudit{})
	for i, bps := range []int{-1, 10000, 60000} {
		if _, err := svc.UpdateFeeConfig(context.Background(), staffPrincipal(),
			FeeConfigInput{PlatformFeeBps: bps}, "k-range-"+string(rune('a'+i)), "h", RequestMeta{}); err == nil {
			t.Fatalf("bps %d accepted", bps)
		} else if e, _ := errs.As(err); e.Code != errs.CodeValidation {
			t.Fatalf("bps %d: expected 42200, got %v", bps, err)
		}
	}
	if _, err := svc.UpdateFeeConfig(context.Background(), staffPrincipal(),
		FeeConfigInput{PlatformFeeBps: 0, Note: "免抽成"}, "k-zero", "h", RequestMeta{}); err != nil {
		t.Fatalf("0 bps (免抽成) must be accepted: %v", err)
	}
	if _, err := svc.UpdateFeeConfig(context.Background(), staffPrincipal(),
		FeeConfigInput{PlatformFeeBps: 100, Note: strings.Repeat("字", maxFeeNoteRunes+1)}, "k-note", "h", RequestMeta{}); err == nil {
		t.Fatal("over-long note accepted")
	}
}

func TestUpdateFeeConfigSkipsUnchangedValue(t *testing.T) {
	audit := &fakeAudit{}
	fees := &fakeFees{live: &FeeSetting{ID: "01OLD", PlatformFeeBps: 3500, Note: "已定", UpdatedBy: "01STAFF"}}
	svc := newSvc(fees, audit)
	view, err := svc.UpdateFeeConfig(context.Background(), staffPrincipal(),
		FeeConfigInput{PlatformFeeBps: 3500, Note: "已定"}, "k-same", "h", RequestMeta{})
	if err != nil {
		t.Fatalf("UpdateFeeConfig: %v", err)
	}
	if len(fees.saved) != 0 || len(audit.entries) != 0 {
		t.Fatalf("unchanged rate must not write: rows=%d audit=%d", len(fees.saved), len(audit.entries))
	}
	if !strings.Contains(string(view), `"source":"DB"`) {
		t.Fatalf("unchanged response should still report the live row: %s", view)
	}
}

func TestUpdateFeeConfigSingletonConflict(t *testing.T) {
	// uq_platform_fee_active 命中（并发调整）时，仓储返回 ErrFeeRowTaken，服务翻译成 40900 而非 50000。
	svc := newSvc(&fakeFees{
		live:    &FeeSetting{ID: "01OLD", PlatformFeeBps: 2000},
		saveErr: fmt.Errorf("insert platform_fee_settings: %w", ErrFeeRowTaken),
	}, &fakeAudit{})
	_, err := svc.UpdateFeeConfig(context.Background(), staffPrincipal(),
		FeeConfigInput{PlatformFeeBps: 3500}, "k-race", "h", RequestMeta{})
	e, ok := errs.As(err)
	if !ok || e.HTTPStatus != http.StatusConflict || e.Code != errs.CodeConflict {
		t.Fatalf("expected 409/40900 from the singleton index, got %v", err)
	}
}
