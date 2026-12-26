package infrastructure

import "guard-care/internal/shared/kernel"

type StaffUserModel struct {
	kernel.BaseModel
	Username           string  `gorm:"column:username;size:64;not null"`
	Email              string  `gorm:"column:email;size:128;not null;default:''"`
	PasswordHash       string  `gorm:"column:password_hash;size:255;not null"`
	Name               string  `gorm:"column:name;size:64;not null"`
	PhoneEnc           string  `gorm:"column:phone_enc;type:text;not null;default:''"`
	PhoneHash          string  `gorm:"column:phone_hash;type:char(64);not null;default:''"`
	CountyID           *string `gorm:"column:county_id;type:char(26)"`
	MFAEnabled         bool    `gorm:"column:mfa_enabled;not null;default:false"`
	MFASecretEnc       string  `gorm:"column:mfa_secret_enc;type:text;not null;default:''"`
	MFABoundAt         int64   `gorm:"column:mfa_bound_at;not null;default:0"`
	IsBuiltin          bool    `gorm:"column:is_builtin;not null;default:false"`
	MustChangePassword bool    `gorm:"column:must_change_password;not null;default:false"`
	FailedAttempts     int     `gorm:"column:failed_attempts;not null;default:0"`
	LockedUntil        int64   `gorm:"column:locked_until;not null;default:0"`
	PasswordChangedAt  int64   `gorm:"column:password_changed_at;not null;default:0"`
	LastLoginAt        int64   `gorm:"column:last_login_at;not null;default:0"`
	Status             string  `gorm:"column:status;size:16;not null;default:ACTIVE"`
}

func (StaffUserModel) TableName() string { return "staff_users" }

type RefreshTokenModel struct {
	ID           string `gorm:"column:id;type:char(26);primaryKey"`
	SubjectType  string `gorm:"column:subject_type;size:16;not null"`
	SubjectID    string `gorm:"column:subject_id;type:char(26);not null"`
	TokenHash    string `gorm:"column:token_hash;type:char(64);not null"`
	ExpiresAt    int64  `gorm:"column:expires_at;not null"`
	RevokedAt    int64  `gorm:"column:revoked_at;not null;default:0"`
	ReplacedByID string `gorm:"column:replaced_by_id;type:char(26);not null;default:''"`
	IP           string `gorm:"column:ip;size:64;not null;default:''"`
	UserAgent    string `gorm:"column:user_agent;size:255;not null;default:''"`
	CreatedAt    int64  `gorm:"column:created_at;not null"`
}

func (RefreshTokenModel) TableName() string { return "refresh_tokens" }

type LoginLogModel struct {
	ID          string `gorm:"column:id;type:char(26);primaryKey"`
	SubjectType string `gorm:"column:subject_type;size:16;not null"`
	SubjectID   string `gorm:"column:subject_id;type:char(26);not null"`
	Channel     string `gorm:"column:channel;size:16;not null"`
	IP          string `gorm:"column:ip;size:64;not null;default:''"`
	UserAgent   string `gorm:"column:user_agent;size:255;not null;default:''"`
	Success     bool   `gorm:"column:success;not null;default:false"`
	CreatedAt   int64  `gorm:"column:created_at;not null"`
}

func (LoginLogModel) TableName() string { return "login_logs" }

type SystemActorModel struct {
	Code        string `gorm:"column:code;size:32;primaryKey"`
	Name        string `gorm:"column:name;size:64;not null"`
	Description string `gorm:"column:description;size:255;not null;default:''"`
	Status      string `gorm:"column:status;size:16;not null;default:ACTIVE"`
	CreatedAt   int64  `gorm:"column:created_at;not null"`
	UpdatedAt   int64  `gorm:"column:updated_at;not null"`
}

func (SystemActorModel) TableName() string { return "system_actors" }
