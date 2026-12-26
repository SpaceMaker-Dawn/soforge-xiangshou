package application

type CustomerEmailLoginInput struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// CustomerTokenResult is the /app auth session payload (matches Android AuthSession).
type CustomerTokenResult struct {
	AccessToken      string `json:"accessToken"`
	RefreshToken     string `json:"refreshToken"`
	AccessExpiresAt  int64  `json:"accessExpiresAt"`
	RefreshExpiresAt int64  `json:"refreshExpiresAt"`
}

// CustomerProfileDTO is the /app/me payload (matches Android CustomerProfile).
type CustomerProfileDTO struct {
	ID                  string `json:"id"`
	Name                string `json:"name"`
	PhoneMasked         string `json:"phoneMasked"`
	EmailMasked         string `json:"emailMasked"`
	RelationLabel       string `json:"relationLabel"`
	CityLine            string `json:"cityLine"`
	CountyID            string `json:"countyId"`
	CountyName          string `json:"countyName"`
	DefaultHospitalName string `json:"defaultHospitalName"`
	AvatarText          string `json:"avatarText"`
}
