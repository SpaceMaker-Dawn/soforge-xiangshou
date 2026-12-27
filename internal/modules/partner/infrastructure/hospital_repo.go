package infrastructure

import (
	"context"
	"strings"

	"gorm.io/gorm"

	"guard-care/internal/shared/kernel/errs"

	partnerapp "guard-care/internal/modules/partner/application"
)

// hospitalColumns is the single projection of hospitals used by every read, so the row the service
// derives FenceReady from always carries the same columns the fence query itself uses.
const hospitalColumns = `id, county_id, name, level, address,
	location_lat AS lat, location_lng AS lng, COALESCE(access_agreement_id, '') AS access_agreement_id,
	status, created_at, updated_at`

// HospitalRepo backs the hospital master data on the hospitals table (migrations/000008).
type HospitalRepo struct{ DB *gorm.DB }

func NewHospitalRepo(db *gorm.DB) *HospitalRepo { return &HospitalRepo{DB: db} }

// List pages over created_at DESC, id DESC — the repo convention shared by every admin list
// (see iam/infrastructure/repository.go StaffRepo.List) — and reads one extra row to answer hasMore.
func (r *HospitalRepo) List(
	ctx context.Context, countyID, status, cursor string, limit int,
) ([]partnerapp.HospitalRow, string, bool, error) {
	q := r.DB.WithContext(ctx).Table("hospitals").Where("deleted_at = 0")
	if countyID != "" {
		q = q.Where("county_id = ?", countyID)
	}
	if status != "" {
		q = q.Where("status = ?", status)
	}
	if cursor != "" {
		var cur []struct {
			CreatedAt int64  `gorm:"column:created_at"`
			ID        string `gorm:"column:id"`
		}
		if err := r.DB.WithContext(ctx).Table("hospitals").
			Select("created_at, id").Where("id = ? AND deleted_at = 0", cursor).Limit(1).Scan(&cur).Error; err != nil {
			return nil, "", false, err
		}
		if len(cur) == 1 {
			q = q.Where("(created_at < ?) OR (created_at = ? AND id < ?)", cur[0].CreatedAt, cur[0].CreatedAt, cur[0].ID)
		}
	}
	var rows []partnerapp.HospitalRow
	if err := q.Select(hospitalColumns).Order("created_at DESC, id DESC").Limit(limit + 1).Scan(&rows).Error; err != nil {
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

func (r *HospitalRepo) Find(ctx context.Context, id string) (*partnerapp.HospitalRow, error) {
	if strings.TrimSpace(id) == "" {
		return nil, nil
	}
	var rows []partnerapp.HospitalRow
	err := r.DB.WithContext(ctx).Table("hospitals").
		Select(hospitalColumns).Where("id = ? AND deleted_at = 0", id).Limit(1).Scan(&rows).Error
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return &rows[0], nil
}

func (r *HospitalRepo) Insert(ctx context.Context, row *partnerapp.HospitalRow) error {
	err := r.DB.WithContext(ctx).Exec(
		`INSERT INTO hospitals
		 (id, county_id, name, level, address, location_lat, location_lng, status, created_at, updated_at, deleted_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0)`,
		row.ID, row.CountyID, row.Name, row.Level, row.Address, row.Lat, row.Lng, row.Status,
		row.CreatedAt, row.UpdatedAt).Error
	if err != nil && errs.IsUniqueViolation(err) {
		// uq_hospitals_county_name_active: hand the service a sentinel instead of a driver error.
		return partnerapp.ErrHospitalDuplicate
	}
	return err
}

// Update replaces the editable fields. withLocation=false keeps the stored centre untouched (a PUT
// that carries no coordinate pair must not clear a working fence). The deleted_at = 0 guard makes the
// write conditional: a row soft-deleted between the read and this statement loses the race.
func (r *HospitalRepo) Update(ctx context.Context, row *partnerapp.HospitalRow, withLocation bool) error {
	set := "name = ?, level = ?, address = ?, status = ?, updated_at = ?"
	args := []any{row.Name, row.Level, row.Address, row.Status, row.UpdatedAt}
	if withLocation {
		set += ", location_lat = ?, location_lng = ?"
		args = append(args, row.Lat, row.Lng)
	}
	args = append(args, row.ID)
	res := r.DB.WithContext(ctx).Exec(
		"UPDATE hospitals SET "+set+" WHERE id = ? AND deleted_at = 0", args...)
	if res.Error != nil {
		if errs.IsUniqueViolation(res.Error) {
			return partnerapp.ErrHospitalDuplicate
		}
		return res.Error
	}
	if res.RowsAffected == 0 {
		return partnerapp.ErrHospitalGone
	}
	return nil
}

func (r *HospitalRepo) CountyExists(ctx context.Context, countyID string) (bool, error) {
	var rows []struct {
		ID string `gorm:"column:id"`
	}
	err := r.DB.WithContext(ctx).Table("counties").Select("id").
		Where("id = ? AND deleted_at = 0", countyID).Limit(1).Scan(&rows).Error
	if err != nil {
		return false, err
	}
	return len(rows) == 1, nil
}

// HospitalCountyOf returns the county of a non-deleted hospital (used by the patient archive to
// validate defaultHospitalId belongs to the patient's county).
func (r *HospitalRepo) HospitalCountyOf(ctx context.Context, hospitalID string) (string, bool, error) {
	var rows []struct {
		CountyID string `gorm:"column:county_id"`
	}
	if err := r.DB.WithContext(ctx).Raw(`SELECT county_id FROM hospitals WHERE id = ? AND deleted_at = 0 LIMIT 1`, hospitalID).Scan(&rows).Error; err != nil {
		return "", false, err
	}
	if len(rows) == 0 {
		return "", false, nil
	}
	return rows[0].CountyID, true, nil
}
