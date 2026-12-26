package application

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"guard-care/internal/shared/kernel/actor"
	httptransport "guard-care/internal/shared/transport/http"
)

// fakeEarningStore records the window the service asked for, so the period contract is asserted at the
// port boundary instead of only in the SQL repository.
type fakeEarningStore struct {
	rows     []EarningRow
	gotFrom  int64
	gotTo    int64
	gotCGID  string
	gotLimit int
}

func (f *fakeEarningStore) Earnings(_ context.Context, caregiverID string, fromMs, toMs int64, limit int) ([]EarningRow, error) {
	f.gotCGID, f.gotFrom, f.gotTo, f.gotLimit = caregiverID, fromMs, toMs, limit
	return f.rows, nil
}

// fakeFeeSource stands in for the settlement service (the port the assembly injects).
type fakeFeeSource struct {
	bps   int
	err   error
	calls int
}

func (f *fakeFeeSource) PlatformFeeBps(context.Context) (int, error) {
	f.calls++
	return f.bps, f.err
}

func TestCaregiverEarningsAccrualShape(t *testing.T) {
	// 2026-12-26 20:38 CST — the handover instant of the live-chain row (order GC2612260005).
	handover := time.Date(2026, 12, 26, 20, 38, 0, 0, cstZone).UnixMilli()
	store := &fakeEarningStore{rows: []EarningRow{{
		OrderID: "ord-5", OrderNo: "GC2612260005", Category: "INPATIENT_CARE", ItemName: "住院陪护（日间 12 小时）",
		PatientName: "周建国", OrderStatus: "COMPLETED", ServiceCents: 26000, TotalCents: 26000, PaidCents: 26000,
		HandoverAt: handover,
	}}}
	fees := &fakeFeeSource{bps: 3500}
	svc := NewCaregiverEarningService(store, fees)
	p := httptransport.Principal{ActorType: actor.TypeCaregiver, CaregiverID: "cg-1"}

	items, err := svc.List(context.Background(), p, "2026-12")
	if err != nil {
		t.Fatalf("list failed: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("want 1 accrual row, got %d", len(items))
	}
	item := items[0]

	// 周期窗口必须是 CST 自然月的左闭右开区间。
	wantFrom := time.Date(2026, 12, 1, 0, 0, 0, 0, cstZone).UnixMilli()
	wantTo := time.Date(2027, 1, 1, 0, 0, 0, 0, cstZone).UnixMilli()
	if store.gotCGID != "cg-1" || store.gotFrom != wantFrom || store.gotTo != wantTo {
		t.Fatalf("window/scope mismatch: cg=%q from=%d to=%d want %d..%d", store.gotCGID, store.gotFrom, store.gotTo, wantFrom, wantTo)
	}
	if store.gotLimit != earningsLimit {
		t.Fatalf("limit must be the service constant, got %d", store.gotLimit)
	}

	// 2026-12-26 裁决：抽成走库内单一真相，接单端按当前费率试算，不再恒 0。
	// 26000 × 3500 / 10000 = 9100，到手 16900；基数与后台计提同源（兄弟库真链路另证）。
	if fees.calls != 1 {
		t.Fatalf("the rate must be read once per request, got %d calls", fees.calls)
	}
	if item.AmountCents != 26000 || item.OrderPaidCents != 26000 {
		t.Fatalf("base must be the service rows: %+v", item)
	}
	if item.PlatformFeeCents != 9100 || item.NetCents != 16900 {
		t.Fatalf("platformFeeCents must follow the injected rate: %+v", item)
	}
	if !strings.Contains(item.Note, "35%") {
		t.Fatalf("note must name the live rate, got %q", item.Note)
	}
	if item.Status != EarningAccrued {
		t.Fatalf("an accrued row must not claim settlement: %+v", item)
	}
	if item.SettleableOn != "" || item.PaidOnLabel != "" {
		t.Fatalf("no settlement date may be asserted: %+v", item)
	}
	// "12-25" 不是 Go 的参考布局，误用会把小时/秒拼进标签（现网读到 "1226-2625"）。
	if item.DateLabel != "12-26" {
		t.Fatalf("dateLabel must be MM-DD, got %q", item.DateLabel)
	}
	if len(item.Timeline) < 2 || item.Timeline[1].TimeLabel != "12-26" {
		t.Fatalf("timeline date label mismatch: %+v", item.Timeline)
	}

	store.rows = []EarningRow{{OrderID: "ord-5", OrderNo: "GC2612260005", ItemName: "住院陪护",
		OrderStatus: "COMPLETED", ServiceCents: 26000, TotalCents: 26000, PaidCents: 26000, HandoverAt: handover,
		HasOpenIncident: true}}
	frozen, err := svc.List(context.Background(), p, "2026-12")
	if err != nil {
		t.Fatalf("frozen list failed: %v", err)
	}
	if frozen[0].Status != EarningFrozen {
		t.Fatalf("an open incident must freeze the accrual: %+v", frozen[0])
	}
}

// TestCaregiverEarningsProrateBeforeCut 锁住「先按实收折算基数、再扣抽成」的顺序：
// 服务行 26000 / 应付 30000 / 实收 15000 → 基数 13000，35% 抽成 4550，到手 8450。
func TestCaregiverEarningsProrateBeforeCut(t *testing.T) {
	handover := time.Date(2026, 12, 26, 20, 38, 0, 0, cstZone).UnixMilli()
	store := &fakeEarningStore{rows: []EarningRow{{
		OrderID: "ord-6", OrderNo: "GC2612260006", ItemName: "院内陪诊", OrderStatus: "COMPLETED",
		ServiceCents: 26000, TotalCents: 30000, PaidCents: 15000, RefundedCents: 0, HandoverAt: handover,
	}}}
	svc := NewCaregiverEarningService(store, &fakeFeeSource{bps: 3500})
	p := httptransport.Principal{ActorType: actor.TypeCaregiver, CaregiverID: "cg-1"}
	items, err := svc.List(context.Background(), p, "")
	if err != nil {
		t.Fatalf("list failed: %v", err)
	}
	if items[0].AmountCents != 13000 || items[0].PlatformFeeCents != 4550 || items[0].NetCents != 8450 {
		t.Fatalf("proration order wrong: %+v", items[0])
	}
}

// TestCaregiverEarningsZeroRate 证「0 是合法费率」而不是「未配置」：免抽成时不得凭空扣钱。
func TestCaregiverEarningsZeroRate(t *testing.T) {
	handover := time.Date(2026, 12, 26, 20, 38, 0, 0, cstZone).UnixMilli()
	store := &fakeEarningStore{rows: []EarningRow{{
		OrderID: "ord-7", OrderNo: "GC2612260007", ItemName: "院内陪诊", OrderStatus: "COMPLETED",
		ServiceCents: 20000, TotalCents: 20000, PaidCents: 20000, HandoverAt: handover,
	}}}
	svc := NewCaregiverEarningService(store, &fakeFeeSource{bps: 0})
	p := httptransport.Principal{ActorType: actor.TypeCaregiver, CaregiverID: "cg-1"}
	items, err := svc.List(context.Background(), p, "")
	if err != nil {
		t.Fatalf("list failed: %v", err)
	}
	if items[0].PlatformFeeCents != 0 || items[0].NetCents != 20000 {
		t.Fatalf("0 bps must mean no commission: %+v", items[0])
	}
	if !strings.Contains(items[0].Note, "免抽成") {
		t.Fatalf("note should explain the zero rate, got %q", items[0].Note)
	}
}

// TestCaregiverEarningsWithoutRateSource 证不臆造：费率端口缺失时整个列表失败，而不是静默返回 0 抽成。
func TestCaregiverEarningsWithoutRateSource(t *testing.T) {
	store := &fakeEarningStore{rows: []EarningRow{{OrderID: "ord-8", ServiceCents: 100, TotalCents: 100, PaidCents: 100}}}
	svc := NewCaregiverEarningService(store, nil)
	p := httptransport.Principal{ActorType: actor.TypeCaregiver, CaregiverID: "cg-1"}
	if _, err := svc.List(context.Background(), p, ""); err == nil {
		t.Fatal("expected the list to fail without a rate source")
	}
}

// TestCaregiverEarningsRateErrorSurfaces 证端口错误不会被吞成 0 抽成。
func TestCaregiverEarningsRateErrorSurfaces(t *testing.T) {
	store := &fakeEarningStore{rows: []EarningRow{{OrderID: "ord-9", ServiceCents: 100, TotalCents: 100, PaidCents: 100}}}
	svc := NewCaregiverEarningService(store, &fakeFeeSource{err: errors.New("db down")})
	p := httptransport.Principal{ActorType: actor.TypeCaregiver, CaregiverID: "cg-1"}
	if _, err := svc.List(context.Background(), p, ""); err == nil {
		t.Fatal("expected the rate read error to surface")
	}
}
