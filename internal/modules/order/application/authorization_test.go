package application

import (
	"context"
	"encoding/json"
	"testing"

	"guard-care/internal/shared/kernel/errs"
)

// TestCreateOrderWritesAuthorizationsAndSharedVisibility covers the per-order authorization letter
// and the shared-order read-only semantics (数据库设计 §3.9.6–3.9.7) at the service layer.
func TestCreateOrderWritesAuthorizationsAndSharedVisibility(t *testing.T) {
	f := newCustomerSvcFixture(t)
	ctx := context.Background()
	// Missing authorizationVersion -> 48005.
	bad := validCreateInput()
	bad.AuthorizationVersion = ""
	_, err := f.svc.CreateOrder(ctx, f.p, "k-bad", "h-bad", bad, RequestMeta{RequestID: "r0"})
	wantAppCode(t, err, errs.CodePatientAuthorizationRequired, 422)

	res, err := f.svc.CreateOrder(ctx, f.p, "k-ok", "h-ok", validCreateInput(), RequestMeta{RequestID: "r1"})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	var wrap CustomerOrderWrapper
	if err := json.Unmarshal(res, &wrap); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	o := wrap.Order
	if !o.IsOwnOrder || o.ReadOnly || o.OrderedBy == nil || o.OrderedBy.RelationLabel != "我" {
		t.Fatalf("own order visibility = %+v", o)
	}
	auth, ok := f.store.authorizations[o.ID]
	if !ok || auth.Status != "SIGNED" || auth.Version != "auth-2026-12" || auth.RelationCode != "CHILD" || len(auth.ScopeJSON) == 0 {
		t.Fatalf("authorization row = %+v", auth)
	}

	// A shared member (ACTIVE relation, joined before order creation) sees the order read-only.
	f.store.customers["user-2"] = &CustomerRef{ID: "cust-2", Name: "周建国", CountyID: "county-1"}
	f.store.relations["pat-1|cust-2"] = &PatientRelationRow{RelationID: "rel-2", Role: "MEMBER", RelationCode: "SPOUSE", RelationLabel: "配偶", JoinedAt: 1}
	member := f.p
	member.UserID = "user-2"
	detail, err := f.svc.OrderDetail(ctx, member, o.ID)
	if err != nil {
		t.Fatalf("shared detail: %v", err)
	}
	if detail.IsOwnOrder || !detail.ReadOnly || detail.TotalCents != 0 || detail.OrderedBy == nil || detail.OrderedBy.RelationLabel != "女儿" {
		t.Fatalf("shared detail = %+v", detail)
	}
	// Shared member cannot confirm (48006).
	_, err = f.svc.ConfirmOrder(ctx, member, o.ID, "k-c", "h-c", RequestMeta{RequestID: "r2"})
	wantAppCode(t, err, errs.CodeSharedOrderReadOnly, 403)
	// Shared member cannot cancel either (48006).
	_, err = f.svc.CancelOrder(ctx, member, o.ID, "k-x", "h-x", CancelOrderInput{Reason: "不想了"})
	wantAppCode(t, err, errs.CodeSharedOrderReadOnly, 403)

	// Owner cancels a PENDING_PAY order -> CANCELLED and the authorization letter is voided.
	out, err := f.svc.CancelOrder(ctx, f.p, o.ID, "k-cancel", "h-cancel", CancelOrderInput{Reason: "临时有事"})
	if err != nil {
		t.Fatalf("cancel: %v", err)
	}
	var cw CustomerOrderWrapper
	_ = json.Unmarshal(out, &cw)
	if cw.Order.Status != "CANCELLED" {
		t.Fatalf("cancelled status = %q", cw.Order.Status)
	}
	if f.store.authorizations[o.ID].Status != "VOID" {
		t.Fatalf("authorization must be VOID after cancel, got %q", f.store.authorizations[o.ID].Status)
	}
}

// TestRescheduleOrderRules covers POST /api/v1/app/orders/:id/reschedule: validation, ownership,
// state window, authorization re-issue with a new expiry, and shared-member read-only refusal.
func TestRescheduleOrderRules(t *testing.T) {
	f := newCustomerSvcFixture(t)
	ctx := context.Background()
	res, err := f.svc.CreateOrder(ctx, f.p, "k-c", "h-c", validCreateInput(), RequestMeta{RequestID: "r0"})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	var wrap CustomerOrderWrapper
	_ = json.Unmarshal(res, &wrap)
	o := wrap.Order
	oldAuth := *f.store.authorizations[o.ID]

	// validation: start must be in the future / end after start
	if _, err := f.svc.RescheduleOrder(ctx, f.p, o.ID, "k-r1", "h-r1", RescheduleInput{ScheduledStartAt: 1, ScheduledEndAt: 2}); err == nil {
		t.Fatalf("past start must be rejected")
	}
	future := oldAuth.ExpiresAt
	if _, err := f.svc.RescheduleOrder(ctx, f.p, o.ID, "k-r2", "h-r2", RescheduleInput{ScheduledStartAt: future, ScheduledEndAt: future}); err == nil {
		t.Fatalf("end <= start must be rejected")
	}

	// a shared member cannot reschedule (48006) — checked before the state guard so the message is 48006
	f.store.customers["user-2"] = &CustomerRef{ID: "cust-2", Name: "周建国", CountyID: "county-1"}
	member := f.p
	member.UserID = "user-2"
	_, err = f.svc.RescheduleOrder(ctx, member, o.ID, "k-r3", "h-r3", RescheduleInput{ScheduledStartAt: future, ScheduledEndAt: future + 3600_000})
	wantAppCode(t, err, errs.CodeSharedOrderReadOnly, 403)

	// PENDING_PAY is before payment and is refused; move the order to PAID to reschedule.
	_, err = f.svc.RescheduleOrder(ctx, f.p, o.ID, "k-r3b", "h-r3b", RescheduleInput{ScheduledStartAt: future, ScheduledEndAt: future + 3600_000})
	if err == nil {
		t.Fatalf("PENDING_PAY order must not be reschedulable")
	}
	paid := f.store.orders[o.ID]
	paid.Status = "PAID"
	if r, ok := f.store.custRows[o.ID]; ok {
		r.Status = "PAID"
	}

	// owner reschedules: window moved, authorization renewed in place (每单一行、order_id 唯一：
	// 续签保留原行与 signed_at/evidence，仅 expires_at 延到新窗口 +24h，状态仍 SIGNED)
	start2, end2 := oldAuth.ExpiresAt+1000, oldAuth.ExpiresAt+3600_000+1000
	out, err := f.svc.RescheduleOrder(ctx, f.p, o.ID, "k-r4", "h-r4", RescheduleInput{ScheduledStartAt: start2, ScheduledEndAt: end2, Reason: "老人复诊改期"})
	if err != nil {
		t.Fatalf("reschedule: %v", err)
	}
	var rw CustomerOrderWrapper
	_ = json.Unmarshal(out, &rw)
	if rw.Order.Status != "PAID" || rw.Order.ScheduledStartAt != start2 || rw.Order.ScheduledEndAt != end2 {
		t.Fatalf("rescheduled order = %+v", rw.Order)
	}
	newAuth := f.store.authorizations[o.ID]
	if newAuth.Status != "SIGNED" || newAuth.ID != oldAuth.ID || newAuth.ExpiresAt != end2+24*60*60*1000 {
		t.Fatalf("renewed authorization = %+v (old id %s)", newAuth, oldAuth.ID)
	}
	if len(f.store.logs[o.ID]) != 2 {
		t.Fatalf("status logs = %d, want 2", len(f.store.logs[o.ID]))
	}

	// an order that has already entered service cannot be rescheduled
	paid.Status = "IN_SERVICE"
	paid.ActualCheckinAt = 123
	_, err = f.svc.RescheduleOrder(ctx, f.p, o.ID, "k-r5", "h-r5", RescheduleInput{ScheduledStartAt: start2, ScheduledEndAt: end2})
	if err == nil {
		t.Fatalf("IN_SERVICE order must not be reschedulable")
	}
}

// TestHospitalCountyIsSeparateFromOrderCounty covers §3.9.8: the hospital county (chosen by the
// ordering customer via hospitalId) is stored as hospital_county_id while orders.county_id stays the
// patient's (ownership) county; unknown/disabled hospital rejects; reschedule can change the
// hospital without moving orders.county_id.
func TestHospitalCountyIsSeparateFromOrderCounty(t *testing.T) {
	f := newCustomerSvcFixture(t)
	ctx := context.Background()
	// Hospital master: hospital h-1 is in county-2 while the patient (pat-1) is in county-1.
	f.store.hospitals["h-1"] = &HospitalRef{ID: "h-1", CountyID: "county-2", Name: "邻县中心医院"}
	f.store.hospitals["h-2"] = &HospitalRef{ID: "h-2", CountyID: "county-2", Name: "邻县第二医院"}

	// unknown hospitalId -> validation error
	bad := validCreateInput()
	bad.HospitalID = "h-none"
	if _, err := f.svc.CreateOrder(ctx, f.p, "k-h-bad", "h-h-bad", bad, RequestMeta{RequestID: "rh0"}); err == nil {
		t.Fatalf("unknown hospitalId must be rejected")
	}

	in := validCreateInput()
	in.HospitalID = "h-1"
	res, err := f.svc.CreateOrder(ctx, f.p, "k-h1", "h-h1", in, RequestMeta{RequestID: "rh1"})
	if err != nil {
		t.Fatalf("create with hospital: %v", err)
	}
	var wrap CustomerOrderWrapper
	_ = json.Unmarshal(res, &wrap)
	o := wrap.Order
	if o.HospitalID != "h-1" || o.HospitalCountyID != "county-2" || o.HospitalName != "邻县中心医院" {
		t.Fatalf("hospital fields = %q %q %q", o.HospitalID, o.HospitalCountyID, o.HospitalName)
	}
	// The ownership county is still the patient county (county-1), NOT the hospital county.
	if f.store.orders[o.ID].CountyID != "county-1" {
		t.Fatalf("order ownership county = %q, want county-1", f.store.orders[o.ID].CountyID)
	}

	// move the order to PAID so reschedule is allowed, then change the hospital to h-2
	if paid := f.store.orders[o.ID]; paid != nil {
		paid.Status = "PAID"
		if r, ok := f.store.custRows[o.ID]; ok {
			r.Status = "PAID"
		}
	}
	auth := *f.store.authorizations[o.ID]
	start, end := auth.ExpiresAt+1000, auth.ExpiresAt+3600_000+1000
	out, err := f.svc.RescheduleOrder(ctx, f.p, o.ID, "k-h-r", "h-h-r", RescheduleInput{
		ScheduledStartAt: start, ScheduledEndAt: end, HospitalID: "h-2", Reason: "换医院",
	})
	if err != nil {
		t.Fatalf("reschedule hospital: %v", err)
	}
	var rw CustomerOrderWrapper
	_ = json.Unmarshal(out, &rw)
	if rw.Order.HospitalID != "h-2" || rw.Order.HospitalCountyID != "county-2" {
		t.Fatalf("hospital after reschedule = %q %q", rw.Order.HospitalID, rw.Order.HospitalCountyID)
	}
	if f.store.orders[o.ID].CountyID != "county-1" {
		t.Fatalf("ownership county must not change on hospital change: %q", f.store.orders[o.ID].CountyID)
	}
	// unknown hospital on reschedule -> rejected
	if _, err := f.svc.RescheduleOrder(ctx, f.p, o.ID, "k-h-r2", "h-h-r2", RescheduleInput{
		ScheduledStartAt: start, ScheduledEndAt: end, HospitalID: "h-none",
	}); err == nil {
		t.Fatalf("unknown hospital on reschedule must be rejected")
	}
}
