package infrastructure

import (
	"context"
	"strings"

	"gorm.io/gorm"

	orderapp "guard-care/internal/modules/order/application"
	"guard-care/internal/shared/kernel/id"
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

// InsertIncident persists an incident ticket (status OPEN, resolution empty, closed_at 0).
// sos is written explicitly (000007 column): it is the one-tap emergency marker the caregiver app
// sends, and the admin path simply persists false.
// reporter_type is bound from the row (review M5): it records which kind of session reported the
// ticket, so the console cannot show a caregiver report as staff action.
func (r *Repo) InsertIncident(ctx context.Context, row *orderapp.IncidentRow) error {
	return r.DB.WithContext(ctx).Exec(
		`INSERT INTO incidents
		 (id, order_id, reporter_id, type, severity, description, sos, status, resolution, closed_at, frozen_cents,
		  reporter_type, closed_by, close_result, deduct_cents, created_at, updated_at, deleted_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, '', 0, ?, ?, '', '', 0, ?, ?, 0)`,
		row.ID, row.OrderID, row.ReporterID, row.Type, row.Severity, row.Description, row.Sos, row.Status,
		row.FrozenCents, row.ReporterType, row.CreatedAt, row.UpdatedAt).Error
}

// HasOtherOpenIncident is the PRE-37 compensation guard. It uses the same "open" predicate as the
// settlement accrual's has_open_incident (settlement/infrastructure/repo.go) so one word has one meaning;
// exceptID keeps our own row out of the count, which matters when the insert timed out after Postgres had
// already committed it.
func (r *Repo) HasOtherOpenIncident(ctx context.Context, orderID, exceptID string) (bool, error) {
	var rows []struct {
		Found int `gorm:"column:found"`
	}
	err := r.DB.WithContext(ctx).
		Raw(`SELECT 1 AS found FROM incidents
		     WHERE order_id = ? AND deleted_at = 0 AND status <> 'CLOSED' AND id <> ? LIMIT 1`,
			orderID, exceptID).Scan(&rows).Error
	return len(rows) > 0, err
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

// ---------------- Customer app (/api/v1/app) order reads + idempotency ----------------

const customerOrderColumns = `
	o.id, o.order_no, o.customer_id, o.county_id, COALESCE(c.name, '') AS county_name,
	o.sku_code, COALESCE(s.name, '') AS sku_name, o.category, o.status, o.payment_status,
	o.total_cents, o.paid_cents, o.refunded_cents,
	o.scheduled_start_at, o.scheduled_end_at, o.actual_checkin_at, o.actual_checkout_at,
	o.version, o.created_at, o.updated_at,
	o.patient_id, o.hospital_id, o.hospital_county_id, o.hospital_name, o.campus, o.remark, o.consent_version, o.contract_version,
	o.review_stars, o.review_text, o.review_tags::text AS review_tags_json, o.checkin_distance_m,
	COALESCE(ps.snapshot::text, '') AS patient_snapshot,
	COALESCE(a.caregiver_id, '') AS caregiver_id, COALESCE(cg.name, '') AS caregiver_name,
	COALESCE(cg.phone_enc, '') AS caregiver_phone_enc, COALESCE(cg.rating, 0) AS caregiver_rating,
	COALESCE(cg.completed_orders, 0) AS caregiver_done, COALESCE(a.status, '') AS assignment_status,
	COALESCE(si.service_cents, 0) AS service_cents,
	COALESCE(cu.name, '') AS customer_name, COALESCE(cu.phone_enc, '') AS customer_phone_enc,
	COALESCE(cu.name, '') AS order_owner_name`

const customerOrderJoins = `
FROM orders o
LEFT JOIN counties c ON c.id = o.county_id AND c.deleted_at = 0
LEFT JOIN service_skus s ON s.code = o.sku_code AND s.deleted_at = 0
LEFT JOIN order_patient_snapshots ps ON ps.order_id = o.id
LEFT JOIN LATERAL (
	SELECT oa.id, oa.caregiver_id, oa.status
	FROM order_assignments oa
	WHERE oa.order_id = o.id AND oa.status IN ('OFFERED','ACCEPTED')
	ORDER BY oa.created_at DESC, oa.id DESC
	LIMIT 1
) a ON TRUE
LEFT JOIN caregivers cg ON cg.id = a.caregiver_id AND cg.deleted_at = 0
LEFT JOIN customers cu ON cu.id = o.customer_id AND cu.deleted_at = 0
LEFT JOIN LATERAL (
	SELECT SUM(oi.amount_cents) AS service_cents
	FROM order_items oi
	WHERE oi.order_id = o.id AND oi.deleted_at = 0
) si ON TRUE`

func (r *Repo) FindCustomerByUser(ctx context.Context, userID string) (*orderapp.CustomerRef, error) {
	rows := make([]orderapp.CustomerRef, 0, 1)
	err := r.DB.WithContext(ctx).Raw(
		"SELECT id, name, county_id FROM customers WHERE user_id = ? AND deleted_at = 0 ORDER BY created_at ASC, id ASC LIMIT 1",
		userID).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return &rows[0], nil
}

func (r *Repo) GetPatient(ctx context.Context, patientID string) (*orderapp.PatientRow, error) {
	if patientID == "" {
		return nil, nil
	}
	rows := make([]orderapp.PatientRow, 0, 1)
	err := r.DB.WithContext(ctx).Raw(
		"SELECT id, customer_id, name, gender, birth_year, county_id, risk_level FROM patients WHERE id = ? AND deleted_at = 0 LIMIT 1",
		patientID).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return &rows[0], nil
}

func (r *Repo) ListCustomerOrders(ctx context.Context, customerID, status, cursor string, limit int) ([]orderapp.CustomerOrderRow, string, bool, error) {
	where := "o.deleted_at = 0 AND o.customer_id = ?"
	args := make([]any, 0, 8)
	args = append(args, customerID)
	if status != "" {
		where += " AND o.status = ?"
		args = append(args, status)
	}
	if cursor != "" {
		var curs []struct {
			CreatedAt int64  `gorm:"column:created_at"`
			ID        string `gorm:"column:id"`
		}
		if err := r.DB.WithContext(ctx).Table("orders").Select("created_at, id").
			Where("id = ? AND customer_id = ? AND deleted_at = 0", cursor, customerID).Limit(1).Scan(&curs).Error; err != nil {
			return nil, "", false, err
		}
		if len(curs) == 1 {
			where += " AND (o.created_at < ? OR (o.created_at = ? AND o.id < ?))"
			args = append(args, curs[0].CreatedAt, curs[0].CreatedAt, curs[0].ID)
		}
	}
	q := "SELECT " + customerOrderColumns + customerOrderJoins + " WHERE " + where + " ORDER BY o.created_at DESC, o.id DESC LIMIT ?"
	args = append(args, limit+1)
	rows := make([]orderapp.CustomerOrderRow, 0, limit+1)
	if err := r.DB.WithContext(ctx).Raw(q, args...).Scan(&rows).Error; err != nil {
		return nil, "", false, err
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

func (r *Repo) GetCustomerOrder(ctx context.Context, id string) (*orderapp.CustomerOrderRow, error) {
	if id == "" {
		return nil, nil
	}
	q := "SELECT " + customerOrderColumns + customerOrderJoins + " WHERE o.id = ? AND o.deleted_at = 0 LIMIT 1"
	rows := make([]orderapp.CustomerOrderRow, 0, 1)
	if err := r.DB.WithContext(ctx).Raw(q, id).Scan(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return &rows[0], nil
}

func (r *Repo) FindIdempotency(ctx context.Context, actorType, actorID, route, key string) (*orderapp.IdempotencyRecord, error) {
	rows := make([]orderapp.IdempotencyRecord, 0, 1)
	err := r.DB.WithContext(ctx).Raw(
		`SELECT id, actor_type, actor_id, route, idem_key, request_hash, response_status,
		        response_body::text AS response_body, created_at, expires_at
		 FROM idempotency_keys
		 WHERE actor_type = ? AND actor_id = ? AND route = ? AND idem_key = ? LIMIT 1`,
		actorType, actorID, route, key).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return &rows[0], nil
}

func (r *Repo) InsertIdempotency(ctx context.Context, rec *orderapp.IdempotencyRecord) error {
	body := "{}"
	if len(rec.ResponseBody) > 0 {
		body = string(rec.ResponseBody)
	}
	return r.DB.WithContext(ctx).Exec(
		`INSERT INTO idempotency_keys
		 (id, actor_type, actor_id, route, idem_key, request_hash, response_status, response_body, created_at, expires_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, CAST(? AS JSONB), ?, ?)`,
		rec.ID, rec.ActorType, rec.ActorID, rec.Route, rec.IdemKey, rec.RequestHash,
		rec.ResponseStatus, body, rec.CreatedAt, rec.ExpiresAt).Error
}

func (r *Repo) UpdateIdempotencyResponse(ctx context.Context, id string, status int, body []byte) error {
	text := "{}"
	if len(body) > 0 {
		text = string(body)
	}
	return r.DB.WithContext(ctx).Exec(
		"UPDATE idempotency_keys SET response_status = ?, response_body = CAST(? AS JSONB) WHERE id = ?",
		status, text, id).Error
}

func (r *Repo) DeleteIdempotency(ctx context.Context, id string) error {
	return r.DB.WithContext(ctx).Exec("DELETE FROM idempotency_keys WHERE id = ?", id).Error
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

// ---------------- caregiver app (/api/v1/caregiver) reads ----------------

const offerColumns = `
	oa.id AS assignment_id, oa.order_id, oa.status, oa.offered_at, oa.expires_at, oa.created_at,
	o.order_no, o.county_id,
	o.sku_code, COALESCE(s.name, '') AS sku_name, o.category,
	o.hospital_name, o.campus, o.remark, o.total_cents, o.paid_cents,
	o.scheduled_start_at, o.scheduled_end_at,
	COALESCE(si.service_cents, 0) AS service_cents,
	COALESCE(ps.snapshot::text, '') AS patient_snapshot,
	COALESCE(s.requires_care_aide, FALSE) AS requires_care_aide`

const offerJoins = `
FROM order_assignments oa
JOIN orders o ON o.id = oa.order_id AND o.deleted_at = 0
LEFT JOIN service_skus s ON s.code = o.sku_code AND s.deleted_at = 0
LEFT JOIN order_patient_snapshots ps ON ps.order_id = o.id
LEFT JOIN LATERAL (
	SELECT SUM(oi.amount_cents) AS service_cents
	FROM order_items oi
	WHERE oi.order_id = o.id AND oi.deleted_at = 0
) si ON TRUE`

// caregiverOrderFilter restricts an order read to caregiver assignments that are still live for them.
// Rows assigned to another caregiver (or never assigned) are simply absent, so the handler answers 404.
const caregiverOrderFilter = `EXISTS (
	SELECT 1 FROM order_assignments mine
	WHERE mine.order_id = o.id AND mine.caregiver_id = ? AND mine.status IN ('OFFERED','ACCEPTED')
)`

func scanOffer(ctx context.Context, db *gorm.DB, q string, args ...any) (*orderapp.OfferRow, error) {
	rows := make([]orderapp.OfferRow, 0, 1)
	if err := db.WithContext(ctx).Raw(q, args...).Scan(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return &rows[0], nil
}

func (r *Repo) GetOffer(ctx context.Context, assignmentID, caregiverID string) (*orderapp.OfferRow, error) {
	if assignmentID == "" || caregiverID == "" {
		return nil, nil
	}
	q := "SELECT " + offerColumns + offerJoins + " WHERE oa.id = ? AND oa.caregiver_id = ? LIMIT 1"
	return scanOffer(ctx, r.DB, q, assignmentID, caregiverID)
}

func (r *Repo) ListOffers(ctx context.Context, caregiverID string, nowMs int64, cursor string, limit int) ([]orderapp.OfferRow, string, bool, error) {
	where := "oa.caregiver_id = ? AND oa.status = 'OFFERED' AND oa.expires_at > ? AND o.status = 'ASSIGNED'"
	args := make([]any, 0, 4)
	args = append(args, caregiverID, nowMs)
	if cursor != "" {
		var curs []struct {
			CreatedAt int64  `gorm:"column:created_at"`
			ID        string `gorm:"column:id"`
		}
		if err := r.DB.WithContext(ctx).Table("order_assignments").Select("created_at, id").
			Where("id = ? AND caregiver_id = ?", cursor, caregiverID).Limit(1).Scan(&curs).Error; err != nil {
			return nil, "", false, err
		}
		if len(curs) == 1 {
			where += " AND (oa.created_at < ? OR (oa.created_at = ? AND oa.id < ?))"
			args = append(args, curs[0].CreatedAt, curs[0].CreatedAt, curs[0].ID)
		}
	}
	q := "SELECT " + offerColumns + offerJoins + " WHERE " + where + " ORDER BY oa.created_at DESC, oa.id DESC LIMIT ?"
	args = append(args, limit+1)
	rows := make([]orderapp.OfferRow, 0, limit+1)
	if err := r.DB.WithContext(ctx).Raw(q, args...).Scan(&rows).Error; err != nil {
		return nil, "", false, err
	}
	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}
	next := ""
	if hasMore && len(rows) > 0 {
		next = rows[len(rows)-1].AssignmentID
	}
	return rows, next, hasMore, nil
}

func (r *Repo) ListCaregiverOrders(
	ctx context.Context, caregiverID string, statuses []string, cursor string, limit int,
) ([]orderapp.CustomerOrderRow, string, bool, error) {
	where := "o.deleted_at = 0 AND " + caregiverOrderFilter
	args := make([]any, 0, 6)
	args = append(args, caregiverID)
	if len(statuses) > 0 {
		where += " AND o.status IN ?"
		args = append(args, statuses)
	}
	if cursor != "" {
		var curs []struct {
			CreatedAt int64  `gorm:"column:created_at"`
			ID        string `gorm:"column:id"`
		}
		if err := r.DB.WithContext(ctx).Table("orders").Select("created_at, id").
			Where("id = ? AND deleted_at = 0", cursor).Limit(1).Scan(&curs).Error; err != nil {
			return nil, "", false, err
		}
		if len(curs) == 1 {
			where += " AND (o.created_at < ? OR (o.created_at = ? AND o.id < ?))"
			args = append(args, curs[0].CreatedAt, curs[0].CreatedAt, curs[0].ID)
		}
	}
	q := "SELECT " + customerOrderColumns + customerOrderJoins + " WHERE " + where + " ORDER BY o.created_at DESC, o.id DESC LIMIT ?"
	args = append(args, limit+1)
	rows := make([]orderapp.CustomerOrderRow, 0, limit+1)
	if err := r.DB.WithContext(ctx).Raw(q, args...).Scan(&rows).Error; err != nil {
		return nil, "", false, err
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

func (r *Repo) GetCaregiverOrder(ctx context.Context, orderID, caregiverID string) (*orderapp.CustomerOrderRow, error) {
	if orderID == "" || caregiverID == "" {
		return nil, nil
	}
	q := "SELECT " + customerOrderColumns + customerOrderJoins +
		" WHERE o.id = ? AND o.deleted_at = 0 AND " + caregiverOrderFilter + " LIMIT 1"
	rows := make([]orderapp.CustomerOrderRow, 0, 1)
	if err := r.DB.WithContext(ctx).Raw(q, orderID, caregiverID).Scan(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return &rows[0], nil
}

// --- fulfilment reads (docs/数据库设计.md §3.6) ---

const serviceRecordColumns = `
	id, order_id, caregiver_id, status, checkin_at, checkout_at,
	checkin_lat, checkin_lng, checkin_accuracy_m, checkin_distance_m, fence_checked,
	tasks::text AS tasks_raw, note, handover_note, notify_way,
	submitted_at, family_confirmed_at, created_at, updated_at`

func (r *Repo) ServiceRecord(ctx context.Context, orderID string) (*orderapp.ServiceRecordRow, error) {
	if orderID == "" {
		return nil, nil
	}
	rows := make([]orderapp.ServiceRecordRow, 0, 1)
	err := r.DB.WithContext(ctx).Raw(
		"SELECT "+serviceRecordColumns+" FROM service_records WHERE order_id = ? AND deleted_at = 0 LIMIT 1",
		orderID).Scan(&rows).Error
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return &rows[0], nil
}

// HospitalByID resolves a hospital the ordering customer picked (hospitalId -> county + name).
// Only an ACTIVE, non-deleted hospital is valid; nil means unknown/disabled (order layer answers 422).
func (r *Repo) HospitalByID(ctx context.Context, hospitalID string) (*orderapp.HospitalRef, error) {
	hospitalID = strings.TrimSpace(hospitalID)
	if hospitalID == "" {
		return nil, nil
	}
	rows := make([]orderapp.HospitalRef, 0, 1)
	err := r.DB.WithContext(ctx).Raw(
		`SELECT id, county_id, name FROM hospitals
		 WHERE id = ? AND status = 'ACTIVE' AND deleted_at = 0 LIMIT 1`, hospitalID).Scan(&rows).Error
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return &rows[0], nil
}

// FenceCentre resolves the check-in geofence centre from hospital master data. New orders carry
// hospital_id (the hospital the customer chose) and resolve by that id (hospital may be in another
// county than the patient's). Legacy orders with hospital_id='' fall back to the pair (county, name);
// a hospital_id that is set but unresolvable does NOT fall back (it means the hospital row is gone).
func (r *Repo) FenceCentre(ctx context.Context, countyID, hospitalName string, hospitalIDs ...string) (*orderapp.FenceCentreRow, error) {
	hospitalID := ""
	if len(hospitalIDs) > 0 {
		hospitalID = strings.TrimSpace(hospitalIDs[0])
	}
	if hospitalID != "" {
		rows := make([]orderapp.FenceCentreRow, 0, 1)
		err := r.DB.WithContext(ctx).Raw(
			`SELECT id, name, location_lat AS lat, location_lng AS lng
			 FROM hospitals
			 WHERE id = ? AND status = 'ACTIVE' AND deleted_at = 0
			 LIMIT 1`, hospitalID).Scan(&rows).Error
		if err != nil {
			return nil, err
		}
		if len(rows) == 0 {
			return nil, nil
		}
		return &rows[0], nil
	}
	countyID = strings.TrimSpace(countyID)
	hospitalName = strings.TrimSpace(hospitalName)
	if countyID == "" || hospitalName == "" {
		return nil, nil
	}
	rows := make([]orderapp.FenceCentreRow, 0, 1)
	err := r.DB.WithContext(ctx).Raw(
		`SELECT id, name, location_lat AS lat, location_lng AS lng
		 FROM hospitals
		 WHERE county_id = ? AND name = ? AND status = 'ACTIVE' AND deleted_at = 0
		 LIMIT 1`, countyID, hospitalName).Scan(&rows).Error
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return &rows[0], nil
}

// TaskTemplate returns the SKU checklist template as stored JSON (array of titles or of objects).
func (r *Repo) TaskTemplate(ctx context.Context, skuCode string) (string, error) {
	skuCode = strings.TrimSpace(skuCode)
	if skuCode == "" {
		return "", nil
	}
	rows := make([]struct {
		Template string `gorm:"column:template"`
	}, 0, 1)
	err := r.DB.WithContext(ctx).Raw(
		`SELECT COALESCE(task_template::text, '[]') AS template
		 FROM service_skus WHERE code = ? AND deleted_at = 0 LIMIT 1`, skuCode).Scan(&rows).Error
	if err != nil || len(rows) == 0 {
		return "", err
	}
	return rows[0].Template, nil
}

// CaregiverOnOrder reports the live ACCEPTED assignment; fulfilment writes refuse without it, while the
// task read surface also shows OFFERED invitations. The status list is a literal, never caller input.
func (r *Repo) CaregiverOnOrder(ctx context.Context, orderID, caregiverID string) (bool, error) {
	if orderID == "" || caregiverID == "" {
		return false, nil
	}
	rows := make([]struct {
		Found int `gorm:"column:found"`
	}, 0, 1)
	err := r.DB.WithContext(ctx).Raw(
		`SELECT 1 AS found FROM order_assignments
		 WHERE order_id = ? AND caregiver_id = ? AND status = 'ACCEPTED' LIMIT 1`,
		orderID, caregiverID).Scan(&rows).Error
	if err != nil {
		return false, err
	}
	return len(rows) > 0, nil
}

// PatientRelation returns the caller's ACTIVE relation on a patient (OWNER or MEMBER).
func (r *Repo) PatientRelation(ctx context.Context, patientID, customerID string) (*orderapp.PatientRelationRow, error) {
	rows := make([]orderapp.PatientRelationRow, 0, 1)
	err := r.DB.WithContext(ctx).Raw(`SELECT id AS relation_id, role, relation_code, relation_label, joined_at
		FROM patient_relations WHERE patient_id = ? AND customer_id = ? AND status = 'ACTIVE' AND deleted_at = 0 LIMIT 1`,
		patientID, customerID).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return &rows[0], nil
}

// ListSharedOrders: orders placed by OTHER members on patients the caller joined as ACTIVE, where
// the order was created at or after the caller's joined_at (数据库设计 §3.9.7).
func (r *Repo) ListSharedOrders(ctx context.Context, customerID, status, cursor string, limit int) ([]orderapp.CustomerOrderRow, string, bool, error) {
	where := `o.deleted_at = 0 AND o.customer_id <> ?
		AND EXISTS (SELECT 1 FROM patient_relations pr
			WHERE pr.patient_id = o.patient_id AND pr.customer_id = ? AND pr.status = 'ACTIVE' AND pr.deleted_at = 0
			  AND o.created_at >= pr.joined_at)`
	args := make([]any, 0, 8)
	args = append(args, customerID, customerID)
	if status != "" {
		where += " AND o.status = ?"
		args = append(args, status)
	}
	q := "SELECT " + customerOrderColumns + customerOrderJoins + " WHERE " + where + " ORDER BY o.created_at DESC, o.id DESC LIMIT ?"
	args = append(args, limit+1)
	rows := make([]orderapp.CustomerOrderRow, 0, limit+1)
	if err := r.DB.WithContext(ctx).Raw(q, args...).Scan(&rows).Error; err != nil {
		return nil, "", false, err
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

// SharedOrderVisible reports whether customerID is an ACTIVE member of the order's patient who
// joined before the order was created (i.e. the order is visible to them read-only).
func (r *Repo) SharedOrderVisible(ctx context.Context, customerID, orderID string) (bool, error) {
	var n int
	err := r.DB.WithContext(ctx).Raw(`SELECT COUNT(*) FROM orders o
		JOIN patient_relations pr ON pr.patient_id = o.patient_id AND pr.customer_id = ?
		     AND pr.status = 'ACTIVE' AND pr.deleted_at = 0 AND o.created_at >= pr.joined_at
		WHERE o.id = ? AND o.deleted_at = 0 AND o.customer_id <> ?`, customerID, orderID, customerID).Scan(&n).Error
	return n > 0, err
}

// VisibleOrderCounty returns the order's county (used for county scope on shared orders).
func (r *Repo) VisibleOrderCounty(ctx context.Context, orderID string) (string, error) {
	var rows []struct {
		CountyID string `gorm:"column:county_id"`
	}
	if err := r.DB.WithContext(ctx).Raw(`SELECT county_id FROM orders WHERE id = ? AND deleted_at = 0 LIMIT 1`, orderID).Scan(&rows).Error; err != nil {
		return "", err
	}
	if len(rows) == 0 {
		return "", nil
	}
	return rows[0].CountyID, nil
}

// VoidAuthorization marks the per-order authorization letter VOID (order cancel / refund).
func (r *Repo) VoidAuthorization(ctx context.Context, orderID string, now int64) error {
	return r.DB.WithContext(ctx).Exec(
		`UPDATE authorizations SET status = 'VOID', updated_at = ? WHERE order_id = ? AND status = 'SIGNED' AND deleted_at = 0`,
		now, orderID).Error
}

// OrderAuthorization returns the order's authorization letter row (for shared-order owner checks).
func (r *Repo) OrderAuthorization(ctx context.Context, orderID string) (*orderapp.AuthorizationRow, error) {
	rows := make([]struct {
		ID            string `gorm:"column:id"`
		OrderID       string `gorm:"column:order_id"`
		PatientID     string `gorm:"column:patient_id"`
		CustomerID    string `gorm:"column:customer_id"`
		RelationCode  string `gorm:"column:relation_code"`
		RelationLabel string `gorm:"column:relation_label"`
		ScopeJSON     string `gorm:"column:scope_json"`
		Version       string `gorm:"column:version"`
		EvidenceJSON  string `gorm:"column:evidence_json"`
		Status        string `gorm:"column:status"`
		SignedAt      int64  `gorm:"column:signed_at"`
		ExpiresAt     int64  `gorm:"column:expires_at"`
	}, 0, 1)
	if err := r.DB.WithContext(ctx).Raw(`SELECT id, order_id, patient_id, customer_id, relation_code, relation_label,
			COALESCE(scope::text, '[]') AS scope_json, version, COALESCE(evidence::text, '{}') AS evidence_json,
			status, signed_at, expires_at
		FROM authorizations WHERE order_id = ? AND deleted_at = 0 ORDER BY created_at DESC LIMIT 1`, orderID).Scan(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	v := rows[0]
	return &orderapp.AuthorizationRow{ID: v.ID, OrderID: v.OrderID, PatientID: v.PatientID, CustomerID: v.CustomerID,
		RelationCode: v.RelationCode, RelationLabel: v.RelationLabel, ScopeJSON: []byte(v.ScopeJSON),
		Version: v.Version, EvidenceJSON: []byte(v.EvidenceJSON), Status: v.Status,
		SignedAt: v.SignedAt, ExpiresAt: v.ExpiresAt}, nil
}

// ExpireOffers marks OFFERED assignments past expires_at as EXPIRED and returns the affected rows.
func (r *Repo) ExpireOffers(ctx context.Context, now int64, limit int) ([]orderapp.OfferExpiry, error) {
	var rows []orderapp.OfferExpiry
	err := r.DB.WithContext(ctx).Raw(`WITH expired AS (
			UPDATE order_assignments SET status = 'EXPIRED', updated_at = ?
			WHERE id IN (
				SELECT id FROM order_assignments
				WHERE status = 'OFFERED' AND expires_at > 0 AND expires_at <= ?
				ORDER BY expires_at ASC LIMIT ?
			)
			RETURNING id, order_id
		)
		SELECT id AS assignment_id, order_id FROM expired`, now, now, limit).Scan(&rows).Error
	return rows, err
}

// PendingAutoConfirm lists PENDING_CONFIRM orders whose handover was submitted at or before cutoffMs.
func (r *Repo) PendingAutoConfirm(ctx context.Context, cutoffMs int64, limit int) ([]orderapp.AutoConfirmCandidate, error) {
	var rows []orderapp.AutoConfirmCandidate
	err := r.DB.WithContext(ctx).Raw(`SELECT o.id AS order_id, o.version, o.order_no, sr.submitted_at AS submitted
		FROM orders o
		JOIN service_records sr ON sr.order_id = o.id AND sr.deleted_at = 0
		WHERE o.deleted_at = 0 AND o.status = 'PENDING_CONFIRM'
		  AND sr.submitted_at > 0 AND sr.submitted_at <= ?
		ORDER BY sr.submitted_at ASC LIMIT ?`, cutoffMs, limit).Scan(&rows).Error
	return rows, err
}

// AutoConfirm advances PENDING_CONFIRM -> COMPLETED under the optimistic version guard and writes
// the SYSTEM status log in one transaction. ok=false means the guard did not match.
func (r *Repo) AutoConfirm(ctx context.Context, orderID string, expectedVersion int, now int64) (bool, error) {
	ok := false
	err := r.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		res := tx.Exec(`UPDATE orders SET status = 'COMPLETED', updated_at = ?, version = version + 1
			WHERE id = ? AND version = ? AND status = 'PENDING_CONFIRM' AND deleted_at = 0`,
			now, orderID, expectedVersion)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return nil
		}
		if err := tx.Exec(`INSERT INTO order_status_logs
			(id, order_id, from_status, to_status, operator_type, operator_id, operator_name, channel, reason, request_id, created_at)
			VALUES (?, ?, 'PENDING_CONFIRM', 'COMPLETED', 'SYSTEM', 'sys.timeout', '系统超时', 'system', '24 小时未确认自动完成', '', ?)`,
			id.New(), orderID, now).Error; err != nil {
			return err
		}
		ok = true
		return nil
	})
	return ok, err
}
