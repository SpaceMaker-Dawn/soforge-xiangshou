package application

import (
	"context"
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

func TestCaregiverEarningsAccrualShape(t *testing.T) {
	// 2026-12-26 20:38 CST — the handover instant of the live-chain row (order GC2612260005).
	handover := time.Date(2026, 12, 26, 20, 38, 0, 0, cstZone).UnixMilli()
	store := &fakeEarningStore{rows: []EarningRow{{
		OrderID: "ord-5", OrderNo: "GC2612260005", Category: "INPATIENT_CARE", ItemName: "住院陪护（日间 12 小时）",
		PatientName: "周建国", OrderStatus: "COMPLETED", AmountCents: 26000, PaidCents: 26000,
		HandoverAt: handover,
	}}}
	svc := NewCaregiverEarningService(store)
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

	// 金额只透传 order_items 快照，且不得宣称到手金额或结算态。
	if item.AmountCents != 26000 || item.OrderPaidCents != 26000 || item.PlatformFeeCents != 0 {
		t.Fatalf("amount must be the snapshot with a zero platform cut: %+v", item)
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
		OrderStatus: "COMPLETED", AmountCents: 26000, PaidCents: 26000, HandoverAt: handover,
		HasOpenIncident: true}}
	frozen, err := svc.List(context.Background(), p, "2026-12")
	if err != nil {
		t.Fatalf("frozen list failed: %v", err)
	}
	if frozen[0].Status != EarningFrozen {
		t.Fatalf("an open incident must freeze the accrual: %+v", frozen[0])
	}
}
