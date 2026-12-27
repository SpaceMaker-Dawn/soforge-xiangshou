package infrastructure

import (
	"context"
	"fmt"
	"strings"

	"gorm.io/gorm"

	orderapp "guard-care/internal/modules/order/application"
	"guard-care/internal/modules/order/domain"
	"guard-care/internal/shared/kernel/id"
)

type TxManager struct{ DB *gorm.DB }

func NewTxManager(db *gorm.DB) *TxManager { return &TxManager{DB: db} }

func (m *TxManager) WithinTx(ctx context.Context, fn func(tx orderapp.TxStore) error) error {
	return m.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return fn(&txStore{DB: tx})
	})
}

type txStore struct{ DB *gorm.DB }

func (t *txStore) LockOrder(ctx context.Context, id string) (*domain.Order, error) {
	var rows []domain.Order
	err := t.DB.WithContext(ctx).
		Raw(`SELECT id, order_no, customer_id, county_id, sku_code, category, status, payment_status,
		            total_cents, paid_cents, refunded_cents, scheduled_start_at, scheduled_end_at,
		            actual_checkin_at, actual_checkout_at, hospital_id, hospital_county_id, hospital_name,
		            version, review_stars, created_at, updated_at, deleted_at
		     FROM orders WHERE id = ? AND deleted_at = 0 FOR UPDATE`, id).
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return &rows[0], nil
}

func (t *txStore) UpdateOrderState(ctx context.Context, id string, expectedVersion int, newStatus domain.Status, actualCheckoutAt, updatedAt int64) (bool, error) {
	res := t.DB.WithContext(ctx).Exec(
		`UPDATE orders
		 SET status = ?,
		     actual_checkout_at = CASE WHEN CAST(? AS BIGINT) > 0 THEN CAST(? AS BIGINT) ELSE actual_checkout_at END,
		     updated_at = ?, version = version + 1
		 WHERE id = ? AND version = ? AND deleted_at = 0`,
		string(newStatus), actualCheckoutAt, actualCheckoutAt, updatedAt, id, expectedVersion)
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected == 1, nil
}

func (t *txStore) InsertStatusLog(ctx context.Context, l *orderapp.StatusLogRow) error {
	return t.DB.WithContext(ctx).Exec(
		`INSERT INTO order_status_logs
		 (id, order_id, from_status, to_status, operator_type, operator_id, operator_name, channel, reason, request_id, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		l.ID, l.OrderID, l.FromStatus, l.ToStatus, l.OperatorType, l.OperatorID, l.OperatorName,
		l.Channel, l.Reason, l.RequestID, l.CreatedAt).Error
}

func (t *txStore) CancelActiveAssignments(ctx context.Context, orderID string, nowMs int64) error {
	return t.DB.WithContext(ctx).Exec(
		`UPDATE order_assignments SET status = 'CANCELLED', updated_at = ?
		 WHERE order_id = ? AND status IN ('OFFERED','ACCEPTED')`, nowMs, orderID).Error
}

func (t *txStore) InsertAssignment(ctx context.Context, a *orderapp.AssignmentRow) error {
	return t.DB.WithContext(ctx).Exec(
		`INSERT INTO order_assignments
		 (id, order_id, caregiver_id, status, offered_at, expires_at, accepted_at, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		a.ID, a.OrderID, a.CaregiverID, a.Status, a.OfferedAt, a.ExpiresAt, a.AcceptedAt, a.CreatedAt, a.UpdatedAt).Error
}

// NextOrderNo draws the next per-day sequence number from order_no_counters in one atomic upsert.
// It replaces the previous advisory-lock + MAX(CAST(SUBSTRING(order_no ...))) scan, which serialized
// every order creation for a day behind a lock and recomputed the max over all of that day's rows
// (O(n²) per day, unindexable because of the CAST/SUBSTRING).
func (t *txStore) NextOrderNo(ctx context.Context, prefix string) (string, error) {
	rows := make([]struct {
		Seq int64 `gorm:"column:seq"`
	}, 0, 1)
	err := t.DB.WithContext(ctx).Raw(
		`INSERT INTO order_no_counters (prefix, last_seq) VALUES (?, 1)
		 ON CONFLICT (prefix) DO UPDATE SET last_seq = order_no_counters.last_seq + 1
		 RETURNING last_seq AS seq`, prefix).Scan(&rows).Error
	if err != nil {
		return "", err
	}
	if len(rows) == 0 {
		return "", fmt.Errorf("order_no_counters returned no sequence for prefix %s", prefix)
	}
	return fmt.Sprintf("%s%04d", prefix, rows[0].Seq), nil
}

func (t *txStore) InsertCustomerOrder(ctx context.Context, row *orderapp.CreateOrderTxRow) error {
	patientSnap := "{}"
	if len(row.PatientSnapshotJSON) > 0 {
		patientSnap = string(row.PatientSnapshotJSON)
	}
	priceSnap := "{}"
	if len(row.PriceSnapshotJSON) > 0 {
		priceSnap = string(row.PriceSnapshotJSON)
	}
	if err := t.DB.WithContext(ctx).Exec(
		`INSERT INTO orders
		 (id, order_no, customer_id, county_id, sku_code, category, status, payment_status,
		  total_cents, paid_cents, refunded_cents, scheduled_start_at, scheduled_end_at,
		  actual_checkin_at, actual_checkout_at, version, patient_id, hospital_id, hospital_county_id,
		  hospital_name, campus, remark,
		  consent_version, contract_version, review_stars, review_text, review_tags, checkin_distance_m,
		  created_at, updated_at, deleted_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 0, 0, ?, ?, 0, 0, 0, ?, ?, ?, ?, ?, ?, ?, ?, 0, '', '[]'::jsonb, 0, ?, ?, 0)`,
		row.OrderID, row.OrderNo, row.CustomerID, row.CountyID, row.SkuCode, row.Category, row.Status, row.PaymentStatus,
		row.TotalCents, row.ScheduledStartAt, row.ScheduledEndAt,
		row.PatientID, row.HospitalID, row.HospitalCountyID, row.HospitalName, row.Campus, row.Remark,
		row.ConsentVersion, row.ContractVersion, row.CreatedAt, row.UpdatedAt).Error; err != nil {
		return err
	}
	if err := t.DB.WithContext(ctx).Exec(
		`INSERT INTO order_items (id, order_id, sku_code, name, quantity, unit_price_cents, amount_cents, created_at, updated_at, deleted_at)
		 VALUES (?, ?, ?, ?, 1, ?, ?, ?, ?, 0)`,
		id.New(), row.OrderID, row.SkuCode, row.SkuName, row.TotalCents, row.TotalCents, row.CreatedAt, row.UpdatedAt).Error; err != nil {
		return err
	}
	if err := t.DB.WithContext(ctx).Exec(
		"INSERT INTO order_patient_snapshots (order_id, patient_id, snapshot, created_at) VALUES (?, ?, CAST(? AS JSONB), ?)",
		row.OrderID, row.PatientID, patientSnap, row.CreatedAt).Error; err != nil {
		return err
	}
	if err := t.DB.WithContext(ctx).Exec(
		`INSERT INTO order_price_snapshots (order_id, price_book_id, price_book_version, snapshot, created_at)
		 VALUES (?, ?, ?, CAST(? AS JSONB), ?)`,
		row.OrderID, row.PriceBookID, row.PriceBookVersion, priceSnap, row.CreatedAt).Error; err != nil {
		return err
	}
	if row.Authorizer != nil {
		scope := "[]"
		if len(row.Authorizer.ScopeJSON) > 0 {
			scope = string(row.Authorizer.ScopeJSON)
		}
		evidence := "{}"
		if len(row.Authorizer.EvidenceJSON) > 0 {
			evidence = string(row.Authorizer.EvidenceJSON)
		}
		if err := t.DB.WithContext(ctx).Exec(
			`INSERT INTO authorizations
			 (id, order_id, patient_id, customer_id, relation_code, relation_label, scope, version, evidence, status, signed_at, expires_at, created_at, updated_at, deleted_at)
			 VALUES (?, ?, ?, ?, ?, ?, CAST(? AS JSONB), ?, CAST(? AS JSONB), ?, ?, ?, ?, ?, 0)`,
			row.Authorizer.ID, row.Authorizer.OrderID, row.Authorizer.PatientID, row.Authorizer.CustomerID,
			row.Authorizer.RelationCode, row.Authorizer.RelationLabel, scope, row.Authorizer.Version, evidence,
			row.Authorizer.Status, row.Authorizer.SignedAt, row.Authorizer.ExpiresAt, row.Authorizer.CreatedAt, row.Authorizer.UpdatedAt).Error; err != nil {
			return err
		}
	}
	if row.StatusLog != nil {
		return t.InsertStatusLog(ctx, row.StatusLog)
	}
	return nil
}

// InsertAuthorization writes a new per-order authorization letter row (建单事务内首签).
func (t *txStore) InsertAuthorization(ctx context.Context, a *orderapp.AuthorizationRow) error {
	scope := "[]"
	if len(a.ScopeJSON) > 0 {
		scope = string(a.ScopeJSON)
	}
	evidence := "{}"
	if len(a.EvidenceJSON) > 0 {
		evidence = string(a.EvidenceJSON)
	}
	return t.DB.WithContext(ctx).Exec(
		`INSERT INTO authorizations
		 (id, order_id, patient_id, customer_id, relation_code, relation_label, scope, version, evidence, status, signed_at, expires_at, created_at, updated_at, deleted_at)
		 VALUES (?, ?, ?, ?, ?, ?, CAST(? AS JSONB), ?, CAST(? AS JSONB), ?, ?, ?, ?, ?, 0)`,
		a.ID, a.OrderID, a.PatientID, a.CustomerID, a.RelationCode, a.RelationLabel, scope, a.Version, evidence,
		a.Status, a.SignedAt, a.ExpiresAt, a.CreatedAt, a.UpdatedAt).Error
}

// RenewAuthorization extends the order's existing authorization letter to the new rescheduled
// window (每单一行、order_id 唯一：改期续签不走 VOID+重插；signed_at/evidence/version 不变).
func (t *txStore) RenewAuthorization(ctx context.Context, orderID string, expiresAt, now int64) error {
	return t.DB.WithContext(ctx).Exec(
		`UPDATE authorizations SET expires_at = ?, updated_at = ? WHERE order_id = ? AND deleted_at = 0`,
		expiresAt, now, orderID).Error
}

// RescheduleOrder moves the order's scheduled window under the optimistic version guard; status is
// unchanged (the status log records the same-status move).
func (t *txStore) RescheduleOrder(ctx context.Context, orderID string, expectedVersion int, startAt, endAt, now int64) (bool, error) {
	res := t.DB.WithContext(ctx).Exec(
		`UPDATE orders SET scheduled_start_at = ?, scheduled_end_at = ?, updated_at = ?, version = version + 1
		 WHERE id = ? AND version = ? AND deleted_at = 0`, startAt, endAt, now, orderID, expectedVersion)
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected == 1, nil
}

// UpdateOrderHospital replaces the chosen hospital under the optimistic version guard (reschedule with
// hospitalId): hospital_id / hospital_county_id / hospital_name only; orders.county_id (patient
// county, ownership) is never touched here.
func (t *txStore) UpdateOrderHospital(ctx context.Context, orderID string, expectedVersion int, hospitalID, hospitalCountyID, hospitalName string, now int64) (bool, error) {
	res := t.DB.WithContext(ctx).Exec(
		`UPDATE orders SET hospital_id = ?, hospital_county_id = ?, hospital_name = ?,
		     updated_at = ?, version = version + 1
		 WHERE id = ? AND version = ? AND deleted_at = 0`,
		hospitalID, hospitalCountyID, hospitalName, now, orderID, expectedVersion)
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected == 1, nil
}

// VoidAuthorization marks the order's per-order authorization letter VOID (order cancel / full refund).
// It is a no-op when the order has no authorizations row (orders created before 2026-12-27).
func (t *txStore) VoidAuthorization(ctx context.Context, orderID string, now int64) error {
	return t.DB.WithContext(ctx).Exec(
		`UPDATE authorizations SET status = 'VOID', updated_at = ? WHERE order_id = ? AND status = 'SIGNED' AND deleted_at = 0`,
		now, orderID).Error
}

func (t *txStore) MarkOrderReviewed(ctx context.Context, orderID string, stars int, text string, tagsJSON []byte, now int64) (bool, error) {
	tags := "[]"
	if len(tagsJSON) > 0 {
		tags = string(tagsJSON)
	}
	res := t.DB.WithContext(ctx).Exec(
		`UPDATE orders
		 SET review_stars = ?, review_text = ?, review_tags = CAST(? AS JSONB), updated_at = ?, version = version + 1
		 WHERE id = ? AND status = 'COMPLETED' AND review_stars = 0 AND deleted_at = 0`,
		stars, text, tags, now, orderID)
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected == 1, nil
}

// GetAssignmentByID reads one invitation for the accept/reject transaction. The caller compares
// caregiver_id and turns a mismatch into 404, so a foreign invitation never reveals it exists.
func (t *txStore) GetAssignmentByID(ctx context.Context, id string) (*orderapp.AssignmentRow, error) {
	if id == "" {
		return nil, nil
	}
	var rows []orderapp.AssignmentRow
	err := t.DB.WithContext(ctx).
		Raw(`SELECT id, order_id, caregiver_id, status, offered_at, expires_at, accepted_at, created_at, updated_at
		     FROM order_assignments WHERE id = ? LIMIT 1`, id).
		Scan(&rows).Error
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return &rows[0], nil
}

// AcceptAssignment is the concurrency guard for taking an offer: it only succeeds while the row is
// still OFFERED and unexpired, so racing accepts resolve to exactly one winner.
func (t *txStore) AcceptAssignment(ctx context.Context, assignmentID string, nowMs int64) (bool, error) {
	res := t.DB.WithContext(ctx).Exec(
		`UPDATE order_assignments
		 SET status = 'ACCEPTED', accepted_at = ?, updated_at = ?
		 WHERE id = ? AND status = 'OFFERED' AND expires_at > ?`,
		nowMs, nowMs, assignmentID, nowMs)
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected == 1, nil
}

// RejectAssignment keeps the refusal bookkeeping (rejected_at / reject_reason, migration 000006)
// and is likewise guarded on status='OFFERED'.
func (t *txStore) RejectAssignment(ctx context.Context, assignmentID, reason string, nowMs int64) (bool, error) {
	res := t.DB.WithContext(ctx).Exec(
		`UPDATE order_assignments
		 SET status = 'REJECTED', rejected_at = ?, reject_reason = ?, updated_at = ?
		 WHERE id = ? AND status = 'OFFERED'`,
		nowMs, reason, nowMs, assignmentID)
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected == 1, nil
}

// WithinFulfillmentTx opens the same transaction as WithinTx and hands out the fulfilment view of the
// same txStore, so fulfilment use cases never carry state-machine methods into their fakes (and back).
func (m *TxManager) WithinFulfillmentTx(ctx context.Context, fn func(orderapp.FulfillmentTx) error) error {
	return m.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return fn(&txStore{DB: tx})
	})
}

// CaregiverAssignmentOwned is the in-transaction ownership re-check: an ops reassign cancels the old
// ACCEPTED row, so a caregiver who lost the assignment mid-flight gets 404 instead of writing onto it.
func (t *txStore) CaregiverAssignmentOwned(ctx context.Context, orderID, caregiverID string) (bool, error) {
	if orderID == "" || caregiverID == "" {
		return false, nil
	}
	rows := make([]struct {
		Found int `gorm:"column:found"`
	}, 0, 1)
	err := t.DB.WithContext(ctx).Raw(
		`SELECT 1 AS found FROM order_assignments
		 WHERE order_id = ? AND caregiver_id = ? AND status = 'ACCEPTED' LIMIT 1`,
		orderID, caregiverID).Scan(&rows).Error
	if err != nil {
		return false, err
	}
	return len(rows) > 0, nil
}

// AdvanceOrderStatus moves one documented edge under the optimistic version guard, refusing when the
// row has already left `from`.
func (t *txStore) AdvanceOrderStatus(ctx context.Context, orderID string, expectedVersion int, from, to domain.Status, nowMs int64) (bool, error) {
	res := t.DB.WithContext(ctx).Exec(
		`UPDATE orders SET status = ?, updated_at = ?, version = version + 1
		 WHERE id = ? AND version = ? AND status = ? AND deleted_at = 0`,
		string(to), nowMs, orderID, expectedVersion, string(from))
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected == 1, nil
}

// CheckinAdvance is the arrival write. The caregiver contract has no separate "departed" endpoint while
// the design allows check-in from 「已接单」, so an ACCEPTED order walks the documented EN_ROUTE hop
// inside the same transaction; the returned statuses let the caller log one row per hop.
func (t *txStore) CheckinAdvance(ctx context.Context, orderID string, expectedVersion int, distanceM int, nowMs int64) ([]domain.Status, bool, error) {
	hops := make([]domain.Status, 0, 2)
	version := expectedVersion
	res := t.DB.WithContext(ctx).Exec(
		`UPDATE orders SET status = 'EN_ROUTE', updated_at = ?, version = version + 1
		 WHERE id = ? AND version = ? AND status = 'ACCEPTED' AND deleted_at = 0`,
		nowMs, orderID, version)
	if res.Error != nil {
		return nil, false, res.Error
	}
	if res.RowsAffected == 1 {
		hops = append(hops, domain.StatusEnRoute)
		version++
	}
	res = t.DB.WithContext(ctx).Exec(
		`UPDATE orders
		 SET status = 'IN_SERVICE', actual_checkin_at = ?, checkin_distance_m = ?,
		     updated_at = ?, version = version + 1
		 WHERE id = ? AND version = ? AND status IN ('ACCEPTED', 'EN_ROUTE') AND deleted_at = 0`,
		nowMs, distanceM, nowMs, orderID, version)
	if res.Error != nil {
		return nil, false, res.Error
	}
	if res.RowsAffected != 1 {
		return nil, false, nil
	}
	return append(hops, domain.StatusInService), true, nil
}

func (t *txStore) LockServiceRecord(ctx context.Context, orderID string) (*orderapp.ServiceRecordRow, error) {
	rows := make([]orderapp.ServiceRecordRow, 0, 1)
	err := t.DB.WithContext(ctx).Raw(
		"SELECT "+serviceRecordColumns+" FROM service_records WHERE order_id = ? AND deleted_at = 0 FOR UPDATE",
		orderID).Scan(&rows).Error
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return &rows[0], nil
}

// InsertServiceRecord writes the arrival record. It upserts on the primary key because the caller may
// be re-using a record row that exists without a check-in (ops-created placeholder).
func (t *txStore) InsertServiceRecord(ctx context.Context, row *orderapp.ServiceRecordRow) error {
	tasks := "[]"
	if row.TasksRaw != "" {
		tasks = row.TasksRaw
	}
	return t.DB.WithContext(ctx).Exec(
		`INSERT INTO service_records
		 (id, order_id, caregiver_id, status, checkin_at, checkin_lat, checkin_lng, checkin_accuracy_m,
		  checkin_distance_m, fence_checked, checkout_at, tasks, note, handover_note, notify_way,
		  submitted_at, family_confirmed_at, created_at, updated_at, deleted_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0, CAST(? AS JSONB), ?, ?, ?, 0, 0, ?, ?, 0)
		 ON CONFLICT (id) DO UPDATE SET
		     status = EXCLUDED.status,
		     checkin_at = EXCLUDED.checkin_at,
		     checkin_lat = EXCLUDED.checkin_lat,
		     checkin_lng = EXCLUDED.checkin_lng,
		     checkin_accuracy_m = EXCLUDED.checkin_accuracy_m,
		     checkin_distance_m = EXCLUDED.checkin_distance_m,
		     fence_checked = EXCLUDED.fence_checked,
		     tasks = EXCLUDED.tasks,
		     updated_at = EXCLUDED.updated_at`,
		row.ID, row.OrderID, row.CaregiverID, row.Status, row.CheckinAt, row.CheckinLat, row.CheckinLng,
		row.CheckinAccuracyM, row.CheckinDistanceM, row.FenceChecked, tasks,
		row.Note, row.HandoverNote, row.NotifyWay, row.CreatedAt, row.UpdatedAt).Error
}

func (t *txStore) UpdateServiceRecordTasks(ctx context.Context, recordID string, tasksJSON []byte, note string, nowMs int64) error {
	tasks := "[]"
	if len(tasksJSON) > 0 {
		tasks = string(tasksJSON)
	}
	return t.DB.WithContext(ctx).Exec(
		`UPDATE service_records
		 SET tasks = CAST(? AS JSONB), note = ?, updated_at = ?
		 WHERE id = ? AND deleted_at = 0`,
		tasks, note, nowMs, recordID).Error
}

func (t *txStore) MarkRecordSubmitted(ctx context.Context, recordID, handoverNote, notifyWay string, nowMs int64) (bool, error) {
	res := t.DB.WithContext(ctx).Exec(
		`UPDATE service_records
		 SET status = 'SUBMITTED', handover_note = ?, notify_way = ?, submitted_at = ?, updated_at = ?
		 WHERE id = ? AND status = 'CHECKED_IN' AND submitted_at = 0 AND deleted_at = 0`,
		handoverNote, notifyWay, nowMs, nowMs, recordID)
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected == 1, nil
}

// InsertLocations writes one batch as a single statement; every row was window-checked in the service.
func (t *txStore) InsertLocations(ctx context.Context, rows []orderapp.LocationInsertRow) error {
	if len(rows) == 0 {
		return nil
	}
	sql := new(strings.Builder)
	sql.WriteString(`INSERT INTO order_locations
		(id, order_id, record_id, caregiver_id, lat, lng, accuracy_m, recorded_at, received_at, created_at) VALUES `)
	args := make([]any, 0, len(rows)*10)
	for i, row := range rows {
		if i > 0 {
			sql.WriteString(", ")
		}
		sql.WriteString("(?, ?, ?, ?, ?, ?, ?, ?, ?, ?)")
		args = append(args, row.ID, row.OrderID, row.RecordID, row.CaregiverID,
			row.Lat, row.Lng, row.AccuracyM, row.RecordedAt, row.ReceivedAt, row.CreatedAt)
	}
	return t.DB.WithContext(ctx).Exec(sql.String(), args...).Error
}
