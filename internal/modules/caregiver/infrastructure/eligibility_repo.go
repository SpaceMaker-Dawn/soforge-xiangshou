package infrastructure

import (
	"context"

	"gorm.io/gorm"

	caregiverapp "guard-care/internal/modules/caregiver/application"
)

type EligibilityRepo struct{ DB *gorm.DB }

func NewEligibilityRepo(db *gorm.DB) *EligibilityRepo { return &EligibilityRepo{DB: db} }

func (r *EligibilityRepo) FindCaregiver(ctx context.Context, id string) (*caregiverapp.CaregiverSnapshot, error) {
	var rows []struct {
		ID        string `gorm:"column:id"`
		Name      string `gorm:"column:name"`
		CountyID  string `gorm:"column:county_id"`
		Status    string `gorm:"column:status"`
		DeletedAt int64  `gorm:"column:deleted_at"`
	}
	if err := r.DB.WithContext(ctx).
		Raw("SELECT id, name, county_id, status, deleted_at FROM caregivers WHERE id = ? LIMIT 1", id).
		Scan(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	row := rows[0]
	return &caregiverapp.CaregiverSnapshot{
		ID: row.ID, Name: row.Name, CountyID: row.CountyID, Status: row.Status, DeletedAt: row.DeletedAt,
	}, nil
}

func (r *EligibilityRepo) ValidCredentialTypes(ctx context.Context, caregiverID string, nowMs int64) (map[string]bool, error) {
	var rows []struct {
		Type string `gorm:"column:type"`
	}
	if err := r.DB.WithContext(ctx).
		Raw(`SELECT DISTINCT type FROM caregiver_credentials
		     WHERE caregiver_id = ? AND deleted_at = 0 AND verified = TRUE AND expires_at > ?`,
			caregiverID, nowMs).
		Scan(&rows).Error; err != nil {
		return nil, err
	}
	out := make(map[string]bool, len(rows))
	for _, row := range rows {
		out[row.Type] = true
	}
	return out, nil
}

func (r *EligibilityRepo) ListCaregivers(ctx context.Context, countyID, cursor string, limit int) ([]caregiverapp.CaregiverListItem, string, bool, error) {
	q := r.DB.WithContext(ctx).Table("caregivers").Where("deleted_at = 0")
	if countyID != "" {
		q = q.Where("county_id = ?", countyID)
	}
	if cursor != "" {
		var curs []struct {
			CreatedAt int64  `gorm:"column:created_at"`
			ID        string `gorm:"column:id"`
		}
		if err := r.DB.WithContext(ctx).Table("caregivers").Select("created_at, id").Where("id = ?", cursor).Limit(1).Scan(&curs).Error; err != nil {
			return nil, "", false, err
		}
		if len(curs) == 1 {
			q = q.Where("(created_at < ?) OR (created_at = ? AND id < ?)", curs[0].CreatedAt, curs[0].CreatedAt, curs[0].ID)
		}
	}
	var rows []struct {
		ID              string `gorm:"column:id"`
		Name            string `gorm:"column:name"`
		CountyID        string `gorm:"column:county_id"`
		Status          string `gorm:"column:status"`
		Rating          int    `gorm:"column:rating"`
		CompletedOrders int    `gorm:"column:completed_orders"`
	}
	if err := q.Select("id, name, county_id, status, rating, completed_orders").
		Order("created_at DESC, id DESC").Limit(limit + 1).Scan(&rows).Error; err != nil {
		return nil, "", false, err
	}
	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}
	items := make([]caregiverapp.CaregiverListItem, 0, len(rows))
	ids := make([]string, 0, len(rows))
	index := make(map[string]int, len(rows))
	for _, row := range rows {
		index[row.ID] = len(items)
		ids = append(ids, row.ID)
		items = append(items, caregiverapp.CaregiverListItem{
			ID: row.ID, Name: row.Name, CountyID: row.CountyID, Status: row.Status,
			Rating: row.Rating, CompletedOrders: row.CompletedOrders,
			Credentials: []caregiverapp.CredentialItem{},
		})
	}
	if len(ids) > 0 {
		var creds []struct {
			CaregiverID string `gorm:"column:caregiver_id"`
			Type        string `gorm:"column:type"`
			Verified    bool   `gorm:"column:verified"`
			ExpiresAt   int64  `gorm:"column:expires_at"`
		}
		if err := r.DB.WithContext(ctx).
			Raw(`SELECT caregiver_id, type, verified, expires_at FROM caregiver_credentials
			     WHERE deleted_at = 0 AND caregiver_id IN ? ORDER BY caregiver_id, type`, ids).
			Scan(&creds).Error; err != nil {
			return nil, "", false, err
		}
		for _, c := range creds {
			if i, ok := index[c.CaregiverID]; ok {
				items[i].Credentials = append(items[i].Credentials, caregiverapp.CredentialItem{
					Type: c.Type, Verified: c.Verified, ExpiresAt: c.ExpiresAt,
				})
			}
		}
	}
	next := ""
	if hasMore && len(items) > 0 {
		next = items[len(items)-1].ID
	}
	return items, next, hasMore, nil
}

// Credentials lists the caregiver credential rows for the self eligibility view. Ordering puts the
// best candidate per type first (verified rows, then the latest expiry) so the caller keeps the head.
func (r *EligibilityRepo) Credentials(ctx context.Context, caregiverID string) ([]caregiverapp.CredentialItem, error) {
	var rows []struct {
		Type      string `gorm:"column:type"`
		Verified  bool   `gorm:"column:verified"`
		ExpiresAt int64  `gorm:"column:expires_at"`
	}
	if err := r.DB.WithContext(ctx).
		Raw(`SELECT type, verified, expires_at FROM caregiver_credentials
		     WHERE caregiver_id = ? AND deleted_at = 0
		     ORDER BY type, verified DESC, expires_at DESC`, caregiverID).
		Scan(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]caregiverapp.CredentialItem, 0, len(rows))
	for _, row := range rows {
		out = append(out, caregiverapp.CredentialItem{Type: row.Type, Verified: row.Verified, ExpiresAt: row.ExpiresAt})
	}
	return out, nil
}

// ListCaregiversFiltered is ListCaregivers with optional status and name keyword predicates.
func (r *EligibilityRepo) ListCaregiversFiltered(ctx context.Context, countyID, status, keyword, cursor string, limit int) ([]caregiverapp.CaregiverListItem, string, bool, error) {
	q := r.DB.WithContext(ctx).Table("caregivers").Where("deleted_at = 0")
	if countyID != "" {
		q = q.Where("county_id = ?", countyID)
	}
	if status != "" {
		q = q.Where("status = ?", status)
	}
	if keyword != "" {
		q = q.Where("name ILIKE ?", "%"+keyword+"%")
	}
	if cursor != "" {
		var curs []struct {
			CreatedAt int64  `gorm:"column:created_at"`
			ID        string `gorm:"column:id"`
		}
		if err := r.DB.WithContext(ctx).Table("caregivers").Select("created_at, id").Where("id = ?", cursor).Limit(1).Scan(&curs).Error; err != nil {
			return nil, "", false, err
		}
		if len(curs) == 1 {
			q = q.Where("(created_at < ?) OR (created_at = ? AND id < ?)", curs[0].CreatedAt, curs[0].CreatedAt, curs[0].ID)
		}
	}
	var rows []struct {
		ID              string `gorm:"column:id"`
		Name            string `gorm:"column:name"`
		CountyID        string `gorm:"column:county_id"`
		Status          string `gorm:"column:status"`
		Rating          int    `gorm:"column:rating"`
		CompletedOrders int    `gorm:"column:completed_orders"`
	}
	if err := q.Select("id, name, county_id, status, rating, completed_orders").
		Order("created_at DESC, id DESC").Limit(limit + 1).Scan(&rows).Error; err != nil {
		return nil, "", false, err
	}
	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}
	items := make([]caregiverapp.CaregiverListItem, 0, len(rows))
	ids := make([]string, 0, len(rows))
	index := make(map[string]int, len(rows))
	for _, row := range rows {
		index[row.ID] = len(items)
		ids = append(ids, row.ID)
		items = append(items, caregiverapp.CaregiverListItem{
			ID: row.ID, Name: row.Name, CountyID: row.CountyID, Status: row.Status,
			Rating: row.Rating, CompletedOrders: row.CompletedOrders,
			Credentials: []caregiverapp.CredentialItem{},
		})
	}
	if len(ids) > 0 {
		var creds []struct {
			CaregiverID string `gorm:"column:caregiver_id"`
			Type        string `gorm:"column:type"`
			Verified    bool   `gorm:"column:verified"`
			ExpiresAt   int64  `gorm:"column:expires_at"`
		}
		if err := r.DB.WithContext(ctx).
			Raw(`SELECT caregiver_id, type, verified, expires_at FROM caregiver_credentials
			     WHERE deleted_at = 0 AND caregiver_id IN ? ORDER BY caregiver_id, type`, ids).
			Scan(&creds).Error; err != nil {
			return nil, "", false, err
		}
		for _, c := range creds {
			if i, ok := index[c.CaregiverID]; ok {
				items[i].Credentials = append(items[i].Credentials, caregiverapp.CredentialItem{
					Type: c.Type, Verified: c.Verified, ExpiresAt: c.ExpiresAt,
				})
			}
		}
	}
	next := ""
	if hasMore && len(items) > 0 {
		next = items[len(items)-1].ID
	}
	return items, next, hasMore, nil
}

// SelfProfile reads the caregiver archive for GET /api/v1/caregiver/me (real values, no demo data).
func (r *EligibilityRepo) SelfProfile(ctx context.Context, caregiverID string) (*caregiverapp.SelfProfileRow, error) {
	var rows []struct {
		ID              string `gorm:"column:id"`
		Name            string `gorm:"column:name"`
		PhoneEnc        string `gorm:"column:phone_enc"`
		CountyID        string `gorm:"column:county_id"`
		CountyName      string `gorm:"column:county_name"`
		Status          string `gorm:"column:status"`
		Rating          int    `gorm:"column:rating"`
		CompletedOrders int    `gorm:"column:completed_orders"`
		CreatedAt       int64  `gorm:"column:created_at"`
	}
	err := r.DB.WithContext(ctx).Raw(`SELECT c.id, c.name, COALESCE(c.phone_enc, '') AS phone_enc, c.county_id,
		COALESCE(ct.name, '') AS county_name, c.status, c.rating, c.completed_orders, c.created_at
		FROM caregivers c LEFT JOIN counties ct ON ct.id = c.county_id AND ct.deleted_at = 0
		WHERE c.id = ? AND c.deleted_at = 0 LIMIT 1`, caregiverID).Scan(&rows).Error
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	row := rows[0]
	return &caregiverapp.SelfProfileRow{
		ID: row.ID, Name: row.Name, PhoneEnc: row.PhoneEnc, CountyID: row.CountyID, CountyName: row.CountyName,
		Status: row.Status, Rating: row.Rating, CompletedOrders: row.CompletedOrders, CreatedAt: row.CreatedAt,
	}, nil
}
