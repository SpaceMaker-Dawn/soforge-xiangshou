package infrastructure

import (
	"context"
	"errors"

	"gorm.io/gorm"

	"guard-care/internal/modules/iam/domain"
	"guard-care/internal/shared/kernel"
	"guard-care/internal/shared/kernel/clock"
	"guard-care/internal/shared/kernel/id"
)

type StaffRepo struct{ DB *gorm.DB }

func NewStaffRepo(db *gorm.DB) *StaffRepo { return &StaffRepo{DB: db} }

func toStaffDomain(m *StaffUserModel) *domain.StaffUser {
	u := &domain.StaffUser{
		ID:                 m.ID,
		Username:           m.Username,
		Email:              m.Email,
		PasswordHash:       m.PasswordHash,
		Name:               m.Name,
		PhoneEnc:           m.PhoneEnc,
		PhoneHash:          m.PhoneHash,
		MFAEnabled:         m.MFAEnabled,
		MFASecretEnc:       m.MFASecretEnc,
		MFABoundAt:         m.MFABoundAt,
		IsBuiltin:          m.IsBuiltin,
		MustChangePassword: m.MustChangePassword,
		FailedAttempts:     m.FailedAttempts,
		LockedUntil:        m.LockedUntil,
		PasswordChangedAt:  m.PasswordChangedAt,
		LastLoginAt:        m.LastLoginAt,
		Status:             domain.StaffStatus(m.Status),
		CreatedAt:          m.CreatedAt,
		UpdatedAt:          m.UpdatedAt,
		DeletedAt:          m.DeletedAt,
	}
	if m.CountyID != nil {
		u.CountyID = *m.CountyID
	}
	return u
}

func toStaffModel(u *domain.StaffUser) *StaffUserModel {
	m := &StaffUserModel{
		BaseModel:          kernel.BaseModel{ID: u.ID, CreatedAt: u.CreatedAt, UpdatedAt: u.UpdatedAt, DeletedAt: u.DeletedAt},
		Username:           u.Username,
		Email:              u.Email,
		PasswordHash:       u.PasswordHash,
		Name:               u.Name,
		PhoneEnc:           u.PhoneEnc,
		PhoneHash:          u.PhoneHash,
		MFAEnabled:         u.MFAEnabled,
		MFASecretEnc:       u.MFASecretEnc,
		MFABoundAt:         u.MFABoundAt,
		IsBuiltin:          u.IsBuiltin,
		MustChangePassword: u.MustChangePassword,
		FailedAttempts:     u.FailedAttempts,
		LockedUntil:        u.LockedUntil,
		PasswordChangedAt:  u.PasswordChangedAt,
		LastLoginAt:        u.LastLoginAt,
		Status:             string(u.Status),
	}
	if u.CountyID != "" {
		c := u.CountyID
		m.CountyID = &c
	}
	return m
}

func (r *StaffRepo) FindByID(ctx context.Context, id string) (*domain.StaffUser, error) {
	var m StaffUserModel
	if err := r.DB.WithContext(ctx).Where("id = ? AND deleted_at = 0", id).First(&m).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return toStaffDomain(&m), nil
}

func (r *StaffRepo) FindByUsername(ctx context.Context, username string) (*domain.StaffUser, error) {
	var m StaffUserModel
	if err := r.DB.WithContext(ctx).Where("username = ? AND deleted_at = 0", username).First(&m).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return toStaffDomain(&m), nil
}

func (r *StaffRepo) FindByEmail(ctx context.Context, email string) (*domain.StaffUser, error) {
	if email == "" {
		return nil, nil
	}
	var m StaffUserModel
	if err := r.DB.WithContext(ctx).Where("email = ? AND deleted_at = 0", email).First(&m).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return toStaffDomain(&m), nil
}

func (r *StaffRepo) FindByPhoneHash(ctx context.Context, phoneHash string) (*domain.StaffUser, error) {
	if phoneHash == "" {
		return nil, nil
	}
	var m StaffUserModel
	if err := r.DB.WithContext(ctx).Where("phone_hash = ? AND deleted_at = 0", phoneHash).First(&m).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return toStaffDomain(&m), nil
}

func (r *StaffRepo) FindBuiltin(ctx context.Context) (*domain.StaffUser, error) {
	var m StaffUserModel
	if err := r.DB.WithContext(ctx).Where("is_builtin = TRUE AND deleted_at = 0").Order("created_at ASC").First(&m).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return toStaffDomain(&m), nil
}

func (r *StaffRepo) Create(ctx context.Context, u *domain.StaffUser) error {
	m := toStaffModel(u)
	m.DeletedAt = 0
	if err := r.DB.WithContext(ctx).Create(m).Error; err != nil {
		return err
	}
	u.ID, u.CreatedAt, u.UpdatedAt = m.ID, m.CreatedAt, m.UpdatedAt
	return nil
}

func (r *StaffRepo) Update(ctx context.Context, u *domain.StaffUser) error {
	m := toStaffModel(u)
	if err := r.DB.WithContext(ctx).Save(m).Error; err != nil {
		return err
	}
	u.UpdatedAt = m.UpdatedAt
	return nil
}

// SetStatus updates a live staff row's status in place; rows already soft-deleted never match.
func (r *StaffRepo) SetStatus(ctx context.Context, id string, status domain.StaffStatus, nowMs int64) (bool, error) {
	res := r.DB.WithContext(ctx).Exec(
		"UPDATE staff_users SET status = ?, updated_at = ? WHERE id = ? AND deleted_at = 0",
		string(status), nowMs, id)
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected == 1, nil
}

func (r *StaffRepo) SoftDelete(ctx context.Context, id string, nowMs int64) error {
	return r.DB.WithContext(ctx).Model(&StaffUserModel{}).
		Where("id = ? AND deleted_at = 0", id).
		Updates(map[string]interface{}{"deleted_at": nowMs, "updated_at": nowMs}).Error
}

func (r *StaffRepo) List(ctx context.Context, cursor string, limit int) ([]*domain.StaffUser, string, bool, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	q := r.DB.WithContext(ctx).Where("deleted_at = 0")
	if cursor != "" {
		var cur StaffUserModel
		if err := r.DB.WithContext(ctx).Where("id = ?", cursor).First(&cur).Error; err == nil {
			q = q.Where("(created_at < ?) OR (created_at = ? AND id < ?)", cur.CreatedAt, cur.CreatedAt, cur.ID)
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, "", false, err
		}
	}
	var rows []StaffUserModel
	if err := q.Order("created_at DESC, id DESC").Limit(limit + 1).Find(&rows).Error; err != nil {
		return nil, "", false, err
	}
	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}
	items := make([]*domain.StaffUser, 0, len(rows))
	for i := range rows {
		items = append(items, toStaffDomain(&rows[i]))
	}
	nextCursor := ""
	if len(items) > 0 {
		nextCursor = items[len(items)-1].ID
	}
	if !hasMore {
		nextCursor = ""
	}
	return items, nextCursor, hasMore, nil
}

func (r *StaffRepo) Count(ctx context.Context) (int64, int64, error) {
	var total, active int64
	if err := r.DB.WithContext(ctx).Model(&StaffUserModel{}).Where("deleted_at = 0").Count(&total).Error; err != nil {
		return 0, 0, err
	}
	if err := r.DB.WithContext(ctx).Model(&StaffUserModel{}).Where("deleted_at = 0 AND status = ?", string(domain.StaffActive)).Count(&active).Error; err != nil {
		return 0, 0, err
	}
	return total, active, nil
}

type RefreshTokenRepo struct{ DB *gorm.DB }

func NewRefreshTokenRepo(db *gorm.DB) *RefreshTokenRepo { return &RefreshTokenRepo{DB: db} }

func (r *RefreshTokenRepo) Create(ctx context.Context, t *domain.RefreshToken) error {
	if t.ID == "" {
		t.ID = id.New()
	}
	if t.CreatedAt == 0 {
		t.CreatedAt = clock.NowMillis()
	}
	m := &RefreshTokenModel{
		ID: t.ID, SubjectType: t.SubjectType, SubjectID: t.SubjectID, TokenHash: t.TokenHash,
		ExpiresAt: t.ExpiresAt, RevokedAt: t.RevokedAt, ReplacedByID: t.ReplacedByID,
		IP: t.IP, UserAgent: t.UserAgent, CreatedAt: t.CreatedAt,
	}
	if err := r.DB.WithContext(ctx).Create(m).Error; err != nil {
		return err
	}
	return nil
}

func (r *RefreshTokenRepo) FindByHash(ctx context.Context, hash string) (*domain.RefreshToken, error) {
	var m RefreshTokenModel
	if err := r.DB.WithContext(ctx).Where("token_hash = ?", hash).First(&m).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &domain.RefreshToken{
		ID: m.ID, SubjectType: m.SubjectType, SubjectID: m.SubjectID, TokenHash: m.TokenHash,
		ExpiresAt: m.ExpiresAt, RevokedAt: m.RevokedAt, ReplacedByID: m.ReplacedByID,
		IP: m.IP, UserAgent: m.UserAgent, CreatedAt: m.CreatedAt,
	}, nil
}

func (r *RefreshTokenRepo) Revoke(ctx context.Context, id string, revokedAt int64, replacedByID string) error {
	updates := map[string]interface{}{"revoked_at": revokedAt}
	if replacedByID != "" {
		updates["replaced_by_id"] = replacedByID
	}
	return r.DB.WithContext(ctx).Model(&RefreshTokenModel{}).
		Where("id = ? AND revoked_at = 0", id).Updates(updates).Error
}

// MarkRotated atomically revokes an active token and returns false if another request already rotated/revoked it.
func (r *RefreshTokenRepo) MarkRotated(ctx context.Context, id string, rotatedAt int64, replacedByID string) (bool, error) {
	res := r.DB.WithContext(ctx).Model(&RefreshTokenModel{}).
		Where("id = ? AND revoked_at = 0", id).
		Updates(map[string]interface{}{"revoked_at": rotatedAt, "replaced_by_id": replacedByID})
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected == 1, nil
}

func (r *RefreshTokenRepo) RevokeAllForSubject(ctx context.Context, subjectType, subjectID string, nowMs int64) error {
	return r.DB.WithContext(ctx).Model(&RefreshTokenModel{}).
		Where("subject_type = ? AND subject_id = ? AND revoked_at = 0", subjectType, subjectID).
		Update("revoked_at", nowMs).Error
}

type LoginLogRepo struct{ DB *gorm.DB }

func NewLoginLogRepo(db *gorm.DB) *LoginLogRepo { return &LoginLogRepo{DB: db} }

func (r *LoginLogRepo) Append(ctx context.Context, l *domain.LoginLog) error {
	if l.ID == "" {
		l.ID = id.New()
	}
	if l.CreatedAt == 0 {
		l.CreatedAt = clock.NowMillis()
	}
	m := &LoginLogModel{
		ID: l.ID, SubjectType: l.SubjectType, SubjectID: l.SubjectID, Channel: l.Channel,
		IP: l.IP, UserAgent: l.UserAgent, Success: l.Success, CreatedAt: l.CreatedAt,
	}
	return r.DB.WithContext(ctx).Create(m).Error
}

type SystemActorRepo struct{ DB *gorm.DB }

func NewSystemActorRepo(db *gorm.DB) *SystemActorRepo { return &SystemActorRepo{DB: db} }

// UpsertIfMissing inserts a system actor only when its code does not exist yet (idempotent seed).
func (r *SystemActorRepo) UpsertIfMissing(ctx context.Context, code, name, description string, nowMs int64) error {
	var existing SystemActorModel
	err := r.DB.WithContext(ctx).Where("code = ?", code).First(&existing).Error
	if err == nil {
		return nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	m := &SystemActorModel{
		Code: code, Name: name, Description: description, Status: "ACTIVE",
		CreatedAt: nowMs, UpdatedAt: nowMs,
	}
	return r.DB.WithContext(ctx).Create(m).Error
}

func (r *SystemActorRepo) Count(ctx context.Context) (int64, error) {
	var n int64
	err := r.DB.WithContext(ctx).Model(&SystemActorModel{}).Count(&n).Error
	return n, err
}
