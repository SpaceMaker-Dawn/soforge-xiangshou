package application

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"guard-care/internal/modules/order/domain"
	"guard-care/internal/shared/kernel/actor"
	"guard-care/internal/shared/kernel/clock"
	"guard-care/internal/shared/kernel/errs"
	"guard-care/internal/shared/kernel/geo"
	httptransport "guard-care/internal/shared/transport/http"
)

// fulfilFake is the B 段 fake for the fulfilment write surface. Every method mirrors the statement it
// stands for in infrastructure/tx.go (conditional UPDATE + version/status guard + CHECK constraint), so
// a production-side mutation of any of those guards turns these tests red.
type fulfilFake struct {
	*caregiverStoreFake

	recordRaw map[string]*ServiceRecordRow // the service_records table, keyed by order_id
	locations []LocationInsertRow
	incidents []*IncidentRow
	audits    []AuditEntry

	fence    *FenceCentreRow // nil = no hospital coordinate on record (the degraded fence case)
	tmpl     string          // service_skus.task_template JSON
	notOwned bool            // simulate 改派 landing after the read-side ownership check
	// commitAfterLock models a concurrent writer committing between the locked read and the guarded
	// UPDATE, which is the only way a mutex-serialised fake can make the version guard fail.
	commitAfterLock bool
	calls           []string
	// recordReadHold models the latency of the service_records SELECT: with it set, every racer reads the
	// record before the winner can insert one, so the arm below tests the version guard instead of the
	// "该订单已完成到院签到" backstop that sits further down the transaction.
	raceGate       *sync.WaitGroup // when set, every locked read parks here until all racers have read: the arm tests the real "two transactions hold the same version" interleaving instead of leaving it to the scheduler
	raceRelease    chan struct{}
	recordReadHold time.Duration
	recordInserts  int // how many INSERTs on service_records actually ran
}

func (f *fulfilFake) LockOrder(ctx context.Context, id string) (*domain.Order, error) {
	locked, err := f.caregiverStoreFake.LockOrder(ctx, id)
	if err != nil || locked == nil {
		return locked, err
	}
	if f.raceGate != nil {
		f.raceGate.Done()
		<-f.raceRelease
	}
	if f.commitAfterLock {
		// The competing commit is its own statement: lock it, never the SELECT FOR UPDATE above (the
		// base fake already did), so the fake does not serialise the window the version guard exists for.
		f.mu.Lock()
		f.orders[id].Version++
		f.mu.Unlock()
	}
	return locked, nil
}

func newFulfilFake(base *caregiverStoreFake) *fulfilFake {
	return &fulfilFake{
		caregiverStoreFake: base,
		recordRaw:          map[string]*ServiceRecordRow{},
		tmpl:               `["确认患者身份","核对服务内容","服务过程留痕","提交交接单"]`,
	}
}

// --- FulfillmentStore ---

func (f *fulfilFake) FenceCentre(_ context.Context, countyID, hospitalName string, hospitalIDs ...string) (*FenceCentreRow, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "fence|"+countyID+"|"+hospitalName)
	if f.fence == nil {
		return nil, nil
	}
	cp := *f.fence
	return &cp, nil
}

func (f *fulfilFake) TaskTemplate(_ context.Context, skuCode string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "tmpl|"+skuCode)
	return f.tmpl, nil
}

func (f *fulfilFake) CaregiverOnOrder(_ context.Context, orderID, caregiverID string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.owned(orderID, caregiverID), nil
}

func (f *fulfilFake) owned(orderID, caregiverID string) bool {
	for _, a := range f.assignments {
		if a.OrderID == orderID && a.CaregiverID == caregiverID && a.Status == "ACCEPTED" {
			return true
		}
	}
	return false
}

func (f *fulfilFake) ServiceRecord(_ context.Context, orderID string) (*ServiceRecordRow, error) {
	if f.recordReadHold > 0 {
		time.Sleep(f.recordReadHold)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	rec := f.recordRaw[orderID]
	if rec == nil {
		return nil, nil
	}
	cp := *rec
	return &cp, nil
}

// --- FulfillmentTxRunner / FulfillmentTx ---

func (f *fulfilFake) WithinFulfillmentTx(ctx context.Context, fn func(FulfillmentTx) error) error {
	return fn(f)
}

func (f *fulfilFake) CaregiverAssignmentOwned(_ context.Context, orderID, caregiverID string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.notOwned {
		return false, nil
	}
	return f.owned(orderID, caregiverID), nil
}

// CheckinAdvance mirrors the two UPDATE statements of txStore.CheckinAdvance, including the
// `status IN ('ACCEPTED','EN_ROUTE')` guard on the arrival write.
func (f *fulfilFake) CheckinAdvance(_ context.Context, orderID string, expectedVersion int, distanceM int, nowMs int64) ([]domain.Status, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	order := f.orders[orderID]
	if order == nil || order.Version != expectedVersion {
		return nil, false, nil
	}
	hops := make([]domain.Status, 0, 2)
	if order.Status == string(domain.StatusAccepted) {
		order.Status = string(domain.StatusEnRoute)
		order.Version++
		hops = append(hops, domain.StatusEnRoute)
	}
	if order.Status != string(domain.StatusAccepted) && order.Status != string(domain.StatusEnRoute) {
		return hops, false, nil
	}
	order.Status = string(domain.StatusInService)
	order.ActualCheckinAt = nowMs
	order.UpdatedAt = nowMs
	order.Version++
	// orders is the base table; custRows stands for the order view the read surface queries.
	if row := f.custRows[orderID]; row != nil {
		row.Status = order.Status
		row.ActualCheckinAt = nowMs
		row.CheckinDistanceM = distanceM
		row.Version = order.Version
	}
	return append(hops, domain.StatusInService), true, nil
}

func (f *fulfilFake) LockServiceRecord(ctx context.Context, orderID string) (*ServiceRecordRow, error) {
	return f.ServiceRecord(ctx, orderID)
}

// InsertServiceRecord is the ON CONFLICT (id) DO UPDATE upsert of tx.go: it refreshes the arrival
// columns and leaves the handover columns of an existing row alone.
func (f *fulfilFake) InsertServiceRecord(_ context.Context, row *ServiceRecordRow) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.recordInserts++
	if row.Status != StatusRecordCheckedIn && row.Status != StatusRecordSubmitted {
		return chkErr("check constraint violated: " + row.Status)
	}
	stored := *row
	if existing := f.recordRaw[row.OrderID]; existing != nil {
		stored.HandoverNote = existing.HandoverNote
		stored.NotifyWay = existing.NotifyWay
		stored.SubmittedAt = existing.SubmittedAt
		stored.FamilyConfirmedAt = existing.FamilyConfirmedAt
		stored.CreatedAt = existing.CreatedAt
	}
	f.recordRaw[row.OrderID] = &stored
	return nil
}

func (f *fulfilFake) UpdateServiceRecordTasks(_ context.Context, recordID string, tasksJSON []byte, note string, nowMs int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	rec := f.byID(recordID)
	if rec == nil {
		return chkErr("no service_records row " + recordID)
	}
	rec.TasksRaw = string(tasksJSON)
	rec.Note = note
	rec.UpdatedAt = nowMs
	return nil
}

// MarkRecordSubmitted is the conditional UPDATE (status='CHECKED_IN' AND submitted_at=0).
func (f *fulfilFake) MarkRecordSubmitted(_ context.Context, recordID, handoverNote, notifyWay string, nowMs int64) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	rec := f.byID(recordID)
	if rec == nil || rec.Status != StatusRecordCheckedIn || rec.SubmittedAt != 0 {
		return false, nil
	}
	rec.Status = StatusRecordSubmitted
	rec.HandoverNote = handoverNote
	rec.NotifyWay = notifyWay
	rec.SubmittedAt = nowMs
	rec.UpdatedAt = nowMs
	return true, nil
}

func (f *fulfilFake) AdvanceOrderStatus(_ context.Context, orderID string, expectedVersion int, from, to domain.Status, nowMs int64) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	order := f.orders[orderID]
	if order == nil || order.Version != expectedVersion || order.Status != string(from) {
		return false, nil
	}
	order.Status = string(to)
	order.UpdatedAt = nowMs
	order.Version++
	if row := f.custRows[orderID]; row != nil {
		row.Status = order.Status
		row.Version = order.Version
	}
	return true, nil
}

func (f *fulfilFake) InsertLocations(_ context.Context, rows []LocationInsertRow) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.locations = append(f.locations, rows...)
	return nil
}

func (f *fulfilFake) byID(recordID string) *ServiceRecordRow {
	for _, rec := range f.recordRaw {
		if rec != nil && rec.ID == recordID {
			return rec
		}
	}
	return nil
}

// --- IncidentStore / AuditRecorder, the two surfaces of the shared incident producer ---

func (f *fulfilFake) InsertIncident(_ context.Context, row *IncidentRow) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if row.Status != "OPEN" {
		return chkErr("check constraint violated: " + row.Status)
	}
	f.incidents = append(f.incidents, row)
	return nil
}

// HasOtherOpenIncident keeps the fake's view of incidents open-ended for the PRE-37 compensation guard.
// No fixture here wires a freezer, so the compensation path never runs in these cases.
func (f *fulfilFake) HasOtherOpenIncident(_ context.Context, orderID, exceptID string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, row := range f.incidents {
		if row != nil && row.OrderID == orderID && row.ID != exceptID && row.Status != "CLOSED" {
			return true, nil
		}
	}
	return false, nil
}

func (f *fulfilFake) Record(_ context.Context, e AuditEntry) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.audits = append(f.audits, e)
	return nil
}

type chkErr string

func (e chkErr) Error() string { return string(e) }

// --- fixture ---

// newFulfilFixture builds the fulfilment service over one accepted order (ord-1, ACCEPTED) with a
// hospital coordinate on record, plus ord-9 which another caregiver holds and must never be reachable.
func newFulfilFixture(t *testing.T) (*CaregiverFulfillmentService, *fulfilFake, httptransport.Principal) {
	t.Helper()
	base := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC) // 18:00 CST
	now := base
	clock.SetForTest(func() time.Time { return now })
	t.Cleanup(func() { clock.SetForTest(func() time.Time { return time.Now() }) })

	snap, _ := json.Marshal(map[string]any{"patientId": "pat-1", "name": "李**", "gender": "女", "birthYear": 1958})
	store := &caregiverStoreFake{
		fakeCustomerStore: newFakeCustomerStore(),
		careAide:          map[string]bool{"ord-1": false},
		rejectText:        map[string]string{},
	}
	store.orders["ord-1"] = &domain.Order{
		ID: "ord-1", OrderNo: "GC202612260001", CustomerID: "cust-1", CountyID: "county-1",
		SkuCode: "ESCORT_HALF", Category: "ESCORT", Status: string(domain.StatusAccepted),
		TotalCents: 12800, PaidCents: 12800, Version: 4, CreatedAt: now.Add(-2 * time.Hour).UnixMilli(),
		ScheduledStartAt: now.Add(-time.Hour).UnixMilli(), ScheduledEndAt: now.Add(3 * time.Hour).UnixMilli(),
	}
	store.custRows["ord-1"] = &CustomerOrderRow{
		ID: "ord-1", OrderNo: "GC202612260001", CustomerID: "cust-1", CountyID: "county-1",
		SkuCode: "ESCORT_HALF", SkuName: "半天陪诊", Category: "ESCORT", Status: string(domain.StatusAccepted),
		PaymentStatus: "PAID", TotalCents: 12800, PaidCents: 12800, ServiceCents: 12000,
		ScheduledStartAt: now.Add(-time.Hour).UnixMilli(), ScheduledEndAt: now.Add(3 * time.Hour).UnixMilli(),
		HospitalName: "青禾县人民医院", Campus: "门诊楼", CustomerName: "陈晓梅",
		PatientSnapshot: string(snap), ReviewTagsJSON: "[]", Version: 4,
		CreatedAt: now.Add(-2 * time.Hour).UnixMilli(), UpdatedAt: now.Add(-2 * time.Hour).UnixMilli(),
	}
	// Accepted by another caregiver: invisible through the caregiver read surface.
	store.orders["ord-9"] = &domain.Order{
		ID: "ord-9", OrderNo: "GC202612260009", CountyID: "county-1", Status: string(domain.StatusAccepted), Version: 1,
	}
	store.custRows["ord-9"] = &CustomerOrderRow{
		ID: "ord-9", OrderNo: "GC202612260009", CountyID: "county-1", Status: string(domain.StatusAccepted),
		HospitalName: "青禾县人民医院", ReviewTagsJSON: "[]", TotalCents: 12800,
	}
	// An invitation this caregiver never accepted: caregiverOrderFilter admits OFFERED rows, so the read
	// surface returns this order while no fulfilment write is allowed on it. This is the only state that
	// separates the two guards inside mustOwnOrder.
	store.orders["ord-7"] = &domain.Order{
		ID: "ord-7", OrderNo: "GC202612260007", CountyID: "county-1", Status: string(domain.StatusAssigned), Version: 1,
	}
	store.custRows["ord-7"] = &CustomerOrderRow{
		ID: "ord-7", OrderNo: "GC202612260007", CountyID: "county-1", Status: string(domain.StatusAssigned),
		SkuCode: "ESCORT_HALF", HospitalName: "青禾县人民医院", ReviewTagsJSON: "[]", TotalCents: 12800,
	}
	store.assignments = []*AssignmentRow{
		{ID: "asg-1", OrderID: "ord-1", CaregiverID: cgSelf, Status: "ACCEPTED", OfferedAt: 1, ExpiresAt: 1 << 62, AcceptedAt: 1},
		{ID: "asg-9", OrderID: "ord-9", CaregiverID: cgOther, Status: "ACCEPTED", OfferedAt: 1, ExpiresAt: 1 << 62, AcceptedAt: 1},
		{ID: "asg-7", OrderID: "ord-7", CaregiverID: cgSelf, Status: "OFFERED", OfferedAt: 1, ExpiresAt: 1 << 62},
	}

	ff := newFulfilFake(store)
	ff.fence = &FenceCentreRow{ID: "hosp-1", Name: "青禾县人民医院", Lat: 30.25, Lng: 120.15}
	tasks := NewCaregiverService(ff, ff, &fakeCaregiverChecker{}, fakePhoneDecryptor{})
	// The query surface is unused on the caregiver path: report() takes the already-resolved order.
	incidents := NewIncidentService(nil, ff, ff)
	svc := NewCaregiverFulfillment(tasks, ff, ff, ff, ff, incidents, ff)
	p := httptransport.Principal{
		UserID: "acc-1", Name: "张守兰", RoleCode: "caregiver", CountyID: "county-1",
		ActorType: actor.TypeCaregiver, Channel: "caregiver", CaregiverID: cgSelf,
	}
	return svc, ff, p
}

// pointNorth returns the latitude `metres` north of the fence centre. Great-circle north-south
// distance is exactly radius * delta-latitude, so this reproduces the intended distance to the metre.
func pointNorth(metres int) float64 {
	return 30.25 + float64(metres)*180/math.Pi/geo.MeanEarthRadiusMeters
}

func hashOf(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// --- check-in ---

func TestCaregiverCheckinInsideFence(t *testing.T) {
	svc, f, p := newFulfilFixture(t)
	ctx := context.Background()

	dto, err := svc.Checkin(ctx, p, "ord-1", CheckinInput{
		Lat: pointNorth(180), Lng: 120.15, AccuracyM: 12, DistanceM: 999,
	}, RequestMeta{RequestID: "req-1"})
	if err != nil {
		t.Fatalf("checkin failed: %v", err)
	}
	if f.orders["ord-1"].Status != string(domain.StatusInService) {
		t.Fatalf("order must be IN_SERVICE after check-in, got %s", f.orders["ord-1"].Status)
	}
	if f.orders["ord-1"].ActualCheckinAt == 0 {
		t.Fatal("actual_checkin_at must be written")
	}
	rec := f.recordRaw["ord-1"]
	if rec == nil || rec.Status != StatusRecordCheckedIn || rec.CheckinAt == 0 || !rec.FenceChecked {
		t.Fatalf("unexpected service record: %+v", rec)
	}
	if rec.CaregiverID != cgSelf {
		t.Fatalf("the record must name the caregiver, got %s", rec.CaregiverID)
	}
	if rec.CheckinDistanceM < 175 || rec.CheckinDistanceM > 185 {
		t.Fatalf("the server must recompute the distance, got %d m", rec.CheckinDistanceM)
	}
	if rec.CheckinDistanceM == 999 {
		t.Fatal("the client-reported distance must never be stored")
	}
	if rec.CheckinLat != pointNorth(180) || rec.CheckinLng != 120.15 {
		t.Fatalf("the arrival fix must be persisted: %+v", rec)
	}
	// ACCEPTED -> EN_ROUTE -> IN_SERVICE writes one order_status_logs row per documented hop.
	logs := f.logs["ord-1"]
	if len(logs) != 2 {
		t.Fatalf("want 2 status logs (EN_ROUTE + IN_SERVICE), got %d: %+v", len(logs), logs)
	}
	if logs[0].FromStatus != string(domain.StatusAccepted) || logs[0].ToStatus != string(domain.StatusEnRoute) {
		t.Fatalf("unexpected first hop: %+v", logs[0])
	}
	if logs[1].FromStatus != string(domain.StatusEnRoute) || logs[1].ToStatus != string(domain.StatusInService) {
		t.Fatalf("unexpected second hop: %+v", logs[1])
	}
	for _, l := range logs {
		if l.OperatorType != string(actor.TypeCaregiver) || l.OperatorID != p.UserID || l.Channel != "caregiver" {
			t.Fatalf("the timeline actor must be the caregiver: %+v", l)
		}
	}
	if dto.Status != string(domain.StatusInService) || dto.CheckinAt == nil || *dto.CheckinAt == 0 {
		t.Fatalf("check-in must answer with the refreshed task payload: %+v", dto)
	}
	if len(dto.Tasks) != 4 || dto.Tasks[0].ID != "t1" || dto.Tasks[3].ID != "t4" {
		t.Fatalf("the task snapshot must come from the SKU template: %+v", dto.Tasks)
	}
	if dto.DistanceM != rec.CheckinDistanceM {
		t.Fatalf("payload distance must be the stored server distance: %d vs %d", dto.DistanceM, rec.CheckinDistanceM)
	}
	if len(f.audits) != 1 || f.audits[0].Action != checkinAuditAction {
		t.Fatalf("check-in audit missing: %+v", f.audits)
	}
	detail := f.audits[0].Detail
	if detail["clientDistanceM"] != 999 || detail["distanceM"] != rec.CheckinDistanceM || detail["fenceChecked"] != true {
		t.Fatalf("the audit must record both distances and the fence outcome: %+v", detail)
	}
	if detail["fenceCentre"] != "青禾县人民医院" || detail["accuracyM"] != 12 {
		t.Fatalf("unexpected audit detail: %+v", detail)
	}
	if _, ok := detail["lat"]; ok {
		t.Fatal("coordinates must not be copied into the audit trail")
	}
	if f.audits[0].Actor.Type != actor.TypeCaregiver {
		t.Fatalf("audit actor_type must be CAREGIVER, got %s", f.audits[0].Actor.Type)
	}
}

func TestCaregiverCheckinOutsideFenceIs43010(t *testing.T) {
	svc, f, p := newFulfilFixture(t)
	ctx := context.Background()

	_, err := svc.Checkin(ctx, p, "ord-1", CheckinInput{Lat: pointNorth(812), Lng: 120.15, DistanceM: 30}, RequestMeta{})
	ae := wantAppCode(t, err, errs.CodeCheckinOutOfGeofence, http.StatusUnprocessableEntity)
	body, ok := ae.Body.(map[string]any)
	if !ok {
		t.Fatalf("43010 must carry the distance payload, got %#v", ae.Body)
	}
	if d, _ := body["distanceM"].(int); d < 805 || d > 820 {
		t.Fatalf("body.distanceM must be the server-computed distance, got %#v", body["distanceM"])
	}
	if body["limitM"] != domain.CheckinRadiusMeters || body["canManualReview"] != true {
		t.Fatalf("unexpected 43010 body: %#v", body)
	}
	// A refused arrival writes nothing at all.
	if f.orders["ord-1"].Status != string(domain.StatusAccepted) || f.orders["ord-1"].ActualCheckinAt != 0 {
		t.Fatalf("a refused check-in must not move the order: %+v", f.orders["ord-1"])
	}
	if f.recordRaw["ord-1"] != nil || len(f.logs["ord-1"]) != 0 || len(f.audits) != 0 {
		t.Fatal("a refused check-in must not write record/log/audit")
	}
}

// The 500 m edge is inclusive: inside it passes, just past it is refused.
func TestCaregiverCheckinFenceEdge(t *testing.T) {
	for _, tc := range []struct {
		metres int
		wantOK bool
	}{{494, true}, {499, true}, {503, false}, {520, false}} {
		svc, f, p := newFulfilFixture(t)
		_, err := svc.Checkin(context.Background(), p, "ord-1", CheckinInput{Lat: pointNorth(tc.metres), Lng: 120.15}, RequestMeta{})
		if tc.wantOK && err != nil {
			t.Fatalf("%d m must pass the fence: %v", tc.metres, err)
		}
		if !tc.wantOK {
			wantAppCode(t, err, errs.CodeCheckinOutOfGeofence, http.StatusUnprocessableEntity)
			if f.recordRaw["ord-1"] != nil {
				t.Fatalf("%d m must not create a record", tc.metres)
			}
		}
	}
}

// C 段: a service place with no usable coordinate refuses the check-in instead of degrading.
// Both shapes count as "no coordinate on record": no hospitals row at all, and a row whose
// location_lat/location_lng are still the 0/0 default (docs/数据库设计.md §2.2).
func TestCaregiverCheckinWithoutFenceCentreIs43011(t *testing.T) {
	cases := []struct {
		name  string
		fence *FenceCentreRow
	}{
		{"no hospital row", nil},
		{"hospital row with 0/0 default", &FenceCentreRow{ID: "hosp-1", Name: "青禾县人民医院", Lat: 0, Lng: 0}},
	}
	for _, tc := range cases {
		svc, f, p := newFulfilFixture(t)
		f.fence = tc.fence

		_, err := svc.Checkin(context.Background(), p, "ord-1", CheckinInput{Lat: pointNorth(5000), Lng: 120.15}, RequestMeta{})
		ae := wantAppCode(t, err, errs.CodeCheckinGeofenceUnavailable, http.StatusUnprocessableEntity)
		body, ok := ae.Body.(map[string]any)
		if !ok {
			t.Fatalf("%s: 43011 must carry the reason payload, got %#v", tc.name, ae.Body)
		}
		if body["reason"] != "fence-centre-missing" || body["canManualReview"] != true {
			t.Fatalf("%s: unexpected 43011 body: %#v", tc.name, body)
		}
		if body["hospitalName"] != "青禾县人民医院" {
			t.Fatalf("%s: ops must see which place lacks coordinates, got %#v", tc.name, body["hospitalName"])
		}
		// Compliance: the refusal must never claim the caregiver is outside the hospital.
		if strings.Contains(ae.Message, "不在") || strings.Contains(ae.Message, "超过 500") {
			t.Fatalf("43011 text must stay distinguishable from 43010, got %q", ae.Message)
		}
		// Nothing is written to the fulfilment surface; only the refusal trace lands in audit_logs.
		if f.orders["ord-1"].Status != string(domain.StatusAccepted) || f.orders["ord-1"].ActualCheckinAt != 0 {
			t.Fatalf("%s: a refused check-in must not move the order: %+v", tc.name, f.orders["ord-1"])
		}
		if f.recordRaw["ord-1"] != nil || len(f.logs["ord-1"]) != 0 {
			t.Fatalf("%s: a refused check-in must not write record/timeline", tc.name)
		}
		if len(f.audits) != 1 {
			t.Fatalf("%s: the refusal must leave exactly one audit row, got %d", tc.name, len(f.audits))
		}
		if f.audits[0].Action != checkinAuditAction || f.audits[0].Detail["result"] != "refused" {
			t.Fatalf("%s: audit must trace the refusal under ORDER_CHECKIN, got %+v", tc.name, f.audits[0].Detail)
		}
		if f.audits[0].Detail["fenceChecked"] != false {
			t.Fatalf("%s: the audit must say the fence was not checked: %+v", tc.name, f.audits[0].Detail)
		}
		if f.audits[0].Actor.Type != actor.TypeCaregiver {
			t.Fatalf("%s: audit actor_type must be CAREGIVER, got %s", tc.name, f.audits[0].Actor.Type)
		}
	}
}

func TestCaregiverCheckinGuards(t *testing.T) {
	ctx := context.Background()

	t.Run("no coordinates", func(t *testing.T) {
		svc, f, p := newFulfilFixture(t)
		_, err := svc.Checkin(ctx, p, "ord-1", CheckinInput{DistanceM: 20}, RequestMeta{})
		wantAppCode(t, err, errs.CodeValidation, http.StatusUnprocessableEntity)
		if f.recordRaw["ord-1"] != nil || f.orders["ord-1"].Status != string(domain.StatusAccepted) {
			t.Fatal("a coordinate-less check-in must not persist")
		}
	})

	t.Run("null island", func(t *testing.T) {
		svc, f, p := newFulfilFixture(t)
		_, err := svc.Checkin(ctx, p, "ord-1", CheckinInput{Lat: 0, Lng: 0}, RequestMeta{})
		wantAppCode(t, err, errs.CodeValidation, http.StatusUnprocessableEntity)
		if f.recordRaw["ord-1"] != nil {
			t.Fatal("0/0 is the no-coordinate sentinel, not a position")
		}
	})

	t.Run("photo upload not open yet", func(t *testing.T) {
		svc, f, p := newFulfilFixture(t)
		_, err := svc.Checkin(ctx, p, "ord-1", CheckinInput{Lat: pointNorth(50), Lng: 120.15, PhotoFileID: "file-1"}, RequestMeta{})
		wantAppCode(t, err, errs.CodeValidation, http.StatusUnprocessableEntity)
		if f.orders["ord-1"].Status != string(domain.StatusAccepted) {
			t.Fatal("a rejected request must not move the order")
		}
	})

	t.Run("already in service", func(t *testing.T) {
		svc, f, p := newFulfilFixture(t)
		f.orders["ord-1"].Status = string(domain.StatusInService)
		_, err := svc.Checkin(ctx, p, "ord-1", CheckinInput{Lat: pointNorth(50), Lng: 120.15}, RequestMeta{})
		wantAppCode(t, err, errs.CodeOrderStateInvalid, http.StatusUnprocessableEntity)
		if f.recordRaw["ord-1"] != nil {
			t.Fatal("an order that is already live must not gain a record")
		}
	})

	t.Run("order completed", func(t *testing.T) {
		svc, f, p := newFulfilFixture(t)
		f.orders["ord-1"].Status = string(domain.StatusCompleted)
		f.custRows["ord-1"].Status = string(domain.StatusCompleted)
		_, err := svc.Checkin(ctx, p, "ord-1", CheckinInput{Lat: pointNorth(50), Lng: 120.15}, RequestMeta{})
		wantAppCode(t, err, errs.CodeOrderStateInvalid, http.StatusUnprocessableEntity)
	})

	t.Run("second arrival after a rollback", func(t *testing.T) {
		svc, f, p := newFulfilFixture(t)
		if _, err := svc.Checkin(ctx, p, "ord-1", CheckinInput{Lat: pointNorth(50), Lng: 120.15}, RequestMeta{}); err != nil {
			t.Fatalf("setup checkin failed: %v", err)
		}
		first := f.recordRaw["ord-1"].CheckinAt
		// Ops pushed the order back to ACCEPTED; the record already holds an arrival.
		f.orders["ord-1"].Status = string(domain.StatusAccepted)
		f.custRows["ord-1"].Status = string(domain.StatusAccepted)
		_, err := svc.Checkin(ctx, p, "ord-1", CheckinInput{Lat: pointNorth(50), Lng: 120.15}, RequestMeta{})
		wantAppCode(t, err, errs.CodeOrderStateInvalid, http.StatusUnprocessableEntity)
		if f.recordRaw["ord-1"].CheckinAt != first {
			t.Fatal("a refused second check-in must not rewrite the arrival instant")
		}
	})

	t.Run("foreign order is 404", func(t *testing.T) {
		svc, f, p := newFulfilFixture(t)
		_, err := svc.Checkin(ctx, p, "ord-9", CheckinInput{Lat: pointNorth(50), Lng: 120.15}, RequestMeta{})
		wantAppCode(t, err, errs.CodeNotFound, http.StatusNotFound)
		if f.orders["ord-9"].Status != string(domain.StatusAccepted) || f.recordRaw["ord-9"] != nil {
			t.Fatal("a foreign order must stay untouched")
		}
	})

	t.Run("reassigned mid-flight is 404", func(t *testing.T) {
		svc, f, p := newFulfilFixture(t)
		// The read-side check passes; ops cancels the assignment before the transaction runs.
		f.notOwned = true
		_, err := svc.Checkin(ctx, p, "ord-1", CheckinInput{Lat: pointNorth(50), Lng: 120.15}, RequestMeta{})
		wantAppCode(t, err, errs.CodeNotFound, http.StatusNotFound)
		if f.orders["ord-1"].Status != string(domain.StatusAccepted) || f.recordRaw["ord-1"] != nil {
			t.Fatal("the in-transaction ownership re-check must stop every write")
		}
		if len(f.logs["ord-1"]) != 0 {
			t.Fatal("no status log may survive a lost ownership re-check")
		}
	})

	t.Run("version lost the race", func(t *testing.T) {
		svc, f, p := newFulfilFixture(t)
		f.commitAfterLock = true // another writer commits after the locked read
		_, err := svc.Checkin(ctx, p, "ord-1", CheckinInput{Lat: pointNorth(50), Lng: 120.15}, RequestMeta{})
		wantAppCode(t, err, errs.CodeOrderStateInvalid, http.StatusUnprocessableEntity)
		if f.recordRaw["ord-1"] != nil {
			t.Fatal("a lost version guard must not create the record")
		}
		if len(f.logs["ord-1"]) != 0 {
			t.Fatal("a lost version guard must not write the timeline")
		}
	})

	t.Run("session without a caregiver archive", func(t *testing.T) {
		svc, _, p := newFulfilFixture(t)
		loose := p
		loose.CaregiverID = ""
		_, err := svc.Checkin(ctx, loose, "ord-1", CheckinInput{Lat: pointNorth(50), Lng: 120.15}, RequestMeta{})
		wantAppCode(t, err, errs.CodeUnauthorized, http.StatusUnauthorized)
	})
}

// TestCaregiverFulfilmentOfferedOnlyIs404 covers the guard that the read surface cannot cover: an
// assignment still in OFFERED (invitation sent, never accepted) keeps the order visible to the
// caregiver, so only the in-service ACCEPTED re-check may stop a fulfilment write. Every write must
// answer 404 (never 403: the archive never received the order) and must leave no row behind.
func TestCaregiverFulfilmentOfferedOnlyIs404(t *testing.T) {
	ctx := context.Background()
	svc, f, p := newFulfilFixture(t)

	// Precondition, asserted rather than assumed: the order is readable and the assignment is not accepted.
	row, err := f.GetCaregiverOrder(ctx, "ord-7", cgSelf)
	if err != nil || row == nil {
		t.Fatalf("an OFFERED assignment must keep the order visible on the read surface, got row=%v err=%v", row, err)
	}
	onOrder, err := f.CaregiverOnOrder(ctx, "ord-7", cgSelf)
	if err != nil || onOrder {
		t.Fatalf("ord-7 must not be an ACCEPTED assignment for %s, got %v err=%v", cgSelf, onOrder, err)
	}

	writes := []struct {
		name string
		call func() error
	}{
		{"checkin", func() error {
			_, err := svc.Checkin(ctx, p, "ord-7", CheckinInput{Lat: pointNorth(50), Lng: 120.15}, RequestMeta{})
			return err
		}},
		{"task", func() error {
			_, err := svc.UpdateTaskItem(ctx, p, "ord-7", "t1", TaskItemInput{Done: true, Note: "未接单也想勾任务"}, RequestMeta{})
			return err
		}},
		{"handover", func() error {
			_, err := svc.SubmitHandover(ctx, p, "ord-7", "k-offer", hashOf([]byte("交班")), HandoverInput{Note: "交班"}, RequestMeta{})
			return err
		}},
		{"incident", func() error {
			_, err := svc.ReportIncident(ctx, p, "ord-7", IncidentInput{
				Type: "FALL_RISK", Level: "HIGH", Description: "患者起身时眩晕，已扶回床上并观察，无外伤",
			}, RequestMeta{})
			return err
		}},
		{"locations", func() error {
			_, err := svc.SubmitLocations(ctx, p, "ord-7", LocationBatchInput{
				Points: []LocationPointInput{{Lat: 30.25, Lng: 120.15, AtMs: clock.NowMillis()}},
			}, RequestMeta{})
			return err
		}},
	}
	for _, w := range writes {
		wantAppCode(t, w.call(), errs.CodeNotFound, http.StatusNotFound)
	}
	if f.recordRaw["ord-7"] != nil {
		t.Fatal("an offered-only assignment must not create a service record")
	}
	if len(f.locations) != 0 || len(f.incidents) != 0 {
		t.Fatalf("no location or incident row may survive an offered-only write, got %d locations, %d incidents", len(f.locations), len(f.incidents))
	}
	if len(f.logs["ord-7"]) != 0 || len(f.audits) != 0 {
		t.Fatalf("no timeline or audit row may be written before acceptance, got %d logs, %d audits", len(f.logs["ord-7"]), len(f.audits))
	}
	if f.orders["ord-7"].Status != string(domain.StatusAssigned) {
		t.Fatal("the order status must be untouched by a refused fulfilment write")
	}
}

// --- task items ---

func checkedIn(t *testing.T, svc *CaregiverFulfillmentService, f *fulfilFake, p httptransport.Principal) {
	t.Helper()
	if _, err := svc.Checkin(context.Background(), p, "ord-1", CheckinInput{Lat: pointNorth(120), Lng: 120.15}, RequestMeta{}); err != nil {
		t.Fatalf("setup checkin failed: %v", err)
	}
}

func TestCaregiverUpdateTaskItem(t *testing.T) {
	ctx := context.Background()
	svc, f, p := newFulfilFixture(t)
	checkedIn(t, svc, f, p)

	dto, err := svc.UpdateTaskItem(ctx, p, "ord-1", "t2", TaskItemInput{Done: true, Note: "已核对腕带"}, RequestMeta{})
	if err != nil {
		t.Fatalf("task update failed: %v", err)
	}
	if len(dto.Tasks) != 4 || !dto.Tasks[1].Done || dto.Tasks[0].Done {
		t.Fatalf("only t2 must be done: %+v", dto.Tasks)
	}
	if dto.Tasks[1].DoneAtLabel == nil || *dto.Tasks[1].DoneAtLabel != "18:00" {
		t.Fatalf("doneAtLabel must be the server clock (18:00 CST), got %+v", dto.Tasks[1].DoneAtLabel)
	}
	if dto.Note != "已核对腕带" {
		t.Fatalf("the service note merges into this endpoint (PRE-4 定稿), got %q", dto.Note)
	}
	stored := decodeTasks(f.recordRaw["ord-1"].TasksRaw)
	if stored[1].DoneAt == 0 {
		t.Fatal("doneAt must be server-written")
	}

	// Repeating the same toggle keeps the first timestamp.
	if _, err := svc.UpdateTaskItem(ctx, p, "ord-1", "t2", TaskItemInput{Done: true}, RequestMeta{}); err != nil {
		t.Fatalf("idempotent re-toggle failed: %v", err)
	}
	if again := decodeTasks(f.recordRaw["ord-1"].TasksRaw)[1].DoneAt; again != stored[1].DoneAt {
		t.Fatalf("a repeated toggle must not rewrite doneAt: %d vs %d", again, stored[1].DoneAt)
	}
	// Un-checking clears it; an omitted note must not erase the stored one.
	if _, err := svc.UpdateTaskItem(ctx, p, "ord-1", "t2", TaskItemInput{Done: false}, RequestMeta{}); err != nil {
		t.Fatalf("un-toggle failed: %v", err)
	}
	rec := f.recordRaw["ord-1"]
	if item := decodeTasks(rec.TasksRaw)[1]; item.Done || item.DoneAt != 0 {
		t.Fatalf("un-checking must clear doneAt: %+v", item)
	}
	if rec.Note != "已核对腕带" {
		t.Fatalf("an omitted note must not erase the stored one: %q", rec.Note)
	}
}

func TestCaregiverUpdateTaskItemRefusals(t *testing.T) {
	ctx := context.Background()

	t.Run("unknown task id", func(t *testing.T) {
		svc, f, p := newFulfilFixture(t)
		checkedIn(t, svc, f, p)
		before := f.recordRaw["ord-1"].TasksRaw
		_, err := svc.UpdateTaskItem(ctx, p, "ord-1", "t9", TaskItemInput{Done: true}, RequestMeta{})
		wantAppCode(t, err, errs.CodeValidation, http.StatusUnprocessableEntity)
		if f.recordRaw["ord-1"].TasksRaw != before {
			t.Fatal("an unknown id must not rewrite the snapshot")
		}
	})

	t.Run("no arrival record", func(t *testing.T) {
		svc, f, p := newFulfilFixture(t)
		f.orders["ord-1"].Status = string(domain.StatusInService)
		f.custRows["ord-1"].Status = string(domain.StatusInService)
		_, err := svc.UpdateTaskItem(ctx, p, "ord-1", "t1", TaskItemInput{Done: true}, RequestMeta{})
		wantAppCode(t, err, errs.CodeOrderStateInvalid, http.StatusUnprocessableEntity)
	})

	t.Run("after handover", func(t *testing.T) {
		svc, f, p := newFulfilFixture(t)
		checkedIn(t, svc, f, p)
		f.orders["ord-1"].Status = string(domain.StatusPendingConfirm)
		f.custRows["ord-1"].Status = string(domain.StatusPendingConfirm)
		_, err := svc.UpdateTaskItem(ctx, p, "ord-1", "t1", TaskItemInput{Done: true}, RequestMeta{})
		wantAppCode(t, err, errs.CodeOrderStateInvalid, http.StatusUnprocessableEntity)
	})

	t.Run("note too long", func(t *testing.T) {
		svc, f, p := newFulfilFixture(t)
		checkedIn(t, svc, f, p)
		before := f.recordRaw["ord-1"].Note
		_, err := svc.UpdateTaskItem(ctx, p, "ord-1", "t1", TaskItemInput{Done: true, Note: strings.Repeat("经", maxFulfillmentNoteRunes+1)}, RequestMeta{})
		wantAppCode(t, err, errs.CodeValidation, http.StatusUnprocessableEntity)
		if f.recordRaw["ord-1"].Note != before {
			t.Fatal("a refused note must not be stored")
		}
	})

	t.Run("photo upload not open yet", func(t *testing.T) {
		svc, f, p := newFulfilFixture(t)
		checkedIn(t, svc, f, p)
		_, err := svc.UpdateTaskItem(ctx, p, "ord-1", "t1", TaskItemInput{Done: true, PhotoFileID: "file-1"}, RequestMeta{})
		wantAppCode(t, err, errs.CodeValidation, http.StatusUnprocessableEntity)
	})

	t.Run("foreign order", func(t *testing.T) {
		svc, f, p := newFulfilFixture(t)
		checkedIn(t, svc, f, p)
		_, err := svc.UpdateTaskItem(ctx, p, "ord-9", "t1", TaskItemInput{Done: true}, RequestMeta{})
		wantAppCode(t, err, errs.CodeNotFound, http.StatusNotFound)
	})
}

// --- handover (records) ---

func TestCaregiverSubmitHandover(t *testing.T) {
	ctx := context.Background()
	svc, f, p := newFulfilFixture(t)
	checkedIn(t, svc, f, p)

	note := "患者已交班给家属，用药清单见附件"
	raw := []byte(`{"orderId":"ord-1","note":"` + note + `","notifyWay":"已电话汇报"}`)
	hash := hashOf(raw)
	body, err := svc.SubmitHandover(ctx, p, "ord-1", "key-1", hash, HandoverInput{Note: note, NotifyWay: "已电话汇报"}, RequestMeta{RequestID: "req-9"})
	if err != nil {
		t.Fatalf("handover failed: %v", err)
	}
	var dto CaregiverTaskDTO
	if err := json.Unmarshal(body, &dto); err != nil {
		t.Fatalf("the stored body must be the CaregiverTask JSON: %v", err)
	}
	if !dto.HandoverSubmitted || dto.HandoverNote != note || dto.NotifyWay != "已电话汇报" {
		t.Fatalf("unexpected handover payload: %+v", dto)
	}
	rec := f.recordRaw["ord-1"]
	if rec.Status != StatusRecordSubmitted || rec.SubmittedAt == 0 {
		t.Fatalf("the record must be frozen: %+v", rec)
	}
	if f.orders["ord-1"].Status != string(domain.StatusPendingConfirm) {
		t.Fatalf("the order must move to PENDING_CONFIRM, got %s", f.orders["ord-1"].Status)
	}
	last := f.logs["ord-1"][len(f.logs["ord-1"])-1]
	if last.FromStatus != string(domain.StatusInService) || last.ToStatus != string(domain.StatusPendingConfirm) {
		t.Fatalf("unexpected handover status log: %+v", last)
	}
	if last.OperatorType != string(actor.TypeCaregiver) || last.Reason != "陪护员提交交接单，等待家属确认" {
		t.Fatalf("unexpected handover log actor/reason: %+v", last)
	}
	// The idempotency row is namespaced by actor_type + caregiver id on the caregiver route.
	stored, ok := f.idem[idemMapKey(string(actor.TypeCaregiver), cgSelf, "POST /api/v1/caregiver/orders/ord-1/records", "key-1")]
	if !ok || stored.ResponseStatus != http.StatusOK || string(stored.ResponseBody) != string(body) {
		t.Fatalf("unexpected idempotency row: %+v ok=%v", stored, ok)
	}

	// Same key + same body: byte-identical replay, no second write.
	version := f.orders["ord-1"].Version
	again, err := svc.SubmitHandover(ctx, p, "ord-1", "key-1", hash, HandoverInput{Note: note, NotifyWay: "已电话汇报"}, RequestMeta{})
	if err != nil {
		t.Fatalf("replay failed: %v", err)
	}
	if string(again) != string(body) {
		t.Fatalf("replay must return the original JSON:\n%s\n%s", body, again)
	}
	if f.orders["ord-1"].Version != version {
		t.Fatal("a replay must not touch the order again")
	}

	// Same key + different body: 40900, the same semantic as the customer write surface.
	_, err = svc.SubmitHandover(ctx, p, "ord-1", "key-1", hashOf([]byte(note+"改了")), HandoverInput{Note: note + "改了"}, RequestMeta{})
	wantAppCode(t, err, errs.CodeConflict, http.StatusConflict)

	// The same key text under a customer actor must not resolve to this row.
	if _, ok := f.idem[idemMapKey(string(actor.TypeCustomer), cgSelf, "POST /api/v1/caregiver/orders/ord-1/records", "key-1")]; ok {
		t.Fatal("actor_type must scope idempotency keys")
	}
}

func TestCaregiverSubmitHandoverRefusals(t *testing.T) {
	ctx := context.Background()
	note := "患者已交班给家属，用药清单见附件"

	t.Run("missing idempotency key", func(t *testing.T) {
		svc, f, p := newFulfilFixture(t)
		checkedIn(t, svc, f, p)
		_, err := svc.SubmitHandover(ctx, p, "ord-1", "", hashOf([]byte(note)), HandoverInput{Note: note, NotifyWay: "已电话汇报"}, RequestMeta{})
		wantAppCode(t, err, errs.CodeValidation, http.StatusUnprocessableEntity)
		if f.recordRaw["ord-1"].SubmittedAt != 0 {
			t.Fatal("a key-less request must not submit")
		}
		if len(f.idem) != 0 {
			t.Fatalf("a key-less request must not reserve an idempotency row: %v", f.idem)
		}
	})

	t.Run("short note", func(t *testing.T) {
		svc, f, p := newFulfilFixture(t)
		checkedIn(t, svc, f, p)
		_, err := svc.SubmitHandover(ctx, p, "ord-1", "k", hashOf([]byte("交班")), HandoverInput{Note: "交班"}, RequestMeta{})
		wantAppCode(t, err, errs.CodeValidation, http.StatusUnprocessableEntity)
		if f.orders["ord-1"].Status != string(domain.StatusInService) {
			t.Fatal("a refused handover must not advance the order")
		}
	})

	t.Run("notify way too long", func(t *testing.T) {
		svc, f, p := newFulfilFixture(t)
		checkedIn(t, svc, f, p)
		_, err := svc.SubmitHandover(ctx, p, "ord-1", "k", hashOf([]byte(note)), HandoverInput{Note: note, NotifyWay: strings.Repeat("话", maxNotifyWayRunes+1)}, RequestMeta{})
		wantAppCode(t, err, errs.CodeValidation, http.StatusUnprocessableEntity)
	})

	t.Run("double submit with fresh keys", func(t *testing.T) {
		svc, f, p := newFulfilFixture(t)
		checkedIn(t, svc, f, p)
		if _, err := svc.SubmitHandover(ctx, p, "ord-1", "k1", hashOf([]byte(note)), HandoverInput{Note: note}, RequestMeta{}); err != nil {
			t.Fatalf("first submit failed: %v", err)
		}
		version := f.orders["ord-1"].Version
		logCount := len(f.logs["ord-1"])
		_, err := svc.SubmitHandover(ctx, p, "ord-1", "k2", hashOf([]byte(note+"2")), HandoverInput{Note: note + "2"}, RequestMeta{})
		wantAppCode(t, err, errs.CodeOrderStateInvalid, http.StatusUnprocessableEntity)
		if f.orders["ord-1"].Version != version || len(f.logs["ord-1"]) != logCount {
			t.Fatal("a second handover must not advance the order twice")
		}
	})

	t.Run("key in flight", func(t *testing.T) {
		svc, f, p := newFulfilFixture(t)
		checkedIn(t, svc, f, p)
		route := "POST /api/v1/caregiver/orders/ord-1/records"
		f.idem[idemMapKey(string(actor.TypeCaregiver), cgSelf, route, "k-inflight")] = &IdempotencyRecord{
			ID: "idem-1", ActorType: string(actor.TypeCaregiver), ActorID: cgSelf, Route: route,
			IdemKey: "k-inflight", RequestHash: hashOf([]byte(note)), ResponseStatus: 0,
			ResponseBody: []byte("{}"), ExpiresAt: clock.NowMillis() + 60_000,
		}
		_, err := svc.SubmitHandover(ctx, p, "ord-1", "k-inflight", hashOf([]byte(note)), HandoverInput{Note: note}, RequestMeta{})
		ae := wantAppCode(t, err, errs.CodeConflict, http.StatusConflict)
		if ae.Message != "请求正在处理中，请稍后重试" {
			t.Fatalf("an in-flight key must report the shared message, got %q", ae.Message)
		}
	})

	t.Run("before check-in", func(t *testing.T) {
		svc, f, p := newFulfilFixture(t)
		f.orders["ord-1"].Status = string(domain.StatusInService)
		f.custRows["ord-1"].Status = string(domain.StatusInService)
		_, err := svc.SubmitHandover(ctx, p, "ord-1", "k", hashOf([]byte(note)), HandoverInput{Note: note}, RequestMeta{})
		wantAppCode(t, err, errs.CodeOrderStateInvalid, http.StatusUnprocessableEntity)
	})
}

// --- incidents ---

func TestCaregiverReportIncident(t *testing.T) {
	ctx := context.Background()
	svc, f, p := newFulfilFixture(t)
	checkedIn(t, svc, f, p)

	ticket, err := svc.ReportIncident(ctx, p, "ord-1", IncidentInput{
		Type: "跌倒", Level: "高", Description: "患者在卫生间滑倒，已扶至床边，意识清醒", Sos: true,
	}, RequestMeta{RequestID: "req-3"})
	if err != nil {
		t.Fatalf("incident report failed: %v", err)
	}
	if len(f.incidents) != 1 {
		t.Fatalf("want one incident row, got %d", len(f.incidents))
	}
	row := f.incidents[0]
	if !row.Sos || row.Status != "OPEN" || row.ReporterID != p.UserID || row.OrderID != "ord-1" {
		t.Fatalf("unexpected incident row: %+v", row)
	}
	// Review M5 (2026-12-26): the caregiver-reported ticket must carry CAREGIVER as its report source.
	// incidents.reporter_type used to be a hard-coded 'STAFF' in the INSERT, so the console showed an
	// employee report for a ticket that deducts this caregiver's earning.
	if row.ReporterType != string(actor.TypeCaregiver) {
		t.Fatalf("incidents.reporter_type must be the reporting session's actor type, got %q", row.ReporterType)
	}
	if ticket.FrozenCents != 12800*3/4 {
		t.Fatalf("the provisional freeze must reuse the shared producer, got %d", ticket.FrozenCents)
	}
	var incidentAudit *AuditEntry
	for i := range f.audits {
		if f.audits[i].Action == incidentAuditAction {
			incidentAudit = &f.audits[i]
		}
	}
	if incidentAudit == nil {
		t.Fatalf("the incident audit shape must be written: %+v", f.audits)
	}
	if incidentAudit.Actor.Type != actor.TypeCaregiver || incidentAudit.Actor.Channel != "caregiver" {
		t.Fatalf("the caregiver incident must be attributed to CAREGIVER: %+v", incidentAudit.Actor)
	}
	if incidentAudit.Detail["sos"] != true || incidentAudit.Detail["incidentId"] != row.ID {
		t.Fatalf("the audit detail must carry the SOS marker and the ticket id: %+v", incidentAudit.Detail)
	}
	if incidentAudit.CountyID != "county-1" {
		t.Fatalf("the audit must stay in the caregiver's county scope: %+v", incidentAudit)
	}
	// The report must not move the order state. This fixture wires no ledger freezer, so it is also the
	// legacy branch: frozen_cents keeps the provisional estimate (see incidentFrozenCents, PRE-37).
	if f.orders["ord-1"].Status != string(domain.StatusInService) || len(f.logs["ord-1"]) != 2 {
		t.Fatalf("an incident report must not change the order state: %+v", f.orders["ord-1"])
	}

	_, err = svc.ReportIncident(ctx, p, "ord-9", IncidentInput{Type: "跌倒", Level: "高", Description: "患者在卫生间滑倒，已扶至床边"}, RequestMeta{})
	wantAppCode(t, err, errs.CodeNotFound, http.StatusNotFound)
	if len(f.incidents) != 1 {
		t.Fatal("a foreign order must not gain an incident row")
	}

	_, err = svc.ReportIncident(ctx, p, "ord-1", IncidentInput{Type: "跌倒", Level: "高", Description: "短"}, RequestMeta{})
	wantAppCode(t, err, errs.CodeValidation, http.StatusUnprocessableEntity)
}

// --- location batch upload ---

func TestCaregiverSubmitLocationsWindow(t *testing.T) {
	ctx := context.Background()

	t.Run("inside the service window", func(t *testing.T) {
		svc, f, p := newFulfilFixture(t)
		checkedIn(t, svc, f, p)
		checkinAt := f.recordRaw["ord-1"].CheckinAt
		res, err := svc.SubmitLocations(ctx, p, "ord-1", LocationBatchInput{Points: []LocationPointInput{
			{Lat: 30.25, Lng: 120.15, AtMs: checkinAt, AccuracyM: 10},
			{Lat: 30.2501, Lng: 120.1502, AtMs: checkinAt + 60_000},
		}}, RequestMeta{})
		if err != nil {
			t.Fatalf("in-window upload failed: %v", err)
		}
		if res.Message != "已记录 2 个定位点" {
			t.Fatalf("unexpected message: %+v", res)
		}
		if len(f.locations) != 2 {
			t.Fatalf("want 2 stored points, got %d", len(f.locations))
		}
		for _, l := range f.locations {
			if l.RecordID != f.recordRaw["ord-1"].ID || l.CaregiverID != cgSelf || l.OrderID != "ord-1" {
				t.Fatalf("a stored point must link the order + record + caregiver: %+v", l)
			}
			if l.ReceivedAt == 0 || l.CreatedAt == 0 {
				t.Fatalf("received_at must be server-stamped: %+v", l)
			}
		}
		if f.locations[1].RecordedAt != checkinAt+60_000 {
			t.Fatalf("recorded_at must keep the sample time: %+v", f.locations[1])
		}
	})

	t.Run("before check-in", func(t *testing.T) {
		svc, f, p := newFulfilFixture(t)
		f.orders["ord-1"].Status = string(domain.StatusInService)
		f.custRows["ord-1"].Status = string(domain.StatusInService)
		_, err := svc.SubmitLocations(ctx, p, "ord-1", LocationBatchInput{Points: []LocationPointInput{{Lat: 30.25, Lng: 120.15, AtMs: clock.NowMillis()}}}, RequestMeta{})
		wantAppCode(t, err, errs.CodeOrderStateInvalid, http.StatusUnprocessableEntity)
		if len(f.locations) != 0 {
			t.Fatal("location collection starts on arrival")
		}
	})

	t.Run("sampled before the check-in instant", func(t *testing.T) {
		svc, f, p := newFulfilFixture(t)
		checkedIn(t, svc, f, p)
		checkinAt := f.recordRaw["ord-1"].CheckinAt
		_, err := svc.SubmitLocations(ctx, p, "ord-1", LocationBatchInput{Points: []LocationPointInput{
			{Lat: 30.25, Lng: 120.15, AtMs: checkinAt + 30_000},
			{Lat: 30.25, Lng: 120.15, AtMs: checkinAt - 10*60_000},
		}}, RequestMeta{})
		wantAppCode(t, err, errs.CodeValidation, http.StatusUnprocessableEntity)
		if len(f.locations) != 0 {
			t.Fatalf("an out-of-window batch must persist nothing, got %d", len(f.locations))
		}
	})

	t.Run("after the handover closed the window", func(t *testing.T) {
		svc, f, p := newFulfilFixture(t)
		checkedIn(t, svc, f, p)
		note := "患者已交班给家属，用药清单见附件"
		if _, err := svc.SubmitHandover(ctx, p, "ord-1", "k", hashOf([]byte(note)), HandoverInput{Note: note}, RequestMeta{}); err != nil {
			t.Fatalf("handover failed: %v", err)
		}
		submittedAt := f.recordRaw["ord-1"].SubmittedAt
		_, err := svc.SubmitLocations(ctx, p, "ord-1", LocationBatchInput{Points: []LocationPointInput{{Lat: 30.25, Lng: 120.15, AtMs: submittedAt + 60_000}}}, RequestMeta{})
		wantAppCode(t, err, errs.CodeValidation, http.StatusUnprocessableEntity)
		// A point sampled while the service was live stays admissible (a replayed cached batch).
		if _, err := svc.SubmitLocations(ctx, p, "ord-1", LocationBatchInput{Points: []LocationPointInput{{Lat: 30.25, Lng: 120.15, AtMs: submittedAt}}}, RequestMeta{}); err != nil {
			t.Fatalf("a point at the closing instant must stay acceptable: %v", err)
		}
	})

	t.Run("newer than the server clock", func(t *testing.T) {
		svc, f, p := newFulfilFixture(t)
		checkedIn(t, svc, f, p)
		_, err := svc.SubmitLocations(ctx, p, "ord-1", LocationBatchInput{Points: []LocationPointInput{
			{Lat: 30.25, Lng: 120.15, AtMs: clock.NowMillis() + domain.MaxLocationWindowFutureMs + 60_000},
		}}, RequestMeta{})
		wantAppCode(t, err, errs.CodeValidation, http.StatusUnprocessableEntity)
	})

	t.Run("older than the retention floor", func(t *testing.T) {
		svc, f, p := newFulfilFixture(t)
		checkedIn(t, svc, f, p)
		// A service that has been open for 91 days: the point is inside the service window, but past the
		// 90-day retention, so intake refuses it instead of storing a point no sweep will keep.
		f.recordRaw["ord-1"].CheckinAt = clock.NowMillis() - 91*24*int64(time.Hour/time.Millisecond)
		_, err := svc.SubmitLocations(ctx, p, "ord-1", LocationBatchInput{Points: []LocationPointInput{
			{Lat: 30.25, Lng: 120.15, AtMs: clock.NowMillis() - (90*24+12)*int64(time.Hour/time.Millisecond)},
		}}, RequestMeta{})
		wantAppCode(t, err, errs.CodeValidation, http.StatusUnprocessableEntity)
		if len(f.locations) != 0 {
			t.Fatal("points past the 90-day retention must be refused at intake")
		}
		if _, err := svc.SubmitLocations(ctx, p, "ord-1", LocationBatchInput{Points: []LocationPointInput{
			{Lat: 30.25, Lng: 120.15, AtMs: clock.NowMillis()},
		}}, RequestMeta{}); err != nil {
			t.Fatalf("a live point on an old service must still be accepted: %v", err)
		}
	})

	t.Run("invalid coordinate, empty and oversized batch", func(t *testing.T) {
		svc, f, p := newFulfilFixture(t)
		checkedIn(t, svc, f, p)
		at := f.recordRaw["ord-1"].CheckinAt + 1000
		_, err := svc.SubmitLocations(ctx, p, "ord-1", LocationBatchInput{Points: []LocationPointInput{{Lat: 0, Lng: 0, AtMs: at}}}, RequestMeta{})
		wantAppCode(t, err, errs.CodeValidation, http.StatusUnprocessableEntity)
		_, err = svc.SubmitLocations(ctx, p, "ord-1", LocationBatchInput{Points: []LocationPointInput{{Lat: 91, Lng: 120.15, AtMs: at}}}, RequestMeta{})
		wantAppCode(t, err, errs.CodeValidation, http.StatusUnprocessableEntity)
		_, err = svc.SubmitLocations(ctx, p, "ord-1", LocationBatchInput{}, RequestMeta{})
		wantAppCode(t, err, errs.CodeValidation, http.StatusUnprocessableEntity)
		oversized := make([]LocationPointInput, domain.MaxLocationBatch+1)
		for i := range oversized {
			oversized[i] = LocationPointInput{Lat: 30.25, Lng: 120.15, AtMs: at}
		}
		_, err = svc.SubmitLocations(ctx, p, "ord-1", LocationBatchInput{Points: oversized}, RequestMeta{})
		wantAppCode(t, err, errs.CodeValidation, http.StatusUnprocessableEntity)
		if len(f.locations) != 0 {
			t.Fatal("refused batches must not persist anything")
		}
	})

	t.Run("foreign order", func(t *testing.T) {
		svc, f, p := newFulfilFixture(t)
		checkedIn(t, svc, f, p)
		_, err := svc.SubmitLocations(ctx, p, "ord-9", LocationBatchInput{Points: []LocationPointInput{{Lat: 30.25, Lng: 120.15, AtMs: clock.NowMillis()}}}, RequestMeta{})
		wantAppCode(t, err, errs.CodeNotFound, http.StatusNotFound)
		if len(f.locations) != 0 {
			t.Fatal("a foreign order must not gain location rows")
		}
	})
}

// --- C 段并发臂（协程级，非 -race：本机无 race 检测器，见台账 §5.0）---

// TestCaregiverCheckinConcurrentSingleWinner fires six real goroutines at one ACCEPTED order. The
// fake keeps each SQL statement atomic but never serialises the transaction, so the only thing that can
// keep the arrival stamp single is the orders version guard inside CheckinAdvance.
func TestCaregiverCheckinConcurrentSingleWinner(t *testing.T) {
	ctx := context.Background()
	svc, f, p := newFulfilFixture(t)
	const racers = 6
	// Every racer must hold the same locked version before any of them updates it; the barrier forces
	// that interleaving instead of leaving it to the scheduler.
	arrivals := &sync.WaitGroup{}
	arrivals.Add(racers)
	release := make(chan struct{})
	f.raceGate, f.raceRelease = arrivals, release
	go func() { arrivals.Wait(); close(release) }()
	// The record read is held long enough that every racer still sees "no record yet", so a lost version
	// guard cannot be masked by the 该订单已完成到院签到 backstop further down the transaction.
	f.recordReadHold = 8 * time.Millisecond

	var wg sync.WaitGroup
	start := make(chan struct{})
	errsOut := make([]error, racers)
	for i := 0; i < racers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-start
			_, err := svc.Checkin(ctx, p, "ord-1",
				CheckinInput{Lat: pointNorth(120), Lng: 120.15, AccuracyM: 12, DistanceM: 999}, RequestMeta{RequestID: "req-race"})
			errsOut[idx] = err
		}(i)
	}
	close(start)
	wg.Wait()

	wins := 0
	for _, err := range errsOut {
		if err == nil {
			wins++
			continue
		}
		// 每个落败者都必须被一条服务端谓词拒绝（版本守卫或状态谓词），不得静默通过。
		wantAppCode(t, err, errs.CodeOrderStateInvalid, http.StatusUnprocessableEntity)
	}
	if wins != 1 {
		t.Fatalf("exactly one check-in must win, got %d of %d (%v)", wins, racers, errsOut)
	}
	order := f.orders["ord-1"]
	if order.Status != string(domain.StatusInService) || order.ActualCheckinAt == 0 {
		t.Fatalf("the order must be advanced once: %+v", order)
	}
	// ACCEPTED -> EN_ROUTE -> IN_SERVICE，且只有胜者写这两跳。
	if len(f.logs["ord-1"]) != 2 {
		t.Fatalf("one check-in must log two hops, got %d", len(f.logs["ord-1"]))
	}
	if f.recordInserts != 1 {
		t.Fatalf("exactly one INSERT on service_records may run, got %d", f.recordInserts)
	}
	if len(f.audits) != 1 || f.audits[0].Action != checkinAuditAction {
		t.Fatalf("exactly one ORDER_CHECKIN audit row, got %+v", f.audits)
	}
	if f.audits[0].Detail["clientDistanceM"] != 999 {
		t.Fatalf("the winner must be the one whose client claim is recorded: %+v", f.audits[0].Detail)
	}
	recs := 0
	for _, rec := range f.recordRaw {
		if rec != nil && rec.CheckinAt > 0 {
			recs++
		}
	}
	if recs != 1 {
		t.Fatalf("one service record must carry the arrival, got %d", recs)
	}
}

// TestCaregiverHandoverConcurrentIdempotentReplay races the same Idempotency-Key from six goroutines.
// The idempotency fake models the unique index (one INSERT wins, the loser re-reads), so the arm proves
// the replay path rather than a serialised loop: one freeze, one audit, byte-identical bodies.
func TestCaregiverHandoverConcurrentIdempotentReplay(t *testing.T) {
	ctx := context.Background()
	svc, f, p := newFulfilFixture(t)
	checkedIn(t, svc, f, p)

	note := "患者已交班给家属，用药清单见附件"
	raw := []byte(`{"orderId":"ord-1","note":"` + note + `","notifyWay":"已电话汇报"}`)
	hash := hashOf(raw)

	// Every racer must finish its SELECT before the winner's INSERT lands, otherwise the arm degenerates
	// into "six sequential replays" and never touches the unique-violation branch.
	f.idemFindHold = 8 * time.Millisecond

	const racers = 6
	var wg sync.WaitGroup
	start := make(chan struct{})
	bodies := make([]string, racers)
	errsOut := make([]error, racers)
	for i := 0; i < racers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-start
			body, err := svc.SubmitHandover(ctx, p, "ord-1", "key-race", hash,
				HandoverInput{Note: note, NotifyWay: "已电话汇报"}, RequestMeta{})
			if body != nil {
				bodies[idx] = string(body)
			}
			errsOut[idx] = err
		}(i)
	}
	close(start)
	wg.Wait()

	ok, inflight := 0, 0
	var first string
	for i, err := range errsOut {
		if err == nil {
			ok++
			if first == "" {
				first = bodies[i]
			} else if bodies[i] != first {
				t.Fatalf("replays must be byte-identical:\n%s\n%s", first, bodies[i])
			}
			continue
		}
		ae := wantAppCode(t, err, errs.CodeConflict, http.StatusConflict)
		if ae.Message == "请求正在处理中，请稍后重试" {
			inflight++
			continue
		}
		t.Fatalf("a concurrent same-key submit may only conflict, got %q", ae.Message)
	}
	// 六路并发全部撞在 idempotency_keys 的唯一索引上（一次 INSERT 成功、五次冲突回落重放），
	// 而不是被假件串成六个顺序重放：这正是 withIdempotency 里「冲突后再读一次」那条分支存在的理由。
	if f.idemInserts != racers || f.idemInsertLosses != racers-1 {
		t.Fatalf("all racers must collide on the unique index, got inserts=%d losses=%d want %d/%d",
			f.idemInserts, f.idemInsertLosses, racers, racers-1)
	}
	// 每个调用方要么拿到落库后的重放体，要么收到「处理中」冲突；出现第三种错误即回归。
	if ok+inflight != racers || ok < 1 {
		t.Fatalf("every caller must resolve to a replay or an in-flight conflict, ok=%d inflight=%d of %d (%v)", ok, inflight, racers, errsOut)
	}
	if first == "" {
		t.Fatal("the winner must return the CaregiverTask payload")
	}
	var dto CaregiverTaskDTO
	if err := json.Unmarshal([]byte(first), &dto); err != nil {
		t.Fatalf("the winner body must be the CaregiverTask JSON: %v", err)
	}
	if !dto.HandoverSubmitted {
		t.Fatalf("unexpected payload: %+v", dto)
	}
	rec := f.recordRaw["ord-1"]
	if rec.Status != StatusRecordSubmitted || rec.SubmittedAt == 0 {
		t.Fatalf("the handover must be frozen once: %+v", rec)
	}
	if got := len(handoverAudits(f)); got != 1 {
		t.Fatalf("exactly one ORDER_HANDOVER audit row, got %d", got)
	}
	freeze := 0
	for _, l := range f.logs["ord-1"] {
		if l.FromStatus == string(domain.StatusInService) && l.ToStatus == string(domain.StatusPendingConfirm) {
			freeze++
		}
	}
	if freeze != 1 {
		t.Fatalf("the IN_SERVICE -> PENDING_CONFIRM hop must appear once, got %d", freeze)
	}
}
