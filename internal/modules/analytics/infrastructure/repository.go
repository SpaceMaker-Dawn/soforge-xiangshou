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
func (r *Repo) Overview(ctx context.Context, countyID string, startMs, endMs int64) (analyticsapp.Overview, error) {
	db := r.DB.WithContext(ctx)
	out := analyticsapp.Overview{}

	if countyID == "" {
		if err := db.Raw("SELECT COUNT(*) FROM staff_users WHERE deleted_at = 0").Scan(&out.StaffTotal).Error; err != nil {
			return out, err
		}
		if err := db.Raw("SELECT COUNT(*) FROM staff_users WHERE deleted_at = 0 AND status = 'ACTIVE'").Scan(&out.StaffActive).Error; err != nil {
			return out, err
		}
		if err := db.Raw("SELECT COUNT(*) FROM caregivers WHERE deleted_at = 0 AND status = 'ACTIVE'").Scan(&out.CaregiversActive).Error; err != nil {
			return out, err
		}
	} else {
		if err := db.Raw("SELECT COUNT(*) FROM staff_users WHERE deleted_at = 0 AND county_id = ?", countyID).Scan(&out.StaffTotal).Error; err != nil {
			return out, err
		}
		if err := db.Raw("SELECT COUNT(*) FROM staff_users WHERE deleted_at = 0 AND status = 'ACTIVE' AND county_id = ?", countyID).Scan(&out.StaffActive).Error; err != nil {
			return out, err
		}
		if err := db.Raw("SELECT COUNT(*) FROM caregivers WHERE deleted_at = 0 AND status = 'ACTIVE' AND county_id = ?", countyID).Scan(&out.CaregiversActive).Error; err != nil {
			return out, err
		}
	}
	if err := db.Raw("SELECT COUNT(*) FROM system_actors").Scan(&out.SystemActorCount).Error; err != nil {
		return out, err
	}

	if countyID == "" {
		if err := db.Raw("SELECT COUNT(*) FROM orders WHERE deleted_at = 0 AND status = 'DISPATCHING'").Scan(&out.PendingDispatch).Error; err != nil {
			return out, err
		}
		if err := db.Raw("SELECT COUNT(*) FROM orders WHERE deleted_at = 0 AND status = 'IN_SERVICE'").Scan(&out.InServiceOrders).Error; err != nil {
			return out, err
		}
		if err := db.Raw("SELECT COUNT(*) FROM orders WHERE deleted_at = 0 AND created_at >= ? AND created_at < ?", startMs, endMs).Scan(&out.TodayOrders).Error; err != nil {
			return out, err
		}
		if err := db.Raw("SELECT COALESCE(SUM(paid_cents), 0) FROM orders WHERE deleted_at = 0 AND created_at >= ? AND created_at < ? AND payment_status IN ('PAID','DEPOSIT_PAID')", startMs, endMs).Scan(&out.TodayGmvCents).Error; err != nil {
			return out, err
		}
		if err := db.Raw("SELECT COUNT(*) FROM incidents WHERE deleted_at = 0 AND status IN ('OPEN','INVESTIGATING')").Scan(&out.OpenIncidents).Error; err != nil {
			return out, err
		}
	} else {
		if err := db.Raw("SELECT COUNT(*) FROM orders WHERE deleted_at = 0 AND county_id = ? AND status = 'DISPATCHING'", countyID).Scan(&out.PendingDispatch).Error; err != nil {
			return out, err
		}
		if err := db.Raw("SELECT COUNT(*) FROM orders WHERE deleted_at = 0 AND county_id = ? AND status = 'IN_SERVICE'", countyID).Scan(&out.InServiceOrders).Error; err != nil {
			return out, err
		}
		if err := db.Raw("SELECT COUNT(*) FROM orders WHERE deleted_at = 0 AND county_id = ? AND created_at >= ? AND created_at < ?", countyID, startMs, endMs).Scan(&out.TodayOrders).Error; err != nil {
			return out, err
		}
		if err := db.Raw("SELECT COALESCE(SUM(paid_cents), 0) FROM orders WHERE deleted_at = 0 AND county_id = ? AND created_at >= ? AND created_at < ? AND payment_status IN ('PAID','DEPOSIT_PAID')", countyID, startMs, endMs).Scan(&out.TodayGmvCents).Error; err != nil {
			return out, err
		}
		if err := db.Raw(`SELECT COUNT(*) FROM incidents i JOIN orders o ON o.id = i.order_id
		                  WHERE i.deleted_at = 0 AND i.status IN ('OPEN','INVESTIGATING') AND o.county_id = ?`, countyID).
			Scan(&out.OpenIncidents).Error; err != nil {
			return out, err
		}
	}
	return out, nil
}
