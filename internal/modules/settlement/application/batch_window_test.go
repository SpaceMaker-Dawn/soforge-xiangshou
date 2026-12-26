package application

import (
	"context"
	"testing"

	"guard-care/internal/shared/kernel/actor"
	httptransport "guard-care/internal/shared/transport/http"
)

// batchRepo records the window CreateBatch actually hands to the repository (review M4).
type batchRepo struct {
	Repo
	counts        int
	countyID      string
	periodStart   int64
	periodEnd     int64
	serverNow     int64
	lastCreatedBy string
}

func (b *batchRepo) CreateBatch(_ context.Context, countyID string, periodStart, periodEnd, now int64, createdBy string) (*BatchDetail, error) {
	b.counts++
	b.countyID = countyID
	b.periodStart = periodStart
	b.periodEnd = periodEnd
	b.serverNow = now
	b.lastCreatedBy = createdBy
	return &BatchDetail{BatchRow: BatchRow{
		ID: "batch-1", BatchNo: "SB202612", CountyID: countyID, PeriodStart: periodStart, PeriodEnd: periodEnd,
		Status: "PENDING", ItemCount: 2, TotalCents: 34800,
	}}, nil
}

func batchPrincipal(role, countyID string) httptransport.Principal {
	return httptransport.Principal{
		ActorType: actor.TypeStaff, UserID: "01STAFF", Name: "财务甲", RoleCode: role, CountyID: countyID,
	}
}

const fixedNow = int64(1767139200000) // 2026-01-01T00:00:00Z, the service clock in these cases

func newBatchService(m *batchRepo) *Service {
	s := newSvc(&fakeFees{}, &fakeAudit{})
	s.repo = m
	s.now = func() int64 { return fixedNow }
	return s
}

// Review M4: the request body used to define the batch window outright, so periodEnd in the future pulled
// earnings whose T+holdDays holding period has not elapsed into a payable batch. The window end is now
// clamped to the server clock and the default 7-day start follows the clamped end.
func TestCreateBatchClampsFuturePeriodEnd(t *testing.T) {
	cases := []struct {
		name            string
		in              CreateBatchInput
		wantStart       int64
		wantEnd         int64
		wantDefaultStar bool
	}{
		{"one year ahead", CreateBatchInput{CountyID: "county-A", PeriodEnd: fixedNow + 365*dayMs}, 0, fixedNow, true},
		{"one hour ahead", CreateBatchInput{CountyID: "county-A", PeriodStart: fixedNow - 2*dayMs, PeriodEnd: fixedNow + 3600_000}, fixedNow - 2*dayMs, fixedNow, false},
		{"historic window kept", CreateBatchInput{CountyID: "county-A", PeriodStart: fixedNow - 20*dayMs, PeriodEnd: fixedNow - 13*dayMs}, fixedNow - 20*dayMs, fixedNow - 13*dayMs, false},
		{"empty window", CreateBatchInput{CountyID: "county-A"}, fixedNow - 7*dayMs, fixedNow, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := &batchRepo{}
			svc := newBatchService(m)
			if _, err := svc.CreateBatch(context.Background(), batchPrincipal("platform_admin", "county-A"), tc.in,
				"key-"+tc.name, "hash", RequestMeta{}); err != nil {
				t.Fatalf("CreateBatch: %v", err)
			}
			if m.periodEnd != tc.wantEnd {
				t.Fatalf("periodEnd = %d, want %d (server now = %d)", m.periodEnd, tc.wantEnd, fixedNow)
			}
			wantStart := tc.wantStart
			if tc.wantDefaultStar {
				wantStart = tc.wantEnd - 7*dayMs
			}
			if m.periodStart != wantStart {
				t.Fatalf("periodStart = %d, want %d", m.periodStart, wantStart)
			}
			if m.serverNow != fixedNow {
				t.Fatalf("repository must receive the server clock, got %d", m.serverNow)
			}
			if m.periodStart > m.periodEnd {
				t.Fatalf("clamping produced an inverted window: %d > %d", m.periodStart, m.periodEnd)
			}
		})
	}
}

// The window is money-scoped, so an inverted request still has to be refused rather than silently swapped.
func TestCreateBatchRejectsInvertedWindow(t *testing.T) {
	m := &batchRepo{}
	svc := newBatchService(m)
	_, err := svc.CreateBatch(context.Background(), batchPrincipal("platform_admin", "county-A"),
		CreateBatchInput{CountyID: "county-A", PeriodStart: fixedNow + 10*dayMs, PeriodEnd: fixedNow + 20*dayMs},
		"key-inverted", "hash", RequestMeta{})
	if err == nil {
		t.Fatal("start beyond (clamped) end must be refused")
	}
	if m.counts != 0 {
		t.Fatalf("refused window must not reach the repository, calls=%d", m.counts)
	}
}
