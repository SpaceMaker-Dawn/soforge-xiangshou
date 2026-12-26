package infrastructure

import (
	"context"

	"gorm.io/gorm"

	orderapp "guard-care/internal/modules/order/application"
)

type Repo struct{ DB *gorm.DB }

func NewRepo(db *gorm.DB) *Repo { return &Repo{DB: db} }

const orderRowColumns = `
	o.id, o.order_no, o.customer_id, o.county_id, COALESCE(c.name, '') AS county_name,
	o.sku_code, COALESCE(s.name, '') AS sku_name, o.category, o.status, o.payment_status,
	o.total_cents, o.paid_cents, o.refunded_cents,
	o.scheduled_start_at, o.scheduled_end_at, o.actual_checkin_at, o.actual_checkout_at,
	o.version, o.created_at, o.updated_at,
	COALESCE(a.id, '') AS assignment_id, COALESCE(a.caregiver_id, '') AS caregiver_id,
	COALESCE(cg.name, '') AS caregiver_name, COALESCE(a.status, '') AS assignment_status,
	COALESCE(a.expires_at, 0) AS assignment_expires_at, COALESCE(a.offered_at, 0) AS assignment_offered_at`

const orderRowJoins = `
FROM orders o
LEFT JOIN counties c ON c.id = o.county_id AND c.deleted_at = 0
LEFT JOIN service_skus s ON s.code = o.sku_code AND s.deleted_at = 0
LEFT JOIN LATERAL (
	SELECT oa.id, oa.caregiver_id, oa.status, oa.offered_at, oa.expires_at
	FROM order_assignments oa
	WHERE oa.order_id = o.id AND oa.status IN ('OFFERED','ACCEPTED')
	ORDER BY oa.created_at DESC, oa.id DESC
	LIMIT 1
) a ON TRUE
LEFT JOIN caregivers cg ON cg.id = a.caregiver_id AND cg.deleted_at = 0`

func (r *Repo) List(ctx context.Context, f orderapp.ListFilter) ([]orderapp.OrderRow, string, bool, error) {
	where := "o.deleted_at = 0"
	args := make([]any, 0, 6)
	if f.CountyID != "" {
		where += " AND o.county_id = ?"
		args = append(args, f.CountyID)
	}
	if f.Status != "" {
		where += " AND o.status = ?"
		args = append(args, f.Status)
	}
	if f.Overdue {
		where += " AND o.status IN ('PAID','DISPATCHING') AND o.created_at <= ?"
		args = append(args, f.OverdueBeforeMs)
	}
	if f.Cursor != "" {
		var curs []struct {
			CreatedAt int64  `gorm:"column:created_at"`
			ID        string `gorm:"column:id"`
		}
		if err := r.DB.WithContext(ctx).Table("orders").Select("created_at, id").Where("id = ?", f.Cursor).Limit(1).Scan(&curs).Error; err != nil {
			return nil, "", false, err
		}
		if len(curs) == 1 {
			where += " AND (o.created_at < ? OR (o.created_at = ? AND o.id < ?))"
			args = append(args, curs[0].CreatedAt, curs[0].CreatedAt, curs[0].ID)
		}
	}
	q := "SELECT " + orderRowColumns + orderRowJoins + " WHERE " + where + " ORDER BY o.created_at DESC, o.id DESC LIMIT ?"
	args = append(args, f.Limit+1)
	var rows []orderapp.OrderRow
	if err := r.DB.WithContext(ctx).Raw(q, args...).Scan(&rows).Error; err != nil {
		return nil, "", false, err
	}
	hasMore := len(rows) > f.Limit
	if hasMore {
		rows = rows[:f.Limit]
	}
	next := ""
	if hasMore && len(rows) > 0 {
		next = rows[len(rows)-1].ID
	}
	return rows, next, hasMore, nil
}

func (r *Repo) Get(ctx context.Context, id string) (*orderapp.OrderRow, error) {
	q := "SELECT " + orderRowColumns + orderRowJoins + " WHERE o.id = ? AND o.deleted_at = 0 LIMIT 1"
	var rows []orderapp.OrderRow
	if err := r.DB.WithContext(ctx).Raw(q, id).Scan(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return &rows[0], nil
}

func (r *Repo) Items(ctx context.Context, orderID string) ([]orderapp.ItemRow, error) {
	var rows []orderapp.ItemRow
	err := r.DB.WithContext(ctx).
		Raw(`SELECT id, order_id, sku_code, name, quantity, unit_price_cents, amount_cents
		     FROM order_items WHERE order_id = ? AND deleted_at = 0 ORDER BY created_at ASC, id ASC`, orderID).
		Scan(&rows).Error
	return rows, err
}

func (r *Repo) PatientSnapshot(ctx context.Context, orderID string) (*orderapp.PatientSnapshotRow, error) {
	var rows []orderapp.PatientSnapshotRow
	err := r.DB.WithContext(ctx).
		Raw(`SELECT patient_id, snapshot::text AS snapshot_json, created_at
		     FROM order_patient_snapshots WHERE order_id = ? LIMIT 1`, orderID).
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return &rows[0], nil
}

func (r *Repo) PriceSnapshot(ctx context.Context, orderID string) (*orderapp.PriceSnapshotRow, error) {
	var rows []orderapp.PriceSnapshotRow
	err := r.DB.WithContext(ctx).
		Raw(`SELECT order_id, price_book_id, price_book_version, snapshot::text AS snapshot_json, created_at
		     FROM order_price_snapshots WHERE order_id = ? LIMIT 1`, orderID).
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return &rows[0], nil
}

func (r *Repo) StatusLogs(ctx context.Context, orderID string) ([]orderapp.StatusLogRow, error) {
	var rows []orderapp.StatusLogRow
	err := r.DB.WithContext(ctx).
		Raw(`SELECT id, order_id, from_status, to_status, operator_type, operator_id, operator_name,
		            channel, reason, request_id, created_at
		     FROM order_status_logs WHERE order_id = ? ORDER BY created_at ASC, id ASC`, orderID).
		Scan(&rows).Error
	return rows, err
}

func (r *Repo) Assignments(ctx context.Context, orderID string) ([]orderapp.AssignmentRow, error) {
	var rows []orderapp.AssignmentRow
	err := r.DB.WithContext(ctx).
		Raw(`SELECT oa.id, oa.order_id, oa.caregiver_id, COALESCE(cg.name, '') AS caregiver_name,
		            oa.status, oa.offered_at, oa.expires_at, oa.accepted_at, oa.created_at, oa.updated_at
		     FROM order_assignments oa
		     LEFT JOIN caregivers cg ON cg.id = oa.caregiver_id AND cg.deleted_at = 0
		     WHERE oa.order_id = ?
		     ORDER BY CASE WHEN oa.status IN ('OFFERED','ACCEPTED') THEN 0 ELSE 1 END, oa.created_at DESC, oa.id DESC`, orderID).
		Scan(&rows).Error
	return rows, err
}

func (r *Repo) SKURequiresCareAide(ctx context.Context, skuCode string) (bool, error) {
	var rows []struct {
		RequiresCareAide bool `gorm:"column:requires_care_aide"`
	}
	err := r.DB.WithContext(ctx).
		Raw("SELECT requires_care_aide FROM service_skus WHERE code = ? AND deleted_at = 0 LIMIT 1", skuCode).
		Scan(&rows).Error
	if err != nil || len(rows) == 0 {
		return false, err
	}
	return rows[0].RequiresCareAide, nil
}
