package application

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"guard-care/internal/shared/kernel/actor"
	"guard-care/internal/shared/kernel/errs"
	"guard-care/internal/shared/kernel/idem"
	httptransport "guard-care/internal/shared/transport/http"
)

// scopeRepo is the payment Repo double for the DataScope arms (review M3). It records the county scope
// every read receives, so a discarded ResolveCountyScope return value is visible in the assertions
// instead of only in a database.
type scopeRepo struct {
	facts            *OrderPayFacts
	factsErr         error
	completeErr      error
	refundCounty     string // ListRefunds argument
	refundGetCounty  string // GetRefund argument
	createdRefunds   int
	completedRefunds int
	failedRefunds    int
	upsertCount      int
}

func (m *scopeRepo) ChannelList(context.Context) ([]ChannelRecord, error) { return nil, nil }
func (m *scopeRepo) ChannelGet(context.Context, string, string) (*ChannelRecord, error) {
	return nil, nil
}
func (m *scopeRepo) ChannelUpsert(context.Context, *ChannelRecord) error { return nil }
func (m *scopeRepo) ChannelSaveValidation(context.Context, string, string, bool, bool, int64) error {
	return nil
}
func (m *scopeRepo) OrderPayFacts(context.Context, string) (*OrderPayFacts, error) {
	return m.facts, m.factsErr
}
func (m *scopeRepo) CustomerIDByUser(context.Context, string) (string, error) { return "", nil }
func (m *scopeRepo) HasActivePayment(context.Context, string) (bool, error)   { return false, nil }
func (m *scopeRepo) CreatePaymentOrder(context.Context, *PaymentOrder) error  { return nil }
func (m *scopeRepo) FindPaymentOrder(context.Context, string) (*PaymentOrder, error) {
	return nil, nil
}

func (m *scopeRepo) FindLatestPaymentOrder(context.Context, string) (*PaymentOrder, error) {
	return nil, nil
}
func (m *scopeRepo) FindLatestPaidPaymentOrder(context.Context, string) (*PaymentOrder, error) {
	return &PaymentOrder{ID: "po-1", Channel: "WECHAT"}, nil
}
func (m *scopeRepo) InsertWebhook(context.Context, string, string, string, string, int64) (bool, error) {
	return true, nil
}
func (m *scopeRepo) MarkWebhookProcessed(context.Context, string, int64) error { return nil }
func (m *scopeRepo) MarkPaymentSuccess(context.Context, string, string, int64, int64) (string, int64, int64, error) {
	return "", 0, 0, nil
}
func (m *scopeRepo) CreateRefund(context.Context, *RefundItem, string) error {
	m.createdRefunds++
	return nil
}
func (m *scopeRepo) CompleteRefund(context.Context, string, string, int64) (string, int64, int64, int64, error) {
	if m.completeErr != nil {
		return "", 0, 0, 0, m.completeErr
	}
	m.completedRefunds++
	return "order-1", 5000, 12000, 9000, nil
}
func (m *scopeRepo) FailRefund(context.Context, string, int64) error {
	m.failedRefunds++
	return nil
}
func (m *scopeRepo) ListRefunds(_ context.Context, _, _, countyID, _ string, _ int) ([]RefundItem, string, bool, error) {
	m.refundCounty = countyID
	return []RefundItem{}, "", false, nil
}
func (m *scopeRepo) GetRefund(_ context.Context, _, countyID string) (*RefundItem, error) {
	m.refundGetCounty = countyID
	return nil, nil
}
func (m *scopeRepo) UpsertRecon(context.Context, *ReconItem) error {
	m.upsertCount++
	return nil
}
func (m *scopeRepo) ListRecon(context.Context, string, string, int64, int64, int) ([]ReconItem, error) {
	return []ReconItem{{ID: "recon-1", Channel: "WECHAT", BillDate: "2026-12-25"}}, nil
}
func (m *scopeRepo) GetRecon(context.Context, string) (*ReconItem, error) {
	return &ReconItem{ID: "recon-1", Channel: "WECHAT", BillDate: "2026-12-25"}, nil
}
func (m *scopeRepo) ReconFacts(context.Context, string, int64, int64) (int64, int, int64, int, error) {
	return 100000, 7, 0, 0, nil
}

func newScopeService(m Repo) *Service {
	return NewService(m, nil, nil, newMemKeys(), "test-enc-domain", "test-webhook-domain")
}

func errOf(_ *RefundItem, err error) error { return err }

func staffPrincipal(role, countyID string) httptransport.Principal {
	return httptransport.Principal{
		ActorType: actor.TypeStaff, UserID: "staff-1", Name: "财务", RoleCode: role, CountyID: countyID,
	}
}

func appErr(t *testing.T, err error) *errs.AppError {
	t.Helper()
	if err == nil {
		return nil
	}
	ae, ok := errs.As(err)
	if !ok {
		t.Fatalf("expected *errs.AppError, got %T (%v)", err, err)
	}
	return ae
}

// Review M3: an A-county finance identity must not be able to refund a B-county order. Before the fix
// Refund never called ResolveCountyScope, so the write went through with 200.
func TestRefundRefusesCrossCountyOrder(t *testing.T) {
	cases := []struct {
		name        string
		role        string
		principal   string
		orderCounty string
		wantCode    int
	}{
		{"county finance on other county", "finance", "county-A", "county-B", errs.CodeForbidden},
		{"county finance on own county", "finance", "county-A", "county-A", 0},
		{"platform admin any county", "platform_admin", "county-A", "county-B", 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := &scopeRepo{facts: &OrderPayFacts{
				OrderID: "order-1", CountyID: tc.orderCounty, Status: "IN_SERVICE", PaymentStatus: "PARTIAL_REFUND",
				TotalCents: 12000, PaidCents: 12000, RefundedCents: 7000, ServiceCents: 9000,
			}}
			_, err := newScopeService(m).Refund(context.Background(), staffPrincipal(tc.role, tc.principal),
				"order-1", RefundInput{AmountCents: 1000, Reason: "重复支付退款"}, "key-refund", "hash-a", RequestMeta{})
			ae := appErr(t, err)
			got := 0
			if ae != nil {
				got = ae.Code
			}
			if got != tc.wantCode {
				t.Fatalf("refund code = %d, want %d (err=%v)", got, tc.wantCode, err)
			}
			if tc.wantCode != errs.CodeForbidden {
				return
			}
			// The refusal must happen before anything is written.
			if m.createdRefunds != 0 || m.completedRefunds != 0 || m.failedRefunds != 0 {
				t.Fatalf("cross-county refund wrote refund_orders rows: created=%d completed=%d failed=%d",
					m.createdRefunds, m.completedRefunds, m.failedRefunds)
			}
		})
	}
}

// Review M3: the resolved scope has to reach the refund reads, otherwise a county finance identity lists
// (and reads by id) refunds of every county.
func TestRefundReadsCarryCountyScope(t *testing.T) {
	m := &scopeRepo{}
	svc := newScopeService(m)
	if _, err := svc.ListRefunds(context.Background(), staffPrincipal("finance", "county-A"), "", "", "", 10); err != nil {
		t.Fatalf("ListRefunds: %v", err)
	}
	if m.refundCounty != "county-A" {
		t.Fatalf("ListRefunds must filter on the resolved county scope, got %q", m.refundCounty)
	}
	if ae := appErr(t, errOf(svc.GetRefund(context.Background(), staffPrincipal("finance", "county-A"), "rf-1"))); ae == nil || ae.Code != errs.CodeNotFound {
		t.Fatalf("GetRefund outside the county scope must report 404, got %v", ae)
	}
	if m.refundGetCounty != "county-A" {
		t.Fatalf("GetRefund must filter on the resolved county scope, got %q", m.refundGetCounty)
	}
	if _, err := svc.ListRefunds(context.Background(), staffPrincipal("platform_admin", "county-A"), "", "", "", 10); err != nil {
		t.Fatalf("ListRefunds platform: %v", err)
	}
	if m.refundCounty != "" {
		t.Fatalf("platform_admin without a countyId filter keeps the empty (all-county) scope, got %q", m.refundCounty)
	}
}

// Review M3: payment_reconciliation has no county dimension, so a county-bound identity may neither read
// nor regenerate the platform-wide daily bill.
func TestReconciliationFamilyIsPlatformScoped(t *testing.T) {
	m := &scopeRepo{}
	svc := newScopeService(m)
	county := staffPrincipal("finance", "county-A")
	if _, err := svc.ListRecon(context.Background(), county, "", "2026-12-25", 0, 0, 10); appErr(t, err) == nil || appErr(t, err).Code != errs.CodeForbidden {
		t.Fatalf("county identity must not list platform reconciliation rows, got %v", err)
	}
	if _, err := svc.GetRecon(context.Background(), county, "recon-1"); appErr(t, err) == nil || appErr(t, err).Code != errs.CodeForbidden {
		t.Fatalf("county identity must not read one platform reconciliation row, got %v", err)
	}
	if _, err := svc.RunRecon(context.Background(), county, "2026-12-25", "", "key-recon", "hash-a", RequestMeta{}); appErr(t, err) == nil || appErr(t, err).Code != errs.CodeForbidden {
		t.Fatalf("county identity must not regenerate platform reconciliation, got %v", err)
	}
	if m.upsertCount != 0 {
		t.Fatalf("refused RunRecon must not write payment_reconciliation, upserts=%d", m.upsertCount)
	}
	if _, err := svc.RunRecon(context.Background(), staffPrincipal("platform_admin", ""), "2026-12-25", "WECHAT", "key-recon", "hash-b", RequestMeta{}); err != nil {
		t.Fatalf("platform_admin RunRecon: %v", err)
	}
	if m.upsertCount == 0 {
		t.Fatal("platform_admin RunRecon must still write the daily rows")
	}
}

// Review M2: when the guarded UPDATE matches no row the service must report the documented 422 + 45005
// (not a 50000) and must not mark the refund as completed.
func TestRefundMapsCapGuardTo45005(t *testing.T) {
	m := &scopeRepo{
		// 9000 already refunded of 12000 paid, asking 2000: the in-service pre-check passes, so the only
		// thing that can stop this is the database-side cap guard (the racing writer took the rest).
		facts: &OrderPayFacts{OrderID: "order-1", CountyID: "county-A", Status: "IN_SERVICE",
			PaymentStatus: "PARTIAL_REFUND", TotalCents: 12000, PaidCents: 12000, RefundedCents: 9000, ServiceCents: 9000},
		completeErr: ErrRefundCapExceeded,
	}
	_, err := newScopeService(m).Refund(context.Background(), staffPrincipal("finance", "county-A"), "order-1",
		RefundInput{AmountCents: 2000, Reason: "重复支付退款"}, "key-cap", "hash-a", RequestMeta{})
	ae := appErr(t, err)
	if ae == nil || ae.Code != errs.CodeRefundExceedsPaid {
		t.Fatalf("concurrent over-refund must map to 45005, got %v", err)
	}
	if m.completedRefunds != 0 {
		t.Fatalf("cap-guard failure must not report a completed refund, completed=%d", m.completedRefunds)
	}
	if m.failedRefunds != 1 {
		t.Fatalf("cap-guard failure must mark the created refund FAILED, failed=%d", m.failedRefunds)
	}
}

// memKeys implements idem.Store over a map (the same port the production wiring injects, see
// internal/bootstrap/app.go) so the payment write endpoints can be exercised through their real
// entry point instead of the unexported apply* helpers.
type memKeys struct{ m map[string]*idem.Record }

func newMemKeys() *memKeys { return &memKeys{m: map[string]*idem.Record{}} }

func (k *memKeys) FindIdempotency(_ context.Context, actorType, actorID, route, key string) (*idem.Record, error) {
	return k.m[actorType+"|"+actorID+"|"+route+"|"+key], nil
}

func (k *memKeys) InsertIdempotency(_ context.Context, rec *idem.Record) error {
	k.m[rec.ActorType+"|"+rec.ActorID+"|"+rec.Route+"|"+rec.IdemKey] = rec
	return nil
}

func (k *memKeys) UpdateIdempotencyResponse(_ context.Context, recID string, status int, body []byte) error {
	for _, rec := range k.m {
		if rec.ID == recID {
			rec.ResponseStatus, rec.ResponseBody = status, body
			return nil
		}
	}
	return errors.New("idempotency record not found: " + recID)
}

func (k *memKeys) DeleteIdempotency(_ context.Context, recID string) error {
	for key, rec := range k.m {
		if rec.ID == recID {
			delete(k.m, key)
		}
	}
	return nil
}

// refundFacts is an order that still has room for a 1000-cent refund, so the request reaches the
// refund write and only the idempotency gate can stop it.
func refundFacts() *OrderPayFacts {
	return &OrderPayFacts{OrderID: "order-1", CountyID: "county-A", Status: "IN_SERVICE",
		PaymentStatus: "PARTIAL_REFUND", TotalCents: 12000, PaidCents: 12000, RefundedCents: 7000, ServiceCents: 9000}
}

// Review S11: POST /admin/orders/:id/refund is documented as Idempotency-Key 必填
// (docs/API契约与接口清单.md:662). The key is read through the shared kernel store, not a second copy.
func TestRefundRequiresIdempotencyKey(t *testing.T) {
	m := &scopeRepo{facts: refundFacts()}
	_, err := newScopeService(m).Refund(context.Background(), staffPrincipal("finance", "county-A"), "order-1",
		RefundInput{AmountCents: 1000, Reason: "重复支付退款"}, "", "hash-a", RequestMeta{})
	ae := appErr(t, err)
	if ae == nil || ae.Code != errs.CodeValidation {
		t.Fatalf("missing Idempotency-Key must answer 422 + 42200, got %v", err)
	}
	if m.createdRefunds != 0 || m.completedRefunds != 0 {
		t.Fatalf("a refused request must not write refund_orders, created=%d completed=%d",
			m.createdRefunds, m.completedRefunds)
	}
}

// A double click used to mint two refund_orders rows and move money twice. Same key + same body replays
// the first response; same key + different body is a conflict, never a second execution.
func TestRefundReplaysSameIdempotencyKey(t *testing.T) {
	m := &scopeRepo{facts: refundFacts()}
	svc := newScopeService(m)
	first, err := svc.Refund(context.Background(), staffPrincipal("finance", "county-A"), "order-1",
		RefundInput{AmountCents: 1000, Reason: "重复支付退款"}, "key-1", idem.Hash([]byte(`{"amountCents":1000}`)), RequestMeta{})
	if err != nil {
		t.Fatalf("first refund: %v", err)
	}
	second, err := svc.Refund(context.Background(), staffPrincipal("finance", "county-A"), "order-1",
		RefundInput{AmountCents: 1000, Reason: "重复支付退款"}, "key-1", idem.Hash([]byte(`{"amountCents":1000}`)), RequestMeta{})
	if err != nil {
		t.Fatalf("replayed refund: %v", err)
	}
	if m.createdRefunds != 1 {
		t.Fatalf("replay must not execute the refund again, created=%d", m.createdRefunds)
	}
	if !bytes.Equal(first, second) {
		t.Fatalf("replay must return the first response body, got %s want %s", second, first)
	}
	_, err = svc.Refund(context.Background(), staffPrincipal("finance", "county-A"), "order-1",
		RefundInput{AmountCents: 5000, Reason: "重复支付退款"}, "key-1", idem.Hash([]byte(`{"amountCents":5000}`)), RequestMeta{})
	ae := appErr(t, err)
	if ae == nil || ae.Code != errs.CodeConflict {
		t.Fatalf("same key with a different body must answer 40900, got %v", err)
	}
	if m.createdRefunds != 1 {
		t.Fatalf("a conflicting key must not execute the refund, created=%d", m.createdRefunds)
	}
}

// A business refusal releases the reservation (idem.Run deletes it), so the same key can still carry
// the corrected retry; without that release every retry after one 403 would answer 409 forever.
func TestRefundReleasesReservationAfterBusinessRefusal(t *testing.T) {
	m := &scopeRepo{facts: refundFacts()}
	store := newMemKeys()
	svc := NewService(m, nil, nil, store, "test-enc-domain", "test-webhook-domain")
	other := staffPrincipal("finance", "county-A")
	crossCounty := &OrderPayFacts{OrderID: "order-1", CountyID: "county-B", Status: "IN_SERVICE",
		PaymentStatus: "PARTIAL_REFUND", TotalCents: 12000, PaidCents: 12000, RefundedCents: 7000, ServiceCents: 9000}
	m.facts = crossCounty
	ae := appErr(t, func() error {
		_, err := svc.Refund(context.Background(), other, "order-1",
			RefundInput{AmountCents: 1000, Reason: "重复支付退款"}, "key-retry", "hash-a", RequestMeta{})
		return err
	}())
	if ae == nil || ae.Code != errs.CodeForbidden {
		t.Fatalf("cross-county refund must answer 40300, got %v", ae)
	}
	if len(store.m) != 0 {
		t.Fatalf("a refused run must release its idempotency reservation, rows=%d", len(store.m))
	}
	m.facts = refundFacts()
	if _, err := svc.Refund(context.Background(), other, "order-1",
		RefundInput{AmountCents: 1000, Reason: "重复支付退款"}, "key-retry", "hash-a", RequestMeta{}); err != nil {
		t.Fatalf("the same key must carry the corrected retry, got %v", err)
	}
	if m.createdRefunds != 1 {
		t.Fatalf("retry after a refusal must execute once, created=%d", m.createdRefunds)
	}
}
