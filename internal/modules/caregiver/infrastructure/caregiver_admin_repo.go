package infrastructure

import (
	"context"

	"gorm.io/gorm"

	caregiverapp "guard-care/internal/modules/caregiver/application"
	"guard-care/internal/shared/kernel/clock"
)

type CaregiverAdminRepo struct{ DB *gorm.DB }

func NewCaregiverAdminRepo(db *gorm.DB) *CaregiverAdminRepo { return &CaregiverAdminRepo{DB: db} }

func (r *CaregiverAdminRepo) CountyExists(ctx context.Context, countyID string) (bool, error) {
	var n int64
	err := r.DB.WithContext(ctx).Raw("SELECT COUNT(*) FROM counties WHERE id = ? AND deleted_at = 0", countyID).Scan(&n).Error
	return n > 0, err
}

func (r *CaregiverAdminRepo) PhoneExists(ctx context.Context, phoneHash string) (bool, error) {
	var n int64
	err := r.DB.WithContext(ctx).Raw(`SELECT
		(SELECT COUNT(*) FROM caregivers WHERE phone_hash = ? AND deleted_at = 0) +
		(SELECT COUNT(*) FROM caregiver_accounts WHERE phone_hash = ? AND deleted_at = 0)`, phoneHash, phoneHash).Scan(&n).Error
	return n > 0, err
}

func (r *CaregiverAdminRepo) CreateCaregiver(ctx context.Context, caregiverID, accountID, name, countyID, phoneEnc, phoneHash string, now int64) error {
	return r.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(`INSERT INTO caregivers (id, name, phone_enc, phone_hash, county_id, status, rating, completed_orders, created_at, updated_at, deleted_at)
			VALUES (?, ?, ?, ?, ?, 'ONBOARDING', 0, 0, ?, ?, 0)`, caregiverID, name, phoneEnc, phoneHash, countyID, now, now).Error; err != nil {
			return err
		}
		return tx.Exec(`INSERT INTO caregiver_accounts (id, caregiver_id, phone_hash, phone_enc, password_hash, status, activated_at, last_login_at, created_at, updated_at, deleted_at)
			VALUES (?, ?, ?, ?, '', 'PENDING_ACTIVATION', 0, 0, ?, ?, 0)`, accountID, caregiverID, phoneHash, phoneEnc, now, now).Error
	})
}

func (r *CaregiverAdminRepo) RequiredCredentialsValid(ctx context.Context, caregiverID string, now int64) (bool, error) {
	var rows []struct {
		Type string `gorm:"column:type"`
	}
	if err := r.DB.WithContext(ctx).Raw(`SELECT DISTINCT type FROM caregiver_credentials
		WHERE caregiver_id = ? AND deleted_at = 0 AND verified = TRUE AND expires_at > ?`, caregiverID, now).Scan(&rows).Error; err != nil {
		return false, err
	}
	have := map[string]bool{}
	for _, row := range rows {
		have[row.Type] = true
	}
	for _, req := range []string{"HEALTH_CERT", "TRAINING_PASS", "INSURANCE"} {
		if !have[req] {
			return false, nil
		}
	}
	return true, nil
}

func (r *CaregiverAdminRepo) SetCaregiverStatus(ctx context.Context, caregiverID, status, accountStatus string, now int64) (bool, error) {
	ok := false
	err := r.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		res := tx.Exec("UPDATE caregivers SET status = ?, updated_at = ? WHERE id = ? AND deleted_at = 0", status, now, caregiverID)
		if res.Error != nil {
			return res.Error
		}
		ok = res.RowsAffected == 1
		if accountStatus != "" {
			if err := tx.Exec("UPDATE caregiver_accounts SET status = ?, updated_at = ? WHERE caregiver_id = ? AND deleted_at = 0", accountStatus, now, caregiverID).Error; err != nil {
				return err
			}
		}
		return nil
	})
	return ok, err
}

func (r *CaregiverAdminRepo) CurrentStatus(ctx context.Context, caregiverID string) (string, string, string, error) {
	var rows []struct {
		Status        string `gorm:"column:status"`
		AccountStatus string `gorm:"column:account_status"`
		CountyID      string `gorm:"column:county_id"`
	}
	err := r.DB.WithContext(ctx).Raw(`SELECT c.status, COALESCE(a.status, '') AS account_status, c.county_id
		FROM caregivers c LEFT JOIN caregiver_accounts a ON a.caregiver_id = c.id AND a.deleted_at = 0
		WHERE c.id = ? AND c.deleted_at = 0 LIMIT 1`, caregiverID).Scan(&rows).Error
	if err != nil || len(rows) == 0 {
		return "", "", "", err
	}
	return rows[0].Status, rows[0].AccountStatus, rows[0].CountyID, nil
}

// ExpiringRepo backs GET /admin/compliance/expiring across caregiver credentials, partner licenses
// and partner vehicle insurance.
type ExpiringRepo struct{ DB *gorm.DB }

func NewExpiringRepo(db *gorm.DB) *ExpiringRepo { return &ExpiringRepo{DB: db} }

type ExpiringItem struct {
	Source    string `json:"source"`
	OwnerType string `json:"ownerType"`
	OwnerID   string `json:"ownerId"`
	OwnerName string `json:"ownerName"`
	CountyID  string `json:"countyId"`
	Type      string `json:"type"`
	ExpiresAt int64  `json:"expiresAt"`
	DaysLeft  int    `json:"daysLeft"`
	Expired   bool   `json:"expired"`
}

func (r *ExpiringRepo) List(ctx context.Context, countyID, source string, deadline int64, now int64) ([]ExpiringItem, error) {
	where := "deleted_at = 0 AND expires_at <= ?"
	args := []any{deadline}
	_ = args
	rows := []ExpiringItem{}
	if source == "" || source == "CAREGIVER_CREDENTIAL" {
		var items []struct {
			OwnerID   string `gorm:"column:owner_id"`
			OwnerName string `gorm:"column:owner_name"`
			CountyID  string `gorm:"column:county_id"`
			Type      string `gorm:"column:type"`
			ExpiresAt int64  `gorm:"column:expires_at"`
		}
		q := `SELECT cc.caregiver_id AS owner_id, c.name AS owner_name, c.county_id, cc.type, cc.expires_at
			FROM caregiver_credentials cc JOIN caregivers c ON c.id = cc.caregiver_id AND c.deleted_at = 0
			WHERE cc.deleted_at = 0 AND cc.expires_at > 0 AND cc.expires_at <= ?`
		a := []any{deadline}
		if countyID != "" {
			q += " AND c.county_id = ?"
			a = append(a, countyID)
		}
		if err := r.DB.WithContext(ctx).Raw(q, a...).Scan(&items).Error; err != nil {
			return nil, err
		}
		for _, it := range items {
			rows = append(rows, ExpiringItem{Source: "CAREGIVER_CREDENTIAL", OwnerType: "CAREGIVER", OwnerID: it.OwnerID, OwnerName: it.OwnerName, CountyID: it.CountyID, Type: it.Type, ExpiresAt: it.ExpiresAt})
		}
	}
	if source == "" || source == "PARTNER_LICENSE" {
		var items []struct {
			OwnerID   string `gorm:"column:owner_id"`
			OwnerName string `gorm:"column:owner_name"`
			CountyID  string `gorm:"column:county_id"`
			Type      string `gorm:"column:type"`
			ExpiresAt int64  `gorm:"column:expires_at"`
		}
		q := `SELECT pl.partner_org_id AS owner_id, po.name AS owner_name, po.county_id, pl.type, pl.expires_at
			FROM partner_licenses pl JOIN partner_orgs po ON po.id = pl.partner_org_id AND po.deleted_at = 0
			WHERE pl.deleted_at = 0 AND pl.expires_at > 0 AND pl.expires_at <= ?`
		a := []any{deadline}
		if countyID != "" {
			q += " AND po.county_id = ?"
			a = append(a, countyID)
		}
		if err := r.DB.WithContext(ctx).Raw(q, a...).Scan(&items).Error; err != nil {
			return nil, err
		}
		for _, it := range items {
			rows = append(rows, ExpiringItem{Source: "PARTNER_LICENSE", OwnerType: "PARTNER", OwnerID: it.OwnerID, OwnerName: it.OwnerName, CountyID: it.CountyID, Type: it.Type, ExpiresAt: it.ExpiresAt})
		}
	}
	if source == "" || source == "PARTNER_VEHICLE" {
		var items []struct {
			OwnerID   string `gorm:"column:owner_id"`
			OwnerName string `gorm:"column:owner_name"`
			CountyID  string `gorm:"column:county_id"`
			Type      string `gorm:"column:type"`
			ExpiresAt int64  `gorm:"column:expires_at"`
		}
		q := `SELECT pv.partner_org_id AS owner_id, po.name AS owner_name, po.county_id, 'VEHICLE_INSURANCE' AS type, pv.insurance_expires_at AS expires_at
			FROM partner_vehicles pv JOIN partner_orgs po ON po.id = pv.partner_org_id AND po.deleted_at = 0
			WHERE pv.deleted_at = 0 AND pv.insurance_expires_at > 0 AND pv.insurance_expires_at <= ?`
		a := []any{deadline}
		if countyID != "" {
			q += " AND po.county_id = ?"
			a = append(a, countyID)
		}
		if err := r.DB.WithContext(ctx).Raw(q, a...).Scan(&items).Error; err != nil {
			return nil, err
		}
		for _, it := range items {
			rows = append(rows, ExpiringItem{Source: "PARTNER_VEHICLE", OwnerType: "PARTNER", OwnerID: it.OwnerID, OwnerName: it.OwnerName, CountyID: it.CountyID, Type: it.Type, ExpiresAt: it.ExpiresAt})
		}
	}
	for i := range rows {
		rows[i].Expired = rows[i].ExpiresAt <= now
		rows[i].DaysLeft = int((rows[i].ExpiresAt - now) / (24 * 60 * 60 * 1000))
	}
	_ = where
	return rows, nil
}

type ExpiringService struct {
	repo *ExpiringRepo
	now  func() int64
}

func NewExpiringService(repo *ExpiringRepo) *ExpiringService {
	return &ExpiringService{repo: repo, now: clock.NowMillis}
}

// List implements GET /api/v1/admin/compliance/expiring.
func (s *ExpiringService) List(ctx context.Context, countyID, source string, days int) ([]ExpiringItem, error) {
	if days <= 0 {
		days = 30
	}
	if days > 180 {
		days = 180
	}
	now := s.now()
	deadline := now + int64(days)*24*60*60*1000
	return s.repo.List(ctx, countyID, source, deadline, now)
}

var _ = caregiverapp.RequestMeta{}
