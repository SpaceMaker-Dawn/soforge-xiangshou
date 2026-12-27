package application

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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

type fakeCustomerStore struct {
	mu               sync.Mutex    // guards the idempotency table only; tx wrappers deliberately do not hold it
	idemInserts      int           // INSERT attempts, so a concurrency arm can prove the racers really collided on the unique index
	idemInsertLosses int           // INSERT attempts that hit the unique violation
	idemFindHold     time.Duration // models the SELECT round-trip so concurrent same-key callers collide at the INSERT
	customers        map[string]*CustomerRef
	patients         map[string]*PatientRow
	idem             map[string]*IdempotencyRecord
	orders           map[string]*domain.Order
	custRows         map[string]*CustomerOrderRow
	logs             map[string][]StatusLogRow
	relations        map[string]*PatientRelationRow // key patientID|customerID
	authorizations   map[string]*AuthorizationRow   // key orderID
	hospitals        map[string]*HospitalRef        // key hospitalID
	seq              int
	inserted         int
	updateIdemErr    error
}

func newFakeCustomerStore() *fakeCustomerStore {
	return &fakeCustomerStore{
		customers: map[string]*CustomerRef{},
		patients:  map[string]*PatientRow{},
		idem:      map[string]*IdempotencyRecord{},
		orders:    map[string]*domain.Order{},
		custRows:  map[string]*CustomerOrderRow{},
		logs:      map[string][]StatusLogRow{},
		relations: map[string]*PatientRelationRow{},
		authorizations: map[string]*AuthorizationRow{},
		hospitals: map[string]*HospitalRef{},
	}
}

func idemMapKey(actorType, actorID, route, key string) string {
	return actorType + "|" + actorID + "|" + route + "|" + key
}

func (f *fakeCustomerStore) FindCustomerByUser(_ context.Context, userID string) (*CustomerRef, error) {
	c, ok := f.customers[userID]
	if !ok {
		return nil, nil
	}
	cp := *c
	return &cp, nil
}

func (f *fakeCustomerStore) PatientRelation(_ context.Context, patientID, customerID string) (*PatientRelationRow, error) {
	r, ok := f.relations[patientID+"|"+customerID]
	if !ok {
		return nil, nil
	}
	cp := *r
	return &cp, nil
}

// customerNameOf resolves the fake customer's display name for the shared-order OrderedBy projection.
func (f *fakeCustomerStore) customerNameOf(customerID string) string {
	for _, c := range f.customers {
		if c.ID == customerID {
			return c.Name
		}
	}
	return ""
}

func (f *fakeCustomerStore) ListSharedOrders(_ context.Context, customerID, status, cursor string, limit int) ([]CustomerOrderRow, string, bool, error) {
	return nil, "", false, nil
}

func (f *fakeCustomerStore) SharedOrderVisible(_ context.Context, customerID, orderID string) (bool, error) {
	row, ok := f.custRows[orderID]
	if !ok {
		return false, nil
	}
	for _, rel := range f.relations {
		if rel.Role == "MEMBER" && rel.RelationID != "" && row.PatientID != "" {
			// relation key format is patientID|customerID; match order patient + caller
			_ = rel
		}
	}
	// inspect relations map: key = patientID|customerID
	for _, key := range []string{} {
		_ = key
	}
	for k, rel := range f.relations {
		if rel == nil {
			continue
		}
		// split key at last '|'
		sep := -1
		for i := len(k) - 1; i >= 0; i-- {
			if k[i] == '|' {
				sep = i
				break
			}
		}
		if sep <= 0 {
			continue
		}
		patientID, cust := k[:sep], k[sep+1:]
		if patientID == row.PatientID && cust == customerID && rel.Role == "MEMBER" && row.CreatedAt >= rel.JoinedAt {
			if r2, ok2 := f.custRows[orderID]; ok2 {
				r2.ViewerRelationCode = rel.RelationCode
				r2.ViewerRelationText = rel.RelationLabel
				r2.OrderOwnerName = f.customerNameOf(row.CustomerID)
			}
			return true, nil
		}
	}
	return false, nil
}

func (f *fakeCustomerStore) VisibleOrderCounty(_ context.Context, orderID string) (string, error) { return "", nil }

func (f *fakeCustomerStore) VoidAuthorization(_ context.Context, orderID string, now int64) error {
	if a, ok := f.authorizations[orderID]; ok {
		a.Status = "VOID"
	}
	return nil
}

func (f *fakeCustomerStore) HospitalByID(_ context.Context, hospitalID string) (*HospitalRef, error) {
	h, ok := f.hospitals[hospitalID]
	if !ok {
		return nil, nil
	}
	cp := *h
	return &cp, nil
}

func (f *fakeCustomerStore) UpdateOrderHospital(_ context.Context, orderID string, expectedVersion int, hospitalID, hospitalCountyID, hospitalName string, now int64) (bool, error) {
	o, ok := f.orders[orderID]
	if !ok || o.Version != expectedVersion {
		return false, nil
	}
	o.HospitalID, o.HospitalCountyID, o.HospitalName = hospitalID, hospitalCountyID, hospitalName
	o.UpdatedAt = now
	o.Version++
	if r, ok := f.custRows[orderID]; ok {
		r.HospitalID, r.HospitalCountyID, r.HospitalName = hospitalID, hospitalCountyID, hospitalName
		r.UpdatedAt = now
		r.Version = o.Version
	}
	return true, nil
}

func (f *fakeCustomerStore) GetPatient(_ context.Context, patientID string) (*PatientRow, error) {
	p, ok := f.patients[patientID]
	if !ok {
		return nil, nil
	}
	cp := *p
	return &cp, nil
}

func (f *fakeCustomerStore) ListCustomerOrders(_ context.Context, customerID, status, cursor string, limit int) ([]CustomerOrderRow, string, bool, error) {
	// Keep insertion order by scanning fixed memory order via createdAt desc is unnecessary for unit tests.
	rows := make([]CustomerOrderRow, 0)
	for _, r := range f.custRows {
		if r.CustomerID != customerID {
			continue
		}
		if status != "" && r.Status != status {
			continue
		}
		rows = append(rows, *r)
	}
	// deterministic newest-first by createdAt then id
	for i := 0; i < len(rows); i++ {
		for j := i + 1; j < len(rows); j++ {
			if rows[j].CreatedAt > rows[i].CreatedAt || (rows[j].CreatedAt == rows[i].CreatedAt && rows[j].ID > rows[i].ID) {
				rows[i], rows[j] = rows[j], rows[i]
			}
		}
	}
	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}
	next := ""
	if hasMore && len(rows) > 0 {
		next = rows[len(rows)-1].ID
	}
	return rows, next, hasMore, nil
}

func (f *fakeCustomerStore) GetCustomerOrder(_ context.Context, id string) (*CustomerOrderRow, error) {
	r, ok := f.custRows[id]
	if !ok {
		return nil, nil
	}
	cp := *r
	return &cp, nil
}

func (f *fakeCustomerStore) StatusLogs(_ context.Context, orderID string) ([]StatusLogRow, error) {
	src := f.logs[orderID]
	out := make([]StatusLogRow, len(src))
	copy(out, src)
	return out, nil
}

func (f *fakeCustomerStore) FindIdempotency(_ context.Context, actorType, actorID, route, key string) (*IdempotencyRecord, error) {
	f.mu.Lock()
	rec, ok := f.idem[idemMapKey(actorType, actorID, route, key)]
	var cp *IdempotencyRecord
	if ok {
		row := *rec
		row.ResponseBody = append([]byte(nil), rec.ResponseBody...)
		cp = &row
	}
	f.mu.Unlock()
	// The hold sits AFTER the read and outside the mutex: it stands for the SELECT round-trip, so
	// same-key racers all observe "no row yet" and then collide on the unique index — which is the
	// branch under test. It serialises nothing that Postgres serialises.
	if f.idemFindHold > 0 {
		time.Sleep(f.idemFindHold)
	}
	return cp, nil
}

func (f *fakeCustomerStore) InsertIdempotency(_ context.Context, rec *IdempotencyRecord) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.idemInserts++
	k := idemMapKey(rec.ActorType, rec.ActorID, rec.Route, rec.IdemKey)
	if _, exists := f.idem[k]; exists {
		f.idemInsertLosses++
		return errors.New("unique violation")
	}
	cp := *rec
	cp.ResponseBody = append([]byte(nil), rec.ResponseBody...)
	f.idem[k] = &cp
	return nil
}

func (f *fakeCustomerStore) UpdateIdempotencyResponse(_ context.Context, id string, status int, body []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.updateIdemErr != nil {
		return f.updateIdemErr
	}
	for _, rec := range f.idem {
		if rec.ID == id {
			rec.ResponseStatus = status
			rec.ResponseBody = append([]byte(nil), body...)
			return nil
		}
	}
	return nil
}

func (f *fakeCustomerStore) DeleteIdempotency(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for k, rec := range f.idem {
		if rec.ID == id {
			delete(f.idem, k)
		}
	}
	return nil
}

func (f *fakeCustomerStore) WithinTx(ctx context.Context, fn func(tx TxStore) error) error {
	return fn(f)
}

func (f *fakeCustomerStore) LockOrder(_ context.Context, id string) (*domain.Order, error) {
	o, ok := f.orders[id]
	if !ok {
		return nil, nil
	}
	cp := *o
	return &cp, nil
}

func (f *fakeCustomerStore) UpdateOrderState(_ context.Context, id string, expectedVersion int, newStatus domain.Status, actualCheckoutAt, updatedAt int64) (bool, error) {
	o, ok := f.orders[id]
	if !ok || o.Version != expectedVersion {
		return false, nil
	}
	o.Status = string(newStatus)
	if actualCheckoutAt > 0 {
		o.ActualCheckoutAt = actualCheckoutAt
	}
	o.UpdatedAt = updatedAt
	o.Version++
	if r, ok := f.custRows[id]; ok {
		r.Status = o.Status
		r.ActualCheckoutAt = o.ActualCheckoutAt
		r.UpdatedAt = o.UpdatedAt
		r.Version = o.Version
	}
	return true, nil
}

func (f *fakeCustomerStore) InsertStatusLog(_ context.Context, l *StatusLogRow) error {
	f.logs[l.OrderID] = append(f.logs[l.OrderID], *l)
	return nil
}

func (f *fakeCustomerStore) CancelActiveAssignments(context.Context, string, int64) error { return nil }

// RescheduleOrder moves the window under the same optimistic version guard as the SQL tx store.
func (f *fakeCustomerStore) RescheduleOrder(_ context.Context, orderID string, expectedVersion int, startAt, endAt, now int64) (bool, error) {
	o, ok := f.orders[orderID]
	if !ok || o.Version != expectedVersion {
		return false, nil
	}
	o.ScheduledStartAt, o.ScheduledEndAt = startAt, endAt
	o.UpdatedAt = now
	o.Version++
	if r, ok := f.custRows[orderID]; ok {
		r.ScheduledStartAt, r.ScheduledEndAt = startAt, endAt
		r.UpdatedAt = now
		r.Version = o.Version
	}
	return true, nil
}

// InsertAuthorization writes the order's authorization letter (建单事务内首签).
func (f *fakeCustomerStore) InsertAuthorization(_ context.Context, a *AuthorizationRow) error {
	cp := *a
	f.authorizations[a.OrderID] = &cp
	return nil
}

// RenewAuthorization extends the existing letter to the new rescheduled window (每单一行：续签不走 VOID+重插).
func (f *fakeCustomerStore) RenewAuthorization(_ context.Context, orderID string, expiresAt, now int64) error {
	a, ok := f.authorizations[orderID]
	if !ok {
		return nil
	}
	a.ExpiresAt = expiresAt
	a.UpdatedAt = now
	return nil
}

// OrderAuthorization returns the order's current authorization letter.
func (f *fakeCustomerStore) OrderAuthorization(_ context.Context, orderID string) (*AuthorizationRow, error) {
	a, ok := f.authorizations[orderID]
	if !ok {
		return nil, nil
	}
	cp := *a
	return &cp, nil
}
func (f *fakeCustomerStore) InsertAssignment(context.Context, *AssignmentRow) error       { return nil }

// Caregiver offer transitions are exercised in caregiver_service_test.go; the customer tests
// only need the TxStore surface to compile.
func (f *fakeCustomerStore) GetAssignmentByID(context.Context, string) (*AssignmentRow, error) {
	return nil, nil
}
func (f *fakeCustomerStore) AcceptAssignment(context.Context, string, int64) (bool, error) {
	return false, nil
}
func (f *fakeCustomerStore) RejectAssignment(context.Context, string, string, int64) (bool, error) {
	return false, nil
}

func (f *fakeCustomerStore) NextOrderNo(_ context.Context, prefix string) (string, error) {
	f.seq++
	return fmt.Sprintf("%s%04d", prefix, f.seq), nil
}

func (f *fakeCustomerStore) InsertCustomerOrder(_ context.Context, row *CreateOrderTxRow) error {
	f.inserted++
	order := &domain.Order{
		ID: row.OrderID, OrderNo: row.OrderNo, CustomerID: row.CustomerID, CountyID: row.CountyID,
		SkuCode: row.SkuCode, Category: row.Category, Status: row.Status, PaymentStatus: row.PaymentStatus,
		TotalCents: row.TotalCents, ScheduledStartAt: row.ScheduledStartAt, ScheduledEndAt: row.ScheduledEndAt,
		CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}
	f.orders[row.OrderID] = order
	f.custRows[row.OrderID] = &CustomerOrderRow{
		ID: row.OrderID, OrderNo: row.OrderNo, CustomerID: row.CustomerID, CountyID: row.CountyID,
		CountyName: "示范县", SkuCode: row.SkuCode, SkuName: row.SkuName, Category: row.Category,
		Status: row.Status, PaymentStatus: row.PaymentStatus, TotalCents: row.TotalCents,
		ScheduledStartAt: row.ScheduledStartAt, ScheduledEndAt: row.ScheduledEndAt,
		CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt, PatientID: row.PatientID, HospitalID: row.HospitalID, HospitalCountyID: row.HospitalCountyID,
		HospitalName: row.HospitalName, Campus: row.Campus, Remark: row.Remark,
		ConsentVersion: row.ConsentVersion, ContractVersion: row.ContractVersion,
		ReviewTagsJSON: "[]", PatientSnapshot: string(row.PatientSnapshotJSON),
		OrderOwnerName: f.customerNameOf(row.CustomerID),
		ViewerRelationCode: "CHILD",
		ViewerRelationText: "女儿",
	}
	if row.Authorizer != nil {
		cp := *row.Authorizer
		f.authorizations[row.OrderID] = &cp
	}
	if row.StatusLog != nil {
		f.logs[row.OrderID] = append(f.logs[row.OrderID], *row.StatusLog)
	}
	return nil
}

func (f *fakeCustomerStore) MarkOrderReviewed(_ context.Context, orderID string, stars int, text string, tagsJSON []byte, now int64) (bool, error) {
	o, ok := f.orders[orderID]
	if !ok || o.Status != string(domain.StatusCompleted) || o.ReviewStars > 0 {
		return false, nil
	}
	o.ReviewStars = stars
	o.UpdatedAt = now
	o.Version++
	if r, ok := f.custRows[orderID]; ok {
		r.ReviewStars = stars
		r.ReviewText = text
		r.ReviewTagsJSON = string(tagsJSON)
		r.UpdatedAt = now
	}
	return true, nil
}

type fakePriceProvider struct {
	price *CatalogPrice
}

func (f fakePriceProvider) GetPublishedPrice(context.Context, string, string) (*CatalogPrice, error) {
	return f.price, nil
}

type fakePhoneDecryptor struct{}

func (fakePhoneDecryptor) Decrypt(enc string) (string, error) {
	if strings.HasPrefix(enc, "enc:") {
		return strings.TrimPrefix(enc, "enc:"), nil
	}
	return "", errors.New("bad cipher")
}
func (fakePhoneDecryptor) MaskPhone(phone string) string {
	if len(phone) == 11 {
		return phone[:3] + "****" + phone[7:]
	}
	return phone
}

type customerSvcFixture struct {
	svc   *CustomerService
	store *fakeCustomerStore
	now   *time.Time
	p     httptransport.Principal
}

func newCustomerSvcFixture(t *testing.T) *customerSvcFixture {
	t.Helper()
	base := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC) // 18:00 CST
	now := base
	clock.SetForTest(func() time.Time { return now })
	t.Cleanup(func() { clock.SetForTest(func() time.Time { return time.Now() }) })
	store := newFakeCustomerStore()
	store.customers["user-1"] = &CustomerRef{ID: "cust-1", Name: "陈晓梅", CountyID: "county-1"}
	store.patients["pat-1"] = &PatientRow{ID: "pat-1", CustomerID: "cust-1", Name: "李桂兰", Gender: "F", BirthYear: 1958, CountyID: "county-1", RiskLevel: "NORMAL"}
	store.relations["pat-1|cust-1"] = &PatientRelationRow{RelationID: "rel-1", Role: "OWNER", RelationCode: "CHILD", RelationLabel: "女儿", JoinedAt: 1}
	store.patients["pat-other"] = &PatientRow{ID: "pat-other", CustomerID: "cust-2", Name: "王某某", Gender: "M", BirthYear: 1950, CountyID: "county-1"}
	price := &CatalogPrice{
		PriceBookID: "pb-1", PriceBookVersion: "v1", SkuCode: "ESCORT_HALF", SkuName: "半天陪诊",
		Category: "ESCORT", Unit: "次", PriceCents: 12800, Included: []string{"陪诊"}, Excluded: []string{"挂号费"},
	}
	svc := NewCustomerServiceWithAuthorization(store, store, fakePriceProvider{price: price}, fakePhoneDecryptor{}, "consent-2026-12", "contract-2026-12", "auth-2026-12")
	return &customerSvcFixture{
		svc: svc, store: store, now: &now,
		p: httptransport.Principal{UserID: "user-1", ActorType: actor.TypeCustomer, RoleCode: "customer", Channel: "app"},
	}
}

func wantAppCode(t *testing.T, err error, code, status int) *errs.AppError {
	t.Helper()
	if err == nil {
		t.Fatalf("expected AppError(%d), got nil", code)
	}
	var ae *errs.AppError
	if !errors.As(err, &ae) {
		t.Fatalf("expected AppError(%d), got %T: %v", code, err, err)
	}
	if ae.Code != code || ae.HTTPStatus != status {
		t.Fatalf("got AppError code=%d status=%d, want code=%d status=%d", ae.Code, ae.HTTPStatus, code, status)
	}
	return ae
}

func validCreateInput() CreateCustomerOrderInput {
	return CreateCustomerOrderInput{
		SkuCode: "escort_half", PatientID: "pat-1", HospitalName: " 青禾县人民医院 ",
		ScheduledStartAt: 1798279200000, ScheduledEndAt: 1798286400000, // 2026-12-26 18:00..20:00 CST range, only ordering matters
		Remark: " 老人耳背 ", ConsentVersion: "consent-2026-12", ContractVersion: "contract-2026-12",
		AuthorizationVersion: "auth-2026-12",
	}
}

func TestCreateOrderValidationAndOwnership(t *testing.T) {
	f := newCustomerSvcFixture(t)
	ctx := context.Background()
	meta := RequestMeta{RequestID: "req-1"}

	_, err := f.svc.CreateOrder(ctx, f.p, "", "", validCreateInput(), meta)
	wantAppCode(t, err, errs.CodeValidation, 422)

	bad := validCreateInput()
	bad.ConsentVersion = "old"
	_, err = f.svc.CreateOrder(ctx, f.p, "key-1", "hash-1", bad, meta)
	wantAppCode(t, err, errs.CodeValidation, 422)
	if f.store.inserted != 0 {
		t.Fatalf("invalid consent must not create order")
	}

	other := validCreateInput()
	other.PatientID = "pat-other"
	_, err = f.svc.CreateOrder(ctx, f.p, "key-1", "hash-2", other, meta)
	wantAppCode(t, err, errs.CodeNotFound, 404)
	if len(f.store.idem) != 0 {
		t.Fatalf("failed create should release idempotency reservation, got %d", len(f.store.idem))
	}

	// No customer profile -> 403 (with a valid authorizationVersion so the auth version check passes).
	noProfile := f.p
	noProfile.UserID = "user-no-profile"
	noProfileIn := validCreateInput()
	noProfileIn.AuthorizationVersion = "auth-2026-12"
	_, err = f.svc.CreateOrder(ctx, noProfile, "key-2", "hash-3", noProfileIn, meta)
	wantAppCode(t, err, errs.CodeForbidden, 403)
}

func TestCreateOrderSuccessAndPayload(t *testing.T) {
	f := newCustomerSvcFixture(t)
	ctx := context.Background()
	res, err := f.svc.CreateOrder(ctx, f.p, "key-1", "hash-1", validCreateInput(), RequestMeta{RequestID: "req-1"})
	if err != nil {
		t.Fatalf("create failed: %v", err)
	}
	var wrap CustomerOrderWrapper
	if err := json.Unmarshal(res, &wrap); err != nil {
		t.Fatalf("unmarshal wrapper: %v (%s)", err, string(res))
	}
	o := wrap.Order
	if o.ID == "" || !strings.HasPrefix(o.OrderNo, "GC261226") || !strings.HasSuffix(o.OrderNo, "0001") {
		t.Fatalf("unexpected id/orderNo: %q %q", o.ID, o.OrderNo)
	}
	if o.Status != "PENDING_PAY" || o.PaymentStatus != "UNPAID" || o.TotalCents != 12800 || o.SkuName != "半天陪诊" {
		t.Fatalf("unexpected order state: %+v", o)
	}
	// Relation now comes from the caller's patient_relations row (女儿) instead of the old "家属" default.
	if o.PatientName != "李**" || o.PatientRelation != "女儿" || o.PatientAge != 68 || o.PatientGender != "女" {
		t.Fatalf("unexpected patient projection: %+v", o)
	}
	if o.HospitalName != "青禾县人民医院" || o.Campus != "门诊楼" || o.Remark != "老人耳背" {
		t.Fatalf("unexpected hospital/remark: %+v", o)
	}
	if o.ScheduledDateLabel != "12-26" || o.ScheduledSlotLabel != "下午 18:00–20:00" {
		t.Fatalf("unexpected schedule labels: %q %q", o.ScheduledDateLabel, o.ScheduledSlotLabel)
	}
	if o.CaregiverID != nil || o.Handover != nil || o.ReviewStars != nil || len(o.Timeline) != 1 || len(o.ReviewTags) != 0 {
		t.Fatalf("unexpected optional fields: %+v", o)
	}
	if o.Timeline[0].Title != "待支付" || o.Timeline[0].Desc != "提交订单" || !o.Timeline[0].Current {
		t.Fatalf("unexpected timeline: %+v", o.Timeline)
	}
	stored := f.store.orders[o.ID]
	if stored == nil || stored.Status != "PENDING_PAY" || stored.PaymentStatus != "UNPAID" || stored.TotalCents != 12800 {
		t.Fatalf("unexpected stored order: %+v", stored)
	}
	snap := f.store.custRows[o.ID].PatientSnapshot
	if !strings.Contains(snap, "李**") || strings.Contains(snap, "李桂兰") {
		t.Fatalf("patient snapshot should be masked, got %s", snap)
	}
}

func TestCreateOrderIdempotency(t *testing.T) {
	f := newCustomerSvcFixture(t)
	ctx := context.Background()
	meta := RequestMeta{RequestID: "req-1"}
	first, err := f.svc.CreateOrder(ctx, f.p, "same-key", "hash-a", validCreateInput(), meta)
	if err != nil {
		t.Fatalf("first create failed: %v", err)
	}
	second, err := f.svc.CreateOrder(ctx, f.p, "same-key", "hash-a", validCreateInput(), meta)
	if err != nil {
		t.Fatalf("replay failed: %v", err)
	}
	if string(first) != string(second) || f.store.inserted != 1 {
		t.Fatalf("replay should return cached response: inserted=%d", f.store.inserted)
	}
	_, err = f.svc.CreateOrder(ctx, f.p, "same-key", "hash-b", validCreateInput(), meta)
	wantAppCode(t, err, errs.CodeConflict, 409)
	third, err := f.svc.CreateOrder(ctx, f.p, "other-key", "hash-a", validCreateInput(), meta)
	if err != nil {
		t.Fatalf("different key failed: %v", err)
	}
	if string(third) == string(first) || f.store.inserted != 2 {
		t.Fatalf("different key should create a new order")
	}
}

func seedCustomerOrder(f *fakeCustomerStore, id, status string) {
	f.orders[id] = &domain.Order{
		ID: id, OrderNo: "GC2612260099", CustomerID: "cust-1", CountyID: "county-1",
		SkuCode: "ESCORT_HALF", Category: "ESCORT", Status: status, PaymentStatus: "PAID",
		TotalCents: 12800, ScheduledStartAt: 1798279200000, ScheduledEndAt: 1798286400000,
		CreatedAt: 1798270000000, UpdatedAt: 1798270000000,
	}
	f.custRows[id] = &CustomerOrderRow{
		ID: id, OrderNo: "GC2612260099", CustomerID: "cust-1", CountyID: "county-1", CountyName: "示范县",
		SkuCode: "ESCORT_HALF", SkuName: "半天陪诊", Category: "ESCORT", Status: status, PaymentStatus: "PAID",
		TotalCents: 12800, PaidCents: 12800, ScheduledStartAt: 1798279200000, ScheduledEndAt: 1798286400000,
		PatientID: "pat-1", HospitalName: "青禾县人民医院", Campus: "门诊楼",
		ConsentVersion: "consent-2026-12", ContractVersion: "contract-2026-12", ReviewTagsJSON: "[]",
		PatientSnapshot: `{"name":"李**","gender":"F","birthYear":1958,"relation":"母亲"}`,
		CreatedAt:       1798270000000, UpdatedAt: 1798270000000,
	}
	f.logs[id] = []StatusLogRow{{ID: "log-1", OrderID: id, FromStatus: "", ToStatus: status, OperatorType: "SYSTEM", OperatorID: "sys", OperatorName: "系统", Channel: "internal", Reason: "状态更新", CreatedAt: 1798270000000}}
}

func TestConfirmOrderFlowAndIdempotency(t *testing.T) {
	f := newCustomerSvcFixture(t)
	ctx := context.Background()
	seedCustomerOrder(f.store, "order-1", "PENDING_CONFIRM")
	meta := RequestMeta{RequestID: "req-confirm"}

	// Missing idempotency key -> 422.
	_, err := f.svc.ConfirmOrder(ctx, f.p, "order-1", "", "hash", meta)
	wantAppCode(t, err, errs.CodeValidation, 422)

	res, err := f.svc.ConfirmOrder(ctx, f.p, "order-1", "confirm-key", "hash-c", meta)
	if err != nil {
		t.Fatalf("confirm failed: %v", err)
	}
	var co CustomerOrder
	if err := json.Unmarshal(res, &co); err != nil {
		t.Fatalf("unmarshal confirm: %v", err)
	}
	if co.Status != "COMPLETED" || co.CheckinAt != nil {
		t.Fatalf("unexpected confirmed order: %+v", co)
	}
	stored := f.store.orders["order-1"]
	if stored.Status != "COMPLETED" || stored.ActualCheckoutAt != f.now.UnixMilli() || stored.Version != 1 {
		t.Fatalf("unexpected stored order after confirm: %+v", stored)
	}
	if len(f.store.logs["order-1"]) != 2 || f.store.logs["order-1"][1].OperatorType != "CUSTOMER" || f.store.logs["order-1"][1].Reason != "家属确认完成" {
		t.Fatalf("expected customer confirm status log, got %+v", f.store.logs["order-1"])
	}
	// Replay does not append another log.
	if _, err := f.svc.ConfirmOrder(ctx, f.p, "order-1", "confirm-key", "hash-c", meta); err != nil {
		t.Fatalf("replay confirm failed: %v", err)
	}
	if len(f.store.logs["order-1"]) != 2 {
		t.Fatalf("idempotent replay should not append logs, got %d", len(f.store.logs["order-1"]))
	}
	// New key on already-completed order -> 42001 with allowedStatus.
	_, err = f.svc.ConfirmOrder(ctx, f.p, "order-1", "confirm-key-2", "hash-c", meta)
	ae := wantAppCode(t, err, errs.CodeOrderStateInvalid, 422)
	body, _ := json.Marshal(ae.Body)
	if !strings.Contains(string(body), "PENDING_CONFIRM") {
		t.Fatalf("expected allowedStatus in error body, got %s", string(body))
	}
	// Non-owner on an order that exists -> 403 + 48006 (shared-order read-only: only the ordering
	// customer may operate it; membership is checked separately by detail visibility).
	other := f.p
	other.UserID = "user-2"
	f.store.customers["user-2"] = &CustomerRef{ID: "cust-2", Name: "周建国", CountyID: "county-1"}
	_, err = f.svc.ConfirmOrder(ctx, other, "order-1", "confirm-key-3", "hash-c", meta)
	wantAppCode(t, err, errs.CodeSharedOrderReadOnly, 403)
}

func TestReviewOrderFlow(t *testing.T) {
	f := newCustomerSvcFixture(t)
	ctx := context.Background()
	seedCustomerOrder(f.store, "order-r", "PENDING_CONFIRM")
	// Not completed yet -> 42001.
	_, err := f.svc.ReviewOrder(ctx, f.p, "order-r", ReviewInput{Stars: 5})
	wantAppCode(t, err, errs.CodeOrderStateInvalid, 422)

	f.store.orders["order-r"].Status = "COMPLETED"
	f.store.custRows["order-r"].Status = "COMPLETED"

	_, err = f.svc.ReviewOrder(ctx, f.p, "order-r", ReviewInput{Stars: 6})
	wantAppCode(t, err, errs.CodeValidation, 422)
	_, err = f.svc.ReviewOrder(ctx, f.p, "order-r", ReviewInput{Stars: 5, Tags: []string{strings.Repeat("长", 17)}})
	wantAppCode(t, err, errs.CodeValidation, 422)

	co, err := f.svc.ReviewOrder(ctx, f.p, "order-r", ReviewInput{Stars: 5, Tags: []string{" 准时到院 ", "", "耐心细致"}, Text: "  很细致  "})
	if err != nil {
		t.Fatalf("review failed: %v", err)
	}
	if co.ReviewStars == nil || *co.ReviewStars != 5 || co.ReviewText == nil || *co.ReviewText != "很细致" || len(co.ReviewTags) != 2 || co.ReviewTags[0] != "准时到院" {
		t.Fatalf("unexpected review result: %+v", co)
	}
	if f.store.orders["order-r"].Version != 1 || f.store.orders["order-r"].ReviewStars != 5 {
		t.Fatalf("expected reviewed order version bump: %+v", f.store.orders["order-r"])
	}
	// Duplicate review -> 40900.
	_, err = f.svc.ReviewOrder(ctx, f.p, "order-r", ReviewInput{Stars: 4})
	wantAppCode(t, err, errs.CodeConflict, 409)

	// Non-owner review -> 403 + 48006 (shared-order read-only).
	other := f.p
	other.UserID = "user-2"
	f.store.customers["user-2"] = &CustomerRef{ID: "cust-2", Name: "周建国", CountyID: "county-1"}
	_, err = f.svc.ReviewOrder(ctx, other, "order-r", ReviewInput{Stars: 5})
	wantAppCode(t, err, errs.CodeSharedOrderReadOnly, 403)
}

func TestListAndDetailIsolation(t *testing.T) {
	f := newCustomerSvcFixture(t)
	ctx := context.Background()
	seedCustomerOrder(f.store, "order-a", "COMPLETED")
	seedCustomerOrder(f.store, "order-b", "PAID")
	f.store.custRows["order-b"].CreatedAt = 1798270000001

	list, err := f.svc.ListOrders(ctx, f.p, "COMPLETED", "", 20)
	if err != nil {
		t.Fatalf("list failed: %v", err)
	}
	if len(list.Items) != 1 || list.Items[0].ID != "order-a" || list.Items[0].CaregiverTags == nil || list.Items[0].Timeline == nil {
		t.Fatalf("unexpected list: %+v", list)
	}
	_, err = f.svc.ListOrders(ctx, f.p, "NOT_A_STATUS", "", 20)
	wantAppCode(t, err, errs.CodeValidation, 422)

	other := f.p
	other.UserID = "user-2"
	f.store.customers["user-2"] = &CustomerRef{ID: "cust-2", Name: "周建国", CountyID: "county-1"}
	_, err = f.svc.OrderDetail(ctx, other, "order-a")
	wantAppCode(t, err, errs.CodeNotFound, 404)
	detail, err := f.svc.OrderDetail(ctx, f.p, "order-a")
	if err != nil || detail.ID != "order-a" {
		t.Fatalf("detail failed: %+v err=%v", detail, err)
	}
}
