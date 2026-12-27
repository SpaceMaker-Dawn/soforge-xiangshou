package application

// Caregiver auth DTOs (接单端 /api/v1/caregiver/auth/*). Field names mirror the Android
// caregiver client models in packages/android/data/.../model/Models.kt.

type CaregiverSendSmsInput struct {
	Phone string `json:"phone"`
}

type CaregiverSmsVerifyInput struct {
	Phone string `json:"phone"`
	Code  string `json:"code"`
}

type CaregiverPasswordLoginInput struct {
	Phone    string `json:"phone"`
	Password string `json:"password"`
}

type CaregiverActivateInput struct {
	Phone    string `json:"phone"`
	Code     string `json:"code"`
	Password string `json:"password"`
}

type CaregiverResetInput struct {
	Phone    string `json:"phone"`
	Code     string `json:"code"`
	Password string `json:"password"`
}

// CaregiverSmsCodeResult is the POST /caregiver/auth/sms/send payload (matches Android SmsCodeResult).
type CaregiverSmsCodeResult struct {
	Sent              bool   `json:"sent"`
	DevCode           string `json:"devCode,omitempty"`
	RetryAfterSeconds int    `json:"retryAfterSeconds"`
}

// CaregiverTokenResult is the caregiver auth session payload (matches Android AuthSession).
type CaregiverTokenResult struct {
	AccessToken      string `json:"accessToken"`
	RefreshToken     string `json:"refreshToken"`
	AccessExpiresAt  int64  `json:"accessExpiresAt"`
	RefreshExpiresAt int64  `json:"refreshExpiresAt"`
}
