package infrastructure

import (
	"context"
	"fmt"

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
		            actual_checkin_at, actual_checkout_at, version, review_stars, created_at, updated_at, deleted_at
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

func (t *txStore) NextOrderNo(ctx context.Context, prefix string) (string, error) {
	if err := t.DB.WithContext(ctx).Exec("SELECT pg_advisory_xact_lock(hashtext(?))", prefix).Error; err != nil {
		return "", err
	}
	rows := make([]struct {
		Seq int64 `gorm:"column:seq"`
	}, 0, 1)
	err := t.DB.WithContext(ctx).Raw(
		`SELECT COALESCE(MAX(CAST(SUBSTRING(order_no FROM LENGTH(?) + 1) AS INTEGER)), 0) AS seq
		 FROM orders
		 WHERE order_no LIKE ? || '%'
		   AND SUBSTRING(order_no FROM LENGTH(?) + 1) ~ '^[0-9]+$'`,
		prefix, prefix, prefix).Scan(&rows).Error
	if err != nil {
		return "", err
	}
	var seq int64
	if len(rows) > 0 {
		seq = rows[0].Seq
	}
	return fmt.Sprintf("%s%04d", prefix, seq+1), nil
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
		  actual_checkin_at, actual_checkout_at, version, patient_id, hospital_name, campus, remark,
		  consent_version, contract_version, review_stars, review_text, review_tags, checkin_distance_m,
		  created_at, updated_at, deleted_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 0, 0, ?, ?, 0, 0, 0, ?, ?, ?, ?, ?, ?, 0, '', '[]'::jsonb, 0, ?, ?, 0)`,
		row.OrderID, row.OrderNo, row.CustomerID, row.CountyID, row.SkuCode, row.Category, row.Status, row.PaymentStatus,
		row.TotalCents, row.ScheduledStartAt, row.ScheduledEndAt,
		row.PatientID, row.HospitalName, row.Campus, row.Remark,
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
	if row.StatusLog != nil {
		return t.InsertStatusLog(ctx, row.StatusLog)
	}
	return nil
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
