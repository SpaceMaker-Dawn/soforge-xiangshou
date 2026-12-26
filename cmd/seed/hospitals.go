package main

import (
	"context"
	"fmt"

	"guard-care/internal/shared/kernel/clock"
	"guard-care/internal/shared/kernel/id"

	"gorm.io/gorm"
)

// hospitalSeed is the dev/staging hospital master data that makes the 500 m check-in geofence real.
//
// Why it lives in cmd/seed and not in internal/devseed: devseed is another slice's file (台账 §5
// 写面边界), and the formal 医院录入面 belongs to the console baton (用户裁决 ②：`hospitals` 正式录入面归
// impl-console). Without a coordinate row, every check-in answers 43011 CHECKIN_GEOFENCE_UNAVAILABLE —
// which is the intended production behaviour, but it makes the签到链 untestable in a dev database.
// These two rows are that missing dev fixture only; they are not the master-data feature.
//
// Coordinates are 示例 values (dev data), and each row is marked in `address` so nobody mistakes a
// seeded hospital for a signed-off 县站 hospital record.
type hospitalSeed struct {
	name string
	lat  float64
	lng  float64
}

var hospitalSeeds = []hospitalSeed{
	// 与既有 dev 订单的 hospital_name 对齐（orders.hospital_name 是自由文本，无外键）。
	{name: "青禾县人民医院", lat: 30.630000, lng: 114.300000},
	{name: "青禾县中医院", lat: 30.642000, lng: 114.318000},
}

// seedHospitals is idempotent: it resolves the seeded county, then inserts each missing hospital and
// repairs a row whose coordinate is still 0/0 (0/0 means "not entered", see 000008 column comment).
func seedHospitals(ctx context.Context, db *gorm.DB) (int, error) {
	var counties []struct {
		ID   string `gorm:"column:id"`
		Name string `gorm:"column:name"`
	}
	if err := db.WithContext(ctx).
		Raw("SELECT id, name FROM counties WHERE name = ? AND deleted_at = 0 LIMIT 1", "青禾县").
		Scan(&counties).Error; err != nil {
		return 0, err
	}
	if len(counties) == 0 {
		return 0, fmt.Errorf("县区「青禾县」不存在，请先运行 devseed（hospitals 需要 county_id）")
	}
	countyID := counties[0].ID

	inserted := 0
	for _, h := range hospitalSeeds {
		var existing []struct {
			ID  string  `gorm:"column:id"`
			Lat float64 `gorm:"column:location_lat"`
			Lng float64 `gorm:"column:location_lng"`
		}
		if err := db.WithContext(ctx).
			Raw(`SELECT id, location_lat, location_lng FROM hospitals
			     WHERE county_id = ? AND name = ? AND deleted_at = 0 LIMIT 1`, countyID, h.name).
			Scan(&existing).Error; err != nil {
			return inserted, err
		}
		now := clock.NowMillis()
		if len(existing) > 0 {
			if existing[0].Lat != 0 || existing[0].Lng != 0 {
				continue // a coordinate is already on record (possibly the console's) — never overwrite it
			}
			if err := db.WithContext(ctx).Exec(
				`UPDATE hospitals SET location_lat = ?, location_lng = ?, updated_at = ?
				 WHERE id = ? AND location_lat = 0 AND location_lng = 0 AND deleted_at = 0`,
				h.lat, h.lng, now, existing[0].ID).Error; err != nil {
				return inserted, err
			}
			inserted++
			continue
		}
		if err := db.WithContext(ctx).Exec(
			`INSERT INTO hospitals
			 (id, county_id, name, level, address, location_lat, location_lng,
			  access_agreement_id, status, created_at, updated_at, deleted_at)
			 VALUES (?, ?, ?, '', ?, ?, ?, '', 'ACTIVE', ?, ?, 0)`,
			id.New(), countyID, h.name,
			"示例坐标（cmd/seed 开发数据，非后台录入）", h.lat, h.lng, now, now).Error; err != nil {
			return inserted, err
		}
		inserted++
	}
	return inserted, nil
}
