package application

// PRE-28 locks for Service.CaregiverEarnings — the read the 接单端收益 uses (2026-12-26 裁决).
//
// The caregiver list must be scoped by the session's caregiver id and nothing else: ResolveCountyScope
// refuses actor_type=CAREGIVER (it is the STAFF data-scope helper), so this method is the caregiver-facing
// door. These cases pin that the door cannot be widened by a county/status/cursor argument and that the
// half-open window is handed to the shared read unchanged (J-5 moved the boundary into the SQL).

import (
	"context"
	"errors"
	"testing"
)

// listEarningsRepo records exactly what the caregiver read hands to the shared Repo.ListEarnings.
type listEarningsRepo struct {
	Repo
	rows    []EarningItem
	err     error
	calls   int
	county  string
	status  string
	caregID string
	cursor  string
	from    int64
	to      int64
	limit   int
}

func (f *listEarningsRepo) ListEarnings(_ context.Context, countyID, status, caregiverID string, from, to int64, cursor string, limit int) ([]EarningItem, string, bool, error) {
	f.calls++
	f.county, f.status, f.caregID = countyID, status, caregiverID
	f.from, f.to, f.cursor, f.limit = from, to, cursor, limit
	return f.rows, "cursor-ignored", true, f.err
}

func TestCaregiverEarningsReadIsOwnerScopedAndHalfOpen(t *testing.T) {
	repo := &listEarningsRepo{rows: []EarningItem{{ID: "01EARN", OrderID: "ord-5", ItemName: "住院陪护", Status: "ACCRUED"}}}
	svc := NewService(repo, nil, nil, nil, 2000, 7)

	rows, err := svc.CaregiverEarnings(context.Background(), " cg-1 ", 1796054400000, 1798732800000, 100)
	if err != nil {
		t.Fatalf("read failed: %v", err)
	}
	if repo.calls != 1 {
		t.Fatalf("the shared ledger read must be used once, got %d", repo.calls)
	}
	if repo.caregID != "cg-1" {
		t.Fatalf("the caregiver id must be the trimmed session scope, got %q", repo.caregID)
	}
	// 县区/状态/游标是后台列表的筛选项，接单端一律留空：传下去等于让调用方决定过滤条件。
	if repo.county != "" || repo.status != "" || repo.cursor != "" {
		t.Fatalf("caregiver read must not pass admin filters: county=%q status=%q cursor=%q", repo.county, repo.status, repo.cursor)
	}
	// 共享读本身就是左闭右开（J-5 统一后），这里不再做闭区间换算：透传即语义。
	if repo.from != 1796054400000 || repo.to != 1798732800000 {
		t.Fatalf("the half-open window must reach the shared read unchanged: got %d..%d", repo.from, repo.to)
	}
	if repo.limit != 100 {
		t.Fatalf("limit passthrough: %d", repo.limit)
	}
	if len(rows) != 1 || rows[0].ItemName != "住院陪护" {
		t.Fatalf("ledger rows must reach the caller unchanged: %+v", rows)
	}
}

// TestCaregiverEarningsReadWithoutPeriod 锁「不设周期」：from/to 都为 0 时上界不得变成 -1
// （-1 会让共享读加上一个 completed_at <= -1 的条件，把整张列表清空）。
func TestCaregiverEarningsReadWithoutPeriod(t *testing.T) {
	repo := &listEarningsRepo{}
	svc := NewService(repo, nil, nil, nil, 2000, 7)
	if _, err := svc.CaregiverEarnings(context.Background(), "cg-1", 0, 0, 0); err != nil {
		t.Fatalf("read failed: %v", err)
	}
	if repo.from != 0 || repo.to != 0 {
		t.Fatalf("an unset window must stay unset, got %d..%d", repo.from, repo.to)
	}
	if repo.limit != 50 {
		t.Fatalf("the default page size is 50, got %d", repo.limit)
	}
}

// TestCaregiverEarningsReadNeedsAnOwnerScope 锁作用域缺行即失败：空 caregiverID 会退化成全库读，
// 绝不能静默返回别的陪护员的应得。
func TestCaregiverEarningsReadNeedsAnOwnerScope(t *testing.T) {
	repo := &listEarningsRepo{rows: []EarningItem{{ID: "01EARN", CaregiverID: "cg-2"}}}
	svc := NewService(repo, nil, nil, nil, 2000, 7)
	for _, id := range []string{"", "   "} {
		if _, err := svc.CaregiverEarnings(context.Background(), id, 0, 0, 100); err == nil {
			t.Fatalf("a blank caregiver id (%q) must not reach the ledger", id)
		}
	}
	if repo.calls != 0 {
		t.Fatalf("the read must be refused before touching the ledger, calls=%d", repo.calls)
	}
}

func TestCaregiverEarningsReadClampsLimit(t *testing.T) {
	repo := &listEarningsRepo{}
	svc := NewService(repo, nil, nil, nil, 2000, 7)
	if _, err := svc.CaregiverEarnings(context.Background(), "cg-1", 0, 0, 500); err != nil {
		t.Fatalf("read failed: %v", err)
	}
	if repo.limit != 100 {
		t.Fatalf("the ledger read must stay capped at 100 rows, got %d", repo.limit)
	}
}

// TestCaregiverEarningsReadEmptyIsSlice 锁序列化形状：无账本行时返回空切片而不是 nil，
// 接单端据此渲染「本月暂无收益」，null 会让 Kotlin 侧 list 解析失败。
func TestCaregiverEarningsReadEmptyIsSlice(t *testing.T) {
	svc := NewService(&listEarningsRepo{}, nil, nil, nil, 2000, 7)
	rows, err := svc.CaregiverEarnings(context.Background(), "cg-1", 0, 0, 100)
	if err != nil {
		t.Fatalf("read failed: %v", err)
	}
	if rows == nil || len(rows) != 0 {
		t.Fatalf("want a non-nil empty slice, got %#v", rows)
	}
}

func TestCaregiverEarningsReadPropagatesRepoError(t *testing.T) {
	svc := NewService(&listEarningsRepo{err: errors.New("db down")}, nil, nil, nil, 2000, 7)
	if _, err := svc.CaregiverEarnings(context.Background(), "cg-1", 0, 0, 100); err == nil {
		t.Fatal("a ledger failure must surface, not degrade to an empty list")
	}
}
