package infrastructure

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"

	"guard-care/internal/modules/iam/domain"
	"guard-care/internal/shared/kernel/actor"
	"guard-care/internal/shared/kernel/clock"
	"guard-care/internal/shared/kernel/id"
	httptransport "guard-care/internal/shared/transport/http"
)

const (
	audAdmin      = "admin"
	audAdminMFA   = "admin-mfa"
	audAdminReset = "admin-reset"
	audApp        = "app"
	audCaregiver  = "caregiver"
)

// Security implements PasswordHasher, Cipher and TokenService.
type Security struct {
	JWTSecret  string
	Issuer     string
	AccessTTL  time.Duration
	RefreshTTL time.Duration
	encKey     []byte
	hmacKey    []byte
}

func NewSecurity(jwtSecret, mfaEncKey, issuer string, accessTTL, refreshTTL time.Duration) *Security {
	derive := func(domain string) []byte {
		h := sha256.Sum256([]byte(domain + jwtSecret))
		return h[:]
	}
	enc := derive("guard-care:mfa-enc:")
	if mfaEncKey != "" {
		h := sha256.Sum256([]byte(mfaEncKey))
		enc = h[:]
	}
	return &Security{
		JWTSecret:  jwtSecret,
		Issuer:     issuer,
		AccessTTL:  accessTTL,
		RefreshTTL: refreshTTL,
		encKey:     enc,
		hmacKey:    derive("guard-care:phone-hash:"),
	}
}

// PatientCipher encrypts patient_sensitive packs. The key domain is independent from JWT / MFA /
// payment keys: GC_PATIENT_ENC_KEY when set, otherwise a public dev placeholder (never production).
type PatientCipher struct {
	key []byte
}

func NewPatientCipher(patientKey string) *PatientCipher {
	src := patientKey
	if src == "" {
		src = DevPatientEncDomain
	}
	sum := sha256.Sum256([]byte("guard-care:patient-enc:" + src))
	return &PatientCipher{key: sum[:]}
}

// DevPatientEncDomain is a public constant, not a secret: dev-only fallback when GC_PATIENT_ENC_KEY is unset.
const DevPatientEncDomain = "guard-care-dev-patient-enc-key-domain"

func (c *PatientCipher) Encrypt(plain string) (string, error) {
	block, err := aes.NewCipher(c.key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	sealed := gcm.Seal(nonce, nonce, []byte(plain), nil)
	return base64.StdEncoding.EncodeToString(sealed), nil
}

func (c *PatientCipher) Decrypt(enc string) (string, error) {
	if enc == "" {
		return "", nil
	}
	raw, err := base64.StdEncoding.DecodeString(enc)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(c.key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(raw) < gcm.NonceSize() {
		return "", errors.New("ciphertext too short")
	}
	plain, err := gcm.Open(nil, raw[:gcm.NonceSize()], raw[gcm.NonceSize():], nil)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

func (s *Security) Hash(password string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(b), err
}

func (s *Security) Compare(hash, password string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

func (s *Security) Encrypt(plain string) (string, error) {
	block, err := aes.NewCipher(s.encKey)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	sealed := gcm.Seal(nonce, nonce, []byte(plain), nil)
	return base64.StdEncoding.EncodeToString(sealed), nil
}

func (s *Security) Decrypt(enc string) (string, error) {
	if enc == "" {
		return "", nil
	}
	raw, err := base64.StdEncoding.DecodeString(enc)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(s.encKey)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(raw) < gcm.NonceSize() {
		return "", errors.New("ciphertext too short")
	}
	nonce, ct := raw[:gcm.NonceSize()], raw[gcm.NonceSize():]
	plain, err := gcm.Open(nil, nonce, ct, nil)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

func (s *Security) PhoneHash(phone string) string {
	phone = strings.TrimSpace(phone)
	if phone == "" {
		return ""
	}
	mac := hmac.New(sha256.New, s.hmacKey)
	mac.Write([]byte(phone))
	return hex.EncodeToString(mac.Sum(nil))
}

func (s *Security) MaskPhone(phone string) string {
	phone = strings.TrimSpace(phone)
	if len(phone) < 7 {
		return "****"
	}
	return phone[:3] + "****" + phone[len(phone)-4:]
}

type Claims struct {
	jwt.RegisteredClaims
	ActorType          string `json:"actorType,omitempty"`
	Name               string `json:"name,omitempty"`
	RoleCode           string `json:"roleCode,omitempty"`
	CountyID           string `json:"countyId,omitempty"`
	MustChangePassword bool   `json:"mustChangePassword,omitempty"`
}

func (s *Security) sign(claims *Claims) (string, error) {
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(s.JWTSecret))
}

func (s *Security) parse(raw, expectedAud string) (*Claims, error) {
	claims := &Claims{}
	keyFunc := func(t *jwt.Token) (interface{}, error) {
		if t.Method.Alg() != jwt.SigningMethodHS256.Alg() {
			return nil, fmt.Errorf("unexpected signing method: %s", t.Method.Alg())
		}
		return []byte(s.JWTSecret), nil
	}
	token, err := jwt.ParseWithClaims(raw, claims, keyFunc,
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithAudience(expectedAud),
		jwt.WithIssuer(s.Issuer),
	)
	if err != nil {
		return nil, err
	}
	if !token.Valid || claims.Subject == "" {
		return nil, errors.New("invalid token")
	}
	return claims, nil
}

func (s *Security) IssueMFAChallenge(staffID string) (string, string, int64, error) {
	nowMs := clock.NowMillis()
	exp := nowMs + (5 * time.Minute).Milliseconds()
	now := time.UnixMilli(nowMs)
	jti := id.New()
	tok, err := s.sign(&Claims{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    s.Issuer,
			Subject:   staffID,
			Audience:  jwt.ClaimStrings{audAdminMFA},
			ExpiresAt: jwt.NewNumericDate(time.UnixMilli(exp)),
			IssuedAt:  jwt.NewNumericDate(now),
			ID:        jti,
		},
		ActorType: string(actor.TypeStaff),
	})
	return tok, jti, exp, err
}

func (s *Security) ParseMFAChallenge(raw string) (string, string, error) {
	claims, err := s.parse(raw, audAdminMFA)
	if err != nil {
		return "", "", err
	}
	if claims.ID == "" {
		return "", "", errors.New("missing token id")
	}
	return claims.Subject, claims.ID, nil
}

func (s *Security) IssueResetToken(staffID string) (string, string, int64, error) {
	nowMs := clock.NowMillis()
	exp := nowMs + (10 * time.Minute).Milliseconds()
	now := time.UnixMilli(nowMs)
	jti := id.New()
	tok, err := s.sign(&Claims{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    s.Issuer,
			Subject:   staffID,
			Audience:  jwt.ClaimStrings{audAdminReset},
			ExpiresAt: jwt.NewNumericDate(time.UnixMilli(exp)),
			IssuedAt:  jwt.NewNumericDate(now),
			ID:        jti,
		},
		ActorType: string(actor.TypeStaff),
	})
	return tok, jti, exp, err
}

func (s *Security) ParseResetToken(raw string) (string, string, error) {
	claims, err := s.parse(raw, audAdminReset)
	if err != nil {
		return "", "", err
	}
	if claims.ID == "" {
		return "", "", errors.New("missing token id")
	}
	return claims.Subject, claims.ID, nil
}

func (s *Security) IssueAccess(userID, actorType, name, roleCode, countyID string, mustChange bool) (string, int64, error) {
	nowMs := clock.NowMillis()
	exp := nowMs + s.AccessTTL.Milliseconds()
	now := time.UnixMilli(nowMs)
	tok, err := s.sign(&Claims{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    s.Issuer,
			Subject:   userID,
			Audience:  jwt.ClaimStrings{audAdmin},
			ExpiresAt: jwt.NewNumericDate(time.UnixMilli(exp)),
			IssuedAt:  jwt.NewNumericDate(now),
			ID:        id.New(),
		},
		ActorType:          actorType,
		Name:               name,
		RoleCode:           roleCode,
		CountyID:           countyID,
		MustChangePassword: mustChange,
	})
	return tok, exp, err
}

// IssueCustomerAccess signs an access token for the /app channel (aud=app, actorType=CUSTOMER, role:customer).
func (s *Security) IssueCustomerAccess(userID, name string) (string, int64, error) {
	nowMs := clock.NowMillis()
	exp := nowMs + s.AccessTTL.Milliseconds()
	now := time.UnixMilli(nowMs)
	tok, err := s.sign(&Claims{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    s.Issuer,
			Subject:   userID,
			Audience:  jwt.ClaimStrings{audApp},
			ExpiresAt: jwt.NewNumericDate(time.UnixMilli(exp)),
			IssuedAt:  jwt.NewNumericDate(now),
			ID:        id.New(),
		},
		ActorType: string(actor.TypeCustomer),
		Name:      name,
		RoleCode:  domain.RoleCustomer,
	})
	return tok, exp, err
}

// IssueCaregiverAccess signs an access token for the /caregiver channel
// (aud=caregiver, actorType=CAREGIVER, role:caregiver). The subject is a caregiver_accounts row.
func (s *Security) IssueCaregiverAccess(userID, name string) (string, int64, error) {
	nowMs := clock.NowMillis()
	exp := nowMs + s.AccessTTL.Milliseconds()
	now := time.UnixMilli(nowMs)
	tok, err := s.sign(&Claims{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    s.Issuer,
			Subject:   userID,
			Audience:  jwt.ClaimStrings{audCaregiver},
			ExpiresAt: jwt.NewNumericDate(time.UnixMilli(exp)),
			IssuedAt:  jwt.NewNumericDate(now),
			ID:        id.New(),
		},
		ActorType: string(actor.TypeCaregiver),
		Name:      name,
		RoleCode:  domain.RoleCaregiver,
	})
	return tok, exp, err
}

func hasAudience(auds jwt.ClaimStrings, target string) bool {
	for _, a := range auds {
		if a == target {
			return true
		}
	}
	return false
}

// VerifyAccess verifies an access token for the admin (aud=admin), app (aud=app) or
// caregiver (aud=caregiver) channel.
// The Auth middleware additionally rejects a token whose channel does not match the route prefix.
func (s *Security) VerifyAccess(raw string) (httptransport.Principal, error) {
	claims := &Claims{}
	keyFunc := func(t *jwt.Token) (interface{}, error) {
		if t.Method.Alg() != jwt.SigningMethodHS256.Alg() {
			return nil, fmt.Errorf("unexpected signing method: %s", t.Method.Alg())
		}
		return []byte(s.JWTSecret), nil
	}
	token, err := jwt.ParseWithClaims(raw, claims, keyFunc,
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(s.Issuer),
	)
	if err != nil || !token.Valid || claims.Subject == "" {
		return httptransport.Principal{}, errors.New("invalid token")
	}
	channel := ""
	switch {
	case hasAudience(claims.Audience, audAdmin):
		channel = "admin"
	case hasAudience(claims.Audience, audApp):
		channel = "app"
	case hasAudience(claims.Audience, audCaregiver):
		channel = "caregiver"
	default:
		return httptransport.Principal{}, errors.New("unexpected token audience")
	}
	actorType := actor.Type(claims.ActorType)
	if channel == "admin" && actorType != actor.TypeStaff {
		return httptransport.Principal{}, errors.New("actor type does not match channel")
	}
	if channel == "app" && actorType != actor.TypeCustomer {
		return httptransport.Principal{}, errors.New("actor type does not match channel")
	}
	if channel == "caregiver" && actorType != actor.TypeCaregiver {
		return httptransport.Principal{}, errors.New("actor type does not match channel")
	}
	return httptransport.Principal{
		UserID:             claims.Subject,
		ActorType:          actorType,
		Name:               claims.Name,
		RoleCode:           claims.RoleCode,
		CountyID:           claims.CountyID,
		Channel:            channel,
		MustChangePassword: claims.MustChangePassword,
	}, nil
}

func (s *Security) NewRefreshToken() (string, string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", "", err
	}
	raw := hex.EncodeToString(buf)
	return raw, s.HashRefresh(raw), nil
}

func (s *Security) HashRefresh(raw string) string {
	h := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(h[:])
}

func (s *Security) RefreshTTLValue() time.Duration { return s.RefreshTTL }

// NowPlusRefreshExpiry returns the refresh token expiry in unix milliseconds.
func (s *Security) NowPlusRefreshExpiry() int64 {
	return clock.NowMillis() + s.RefreshTTL.Milliseconds()
}
