package infrastructure

import (
	"context"
	"errors"

	"gorm.io/gorm"

	"guard-care/internal/modules/iam/domain"
	"guard-care/internal/shared/kernel"
)

type CustomerUserModel struct {
	kernel.BaseModel
	Email          string `gorm:"column:email;size:128;not null;default:''"`
	PasswordHash   string `gorm:"column:password_hash;size:255;not null;default:''"`
	PhoneEnc       string `gorm:"column:phone_enc;type:text;not null;default:''"`
	PhoneHash      string `gorm:"column:phone_hash;type:char(64);not null;default:''"`
	WechatOpenID   string `gorm:"column:wechat_openid;size:128;not null;default:''"`
	WechatUnionID  string `gorm:"column:wechat_unionid;size:128;not null;default:''"`
	FailedAttempts int    `gorm:"column:failed_attempts;not null;default:0"`
	LockedUntil    int64  `gorm:"column:locked_until;not null;default:0"`
	LastLoginAt    int64  `gorm:"column:last_login_at;not null;default:0"`
	Status         string `gorm:"column:status;size:16;not null;default:ACTIVE"`
}

func (CustomerUserModel) TableName() string { return "users" }

type CustomerUserRepo struct{ DB *gorm.DB }

func NewCustomerUserRepo(db *gorm.DB) *CustomerUserRepo { return &CustomerUserRepo{DB: db} }

func toCustomerDomain(m *CustomerUserModel) *domain.CustomerUser {
	return &domain.CustomerUser{
		ID:             m.ID,
		Email:          m.Email,
		PasswordHash:   m.PasswordHash,
		PhoneEnc:       m.PhoneEnc,
		PhoneHash:      m.PhoneHash,
		FailedAttempts: m.FailedAttempts,
		LockedUntil:    m.LockedUntil,
		LastLoginAt:    m.LastLoginAt,
		Status:         domain.CustomerStatus(m.Status),
		CreatedAt:      m.CreatedAt,
		UpdatedAt:      m.UpdatedAt,
		DeletedAt:      m.DeletedAt,
	}
}

// Update persists only the auth state columns so wechat bindings on users are never wiped.
func (r *CustomerUserRepo) Update(ctx context.Context, u *domain.CustomerUser) error {
	return r.DB.WithContext(ctx).Model(&CustomerUserModel{}).
		Where("id = ? AND deleted_at = 0", u.ID).
		Updates(map[string]any{
			"email":           u.Email,
			"password_hash":   u.PasswordHash,
			"failed_attempts": u.FailedAttempts,
			"locked_until":    u.LockedUntil,
			"last_login_at":   u.LastLoginAt,
			"status":          string(u.Status),
			"updated_at":      u.UpdatedAt,
		}).Error
}

func (r *CustomerUserRepo) FindByID(ctx context.Context, id string) (*domain.CustomerUser, error) {
	var m CustomerUserModel
	if err := r.DB.WithContext(ctx).Where("id = ? AND deleted_at = 0", id).First(&m).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return toCustomerDomain(&m), nil
}

func (r *CustomerUserRepo) FindByEmail(ctx context.Context, email string) (*domain.CustomerUser, error) {
	if email == "" {
		return nil, nil
	}
	var m CustomerUserModel
	if err := r.DB.WithContext(ctx).Where("email = ? AND deleted_at = 0", email).First(&m).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return toCustomerDomain(&m), nil
}

func (r *CustomerUserRepo) FindByPhoneHash(ctx context.Context, phoneHash string) (*domain.CustomerUser, error) {
	if phoneHash == "" {
		return nil, nil
	}
	var m CustomerUserModel
	if err := r.DB.WithContext(ctx).Where("phone_hash = ? AND deleted_at = 0", phoneHash).First(&m).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return toCustomerDomain(&m), nil
}

// Create inserts a newly registered customer account (created by SMS verification login).
// UserBrief returns the customer's display name, decrypted phone and phone hash from users.
// Used by the patient-archive scene to send SMS codes to the account's bound phone.
func (r *CustomerUserRepo) UserBrief(ctx context.Context, userID string) (name, phone, phoneHash string, err error) {
	var rows []struct {
		Name      string `gorm:"column:name"`
		PhoneEnc  string `gorm:"column:phone_enc"`
		PhoneHash string `gorm:"column:phone_hash"`
	}
	err = r.DB.WithContext(ctx).Raw(`SELECT COALESCE(name, '') AS name, COALESCE(phone_enc, '') AS phone_enc,
		COALESCE(phone_hash, '') AS phone_hash FROM users WHERE id = ? AND deleted_at = 0 LIMIT 1`, userID).Scan(&rows).Error
	if err != nil || len(rows) == 0 {
		return "", "", "", err
	}
	return rows[0].Name, rows[0].PhoneEnc, rows[0].PhoneHash, nil
}

func (r *CustomerUserRepo) Create(ctx context.Context, u *domain.CustomerUser) error {
	status := string(u.Status)
	if status == "" {
		status = string(domain.CustomerActive)
	}
	m := &CustomerUserModel{
		BaseModel: kernel.BaseModel{
			ID: u.ID, CreatedAt: u.CreatedAt, UpdatedAt: u.UpdatedAt, DeletedAt: u.DeletedAt,
		},
		Email: u.Email, PasswordHash: u.PasswordHash, PhoneEnc: u.PhoneEnc, PhoneHash: u.PhoneHash,
		FailedAttempts: u.FailedAttempts, LockedUntil: u.LockedUntil, LastLoginAt: u.LastLoginAt,
		Status: status,
	}
	return r.DB.WithContext(ctx).Create(m).Error
}

type customerProfileRow struct {
	UserID     string `gorm:"column:user_id"`
	Name       string `gorm:"column:name"`
	Email      string `gorm:"column:email"`
	PhoneEnc   string `gorm:"column:phone_enc"`
	CountyID   string `gorm:"column:county_id"`
	CountyName string `gorm:"column:county_name"`
}

// FindProfile reads the linked customer/county display fields for /app/me.
func (r *CustomerUserRepo) FindProfile(ctx context.Context, userID string) (*domain.CustomerProfile, error) {
	var row customerProfileRow
	err := r.DB.WithContext(ctx).Raw(`
		SELECT u.id AS user_id, COALESCE(c.name, '') AS name, u.email AS email, u.phone_enc AS phone_enc,
		       COALESCE(c.county_id, '') AS county_id, COALESCE(ct.name, '') AS county_name
		FROM users u
		LEFT JOIN customers c ON c.user_id = u.id AND c.deleted_at = 0
		LEFT JOIN counties ct ON ct.id = c.county_id AND ct.deleted_at = 0
		WHERE u.id = ? AND u.deleted_at = 0
		ORDER BY c.created_at ASC
		LIMIT 1`, userID).Scan(&row).Error
	if err != nil {
		return nil, err
	}
	if row.UserID == "" {
		return nil, nil
	}
	return &domain.CustomerProfile{
		UserID: row.UserID, Name: row.Name, Email: row.Email, PhoneEnc: row.PhoneEnc,
		CountyID: row.CountyID, CountyName: row.CountyName,
	}, nil
}
