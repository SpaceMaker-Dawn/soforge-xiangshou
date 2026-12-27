package application

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"guard-care/internal/modules/order/domain"
	"guard-care/internal/shared/kernel/actor"
	"guard-care/internal/shared/kernel/clock"
	"guard-care/internal/shared/kernel/errs"
	httptransport "guard-care/internal/shared/transport/http"
)

const (
	cgSelf  = "01CAREGIVERARCHIVE0000000001"
	cgOther = "01CAREGIVERARCHIVE0000000002"
)

// fakeCaregiverChecker records the dispatch-gate arguments the accept path must forward.
type fakeCaregiverChecker struct {
	brief *CaregiverBrief
	err   error
	calls []string
}

func (f *fakeCaregiverChecker) CheckAssignable(_ context.Context, caregiverID, countyID string, requiresCareAide bool, _ int64) (*CaregiverBrief, error) {
	f.calls = append(f.calls, caregiverID+"|"+countyID+"|"+strconv.FormatBool(requiresCareAide))
	if f.err != nil {
		return nil, f.err
	}
	if f.brief != nil {
		cp := *f.brief
		return &cp, nil
	}
	return &CaregiverBrief{ID: caregiverID, Name: "张守兰", CountyID: countyID, Status: "ACTIVE"}, nil
}

// caregiverStoreFake mirrors the caregiver SQL surface of repo.go: offers and task reads are both
// derived from the order_assignments rows (status OFFERED/ACCEPTED), so an accept or a reject
// changes the read paths exactly the way the database does.
type caregiverStoreFake struct {
	*fakeCustomerStore
	mu          sync.Mutex
	assignments []*AssignmentRow
	careAide    map[string]bool
	rejectText  map[string]string
	accepted    []string
	listOffersQ []string
	// The two database-level guards need row state the scheduler will not reliably produce on its own, so
	// these knobs inject it: acceptUpdateLoses forces the one state the conditional UPDATE exists for.
	acceptAttempts       int  // how often the conditional UPDATE was executed
	acceptUpdateLoses    bool // the UPDATE matches 0 rows although the in-tx pre-check passed
	assignmentForeignRow bool // the row read inside the transaction belongs to another caregiver
	tasksQ               []string
	// raceGate/raceRelease force the real interleaving instead of leaving it to the scheduler: every racer
	// parks inside the conditional UPDATE until all of them have arrived, so each one has already read the
	// OFFERED row and captured the same order version before any of them is allowed to write. Statement
	// atomicity is kept (the park sits outside the mutex), so the arm still measures a genuine race.
	raceGate    *sync.WaitGroup
	raceRelease chan struct{}
}

func (f *caregiverStoreFake) find(id string) *AssignmentRow {
	for _, a := range f.assignments {
		if a.ID == id {
			return a
		}
	}
	return nil
}

func (f *caregiverStoreFake) buildOffer(a *AssignmentRow) OfferRow {
	row := f.custRows[a.OrderID]
	if row == nil {
		return OfferRow{AssignmentID: a.ID, OrderID: a.OrderID, CaregiverID: a.CaregiverID, Status: a.Status}
	}
	return OfferRow{
		AssignmentID: a.ID, OrderID: a.OrderID, OrderNo: row.OrderNo, CaregiverID: a.CaregiverID,
		Status: a.Status, OfferedAt: a.OfferedAt, ExpiresAt: a.ExpiresAt, CreatedAt: a.CreatedAt,
		SkuCode: row.SkuCode, SkuName: row.SkuName, Category: row.Category,
		CountyID: row.CountyID, HospitalName: row.HospitalName, Campus: row.Campus, Remark: row.Remark,
		TotalCents: row.TotalCents, PaidCents: row.PaidCents, ServiceCents: row.ServiceCents,
		ScheduledStartAt: row.ScheduledStartAt, ScheduledEndAt: row.ScheduledEndAt,
		PatientSnapshot: row.PatientSnapshot, RequiresCareAide: f.careAide[a.OrderID],
	}
}

func (f *caregiverStoreFake) ListOffers(_ context.Context, caregiverID string, nowMs int64, cursor string, limit int) ([]OfferRow, string, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.listOffersQ = append(f.listOffersQ, caregiverID+"|"+cursor+"|"+strconv.Itoa(limit))
	rows := make([]OfferRow, 0, len(f.assignments))
	for _, a := range f.assignments {
		// WHERE oa.caregiver_id = ? AND oa.status = 'OFFERED' AND oa.expires_at > ? AND o.status = 'ASSIGNED'
		if a.CaregiverID != caregiverID || a.Status != "OFFERED" || a.ExpiresAt <= nowMs {
			continue
		}
		// The joined order row must still be ASSIGNED (o.status = 'ASSIGNED' in the WHERE).
		joined := f.orders[a.OrderID]
		if joined == nil || joined.Status != string(domain.StatusAssigned) {
			continue
		}
		rows = append(rows, f.buildOffer(a))
	}
	// ORDER BY oa.created_at DESC, oa.id DESC, with the limit+1 probe.
	for i := 0; i < len(rows); i++ {
		for j := i + 1; j < len(rows); j++ {
			if rows[j].CreatedAt > rows[i].CreatedAt || (rows[j].CreatedAt == rows[i].CreatedAt && rows[j].AssignmentID > rows[i].AssignmentID) {
				rows[i], rows[j] = rows[j], rows[i]
			}
		}
	}
	hasMore := limit > 0 && len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}
	next := ""
	if hasMore {
		next = rows[len(rows)-1].AssignmentID
	}
	return rows, next, hasMore, nil
}

func (f *caregiverStoreFake) GetOffer(_ context.Context, assignmentID, caregiverID string) (*OfferRow, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	// WHERE oa.id = ? AND oa.caregiver_id = ? — no status or expiry filter.
	a := f.find(assignmentID)
	if a == nil || a.CaregiverID != caregiverID {
		return nil, nil
	}
	off := f.buildOffer(a)
	return &off, nil
}

func (f *caregiverStoreFake) ListCaregiverOrders(_ context.Context, caregiverID string, statuses []string, cursor string, limit int) ([]CustomerOrderRow, string, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.tasksQ = append(f.tasksQ, caregiverID+"|"+strings.Join(statuses, ",")+"|"+cursor+"|"+strconv.Itoa(limit))
	allowed := make(map[string]bool, len(statuses))
	for _, s := range statuses {
		allowed[s] = true
	}
	live := f.liveOrderIDs(caregiverID)
	rows := make([]CustomerOrderRow, 0, len(f.custRows))
	for _, r := range f.custRows {
		if !live[r.ID] || (len(statuses) > 0 && !allowed[r.Status]) {
			continue
		}
		rows = append(rows, *r)
	}
	for i := 0; i < len(rows); i++ {
		for j := i + 1; j < len(rows); j++ {
			if rows[j].CreatedAt > rows[i].CreatedAt || (rows[j].CreatedAt == rows[i].CreatedAt && rows[j].ID > rows[i].ID) {
				rows[i], rows[j] = rows[j], rows[i]
			}
		}
	}
	hasMore := limit > 0 && len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}
	next := ""
	if hasMore {
		next = rows[len(rows)-1].ID
	}
	return rows, next, hasMore, nil
}

// liveOrderIDs reproduces the EXISTS filter: only OFFERED/ACCEPTED assignments keep an order visible.
func (f *caregiverStoreFake) liveOrderIDs(caregiverID string) map[string]bool {
	out := map[string]bool{}
	for _, a := range f.assignments {
		if a.CaregiverID == caregiverID && (a.Status == "OFFERED" || a.Status == "ACCEPTED") {
			out[a.OrderID] = true
		}
	}
	return out
}

func (f *caregiverStoreFake) GetCaregiverOrder(_ context.Context, orderID, caregiverID string) (*CustomerOrderRow, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.liveOrderIDs(caregiverID)[orderID] {
		return nil, nil
	}
	r, ok := f.custRows[orderID]
	if !ok {
		return nil, nil
	}
	cp := *r
	return &cp, nil
}

func (f *caregiverStoreFake) WithinTx(ctx context.Context, fn func(TxStore) error) error {
	return fn(f)
}

func (f *caregiverStoreFake) LockOrder(ctx context.Context, id string) (*domain.Order, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.fakeCustomerStore.LockOrder(ctx, id)
}

func (f *caregiverStoreFake) UpdateOrderHospital(context.Context, string, int, string, string, string, int64) (bool, error) {
	return true, nil
}

func (f *caregiverStoreFake) UpdateOrderState(ctx context.Context, id string, expectedVersion int, newStatus domain.Status, actualCheckoutAt, updatedAt int64) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.fakeCustomerStore.UpdateOrderState(ctx, id, expectedVersion, newStatus, actualCheckoutAt, updatedAt)
}

func (f *caregiverStoreFake) InsertStatusLog(ctx context.Context, l *StatusLogRow) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.fakeCustomerStore.InsertStatusLog(ctx, l)
}

func (f *caregiverStoreFake) StatusLogs(ctx context.Context, orderID string) ([]StatusLogRow, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.fakeCustomerStore.StatusLogs(ctx, orderID)
}

func (f *caregiverStoreFake) GetAssignmentByID(_ context.Context, id string) (*AssignmentRow, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	a := f.find(id)
	if a == nil {
		return nil, nil
	}
	cp := *a
	if f.assignmentForeignRow {
		cp.CaregiverID = cgOther
	}
	return &cp, nil
}

// ServiceRecord keeps the fake satisfying CaregiverStore for the A 段 read tests; the B 段 fulfilment
// writes are covered with their own fake in caregiver_fulfillment_test.go.
func (f *caregiverStoreFake) ServiceRecord(_ context.Context, _ string) (*ServiceRecordRow, error) {
	return nil, nil
}

// AcceptAssignment is the conditional UPDATE: one caller can flip OFFERED -> ACCEPTED, the next sees 0 rows.
func (f *caregiverStoreFake) AcceptAssignment(_ context.Context, id string, nowMs int64) (bool, error) {
	if f.raceGate != nil {
		f.raceGate.Done()
		<-f.raceRelease
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.acceptAttempts++
	if f.acceptUpdateLoses {
		return false, nil
	}
	a := f.find(id)
	if a == nil || a.Status != "OFFERED" || a.ExpiresAt <= nowMs {
		return false, nil
	}
	a.Status = "ACCEPTED"
	a.AcceptedAt = nowMs
	a.UpdatedAt = nowMs
	f.accepted = append(f.accepted, id)
	return true, nil
}

func (f *caregiverStoreFake) RejectAssignment(_ context.Context, id, reason string, nowMs int64) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	a := f.find(id)
	if a == nil || a.Status != "OFFERED" {
		return false, nil
	}
	a.Status = "REJECTED"
	a.UpdatedAt = nowMs
	f.rejectText[id] = reason
	return true, nil
}

type caregiverSvcFixture struct {
	svc      *CaregiverService
	store    *caregiverStoreFake
	checker  *fakeCaregiverChecker
	p        httptransport.Principal
	otherP   httptransport.Principal
	nowMs    int64
	startCST time.Time
}

func newCaregiverSvcFixture(t *testing.T) *caregiverSvcFixture {
	t.Helper()
	base := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC) // 18:00 CST
	now := base
	clock.SetForTest(func() time.Time { return now })
	t.Cleanup(func() { clock.SetForTest(func() time.Time { return time.Now() }) })

	snap, _ := json.Marshal(map[string]any{
		"patientId": "pat-1", "name": "李**", "gender": "女", "birthYear": 1958, "riskLevel": "HIGH", "relation": "家属",
	})
	store := &caregiverStoreFake{
		fakeCustomerStore: newFakeCustomerStore(),
		careAide:          map[string]bool{"ord-1": true, "ord-2": false},
		rejectText:        map[string]string{},
	}
	store.orders["ord-1"] = &domain.Order{
		ID: "ord-1", OrderNo: "GC202612260001", CustomerID: "cust-1", CountyID: "county-1",
		SkuCode: "ESCORT_HALF", Category: "ESCORT", Status: string(domain.StatusAssigned),
		TotalCents: 12800, PaidCents: 12800, Version: 4, CreatedAt: now.Add(-2 * time.Hour).UnixMilli(),
		ScheduledStartAt: startOfCSTDay(base, 1, 9, 0), ScheduledEndAt: startOfCSTDay(base, 1, 12, 0),
	}
	store.custRows["ord-1"] = &CustomerOrderRow{
		ID: "ord-1", OrderNo: "GC202612260001", CustomerID: "cust-1", CountyID: "county-1",
		SkuCode: "ESCORT_HALF", SkuName: "半天陪诊", Category: "ESCORT", Status: string(domain.StatusAssigned),
		PaymentStatus: "PAID", TotalCents: 12800, PaidCents: 12800, ServiceCents: 12000,
		ScheduledStartAt: startOfCSTDay(base, 1, 9, 0), ScheduledEndAt: startOfCSTDay(base, 1, 12, 0),
		CreatedAt: now.Add(-2 * time.Hour).UnixMilli(), UpdatedAt: now.Add(-2 * time.Hour).UnixMilli(),
		HospitalName: "青禾县人民医院", Campus: "门诊楼", Remark: "老人耳背",
		CustomerName: "陈晓梅", CustomerPhoneEnc: "enc:13900139000",
		PatientSnapshot: string(snap), ReviewTagsJSON: "[]", Version: 4,
	}
	// A second invitation whose order already moved on (must not be listed as actionable).
	store.orders["ord-2"] = &domain.Order{
		ID: "ord-2", OrderNo: "GC202612260002", CustomerID: "cust-1", CountyID: "county-1",
		SkuCode: "CARE_DAY", Category: "CARE", Status: string(domain.StatusCompleted), TotalCents: 26000, PaidCents: 26000,
		Version: 9, CreatedAt: now.Add(-30 * 24 * time.Hour).UnixMilli(),
	}
	store.custRows["ord-2"] = &CustomerOrderRow{
		ID: "ord-2", OrderNo: "GC202612260002", CustomerID: "cust-1", CountyID: "county-1",
		SkuCode: "CARE_DAY", Category: "CARE", Status: string(domain.StatusCompleted), TotalCents: 26000, PaidCents: 26000,
		CreatedAt: now.Add(-30 * 24 * time.Hour).UnixMilli(), UpdatedAt: now.UnixMilli(),
		HospitalName: "青禾县人民医院", PatientSnapshot: string(snap), ReviewTagsJSON: "[]",
		ActualCheckinAt: now.Add(-29 * 24 * time.Hour).UnixMilli(), CheckinDistanceM: 120,
		ReviewStars: 5, ReviewText: "很细心",
	}
	// A stale invitation the station left behind on a finished order: still OFFERED and unexpired,
	// so only the locked order row can stop an accept.
	store.orders["ord-4"] = &domain.Order{
		ID: "ord-4", OrderNo: "GC202612260004", CustomerID: "cust-1", CountyID: "county-1",
		SkuCode: "ESCORT_HALF", Category: "ESCORT", Status: string(domain.StatusCancelled),
		TotalCents: 12800, PaidCents: 0, Version: 11, CreatedAt: now.Add(-48 * time.Hour).UnixMilli(),
	}
	store.custRows["ord-4"] = &CustomerOrderRow{
		ID: "ord-4", OrderNo: "GC202612260004", CustomerID: "cust-1", CountyID: "county-1",
		SkuCode: "ESCORT_HALF", SkuName: "半天陪诊", Category: "ESCORT", Status: string(domain.StatusCancelled),
		TotalCents: 12800, CreatedAt: now.Add(-48 * time.Hour).UnixMilli(), UpdatedAt: now.Add(-40 * time.Hour).UnixMilli(),
		HospitalName: "青禾县人民医院", PatientSnapshot: string(snap), ReviewTagsJSON: "[]",
	}
	store.assignments = []*AssignmentRow{
		{ID: "asg-1", OrderID: "ord-1", CaregiverID: cgSelf, Status: "OFFERED",
			OfferedAt: now.UnixMilli(), ExpiresAt: now.Add(30 * time.Minute).UnixMilli(), CreatedAt: now.UnixMilli()},
		{ID: "asg-2", OrderID: "ord-2", CaregiverID: cgSelf, Status: "ACCEPTED",
			OfferedAt: now.Add(-30 * 24 * time.Hour).UnixMilli(), ExpiresAt: now.Add(-29 * 24 * time.Hour).UnixMilli(),
			CreatedAt: now.Add(-30 * 24 * time.Hour).UnixMilli()},
		{ID: "asg-3", OrderID: "ord-1", CaregiverID: cgOther, Status: "OFFERED",
			OfferedAt: now.UnixMilli(), ExpiresAt: now.Add(30 * time.Minute).UnixMilli(), CreatedAt: now.UnixMilli()},
		// A second caregiver's own order: never visible through cgSelf, and vice versa.
		{ID: "asg-4", OrderID: "ord-3", CaregiverID: cgOther, Status: "ACCEPTED",
			OfferedAt: now.Add(-3 * time.Hour).UnixMilli(), ExpiresAt: now.Add(2 * time.Hour).UnixMilli(),
			CreatedAt: now.Add(-3 * time.Hour).UnixMilli()},
		{ID: "asg-5", OrderID: "ord-4", CaregiverID: cgSelf, Status: "OFFERED",
			OfferedAt: now.Add(-48 * time.Hour).UnixMilli(), ExpiresAt: now.Add(30 * time.Minute).UnixMilli(),
			CreatedAt: now.Add(-48 * time.Hour).UnixMilli()},
	}
	store.logs["ord-2"] = []StatusLogRow{
		{OrderID: "ord-2", FromStatus: string(domain.StatusDispatching), ToStatus: string(domain.StatusAssigned), Reason: "县站派单", CreatedAt: now.Add(-30 * 24 * time.Hour).UnixMilli()},
		{OrderID: "ord-2", FromStatus: string(domain.StatusAssigned), ToStatus: string(domain.StatusCompleted), Reason: "服务完成", CreatedAt: now.Add(-29 * 24 * time.Hour).UnixMilli()},
	}
	// Another caregiver's in-progress order: an ongoing status, so a scope leak would be visible.
	store.orders["ord-3"] = &domain.Order{
		ID: "ord-3", OrderNo: "GC202612260003", CustomerID: "cust-2", CountyID: "county-1",
		SkuCode: "CARE_DAY", Category: "CARE", Status: string(domain.StatusInService),
		TotalCents: 30000, PaidCents: 30000, Version: 6, CreatedAt: now.Add(-3 * time.Hour).UnixMilli(),
	}
	store.custRows["ord-3"] = &CustomerOrderRow{
		ID: "ord-3", OrderNo: "GC202612260003", CustomerID: "cust-2", CountyID: "county-1",
		SkuCode: "CARE_DAY", SkuName: "全天陪护", Category: "CARE", Status: string(domain.StatusInService),
		TotalCents: 30000, PaidCents: 30000, ServiceCents: 30000,
		CreatedAt: now.Add(-3 * time.Hour).UnixMilli(), UpdatedAt: now.Add(-3 * time.Hour).UnixMilli(),
		HospitalName: "青禾县人民医院", Campus: "住院部", CustomerName: "刘志强",
		PatientSnapshot: string(snap), ReviewTagsJSON: "[]",
	}

	checker := &fakeCaregiverChecker{}
	svc := NewCaregiverService(store, store, checker, fakePhoneDecryptor{})
	return &caregiverSvcFixture{
		svc: svc, store: store, checker: checker, nowMs: now.UnixMilli(), startCST: base,
		p: httptransport.Principal{
			UserID: "01CAREGIVER00000000000001", ActorType: actor.TypeCaregiver, RoleCode: "caregiver",
			Channel: "caregiver", CountyID: "county-1", CaregiverID: cgSelf, Name: "张守兰",
		},
		otherP: httptransport.Principal{
			UserID: "01CAREGIVER00000000000002", ActorType: actor.TypeCaregiver, RoleCode: "caregiver",
			Channel: "caregiver", CountyID: "county-1", CaregiverID: cgOther, Name: "王秀英",
		},
	}
}

// startOfCSTDay returns the unix-ms of dayOffset days after base at hh:mm CST.
func startOfCSTDay(base time.Time, dayOffset, hh, mm int) int64 {
	cst := time.FixedZone("CST", 8*60*60)
	d := base.In(cst).AddDate(0, 0, dayOffset)
	return time.Date(d.Year(), d.Month(), d.Day(), hh, mm, 0, 0, cst).UnixMilli()
}

func TestCaregiverServiceScopeComesFromSessionOnly(t *testing.T) {
	f := newCaregiverSvcFixture(t)
	ctx := context.Background()
	// A principal whose session never resolved to a caregiver archive must not reach any query.
	loose := httptransport.Principal{UserID: "01CAREGIVER00000000000001", ActorType: actor.TypeCaregiver, Channel: "caregiver"}

	_, err := f.svc.ListOffers(ctx, loose, "", 20)
	wantAppCode(t, err, errs.CodeUnauthorized, http.StatusUnauthorized)
	_, err = f.svc.AcceptOffer(ctx, loose, "asg-1", RequestMeta{})
	wantAppCode(t, err, errs.CodeUnauthorized, http.StatusUnauthorized)
	_, err = f.svc.RejectOffer(ctx, loose, "asg-1", "时间冲突", RequestMeta{})
	wantAppCode(t, err, errs.CodeUnauthorized, http.StatusUnauthorized)
	_, err = f.svc.ListTasks(ctx, loose, "", "", 20)
	wantAppCode(t, err, errs.CodeUnauthorized, http.StatusUnauthorized)
	_, err = f.svc.TaskDetail(ctx, loose, "ord-1")
	wantAppCode(t, err, errs.CodeUnauthorized, http.StatusUnauthorized)

	// The isolation key is taken from the session even when a caller tries to smuggle another id.
	if n := len(f.store.listOffersQ); n != 0 {
		t.Fatalf("no query may run without a resolved caregiver id, got %d", n)
	}
}

func TestCaregiverListOffers(t *testing.T) {
	f := newCaregiverSvcFixture(t)
	res, err := f.svc.ListOffers(context.Background(), f.p, "", 50)
	if err != nil {
		t.Fatalf("list offers: %v", err)
	}
	// asg-2 is ACCEPTED (not an invitation) and asg-3 belongs to another caregiver.
	if len(res) != 1 {
		t.Fatalf("want 1 actionable offer, got %d: %+v", len(res), res)
	}
	o := res[0]
	if o.ID != "asg-1" || o.CategoryLabel != "陪诊" || o.CategoryFilter != "ESCORT" || o.Title != "半天陪诊" {
		t.Fatalf("unexpected identity fields: %+v", o)
	}
	if o.TimeLabel != "明天 上午 09:00–12:00" || o.DurationHours != 3 {
		t.Fatalf("unexpected time fields: %q / %d", o.TimeLabel, o.DurationHours)
	}
	if o.Location != "青禾县人民医院 · 门诊楼" {
		t.Fatalf("unexpected location: %q", o.Location)
	}
	// order_items sum wins over the order total; platformFeeCents stays 0 because the cut is only
	// created at 完成计提, not because no rate source exists（费率现在在 platform_fee_settings）。
	if o.PayCents != 12000 || o.OrderPaidCents != 12800 || o.PlatformFeeCents != 0 || o.PayNote != "以结算单为准" {
		t.Fatalf("unexpected pay fields: %+v", o)
	}
	if o.PatientName != "李**" || o.PatientLine != "68岁 · 女 · 高风险" {
		t.Fatalf("unexpected patient line: %+v", o)
	}
	if o.RequirementLine != "需护理员等级证 · 老人耳背" {
		t.Fatalf("unexpected requirement line: %q", o.RequirementLine)
	}
	if o.ExpiresAtMs != f.nowMs+int64(30*time.Minute/time.Millisecond) {
		t.Fatalf("expiresAtMs = %d, want %d", o.ExpiresAtMs, f.nowMs+int64(30*time.Minute/time.Millisecond))
	}
	if o.DistanceKm != 0 || len(o.Tags) != 0 || o.UrgentTag != nil || !o.RequiresCareAide {
		t.Fatalf("unexpected placeholder fields: %+v", o)
	}
	// The client model is a bare list: the body must marshal as a JSON array.
	raw, err := json.Marshal(res)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if !strings.HasPrefix(string(raw), "[") {
		t.Fatalf("offers body must be an array, got %s", raw)
	}
	// tags always serializes as an array (never null); the nullable urgentTag is omitted.
	if !strings.Contains(string(raw), `"tags":[]`) {
		t.Fatalf("tags must serialize as an empty array, got %s", raw)
	}
	if strings.Contains(string(raw), `"urgentTag"`) {
		t.Fatalf("unset urgentTag must be omitted, got %s", raw)
	}
	if len(f.store.listOffersQ) != 1 || !strings.HasPrefix(f.store.listOffersQ[0], cgSelf+"||50") {
		t.Fatalf("want one scoped query, got %v", f.store.listOffersQ)
	}
}

func TestCaregiverAcceptOffer(t *testing.T) {
	f := newCaregiverSvcFixture(t)
	ctx := context.Background()
	task, err := f.svc.AcceptOffer(ctx, f.p, "asg-1", RequestMeta{RequestID: "req-accept-1"})
	if err != nil {
		t.Fatalf("accept failed: %v", err)
	}
	if task.ID != "ord-1" || task.Status != string(domain.StatusAccepted) {
		t.Fatalf("accept must return the accepted task, got %+v", task)
	}
	if task.FamilyLine != "家属 陈晓梅" || task.FamilyPhoneMasked != "139****9000" {
		t.Fatalf("unexpected family fields: %+v", task)
	}
	if task.LocationLine != task.AddressLine || task.PayCents != 12000 {
		t.Fatalf("unexpected detail fields: %+v", task)
	}
	if task.SettlementStatus != "" || task.NotifyWay != "" || len(task.Tasks) != 0 || len(task.Photos) != 0 {
		t.Fatalf("A段 must not invent fulfilment data: %+v", task)
	}
	if task.CheckinAt != nil || task.ReviewStars != nil {
		t.Fatalf("unset fulfilment pointers must stay omitted: %+v", task)
	}
	if len(f.store.accepted) != 1 || f.store.accepted[0] != "asg-1" {
		t.Fatalf("want exactly one accepted assignment, got %v", f.store.accepted)
	}
	if got := f.store.orders["ord-1"].Status; got != string(domain.StatusAccepted) {
		t.Fatalf("order status = %s, want ACCEPTED", got)
	}
	// The eligibility gate is the same hard check the back-office dispatch uses.
	if len(f.checker.calls) != 1 || f.checker.calls[0] != cgSelf+"|county-1|true" {
		t.Fatalf("unexpected gate calls: %v", f.checker.calls)
	}
	logs := f.store.logs["ord-1"]
	if len(logs) != 1 {
		t.Fatalf("want one status log, got %d", len(logs))
	}
	l := logs[0]
	if l.FromStatus != string(domain.StatusAssigned) || l.ToStatus != string(domain.StatusAccepted) {
		t.Fatalf("unexpected transition: %+v", l)
	}
	if l.OperatorType != string(actor.TypeCaregiver) || l.OperatorID != f.p.UserID || l.Channel != "caregiver" {
		t.Fatalf("operator identity must be the caregiver session: %+v", l)
	}
	if l.Reason != "陪护员接受指派" || l.RequestID != "req-accept-1" || l.CreatedAt != f.nowMs {
		t.Fatalf("unexpected log payload: %+v", l)
	}
	if len(task.Timeline) != 1 || !task.Timeline[0].Current {
		t.Fatalf("timeline should mark the accepted step current: %+v", task.Timeline)
	}

	// A second accept after ACCEPTED is a state conflict, not a silent success.
	_, err = f.svc.AcceptOffer(ctx, f.p, "asg-1", RequestMeta{})
	wantAppCode(t, err, errs.CodeDispatchOfferExpired, http.StatusConflict)
}

// Row isolation: another caregiver's invitation answers 404, and no write happens.
func TestCaregiverOfferOwnershipIs404(t *testing.T) {
	f := newCaregiverSvcFixture(t)
	ctx := context.Background()

	_, err := f.svc.AcceptOffer(ctx, f.p, "asg-3", RequestMeta{})
	wantAppCode(t, err, errs.CodeNotFound, http.StatusNotFound)
	_, err = f.svc.RejectOffer(ctx, f.p, "asg-3", "时间冲突", RequestMeta{})
	wantAppCode(t, err, errs.CodeNotFound, http.StatusNotFound)
	_, err = f.svc.AcceptOffer(ctx, f.p, "asg-unknown", RequestMeta{})
	wantAppCode(t, err, errs.CodeNotFound, http.StatusNotFound)
	if len(f.store.accepted) != 0 || len(f.store.logs["ord-1"]) != 0 {
		t.Fatalf("a foreign invitation must not be writable: accepted=%v logs=%v", f.store.accepted, f.store.logs["ord-1"])
	}
	if len(f.checker.calls) != 0 {
		t.Fatalf("the gate must not run for a 404, got %v", f.checker.calls)
	}
}

// Expired invitations answer 409 / 43002 before any write.
func TestCaregiverAcceptExpiredOffer(t *testing.T) {
	f := newCaregiverSvcFixture(t)
	f.store.assignments[0].ExpiresAt = f.nowMs - 1
	_, err := f.svc.AcceptOffer(context.Background(), f.p, "asg-1", RequestMeta{})
	wantAppCode(t, err, errs.CodeDispatchOfferExpired, http.StatusConflict)
	if len(f.store.accepted) != 0 || len(f.checker.calls) != 0 {
		t.Fatalf("an expired offer must not reach the gate or write: %v / %v", f.store.accepted, f.checker.calls)
	}
}

// A stale invitation on an order that already moved on (cancelled by the station, assignment left
// OFFERED) must be refused by the locked order row, before the eligibility gate runs.
func TestCaregiverAcceptStaleOfferOrderMovedOn(t *testing.T) {
	f := newCaregiverSvcFixture(t)
	ctx := context.Background()

	_, err := f.svc.AcceptOffer(ctx, f.p, "asg-5", RequestMeta{})
	wantAppCode(t, err, errs.CodeDispatchOfferExpired, http.StatusConflict)
	if len(f.store.accepted) != 0 || len(f.store.logs["ord-4"]) != 0 {
		t.Fatalf("a stale invitation must not be writable: %v / %v", f.store.accepted, f.store.logs["ord-4"])
	}
	if len(f.checker.calls) != 0 {
		t.Fatalf("the gate must not run for a dead order, got %v", f.checker.calls)
	}
	if f.store.orders["ord-4"].Status != string(domain.StatusCancelled) {
		t.Fatalf("order status must stay CANCELLED, got %s", f.store.orders["ord-4"].Status)
	}
	// The list query itself never offers it (o.status = 'ASSIGNED' in the WHERE).
	offers, err := f.svc.ListOffers(ctx, f.p, "", 50)
	if err != nil {
		t.Fatalf("list offers: %v", err)
	}
	for _, o := range offers {
		if o.ID == "asg-5" {
			t.Fatalf("a stale invitation must not be listed: %+v", offers)
		}
	}
}

// The gate's rejection (43001) must propagate unchanged and leave the invitation offerable.
func TestCaregiverAcceptBlockedByEligibility(t *testing.T) {
	f := newCaregiverSvcFixture(t)
	f.checker.err = errs.New(errs.CodeCaregiverNotEligible, http.StatusUnprocessableEntity, "资质已过期", nil)
	_, err := f.svc.AcceptOffer(context.Background(), f.p, "asg-1", RequestMeta{})
	wantAppCode(t, err, errs.CodeCaregiverNotEligible, http.StatusUnprocessableEntity)
	if len(f.store.accepted) != 0 {
		t.Fatalf("eligibility failure must not flip the assignment, got %v", f.store.accepted)
	}
	if a := f.store.assignments[0]; a.Status != "OFFERED" {
		t.Fatalf("assignment status = %s, want OFFERED", a.Status)
	}
}

// Two concurrent accepts of one invitation: exactly one wins, the loser sees 409 / 43002. The barrier
// forces both accepts to hold the same OFFERED row and the same order version, so the arm measures the
// database-level conditional update instead of the in-transaction pre-check that a serialised schedule
// would hit first.
func TestCaregiverAcceptConcurrentSingleWinner(t *testing.T) {
	f := newCaregiverSvcFixture(t)
	ctx := context.Background()

	const racers = 2
	arrivals := &sync.WaitGroup{}
	arrivals.Add(racers)
	release := make(chan struct{})
	f.store.raceGate, f.store.raceRelease = arrivals, release
	go func() { arrivals.Wait(); close(release) }()

	var wg sync.WaitGroup
	start := make(chan struct{})
	errsOut := make([]error, racers)
	for i := 0; i < racers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-start
			_, err := f.svc.AcceptOffer(ctx, f.p, "asg-1", RequestMeta{})
			errsOut[idx] = err
		}(i)
	}
	close(start)
	wg.Wait()

	// Witness that the race really happened: both accepts must have reached the UPDATE. If the fake (or
	// the scheduler) serialised them, the loser would stop at the pre-check and this count would be 1.
	if f.store.acceptAttempts != racers {
		t.Fatalf("every racer must reach the conditional UPDATE, attempts=%d want %d", f.store.acceptAttempts, racers)
	}
	wins, conflicts := 0, 0
	for _, err := range errsOut {
		if err == nil {
			wins++
			continue
		}
		wantAppCode(t, err, errs.CodeDispatchOfferExpired, http.StatusConflict)
		conflicts++
	}
	if wins != 1 || conflicts != 1 {
		t.Fatalf("want exactly one winner, got wins=%d conflicts=%d (%v)", wins, conflicts, errsOut)
	}
	if len(f.store.accepted) != 1 {
		t.Fatalf("the conditional update must run once, got %v", f.store.accepted)
	}
	if len(f.store.logs["ord-1"]) != 1 {
		t.Fatalf("one accept must log one transition, got %d", len(f.store.logs["ord-1"]))
	}
}

func TestCaregiverRejectOffer(t *testing.T) {
	f := newCaregiverSvcFixture(t)
	ctx := context.Background()

	_, err := f.svc.RejectOffer(ctx, f.p, "asg-1", "   ", RequestMeta{})
	wantAppCode(t, err, errs.CodeValidation, http.StatusUnprocessableEntity)
	if len(f.store.rejectText) != 0 {
		t.Fatalf("a missing reason must not reject anything: %v", f.store.rejectText)
	}

	res, err := f.svc.RejectOffer(ctx, f.p, "asg-1", " 同一时段已有订单 ", RequestMeta{RequestID: "req-reject-1"})
	if err != nil {
		t.Fatalf("reject failed: %v", err)
	}
	if res.Message == "" {
		t.Fatalf("reject must answer a display message")
	}
	if got := f.store.assignments[0].Status; got != "REJECTED" {
		t.Fatalf("assignment status = %s, want REJECTED", got)
	}
	// Trimmed before persisting, and the order returns to the dispatch pool (reject -> 改派).
	if f.store.rejectText["asg-1"] != "同一时段已有订单" {
		t.Fatalf("reject reason = %q", f.store.rejectText["asg-1"])
	}
	if got := f.store.orders["ord-1"].Status; got != string(domain.StatusDispatching) {
		t.Fatalf("order status = %s, want DISPATCHING", got)
	}
	l := f.store.logs["ord-1"][0]
	if l.ToStatus != string(domain.StatusDispatching) || l.Reason != "陪护员拒单：同一时段已有订单" {
		t.Fatalf("unexpected status log: %+v", l)
	}
	if l.OperatorType != string(actor.TypeCaregiver) || l.Channel != "caregiver" || l.OperatorID != f.p.UserID {
		t.Fatalf("unexpected operator: %+v", l)
	}
	// A rejected invitation is no longer visible to the caregiver (EXISTS only OFFERED/ACCEPTED).
	offers, err := f.svc.ListOffers(ctx, f.p, "", 50)
	if err != nil {
		t.Fatalf("list after reject: %v", err)
	}
	if len(offers) != 0 {
		t.Fatalf("rejected offer must disappear, got %+v", offers)
	}
	tasks, err := f.svc.ListTasks(ctx, f.p, string(domain.StatusAssigned), "", 20)
	if err != nil {
		t.Fatalf("tasks after reject: %v", err)
	}
	if len(tasks.Items) != 0 {
		t.Fatalf("a reassigned-away order must not stay in the task list: %+v", tasks.Items)
	}
	// A repeat reject of the same invitation is a conflict, not a second DISPATCHING transition.
	_, err = f.svc.RejectOffer(ctx, f.p, "asg-1", "重复拒单", RequestMeta{})
	wantAppCode(t, err, errs.CodeDispatchOfferExpired, http.StatusConflict)
}

func TestCaregiverRejectReasonMaxLength(t *testing.T) {
	f := newCaregiverSvcFixture(t)
	_, err := f.svc.RejectOffer(context.Background(), f.p, "asg-1", strings.Repeat("长", maxReasonRunes+1), RequestMeta{})
	wantAppCode(t, err, errs.CodeValidation, http.StatusUnprocessableEntity)
	if len(f.store.rejectText) != 0 {
		t.Fatalf("over-long reason must be rejected before write: %v", f.store.rejectText)
	}
}

func TestCaregiverListTasks(t *testing.T) {
	f := newCaregiverSvcFixture(t)
	ctx := context.Background()

	res, err := f.svc.ListTasks(ctx, f.p, "", "", 20)
	if err != nil {
		t.Fatalf("list tasks: %v", err)
	}
	want := strings.Join(ongoingCaregiverStatuses, ",")
	if len(f.store.tasksQ) != 1 || !strings.Contains(f.store.tasksQ[0], "|"+want+"|") {
		t.Fatalf("default status set = %v, want %q", f.store.tasksQ, want)
	}
	// ord-1 is ASSIGNED (ongoing) and assigned to this caregiver; ord-2 is COMPLETED and ord-3
	// belongs to another caregiver, so neither may appear.
	if len(res.Items) != 1 || res.Items[0].ID != "ord-1" {
		t.Fatalf("unexpected default list payload: %+v", res.Items)
	}
	if res.NextCursor != "" || res.HasMore {
		t.Fatalf("unexpected pagination payload: %+v", res)
	}
	if res.Items == nil {
		t.Fatalf("items must marshal as [] not null")
	}
	other, err := f.svc.ListTasks(ctx, f.otherP, "", "", 20)
	if err != nil {
		t.Fatalf("other caregiver list: %v", err)
	}
	// created_at DESC: ord-1 (2h ago) before ord-3 (3h ago); neither of cgSelf's rows leaks in.
	if len(other.Items) != 2 || other.Items[0].ID != "ord-1" || other.Items[1].ID != "ord-3" {
		t.Fatalf("the other caregiver must see their own rows only: %+v", other.Items)
	}

	history, err := f.svc.ListTasks(ctx, f.p, "completed", "", 20)
	if err != nil {
		t.Fatalf("history list: %v", err)
	}
	if len(history.Items) != 1 || history.Items[0].ID != "ord-2" {
		t.Fatalf("want the completed task, got %+v", history.Items)
	}
	item := history.Items[0]
	if !item.History || item.StatusLabel == "" {
		t.Fatalf("terminal rows must be flagged history: %+v", item)
	}
	if item.CheckinAt == nil || item.CheckinDistanceM == nil || *item.CheckinDistanceM != 120 {
		t.Fatalf("checkin snapshot missing: %+v", item)
	}
	if item.ReviewStars == nil || *item.ReviewStars != 5 || item.ReviewText == nil || *item.ReviewText != "很细心" {
		t.Fatalf("review snapshot missing: %+v", item)
	}
	if len(item.Timeline) != 2 || item.Timeline[0].Done != true || item.Timeline[1].Current != false {
		t.Fatalf("timeline state flags wrong: %+v", item.Timeline)
	}
	if item.PayCents != 26000 {
		t.Fatalf("payCents must fall back to the order total without order_items, got %d", item.PayCents)
	}

	_, err = f.svc.ListTasks(ctx, f.p, "BOGUS", "", 20)
	ae := wantAppCode(t, err, errs.CodeValidation, http.StatusUnprocessableEntity)
	fields, ok := ae.Body.(map[string]any)["fields"].([]map[string]string)
	if !ok || len(fields) != 1 || fields[0]["field"] != "status" {
		t.Fatalf("want a field-scoped status error, got %#v", ae.Body)
	}
}

func TestCaregiverTaskDetail(t *testing.T) {
	f := newCaregiverSvcFixture(t)
	ctx := context.Background()

	detail, err := f.svc.TaskDetail(ctx, f.p, "ord-1")
	if err != nil {
		t.Fatalf("detail failed: %v", err)
	}
	if detail.ID != "ord-1" || detail.OrderNo != "GC202612260001" || detail.StatusLabel == "" {
		t.Fatalf("unexpected detail: %+v", detail)
	}
	if detail.SkuName != "半天陪诊" || detail.HospitalName != "青禾县人民医院" || detail.Campus != "门诊楼" {
		t.Fatalf("unexpected detail identity: %+v", detail)
	}
	if detail.AddressLine != detail.LocationLine || detail.PatientNote != "老人耳背" {
		t.Fatalf("detail location/note mismatch: %+v", detail)
	}
	if detail.TimeLabel != "明天 上午 09:00–12:00" || detail.ScheduledStartAt == 0 {
		t.Fatalf("unexpected detail time: %+v", detail)
	}
	if detail.History {
		t.Fatalf("an ongoing order must not be flagged history: %+v", detail)
	}
	// ord-3 is the other caregiver's order: 404, not 403, so existence is not revealed.
	_, err = f.svc.TaskDetail(ctx, f.p, "ord-3")
	if err == nil {
		t.Fatalf("another caregiver's order must not be readable")
	}
	wantAppCode(t, err, errs.CodeNotFound, http.StatusNotFound)

	// The same row is readable by its own caregiver (isolation is per-assignment, not a blanket block).
	own, err := f.svc.TaskDetail(ctx, f.otherP, "ord-3")
	if err != nil {
		t.Fatalf("owner detail failed: %v", err)
	}
	if own.ID != "ord-3" || own.Status != string(domain.StatusInService) {
		t.Fatalf("unexpected owner detail: %+v", own)
	}

	// Unknown orders answer 404 as well.
	_, err = f.svc.TaskDetail(ctx, f.p, "ord-missing")
	wantAppCode(t, err, errs.CodeNotFound, http.StatusNotFound)
}

// TestCaregiverAcceptLosesTheConditionalUpdate covers the layer TestCaregiverAcceptConcurrentSingleWinner
// cannot reach: the fake serialises every method, so the losing goroutine is always stopped by the
// in-transaction pre-check and never executes the UPDATE. This test puts the transaction in the state the
// conditional UPDATE exists for — a concurrent accept committed between our SELECT and our UPDATE — and
// requires the service to refuse anyway.
func TestCaregiverAcceptLosesTheConditionalUpdate(t *testing.T) {
	f := newCaregiverSvcFixture(t)
	ctx := context.Background()
	f.store.acceptUpdateLoses = true

	_, err := f.svc.AcceptOffer(ctx, f.p, "asg-1", RequestMeta{})
	wantAppCode(t, err, errs.CodeDispatchOfferExpired, http.StatusConflict)
	if f.store.acceptAttempts != 1 {
		t.Fatalf("the guard must be reached, attempts=%d", f.store.acceptAttempts)
	}
	if len(f.store.accepted) != 0 {
		t.Fatalf("a lost UPDATE must not report a win: %v", f.store.accepted)
	}
	if f.store.orders["ord-1"].Status != string(domain.StatusAssigned) {
		t.Fatalf("a lost UPDATE must not advance the order, got %s", f.store.orders["ord-1"].Status)
	}
	if len(f.store.logs["ord-1"]) != 0 {
		t.Fatalf("a lost UPDATE must not write the timeline, got %d rows", len(f.store.logs["ord-1"]))
	}
}

// TestCaregiverAcceptRechecksAssignmentOwner covers the in-transaction ownership re-check, which the
// read-side GetOffer filter otherwise makes unreachable: the invitation row is re-read by id inside the
// transaction, so it must be re-checked there instead of trusting the earlier filtered read.
func TestCaregiverAcceptRechecksAssignmentOwner(t *testing.T) {
	f := newCaregiverSvcFixture(t)
	ctx := context.Background()
	f.store.assignmentForeignRow = true

	_, err := f.svc.AcceptOffer(ctx, f.p, "asg-1", RequestMeta{})
	wantAppCode(t, err, errs.CodeNotFound, http.StatusNotFound)
	if f.store.acceptAttempts != 0 {
		t.Fatalf("a foreign invitation must never be flipped, attempts=%d", f.store.acceptAttempts)
	}
	if len(f.store.accepted) != 0 || len(f.store.logs["ord-1"]) != 0 {
		t.Fatalf("a foreign invitation must not be written or logged: %v / %v", f.store.accepted, f.store.logs["ord-1"])
	}
	if f.store.orders["ord-1"].Status != string(domain.StatusAssigned) {
		t.Fatalf("the order must stay with the station, got %s", f.store.orders["ord-1"].Status)
	}
}
