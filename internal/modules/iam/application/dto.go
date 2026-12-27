package application

type LoginInput struct {
	Username    string `json:"username"`
	Password    string `json:"password"`
	CaptchaID   string `json:"captchaId"`
	CaptchaCode string `json:"captchaCode"`
}

type CaptchaResult struct {
	CaptchaID    string `json:"captchaId"`
	ImageDataURL string `json:"imageDataUrl"`
	ExpiresAt    int64  `json:"expiresAt"`
}

type LoginResult struct {
	MFARequired     bool   `json:"mfaRequired"`
	MFABindRequired bool   `json:"mfaBindRequired"`
	MFAToken        string `json:"mfaToken"`
	ExpiresAt       int64  `json:"expiresAt"`
	MFASecret       string `json:"mfaSecret,omitempty"`
	OtpauthURI      string `json:"otpauthUri,omitempty"`
}

type MFAVerifyInput struct {
	MFAToken string `json:"mfaToken"`
	Code     string `json:"code"`
}

type UserDTO struct {
	ID                 string `json:"id"`
	Username           string `json:"username"`
	Email              string `json:"email"`
	Name               string `json:"name"`
	ActorType          string `json:"actorType"`
	RoleCode           string `json:"roleCode"`
	RoleName           string `json:"roleName"`
	CountyID           string `json:"countyId"`
	MFAEnabled         bool   `json:"mfaEnabled"`
	MustChangePassword bool   `json:"mustChangePassword"`
	PhoneMasked        string `json:"phoneMasked,omitempty"`
}

type TokenResult struct {
	AccessToken        string  `json:"accessToken"`
	RefreshToken       string  `json:"refreshToken"`
	AccessExpiresAt    int64   `json:"accessExpiresAt"`
	RefreshExpiresAt   int64   `json:"refreshExpiresAt"`
	MustChangePassword bool    `json:"mustChangePassword"`
	User               UserDTO `json:"user"`
}

type RefreshInput struct {
	RefreshToken string `json:"refreshToken"`
}

type LogoutInput struct {
	RefreshToken string `json:"refreshToken"`
}

type ChangePasswordInput struct {
	OldPassword string `json:"oldPassword"`
	NewPassword string `json:"newPassword"`
}

type ForgotSendInput struct {
	Username string `json:"username"`
}

type ForgotSendResult struct {
	MaskedPhone string `json:"maskedPhone"`
	Sent        bool   `json:"sent"`
	DevCode     string `json:"devCode,omitempty"`
}

type ForgotVerifyInput struct {
	Username string `json:"username"`
	Code     string `json:"code"`
}

type ForgotVerifyResult struct {
	ResetToken string `json:"resetToken"`
	ExpiresAt  int64  `json:"expiresAt"`
}

type ForgotResetInput struct {
	ResetToken  string `json:"resetToken"`
	NewPassword string `json:"newPassword"`
}

type StaffItem struct {
	ID                 string `json:"id"`
	Username           string `json:"username"`
	Email              string `json:"email"`
	Name               string `json:"name"`
	RoleCode           string `json:"roleCode"`
	RoleName           string `json:"roleName"`
	CountyID           string `json:"countyId"`
	MFAEnabled         bool   `json:"mfaEnabled"`
	MFABoundAt         int64  `json:"mfaBoundAt"`
	LastLoginAt        int64  `json:"lastLoginAt"`
	Status             string `json:"status"`
	IsBuiltin          bool   `json:"isBuiltin"`
	MustChangePassword bool   `json:"mustChangePassword"`
	CreatedAt          int64  `json:"createdAt"`
}

type ListStaffResult struct {
	Items      []StaffItem `json:"items"`
	NextCursor string      `json:"nextCursor"`
	HasMore    bool        `json:"hasMore"`
}

type CreateStaffInput struct {
	Username        string `json:"username"`
	Email           string `json:"email"`
	Name            string `json:"name"`
	Phone           string `json:"phone"`
	RoleCode        string `json:"roleCode"`
	CountyID        string `json:"countyId"`
	InitialPassword string `json:"initialPassword"`
}

type ChangeRoleInput struct {
	RoleCode string `json:"roleCode"`
	Reason   string `json:"reason"`
}

// ChangeStatusInput is PATCH /api/v1/admin/staff-users/:id/status (PRE-10).
type ChangeStatusInput struct {
	Status string `json:"status"`
	Reason string `json:"reason"`
}
