package infrastructure

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"gorm.io/gorm"

	patientdomain "guard-care/internal/modules/patient/domain"
	"guard-care/internal/shared/kernel/id"
)

// Repo implements patientdomain.Repository on PostgreSQL. All writes that touch two tables run in
// one transaction; per-customer / per-patient races are serialised with transaction-scoped advisory
// locks (same pattern as order numbers).
type Repo struct{ DB *gorm.DB }

func NewRepo(db *gorm.DB) *Repo { return &Repo{DB: db} }

func (r *Repo) EnsureCustomer(ctx context.Context, userID string, now int64) (*patientdomain.CustomerRef, error) {
	var ref *patientdomain.CustomerRef
	err := r.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtext(?))", "patient:customer:"+userID).Error; err != nil {
			return err
		}
		var rows []struct {
			ID        string `gorm:"column:id"`
			Name      string `gorm:"column:name"`
			CountyID  string `gorm:"column:county_id"`
			PhoneEnc  string `gorm:"column:phone_enc"`
			PhoneHash string `gorm:"column:phone_hash"`
		}
		if err := tx.Raw(`SELECT id, name, county_id, COALESCE(phone_enc, '') AS phone_enc, COALESCE(phone_hash, '') AS phone_hash
			FROM customers WHERE user_id = ? AND deleted_at = 0 ORDER BY created_at ASC LIMIT 1`, userID).Scan(&rows).Error; err != nil {
			return err
		}
		if len(rows) > 0 {
			ref = &patientdomain.CustomerRef{ID: rows[0].ID, Name: rows[0].Name, CountyID: rows[0].CountyID,
				PhoneEnc: rows[0].PhoneEnc, PhoneHash: rows[0].PhoneHash}
			return nil
		}
		// ISS-02: a user registered through SMS/email has only a users row; lazily create the
		// customers archive so the patient / order flows work for real new users.
		var users []struct {
			PhoneEnc  string `gorm:"column:phone_enc"`
			PhoneHash string `gorm:"column:phone_hash"`
		}
		if err := tx.Raw(`SELECT COALESCE(phone_enc, '') AS phone_enc, COALESCE(phone_hash, '') AS phone_hash
			FROM users WHERE id = ? AND deleted_at = 0 LIMIT 1`, userID).Scan(&users).Error; err != nil {
			return err
		}
		phoneEnc, phoneHash := "", ""
		if len(users) > 0 {
			phoneEnc, phoneHash = users[0].PhoneEnc, users[0].PhoneHash
		}
		newID := id.New()
		if err := tx.Exec(`INSERT INTO customers (id, user_id, name, phone_enc, phone_hash, county_id, created_at, updated_at, deleted_at)
			VALUES (?, ?, '家属', ?, ?, '', ?, ?, 0)`, newID, userID, phoneEnc, phoneHash, now, now).Error; err != nil {
			return err
		}
		ref = &patientdomain.CustomerRef{ID: newID, Name: "家属", CountyID: "", PhoneEnc: phoneEnc, PhoneHash: phoneHash}
		return nil
	})
	return ref, err
}

func (r *Repo) CustomerPhone(ctx context.Context, customerID string) (string, string, error) {
	var rows []struct {
		PhoneEnc  string `gorm:"column:phone_enc"`
		PhoneHash string `gorm:"column:phone_hash"`
	}
	if err := r.DB.WithContext(ctx).Raw(`SELECT COALESCE(phone_enc, '') AS phone_enc, COALESCE(phone_hash, '') AS phone_hash
		FROM customers WHERE id = ? AND deleted_at = 0 LIMIT 1`, customerID).Scan(&rows).Error; err != nil {
		return "", "", err
	}
	if len(rows) == 0 {
		return "", "", nil
	}
	return rows[0].PhoneEnc, rows[0].PhoneHash, nil
}

func (r *Repo) ListVisible(ctx context.Context, customerID string, now int64) ([]patientdomain.PatientCardRow, error) {
	var rows []struct {
		ID                string `gorm:"column:id"`
		Name              string `gorm:"column:name"`
		Gender            string `gorm:"column:gender"`
		BirthYear         int    `gorm:"column:birth_year"`
		RelationCode      string `gorm:"column:relation_code"`
		RelationLabel     string `gorm:"column:relation_label"`
		MyRole            string `gorm:"column:my_role"`
		IsDefault         bool   `gorm:"column:is_default"`
		CountyName        string `gorm:"column:county_name"`
		OwnerName         string `gorm:"column:owner_name"`
		SharedMemberCount int    `gorm:"column:shared_member_count"`
		LastUsedAt        int64  `gorm:"column:last_used_at"`
	}
	err := r.DB.WithContext(ctx).Raw(`SELECT p.id, p.name, p.gender, p.birth_year,
			my.relation_code, my.relation_label, my.role AS my_role, my.is_default,
			COALESCE(cn.name, '') AS county_name, COALESCE(oc.name, '') AS owner_name,
			(SELECT COUNT(*) FROM patient_relations m
			  WHERE m.patient_id = p.id AND m.status = 'ACTIVE' AND m.deleted_at = 0) AS shared_member_count,
			COALESCE((SELECT MAX(o.created_at) FROM orders o
			  WHERE o.patient_id = p.id AND o.customer_id = ? AND o.deleted_at = 0), 0) AS last_used_at
		FROM patients p
		JOIN patient_relations my ON my.patient_id = p.id AND my.customer_id = ?
		     AND my.status = 'ACTIVE' AND my.deleted_at = 0
		LEFT JOIN counties cn ON cn.id = p.county_id AND cn.deleted_at = 0
		LEFT JOIN customers oc ON oc.id = p.customer_id AND oc.deleted_at = 0
		WHERE p.deleted_at = 0
		ORDER BY my.is_default DESC, last_used_at DESC, p.created_at DESC`, customerID, customerID).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]patientdomain.PatientCardRow, 0, len(rows))
	for _, v := range rows {
		out = append(out, patientdomain.PatientCardRow{
			ID: v.ID, Name: v.Name, Gender: v.Gender, BirthYear: v.BirthYear,
			RelationCode: v.RelationCode, RelationLabel: v.RelationLabel, MyRole: v.MyRole, IsDefault: v.IsDefault,
			CountyName: v.CountyName, OwnerName: v.OwnerName, SharedMemberCount: v.SharedMemberCount, LastUsedAt: v.LastUsedAt,
		})
	}
	return out, nil
}

func (r *Repo) CountCreated(ctx context.Context, customerID string) (int, error) {
	var n int
	err := r.DB.WithContext(ctx).Raw(`SELECT COUNT(*) FROM patients WHERE customer_id = ? AND deleted_at = 0`, customerID).Scan(&n).Error
	return n, err
}

func (r *Repo) GetPatient(ctx context.Context, patientID string) (*patientdomain.Patient, error) {
	var rows []struct {
		ID                string `gorm:"column:id"`
		CustomerID        string `gorm:"column:customer_id"`
		Name              string `gorm:"column:name"`
		Gender            string `gorm:"column:gender"`
		BirthYear         int    `gorm:"column:birth_year"`
		CountyID          string `gorm:"column:county_id"`
		DefaultHospitalID string `gorm:"column:default_hospital_id"`
		RiskLevel         string `gorm:"column:risk_level"`
		CareNote          string `gorm:"column:care_note"`
		CreatedAt         int64  `gorm:"column:created_at"`
		UpdatedAt         int64  `gorm:"column:updated_at"`
	}
	if err := r.DB.WithContext(ctx).Raw(`SELECT id, customer_id, name, gender, birth_year, county_id, default_hospital_id,
		risk_level, COALESCE(care_note, '') AS care_note, created_at, updated_at
		FROM patients WHERE id = ? AND deleted_at = 0 LIMIT 1`, patientID).Scan(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	v := rows[0]
	return &patientdomain.Patient{
		ID: v.ID, CustomerID: v.CustomerID, Name: v.Name, Gender: v.Gender, BirthYear: v.BirthYear,
		CountyID: v.CountyID, DefaultHospitalID: v.DefaultHospitalID, RiskLevel: v.RiskLevel,
		CareNote: v.CareNote, CreatedAt: v.CreatedAt, UpdatedAt: v.UpdatedAt,
	}, nil
}

func (r *Repo) CountyName(ctx context.Context, countyID string) (string, error) {
	var rows []struct {
		Name string `gorm:"column:name"`
	}
	if err := r.DB.WithContext(ctx).Raw(`SELECT name FROM counties WHERE id = ? AND deleted_at = 0 LIMIT 1`, countyID).Scan(&rows).Error; err != nil {
		return "", err
	}
	if len(rows) == 0 {
		return "", nil
	}
	return rows[0].Name, nil
}

func (r *Repo) GetRelation(ctx context.Context, patientID, customerID string) (*patientdomain.Relation, error) {
	var rows []struct {
		ID            string `gorm:"column:id"`
		PatientID     string `gorm:"column:patient_id"`
		CustomerID    string `gorm:"column:customer_id"`
		RelationCode  string `gorm:"column:relation_code"`
		RelationLabel string `gorm:"column:relation_label"`
		Role          string `gorm:"column:role"`
		Status        string `gorm:"column:status"`
		IsDefault     bool   `gorm:"column:is_default"`
		InvitedBy     string `gorm:"column:invited_by"`
		JoinedAt      int64  `gorm:"column:joined_at"`
		LeftAt        int64  `gorm:"column:left_at"`
		CreatedAt     int64  `gorm:"column:created_at"`
		UpdatedAt     int64  `gorm:"column:updated_at"`
	}
	if err := r.DB.WithContext(ctx).Raw(`SELECT id, patient_id, customer_id, relation_code, relation_label, role, status,
		is_default, invited_by, joined_at, left_at, created_at, updated_at
		FROM patient_relations WHERE patient_id = ? AND customer_id = ? AND deleted_at = 0
		ORDER BY created_at DESC LIMIT 1`, patientID, customerID).Scan(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	v := rows[0]
	return &patientdomain.Relation{
		ID: v.ID, PatientID: v.PatientID, CustomerID: v.CustomerID, RelationCode: v.RelationCode,
		RelationLabel: v.RelationLabel, Role: v.Role, Status: v.Status, IsDefault: v.IsDefault,
		InvitedBy: v.InvitedBy, JoinedAt: v.JoinedAt, LeftAt: v.LeftAt, CreatedAt: v.CreatedAt, UpdatedAt: v.UpdatedAt,
	}, nil
}

func (r *Repo) ListActiveMembers(ctx context.Context, patientID string) ([]patientdomain.MemberRow, error) {
	var rows []struct {
		MemberID      string `gorm:"column:member_id"`
		Name          string `gorm:"column:name"`
		RelationCode  string `gorm:"column:relation_code"`
		RelationLabel string `gorm:"column:relation_label"`
		Role          string `gorm:"column:role"`
		JoinedAt      int64  `gorm:"column:joined_at"`
	}
	err := r.DB.WithContext(ctx).Raw(`SELECT pr.id AS member_id, COALESCE(c.name, '') AS name, pr.relation_code,
			pr.relation_label, pr.role, pr.joined_at
		FROM patient_relations pr
		LEFT JOIN customers c ON c.id = pr.customer_id AND c.deleted_at = 0
		WHERE pr.patient_id = ? AND pr.status = 'ACTIVE' AND pr.deleted_at = 0
		ORDER BY pr.joined_at ASC, pr.id ASC`, patientID).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]patientdomain.MemberRow, 0, len(rows))
	for _, v := range rows {
		out = append(out, patientdomain.MemberRow{
			MemberID: v.MemberID, Name: v.Name, RelationCode: v.RelationCode,
			RelationLabel: v.RelationLabel, Role: v.Role, JoinedAt: v.JoinedAt,
		})
	}
	return out, nil
}

func (r *Repo) CountActiveMembers(ctx context.Context, patientID string) (int, error) {
	var n int
	err := r.DB.WithContext(ctx).Raw(`SELECT COUNT(*) FROM patient_relations WHERE patient_id = ? AND status = 'ACTIVE' AND deleted_at = 0`, patientID).Scan(&n).Error
	return n, err
}

func (r *Repo) CreatePatientWithOwner(ctx context.Context, p *patientdomain.Patient, rel *patientdomain.Relation) error {
	return r.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtext(?))", "patient:create:"+p.CustomerID).Error; err != nil {
			return err
		}
		var cnt int
		if err := tx.Raw(`SELECT COUNT(*) FROM patients WHERE customer_id = ? AND deleted_at = 0`, p.CustomerID).Scan(&cnt).Error; err != nil {
			return err
		}
		if cnt >= patientdomain.MaxPatientsPerCustomer {
			return patientdomain.ErrPatientLimitReached
		}
		if err := tx.Exec(`INSERT INTO patients (id, customer_id, name, gender, birth_year, county_id, default_hospital_id, risk_level, care_note, created_at, updated_at, deleted_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0)`,
			p.ID, p.CustomerID, p.Name, p.Gender, p.BirthYear, p.CountyID, p.DefaultHospitalID, p.RiskLevel, p.CareNote, p.CreatedAt, p.UpdatedAt).Error; err != nil {
			return err
		}
		rel.IsDefault = cnt == 0
		p.IsDefault = rel.IsDefault
		return tx.Exec(`INSERT INTO patient_relations (id, patient_id, customer_id, relation_code, relation_label, role, status, is_default, invited_by, joined_at, left_at, created_at, updated_at, deleted_at)
			VALUES (?, ?, ?, ?, ?, 'OWNER', 'ACTIVE', ?, ?, ?, 0, ?, ?, 0)`,
			rel.ID, rel.PatientID, rel.CustomerID, rel.RelationCode, rel.RelationLabel, rel.IsDefault, rel.InvitedBy, rel.JoinedAt, rel.CreatedAt, rel.UpdatedAt).Error
	})
}

func (r *Repo) UpdatePatient(ctx context.Context, p *patientdomain.Patient) error {
	return r.DB.WithContext(ctx).Exec(`UPDATE patients SET name = ?, gender = ?, birth_year = ?, county_id = ?,
		default_hospital_id = ?, care_note = ?, updated_at = ? WHERE id = ? AND deleted_at = 0`,
		p.Name, p.Gender, p.BirthYear, p.CountyID, p.DefaultHospitalID, p.CareNote, p.UpdatedAt, p.ID).Error
}

func (r *Repo) UpdateRelation(ctx context.Context, rel *patientdomain.Relation) error {
	return r.DB.WithContext(ctx).Exec(`UPDATE patient_relations SET relation_code = ?, relation_label = ?, updated_at = ?
		WHERE id = ? AND deleted_at = 0`, rel.RelationCode, rel.RelationLabel, rel.UpdatedAt, rel.ID).Error
}

func (r *Repo) SetRelationDefault(ctx context.Context, patientID, customerID string, now int64) error {
	return r.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtext(?))", "patient:default:"+customerID).Error; err != nil {
			return err
		}
		if err := tx.Exec(`UPDATE patient_relations SET is_default = FALSE, updated_at = ?
			WHERE customer_id = ? AND is_default = TRUE AND deleted_at = 0`, now, customerID).Error; err != nil {
			return err
		}
		res := tx.Exec(`UPDATE patient_relations SET is_default = TRUE, updated_at = ?
			WHERE patient_id = ? AND customer_id = ? AND status = 'ACTIVE' AND deleted_at = 0`, now, patientID, customerID)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return sql.ErrNoRows
		}
		return nil
	})
}

func (r *Repo) HasActiveOrders(ctx context.Context, patientID string) (bool, error) {
	var n int
	err := r.DB.WithContext(ctx).Raw(`SELECT COUNT(*) FROM orders WHERE patient_id = ? AND deleted_at = 0 AND status IN `+patientdomain.ActiveOrderStatuses, patientID).Scan(&n).Error
	return n > 0, err
}

func (r *Repo) SoftDeletePatient(ctx context.Context, patientID string, now int64) error {
	return r.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(`UPDATE patients SET deleted_at = ?, updated_at = ? WHERE id = ? AND deleted_at = 0`, now, now, patientID).Error; err != nil {
			return err
		}
		if err := tx.Exec(`UPDATE patient_relations SET status = 'EXITED', left_at = ?, is_default = FALSE, deleted_at = ?, updated_at = ?
			WHERE patient_id = ? AND deleted_at = 0`, now, now, now, patientID).Error; err != nil {
			return err
		}
		return tx.Exec(`DELETE FROM patient_sensitive WHERE patient_id = ?`, patientID).Error
	})
}

func (r *Repo) GetSensitive(ctx context.Context, patientID string) ([]byte, int, bool, error) {
	var rows []struct {
		Enc        []byte `gorm:"column:sensitive_enc"`
		KeyVersion int    `gorm:"column:key_version"`
	}
	if err := r.DB.WithContext(ctx).Raw(`SELECT sensitive_enc, key_version FROM patient_sensitive WHERE patient_id = ? LIMIT 1`, patientID).Scan(&rows).Error; err != nil {
		return nil, 0, false, err
	}
	if len(rows) == 0 {
		return nil, 0, false, nil
	}
	return rows[0].Enc, rows[0].KeyVersion, true, nil
}

func (r *Repo) UpsertSensitive(ctx context.Context, patientID string, enc []byte, keyVersion int, updatedBy string, now int64) error {
	return r.DB.WithContext(ctx).Exec(`INSERT INTO patient_sensitive (patient_id, sensitive_enc, key_version, updated_by, updated_at)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (patient_id) DO UPDATE SET sensitive_enc = EXCLUDED.sensitive_enc,
			key_version = EXCLUDED.key_version, updated_by = EXCLUDED.updated_by, updated_at = EXCLUDED.updated_at`,
		patientID, enc, keyVersion, updatedBy, now).Error
}

func (r *Repo) CreateInvitation(ctx context.Context, patientID, inviterCustomerID, codeHash string, now, expiresAt int64) error {
	return r.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtext(?))", "patient:invite:"+patientID).Error; err != nil {
			return err
		}
		if err := tx.Exec(`UPDATE patient_invitations SET status = 'REVOKED', updated_at = ?
			WHERE patient_id = ? AND status = 'PENDING' AND deleted_at = 0`, now, patientID).Error; err != nil {
			return err
		}
		return tx.Exec(`INSERT INTO patient_invitations (id, patient_id, inviter_customer_id, code_hash, expires_at, status, accepted_by, accepted_at, created_at, updated_at, deleted_at)
			VALUES (?, ?, ?, ?, ?, 'PENDING', '', 0, ?, ?, 0)`, id.New(), patientID, inviterCustomerID, codeHash, expiresAt, now, now).Error
	})
}

func (r *Repo) FindInvitationByHash(ctx context.Context, codeHash string) (*patientdomain.Invitation, error) {
	var rows []struct {
		ID                string `gorm:"column:id"`
		PatientID         string `gorm:"column:patient_id"`
		InviterCustomerID string `gorm:"column:inviter_customer_id"`
		CodeHash          string `gorm:"column:code_hash"`
		ExpiresAt         int64  `gorm:"column:expires_at"`
		Status            string `gorm:"column:status"`
		AcceptedBy        string `gorm:"column:accepted_by"`
		AcceptedAt        int64  `gorm:"column:accepted_at"`
	}
	if err := r.DB.WithContext(ctx).Raw(`SELECT id, patient_id, inviter_customer_id, code_hash, expires_at, status, accepted_by, accepted_at
		FROM patient_invitations WHERE code_hash = ? AND deleted_at = 0 LIMIT 1`, codeHash).Scan(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	v := rows[0]
	return &patientdomain.Invitation{ID: v.ID, PatientID: v.PatientID, InviterCustomerID: v.InviterCustomerID,
		CodeHash: v.CodeHash, ExpiresAt: v.ExpiresAt, Status: v.Status, AcceptedBy: v.AcceptedBy, AcceptedAt: v.AcceptedAt}, nil
}

// AcceptInvitation turns a PENDING invitation into an ACTIVE MEMBER relation in one transaction:
// it locks the invitation row, enforces the member cap (48002), reuses an exited/removed relation
// row when present (unique (patient_id, customer_id)), and only then marks the invitation ACCEPTED.
func (r *Repo) AcceptInvitation(ctx context.Context, patientID, inviterCustomerID, invitationID, customerID, relationCode, relationLabel string, now int64) (*patientdomain.Relation, error) {
	var out *patientdomain.Relation
	err := r.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtext(?))", "patient:accept:"+patientID).Error; err != nil {
			return err
		}
		var inv []struct {
			Status    string `gorm:"column:status"`
			ExpiresAt int64  `gorm:"column:expires_at"`
		}
		if err := tx.Raw(`SELECT status, expires_at FROM patient_invitations WHERE id = ? AND deleted_at = 0 FOR UPDATE`, invitationID).Scan(&inv).Error; err != nil {
			return err
		}
		if len(inv) == 0 || inv[0].Status != "PENDING" || inv[0].ExpiresAt <= now {
			return patientdomain.ErrInvitationInvalid
		}
		var active int
		if err := tx.Raw(`SELECT COUNT(*) FROM patient_relations WHERE patient_id = ? AND status = 'ACTIVE' AND deleted_at = 0`, patientID).Scan(&active).Error; err != nil {
			return err
		}
		if active >= patientdomain.MaxActiveMembers {
			return patientdomain.ErrMemberLimitReached
		}
		var existing []struct {
			ID     string `gorm:"column:id"`
			Status string `gorm:"column:status"`
		}
		if err := tx.Raw(`SELECT id, status FROM patient_relations WHERE patient_id = ? AND customer_id = ? AND deleted_at = 0 LIMIT 1 FOR UPDATE`, patientID, customerID).Scan(&existing).Error; err != nil {
			return err
		}
		rel := &patientdomain.Relation{
			PatientID: patientID, CustomerID: customerID, RelationCode: relationCode, RelationLabel: relationLabel,
			Role: patientdomain.RoleMember, Status: patientdomain.StatusActive, InvitedBy: inviterCustomerID,
			JoinedAt: now, CreatedAt: now, UpdatedAt: now,
		}
		if len(existing) > 0 {
			if existing[0].Status == patientdomain.StatusActive {
				return patientdomain.ErrAlreadyMember
			}
			rel.ID = existing[0].ID
			if err := tx.Exec(`UPDATE patient_relations SET relation_code = ?, relation_label = ?, role = 'MEMBER',
				status = 'ACTIVE', is_default = FALSE, invited_by = ?, joined_at = ?, left_at = 0, updated_at = ?
				WHERE id = ? AND deleted_at = 0`, relationCode, relationLabel, inviterCustomerID, now, now, rel.ID).Error; err != nil {
				return err
			}
		} else {
			rel.ID = id.New()
			if err := tx.Exec(`INSERT INTO patient_relations (id, patient_id, customer_id, relation_code, relation_label, role, status, is_default, invited_by, joined_at, left_at, created_at, updated_at, deleted_at)
				VALUES (?, ?, ?, ?, ?, 'MEMBER', 'ACTIVE', FALSE, ?, ?, 0, ?, ?, 0)`,
				rel.ID, patientID, customerID, relationCode, relationLabel, inviterCustomerID, now, now, now).Error; err != nil {
				return err
			}
		}
		res := tx.Exec(`UPDATE patient_invitations SET status = 'ACCEPTED', accepted_by = ?, accepted_at = ?, updated_at = ?
			WHERE id = ? AND status = 'PENDING' AND deleted_at = 0`, customerID, now, now, invitationID)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return patientdomain.ErrInvitationInvalid
		}
		out = rel
		return nil
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, patientdomain.ErrInvitationInvalid
		}
		return nil, err
	}
	return out, nil
}

func (r *Repo) RemoveMember(ctx context.Context, patientID, memberID string, now int64) (int64, error) {
	res := r.DB.WithContext(ctx).Exec(`UPDATE patient_relations SET status = 'REMOVED', left_at = ?, is_default = FALSE, updated_at = ?
		WHERE id = ? AND patient_id = ? AND status = 'ACTIVE' AND deleted_at = 0`, now, now, memberID, patientID)
	return res.RowsAffected, res.Error
}

func (r *Repo) LeavePatient(ctx context.Context, patientID, customerID string, now int64) (int64, error) {
	res := r.DB.WithContext(ctx).Exec(`UPDATE patient_relations SET status = 'EXITED', left_at = ?, is_default = FALSE, updated_at = ?
		WHERE patient_id = ? AND customer_id = ? AND status = 'ACTIVE' AND deleted_at = 0`, now, now, patientID, customerID)
	return res.RowsAffected, res.Error
}

// compile-time guard: keep the time import used for callers passing millisecond timestamps.
var _ = time.Now
