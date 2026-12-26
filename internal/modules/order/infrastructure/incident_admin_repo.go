package infrastructure

import (
	"context"

	orderapp "guard-care/internal/modules/order/application"
)

const adminIncidentColumns = `
	i.id, i.order_id, COALESCE(o.order_no, '') AS order_no,
	COALESCE(ops.snapshot ->> 'name', '') AS patient_name,
	COALESCE(s.name, '') AS sku_name,
	COALESCE((SELECT cg.name FROM order_assignments oa JOIN caregivers cg ON cg.id = oa.caregiver_id
	          WHERE oa.order_id = i.order_id AND oa.deleted_at = 0 ORDER BY oa.created_at DESC LIMIT 1),
	         (SELECT cg.name FROM service_records sr JOIN caregivers cg ON cg.id = sr.caregiver_id
	          WHERE sr.order_id = i.order_id AND sr.deleted_at = 0 LIMIT 1), '') AS caregiver_name,
	i.type, i.severity, i.description, i.status, i.sos, i.frozen_cents, i.created_at, i.closed_at,
	i.close_result, COALESCE(o.county_id, '') AS county_id`

const adminIncidentJoins = `
FROM incidents i
LEFT JOIN orders o ON o.id = i.order_id AND o.deleted_at = 0
LEFT JOIN order_patient_snapshots ops ON ops.order_id = i.order_id
LEFT JOIN service_skus s ON s.code = o.sku_code AND s.deleted_at = 0`

func (r *Repo) ListAdminIncidents(ctx context.Context, f orderapp.IncidentAdminFilter) ([]orderapp.AdminIncidentItem, string, bool, error) {
	where := "i.deleted_at = 0"
	args := []any{}
	if f.CountyID != "" {
		where += " AND o.county_id = ?"
		args = append(args, f.CountyID)
	}
	if f.Status != "" {
		where += " AND i.status = ?"
		args = append(args, f.Status)
	}
	if f.Severity != "" {
		where += " AND i.severity = ?"
		args = append(args, f.Severity)
	}
	if f.OrderID != "" {
		where += " AND i.order_id = ?"
		args = append(args, f.OrderID)
	}
	if f.Cursor != "" {
		var curs []struct {
			CreatedAt int64  `gorm:"column:created_at"`
			ID        string `gorm:"column:id"`
		}
		if err := r.DB.WithContext(ctx).Table("incidents").Select("created_at, id").Where("id = ?", f.Cursor).Limit(1).Scan(&curs).Error; err != nil {
			return nil, "", false, err
		}
		if len(curs) == 1 {
			where += " AND (i.created_at < ? OR (i.created_at = ? AND i.id < ?))"
			args = append(args, curs[0].CreatedAt, curs[0].CreatedAt, curs[0].ID)
		}
	}
	args = append(args, f.Limit+1)
	var rows []orderapp.AdminIncidentItem
	err := r.DB.WithContext(ctx).Raw("SELECT "+adminIncidentColumns+adminIncidentJoins+
		" WHERE "+where+" ORDER BY i.created_at DESC, i.id DESC LIMIT ?", args...).Scan(&rows).Error
	if err != nil {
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

func (r *Repo) GetAdminIncident(ctx context.Context, id string) (*orderapp.AdminIncidentDetail, error) {
	var rows []struct {
		orderapp.AdminIncidentItem
		Resolution    string `gorm:"column:resolution"`
		ClosedBy      string `gorm:"column:closed_by"`
		DeductCents   int64  `gorm:"column:deduct_cents"`
		ReporterType  string `gorm:"column:reporter_type"`
		EarningStatus string `gorm:"column:earning_status"`
		NetCents      int64  `gorm:"column:net_cents"`
		DeductedCents int64  `gorm:"column:deducted_cents"`
	}
	err := r.DB.WithContext(ctx).Raw(`SELECT `+adminIncidentColumns+`,
		i.resolution, i.closed_by, i.deduct_cents, i.reporter_type,
		COALESCE(e.status, '') AS earning_status, COALESCE(e.net_cents, 0) AS net_cents,
		COALESCE(e.deducted_cents, 0) AS deducted_cents`+adminIncidentJoins+`
		LEFT JOIN caregiver_earnings e ON e.order_id = i.order_id AND e.deleted_at = 0
		WHERE i.id = ? AND i.deleted_at = 0 LIMIT 1`, id).Scan(&rows).Error
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	row := rows[0]
	return &orderapp.AdminIncidentDetail{
		AdminIncidentItem: row.AdminIncidentItem,
		Resolution: row.Resolution, ClosedBy: row.ClosedBy, DeductCents: row.DeductCents,
		ReporterType: row.ReporterType, EarningStatus: row.EarningStatus,
		NetCents: row.NetCents, DeductedCents: row.DeductedCents,
	}, nil
}

func (r *Repo) StartInvestigateIncident(ctx context.Context, id string, now int64) (bool, error) {
	res := r.DB.WithContext(ctx).Exec(`UPDATE incidents SET status = 'INVESTIGATING', updated_at = ?
		WHERE id = ? AND status = 'OPEN' AND deleted_at = 0`, now, id)
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected == 1, nil
}

func (r *Repo) CloseIncident(ctx context.Context, id, closedBy, resolution, result string, deductCents, now int64) (bool, error) {
	res := r.DB.WithContext(ctx).Exec(`UPDATE incidents
		SET status = 'CLOSED', resolution = ?, closed_at = ?, closed_by = ?, close_result = ?, deduct_cents = ?, updated_at = ?
		WHERE id = ? AND status = 'INVESTIGATING' AND deleted_at = 0`,
		resolution, now, closedBy, result, deductCents, now, id)
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected == 1, nil
}

// ReopenIncident is the compensation of review M6: it clears a closure this request wrote, and only
// while the row still carries that closer, so it can never undo somebody else's verdict.
func (r *Repo) ReopenIncident(ctx context.Context, id, closedBy string, now int64) (bool, error) {
	res := r.DB.WithContext(ctx).Exec(`UPDATE incidents
		SET status = 'INVESTIGATING', resolution = '', closed_at = 0, close_result = '', deduct_cents = 0, updated_at = ?
		WHERE id = ? AND status = 'CLOSED' AND closed_by = ? AND deleted_at = 0`, now, id, closedBy)
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected == 1, nil
}
