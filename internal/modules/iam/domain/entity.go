package domain

type StaffStatus string

const (
	StaffActive    StaffStatus = "ACTIVE"
	StaffSuspended StaffStatus = "SUSPENDED"
	StaffDisabled  StaffStatus = "DISABLED"
)

type StaffUser struct {
	ID                 string
	Username           string
	Email              string
	PasswordHash       string
	Name               string
	PhoneEnc           string
	PhoneHash          string
	CountyID           string
	MFAEnabled         bool
	MFASecretEnc       string
	MFABoundAt         int64
	IsBuiltin          bool
	MustChangePassword bool
	FailedAttempts     int
	LockedUntil        int64
	PasswordChangedAt  int64
	LastLoginAt        int64
	Status             StaffStatus
	CreatedAt          int64
	UpdatedAt          int64
	DeletedAt          int64
}

type RefreshToken struct {
	ID           string
	SubjectType  string
	SubjectID    string
	TokenHash    string
	ExpiresAt    int64
	RevokedAt    int64
	ReplacedByID string
	IP           string
	UserAgent    string
	CreatedAt    int64
}

type LoginLog struct {
	ID          string
	SubjectType string
	SubjectID   string
	Channel     string
	IP          string
	UserAgent   string
	Success     bool
	CreatedAt   int64
}
