package infrastructure

import (
	"context"

	"gorm.io/gorm"

	analyticsapp "guard-care/internal/modules/analytics/application"
)

type Repo struct{ DB *gorm.DB }

func NewRepo(db *gorm.DB) *Repo { return &Repo{DB: db} }

// Overview computes the dashboard counters. countyID == "" means all counties (platform_admin only);
// otherwise staff, caregivers, orders and incidents are restricted to that county (DataScope).
//
// All counters are read in one round trip per scope: each counter is a scalar subquery of a single
// SELECT, replacing the previous ten sequential COUNT/SUM queries per dashboard request.
func (r *Repo) Overview(ctx context.Context, countyID string, startMs, endMs int64) (analyticsapp.Overview, error) {
	db := r.DB.WithContext(ctx)
	var row struct {
		StaffTotal       int64 `gorm:"column:staff_total"`
		StaffActive      int64 `gorm:"column:staff_active"`
		CaregiversActive int64 `gorm:"column:caregivers_active"`
		SystemActorCount int64 `gorm:"column:system_actor_count"`
		PendingDispatch  int64 `gorm:"column:pending_dispatch"`
		InServiceOrders  int64 `gorm:"column:in_service_orders"`
		TodayOrders      int64 `gorm:"column:today_orders"`
		TodayGmvCents    int64 `gorm:"column:today_gmv_cents"`
		OpenIncidents    int64 `gorm:"column:open_incidents"`
	}
	var err error
	if countyID == "" {
		err = db.Raw(`SELECT
			(SELECT COUNT(*) FROM staff_users WHERE deleted_at = 0) AS staff_total,
			(SELECT COUNT(*) FROM staff_users WHERE deleted_at = 0 AND status = 'ACTIVE') AS staff_active,
			(SELECT COUNT(*) FROM caregivers WHERE deleted_at = 0 AND status = 'ACTIVE') AS caregivers_active,
			(SELECT COUNT(*) FROM system_actors) AS system_actor_count,
			(SELECT COUNT(*) FROM orders WHERE deleted_at = 0 AND status = 'DISPATCHING') AS pending_dispatch,
			(SELECT COUNT(*) FROM orders WHERE deleted_at = 0 AND status = 'IN_SERVICE') AS in_service_orders,
			(SELECT COUNT(*) FROM orders WHERE deleted_at = 0 AND created_at >= ? AND created_at < ?) AS today_orders,
			(SELECT COALESCE(SUM(paid_cents), 0) FROM orders WHERE deleted_at = 0 AND created_at >= ? AND created_at < ? AND payment_status IN ('PAID','DEPOSIT_PAID')) AS today_gmv_cents,
			(SELECT COUNT(*) FROM incidents WHERE deleted_at = 0 AND status IN ('OPEN','INVESTIGATING')) AS open_incidents`,
			startMs, endMs, startMs, endMs).Scan(&row).Error
	} else {
		err = db.Raw(`SELECT
			(SELECT COUNT(*) FROM staff_users WHERE deleted_at = 0 AND county_id = ?) AS staff_total,
			(SELECT COUNT(*) FROM staff_users WHERE deleted_at = 0 AND status = 'ACTIVE' AND county_id = ?) AS staff_active,
			(SELECT COUNT(*) FROM caregivers WHERE deleted_at = 0 AND status = 'ACTIVE' AND county_id = ?) AS caregivers_active,
			(SELECT COUNT(*) FROM system_actors) AS system_actor_count,
			(SELECT COUNT(*) FROM orders WHERE deleted_at = 0 AND status = 'DISPATCHING' AND county_id = ?) AS pending_dispatch,
			(SELECT COUNT(*) FROM orders WHERE deleted_at = 0 AND status = 'IN_SERVICE' AND county_id = ?) AS in_service_orders,
			(SELECT COUNT(*) FROM orders WHERE deleted_at = 0 AND county_id = ? AND created_at >= ? AND created_at < ?) AS today_orders,
			(SELECT COALESCE(SUM(paid_cents), 0) FROM orders WHERE deleted_at = 0 AND county_id = ? AND created_at >= ? AND created_at < ? AND payment_status IN ('PAID','DEPOSIT_PAID')) AS today_gmv_cents,
			(SELECT COUNT(*) FROM incidents i JOIN orders o ON o.id = i.order_id
			  WHERE i.deleted_at = 0 AND i.status IN ('OPEN','INVESTIGATING') AND o.county_id = ?) AS open_incidents`,
			countyID, countyID, countyID,
			countyID, countyID,
			countyID, startMs, endMs,
			countyID, startMs, endMs,
			countyID).Scan(&row).Error
	}
	if err != nil {
		return analyticsapp.Overview{}, err
	}
	return analyticsapp.Overview{
		StaffTotal:       row.StaffTotal,
		StaffActive:      row.StaffActive,
		SystemActorCount: row.SystemActorCount,
		CaregiversActive: row.CaregiversActive,
		PendingDispatch:  row.PendingDispatch,
		InServiceOrders:  row.InServiceOrders,
		OpenIncidents:    row.OpenIncidents,
		TodayOrders:      row.TodayOrders,
		TodayGmvCents:    row.TodayGmvCents,
	}, nil
}
