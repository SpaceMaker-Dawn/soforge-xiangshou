package infrastructure

import (
	"context"

	"gorm.io/gorm"

	partnerapp "guard-care/internal/modules/partner/application"
	"guard-care/internal/shared/kernel/id"
)

func newPartnerID() string { return id.New() }

type PartnerRepo struct{ DB *gorm.DB }

func NewPartnerRepo(db *gorm.DB) *PartnerRepo { return &PartnerRepo{DB: db} }

func (r *PartnerRepo) CountyExists(ctx context.Context, countyID string) (bool, error) {
	var n int64
	err := r.DB.WithContext(ctx).Raw("SELECT COUNT(*) FROM counties WHERE id = ? AND deleted_at = 0", countyID).Scan(&n).Error
	return n > 0, err
}

func (r *PartnerRepo) DuplicateName(ctx context.Context, countyID, ptype, name, excludeID string) (bool, error) {
	q := "SELECT COUNT(*) FROM partner_orgs WHERE county_id = ? AND type = ? AND name = ? AND deleted_at = 0"
	args := []any{countyID, ptype, name}
	if excludeID != "" {
		q += " AND id <> ?"
		args = append(args, excludeID)
	}
	var n int64
	err := r.DB.WithContext(ctx).Raw(q, args...).Scan(&n).Error
	return n > 0, err
}

func (r *PartnerRepo) Insert(ctx context.Context, row *partnerapp.PartnerRow, contactEnc string) error {
	return r.DB.WithContext(ctx).Exec(`INSERT INTO partner_orgs (id, county_id, type, name, contact_enc, status, created_at, updated_at, deleted_at)
		VALUES (?, ?, ?, ?, ?, 'ONBOARDING', ?, ?, 0)`, row.ID, row.CountyID, row.Type, row.Name, contactEnc, row.CreatedAt, row.CreatedAt).Error
}

func (r *PartnerRepo) UpdateBasic(ctx context.Context, id, name, contactEnc string, now int64) (bool, error) {
	var res *gorm.DB
	if contactEnc != "" {
		res = r.DB.WithContext(ctx).Exec("UPDATE partner_orgs SET name = ?, contact_enc = ?, updated_at = ? WHERE id = ? AND deleted_at = 0", name, contactEnc, now, id)
	} else {
		res = r.DB.WithContext(ctx).Exec("UPDATE partner_orgs SET name = ?, updated_at = ? WHERE id = ? AND deleted_at = 0", name, now, id)
	}
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected == 1, nil
}

func (r *PartnerRepo) List(ctx context.Context, countyID, ptype, status string, warning bool, cursor string, limit int, now int64) ([]partnerapp.PartnerRow, string, bool, error) {
	where := "p.deleted_at = 0"
	args := []any{}
	if countyID != "" {
		where += " AND p.county_id = ?"
		args = append(args, countyID)
	}
	if ptype != "" {
		where += " AND p.type = ?"
		args = append(args, ptype)
	}
	if status != "" {
		where += " AND p.status = ?"
		args = append(args, status)
	}
	if cursor != "" {
		var curs []struct {
			CreatedAt int64  `gorm:"column:created_at"`
			ID        string `gorm:"column:id"`
		}
		if err := r.DB.WithContext(ctx).Table("partner_orgs").Select("created_at, id").Where("id = ?", cursor).Limit(1).Scan(&curs).Error; err != nil {
			return nil, "", false, err
		}
		if len(curs) == 1 {
			where += " AND (p.created_at < ? OR (p.created_at = ? AND p.id < ?))"
			args = append(args, curs[0].CreatedAt, curs[0].CreatedAt, curs[0].ID)
		}
	}
	args = append(args, limit+1)
	var rows []partnerapp.PartnerRow
	err := r.DB.WithContext(ctx).Raw(`SELECT p.id, p.county_id, p.type, p.name, p.status, p.created_at
		FROM partner_orgs p WHERE `+where+` ORDER BY p.created_at DESC, p.id DESC LIMIT ?`, args...).Scan(&rows).Error
	if err != nil {
		return nil, "", false, err
	}
	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}
	filtered := make([]partnerapp.PartnerRow, 0, len(rows))
	if len(rows) > 0 {
		if err := r.decorateRows(ctx, rows, now); err != nil {
			return nil, "", false, err
		}
	}
	for i := range rows {
		if warning && !rows[i].Warning {
			continue
		}
		filtered = append(filtered, rows[i])
	}
	next := ""
	if hasMore && len(rows) > 0 {
		next = rows[len(rows)-1].ID
	}
	return filtered, next, hasMore, nil
}

// decorateRows fills license summary/warning for a page of partners with two grouped queries
// instead of two queries per row. The previous per-row decorator was an N+1: a limit=100 page
// issued up to 200 extra round trips, and it swallowed query errors.
func (r *PartnerRepo) decorateRows(ctx context.Context, rows []partnerapp.PartnerRow, now int64) error {
	ids := make([]string, 0, len(rows))
	for i := range rows {
		rows[i].BusinessTags = []string{}
		rows[i].KeyLicenseType = ""
		rows[i].KeyLicenseExpiresAt = 0
		rows[i].LicenseSummary = "证照未登记"
		ids = append(ids, rows[i].ID)
	}
	if len(ids) == 0 {
		return nil
	}
	warnDeadline := now + 30*24*60*60*1000
	var lic []struct {
		PartnerOrgID string `gorm:"column:partner_org_id"`
		Type         string `gorm:"column:type"`
		ExpiresAt    int64  `gorm:"column:expires_at"`
		Verified     bool   `gorm:"column:verified"`
	}
	if err := r.DB.WithContext(ctx).Raw(`SELECT partner_org_id, type, expires_at, verified FROM partner_licenses
		WHERE partner_org_id IN ? AND deleted_at = 0 ORDER BY partner_org_id, expires_at ASC`, ids).Scan(&lic).Error; err != nil {
		return err
	}
	type licRow struct {
		Type      string
		ExpiresAt int64
		Verified  bool
	}
	licByPartner := make(map[string][]licRow, len(rows))
	for _, l := range lic {
		licByPartner[l.PartnerOrgID] = append(licByPartner[l.PartnerOrgID], licRow{Type: l.Type, ExpiresAt: l.ExpiresAt, Verified: l.Verified})
	}
	var vehicles []struct {
		PartnerOrgID string `gorm:"column:partner_org_id"`
		Count        int64  `gorm:"column:cnt"`
	}
	if err := r.DB.WithContext(ctx).Raw(`SELECT partner_org_id, COUNT(*) AS cnt FROM partner_vehicles
		WHERE partner_org_id IN ? AND deleted_at = 0 AND insurance_expires_at > 0 AND insurance_expires_at <= ?
		GROUP BY partner_org_id`, ids, warnDeadline).Scan(&vehicles).Error; err != nil {
		return err
	}
	vehicleWarn := make(map[string]int64, len(vehicles))
	for _, v := range vehicles {
		vehicleWarn[v.PartnerOrgID] = v.Count
	}
	for i := range rows {
		row := &rows[i]
		items := licByPartner[row.ID]
		if len(items) > 0 {
			row.KeyLicenseType = items[0].Type
			row.KeyLicenseExpiresAt = items[0].ExpiresAt
			verified := 0
			for _, l := range items {
				if l.Verified && l.ExpiresAt > now {
					verified++
				}
				if l.ExpiresAt > 0 && l.ExpiresAt <= warnDeadline {
					row.Warning = true
				}
			}
			row.LicenseSummary = "证照 " + itoa(verified) + "/" + itoa(len(items)) + " 有效"
			if len(items) == 1 {
				row.LicenseSummary = items[0].Type
			}
		}
		if vehicleWarn[row.ID] > 0 {
			row.Warning = true
		}
		row.BusinessTags = append(row.BusinessTags, row.Type)
	}
	return nil
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	buf := [20]byte{}
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

func (r *PartnerRepo) Get(ctx context.Context, id string, now int64) (*partnerapp.PartnerDetail, error) {
	var rows []partnerapp.PartnerRow
	err := r.DB.WithContext(ctx).Raw(`SELECT p.id, p.county_id, p.type, p.name, p.status, p.created_at
		FROM partner_orgs p WHERE p.id = ? AND p.deleted_at = 0 LIMIT 1`, id).Scan(&rows).Error
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	detail := &partnerapp.PartnerDetail{
		PartnerRow: rows[0], Licenses: []partnerapp.LicenseItem{}, Vehicles: []partnerapp.VehicleItem{}, Drivers: []partnerapp.DriverItem{},
	}
	if err := r.decorateRows(ctx, rows, now); err != nil {
		return nil, err
	}
	detail.PartnerRow = rows[0]
	var lic []struct {
		ID         string `gorm:"column:id"`
		Type       string `gorm:"column:type"`
		Issuer     string `gorm:"column:issuer"`
		FileID     string `gorm:"column:file_id"`
		ExpiresAt  int64  `gorm:"column:expires_at"`
		Verified   bool   `gorm:"column:verified"`
		VerifiedAt int64  `gorm:"column:verified_at"`
	}
	if err := r.DB.WithContext(ctx).Raw(`SELECT id, type, issuer, COALESCE(file_id, '') AS file_id, expires_at, verified, verified_at
		FROM partner_licenses WHERE partner_org_id = ? AND deleted_at = 0 ORDER BY created_at DESC, id DESC`, id).Scan(&lic).Error; err != nil {
		return nil, err
	}
	for _, l := range lic {
		item := partnerapp.LicenseItem{ID: l.ID, Type: l.Type, Issuer: l.Issuer, FileID: l.FileID, ExpiresAt: l.ExpiresAt, Verified: l.Verified, VerifiedAt: l.VerifiedAt}
		switch {
		case !l.Verified:
			item.Status = "PENDING_REVIEW"
		case l.ExpiresAt > 0 && l.ExpiresAt <= now:
			item.Status = "EXPIRED"
		default:
			item.Status = "VALID"
		}
		detail.Licenses = append(detail.Licenses, item)
	}
	if err := r.DB.WithContext(ctx).Raw(`SELECT id, plate_no, vehicle_type, transport_cert_no, insurance_expires_at, status
		FROM partner_vehicles WHERE partner_org_id = ? AND deleted_at = 0 ORDER BY created_at DESC`, id).Scan(&detail.Vehicles).Error; err != nil {
		return nil, err
	}
	if err := r.DB.WithContext(ctx).Raw(`SELECT id, name, qualification_no, qualified_expires_at, status
		FROM partner_drivers WHERE partner_org_id = ? AND deleted_at = 0 ORDER BY created_at DESC`, id).Scan(&detail.Drivers).Error; err != nil {
		return nil, err
	}
	return detail, nil
}

func (r *PartnerRepo) RegisterLicense(ctx context.Context, partnerID string, row *partnerapp.LicenseItem, numberEnc string, now int64) error {
	return r.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(`UPDATE partner_licenses SET deleted_at = ?, updated_at = ? WHERE partner_org_id = ? AND type = ? AND deleted_at = 0`,
			now, now, partnerID, row.Type).Error; err != nil {
			return err
		}
		return tx.Exec(`INSERT INTO partner_licenses
			(id, partner_org_id, type, number_enc, issuer, file_id, expires_at, verified, verified_at, verified_by, created_at, updated_at, deleted_at)
			VALUES (?, ?, ?, ?, ?, NULLIF(?, ''), ?, FALSE, 0, '', ?, ?, 0)`,
			row.ID, partnerID, row.Type, numberEnc, row.Issuer, row.FileID, row.ExpiresAt, now, now).Error
	})
}

func (r *PartnerRepo) FindLicense(ctx context.Context, partnerID, licenseID string) (*partnerapp.LicenseItem, error) {
	var rows []struct {
		ID        string `gorm:"column:id"`
		Type      string `gorm:"column:type"`
		Issuer    string `gorm:"column:issuer"`
		ExpiresAt int64  `gorm:"column:expires_at"`
		Verified  bool   `gorm:"column:verified"`
	}
	err := r.DB.WithContext(ctx).Raw(`SELECT id, type, issuer, expires_at, verified FROM partner_licenses
		WHERE id = ? AND partner_org_id = ? AND deleted_at = 0 LIMIT 1`, licenseID, partnerID).Scan(&rows).Error
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	row := rows[0]
	return &partnerapp.LicenseItem{ID: row.ID, Type: row.Type, Issuer: row.Issuer, ExpiresAt: row.ExpiresAt, Verified: row.Verified}, nil
}

func (r *PartnerRepo) VerifyLicense(ctx context.Context, partnerID, licenseID, verifiedBy string, approved bool, expiresAt, now int64) (bool, error) {
	res := r.DB.WithContext(ctx).Exec(`UPDATE partner_licenses
		SET verified = ?, verified_at = ?, verified_by = ?, expires_at = ?, updated_at = ?
		WHERE id = ? AND partner_org_id = ? AND verified = FALSE AND deleted_at = 0`,
		approved, now, verifiedBy, expiresAt, now, licenseID, partnerID)
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected == 1, nil
}

func (r *PartnerRepo) RequiredLicensesValid(ctx context.Context, partnerID, ptype string, now int64) (bool, error) {
	reqType := map[string]string{
		"HOSPITAL": "HOSPITAL_ACCESS", "TRANSPORT": "ROAD_TRANSPORT_PERMIT",
		"FOOD": "FOOD_BUSINESS_LICENSE", "CARE_COMPANY": "BUSINESS_LICENSE",
	}[ptype]
	if reqType == "" {
		return false, nil
	}
	var n int64
	if err := r.DB.WithContext(ctx).Raw(`SELECT COUNT(*) FROM partner_licenses
		WHERE partner_org_id = ? AND type = ? AND verified = TRUE AND expires_at > ? AND deleted_at = 0`,
		partnerID, reqType, now).Scan(&n).Error; err != nil {
		return false, err
	}
	if n == 0 {
		return false, nil
	}
	if ptype == "TRANSPORT" {
		var veh int64
		if err := r.DB.WithContext(ctx).Raw(`SELECT COUNT(*) FROM partner_vehicles
			WHERE partner_org_id = ? AND deleted_at = 0 AND status = 'ACTIVE' AND transport_cert_no <> '' AND insurance_expires_at > ?`,
			partnerID, now).Scan(&veh).Error; err != nil {
			return false, err
		}
		var drv int64
		if err := r.DB.WithContext(ctx).Raw(`SELECT COUNT(*) FROM partner_drivers
			WHERE partner_org_id = ? AND deleted_at = 0 AND status = 'ACTIVE' AND qualified_expires_at > ?`,
			partnerID, now).Scan(&drv).Error; err != nil {
			return false, err
		}
		if veh == 0 || drv == 0 {
			return false, nil
		}
	}
	return true, nil
}

func (r *PartnerRepo) SetStatus(ctx context.Context, id, status string, now int64) (bool, error) {
	res := r.DB.WithContext(ctx).Exec("UPDATE partner_orgs SET status = ?, updated_at = ? WHERE id = ? AND deleted_at = 0", status, now, id)
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected == 1, nil
}

func (r *PartnerRepo) CurrentStatus(ctx context.Context, id string) (string, string, string, error) {
	var rows []struct {
		Status   string `gorm:"column:status"`
		Type     string `gorm:"column:type"`
		CountyID string `gorm:"column:county_id"`
	}
	err := r.DB.WithContext(ctx).Raw("SELECT status, type, county_id FROM partner_orgs WHERE id = ? AND deleted_at = 0 LIMIT 1", id).Scan(&rows).Error
	if err != nil || len(rows) == 0 {
		return "", "", "", err
	}
	return rows[0].Status, rows[0].Type, rows[0].CountyID, nil
}

func (r *PartnerRepo) UpsertVehicle(ctx context.Context, partnerID string, in partnerapp.VehicleInput, now int64) error {
	var existing []struct {
		ID string `gorm:"column:id"`
	}
	_ = r.DB.WithContext(ctx).Raw("SELECT id FROM partner_vehicles WHERE partner_org_id = ? AND plate_no = ? AND deleted_at = 0 LIMIT 1", partnerID, in.PlateNo).Scan(&existing).Error
	if len(existing) > 0 {
		return r.DB.WithContext(ctx).Exec(`UPDATE partner_vehicles SET vehicle_type = ?, transport_cert_no = ?, insurance_expires_at = ?, status = 'ACTIVE', updated_at = ?
			WHERE id = ?`, in.VehicleType, in.TransportCertNo, in.InsuranceExpiresAt, now, existing[0].ID).Error
	}
	return r.DB.WithContext(ctx).Exec(`INSERT INTO partner_vehicles (id, partner_org_id, plate_no, vehicle_type, transport_cert_no, insurance_expires_at, status, created_at, updated_at, deleted_at)
		VALUES (?, ?, ?, ?, ?, ?, 'ACTIVE', ?, ?, 0)`, newPartnerID(), partnerID, in.PlateNo, in.VehicleType, in.TransportCertNo, in.InsuranceExpiresAt, now, now).Error
}

func (r *PartnerRepo) UpsertDriver(ctx context.Context, partnerID string, in partnerapp.DriverInput, licenseEnc string, now int64) error {
	var existing []struct {
		ID string `gorm:"column:id"`
	}
	_ = r.DB.WithContext(ctx).Raw("SELECT id FROM partner_drivers WHERE partner_org_id = ? AND name = ? AND deleted_at = 0 LIMIT 1", partnerID, in.Name).Scan(&existing).Error
	if len(existing) > 0 {
		return r.DB.WithContext(ctx).Exec(`UPDATE partner_drivers SET license_no_enc = ?, qualification_no = ?, qualified_expires_at = ?, status = 'ACTIVE', updated_at = ?
			WHERE id = ?`, licenseEnc, in.QualificationNo, in.QualifiedExpiresAt, now, existing[0].ID).Error
	}
	return r.DB.WithContext(ctx).Exec(`INSERT INTO partner_drivers (id, partner_org_id, name, license_no_enc, qualification_no, qualified_expires_at, status, created_at, updated_at, deleted_at)
		VALUES (?, ?, ?, ?, ?, ?, 'ACTIVE', ?, ?, 0)`, newPartnerID(), partnerID, in.Name, licenseEnc, in.QualificationNo, in.QualifiedExpiresAt, now, now).Error
}
