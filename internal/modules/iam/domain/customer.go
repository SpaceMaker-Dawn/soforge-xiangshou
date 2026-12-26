package domain

import (
	"regexp"
	"strings"
)

type CustomerStatus string

const (
	CustomerActive    CustomerStatus = "ACTIVE"
	CustomerSuspended CustomerStatus = "SUSPENDED"
	CustomerDisabled  CustomerStatus = "DISABLED"
)

// RoleCustomer is the Casbin role bound to every customer account.
const RoleCustomer = "customer"

// CustomerUser is the CUSTOMER account carrier (table users).
type CustomerUser struct {
	ID             string
	Email          string
	PasswordHash   string
	PhoneEnc       string
	PhoneHash      string
	FailedAttempts int
	LockedUntil    int64
	LastLoginAt    int64
	Status         CustomerStatus
	CreatedAt      int64
	UpdatedAt      int64
	DeletedAt      int64
}

// CustomerProfile is the read projection for GET /api/v1/app/me.
type CustomerProfile struct {
	UserID     string
	Name       string
	Email      string
	PhoneEnc   string
	CountyID   string
	CountyName string
}

var customerEmailPattern = regexp.MustCompile("^[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\\.[A-Za-z]{2,}$")
var customerPhonePattern = regexp.MustCompile("^1[3-9][0-9]{9}$")

// NormalizePhone strips formatting and the +86/86 country prefix, returning the 11-digit mainland mobile number.
func NormalizePhone(phone string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(phone) {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	digits := b.String()
	if len(digits) == 13 && strings.HasPrefix(digits, "86") {
		digits = digits[2:]
	}
	if len(digits) > 11 {
		digits = digits[len(digits)-11:]
	}
	return digits
}

// ValidCustomerPhone checks the normalized 11-digit mainland mobile format.
func ValidCustomerPhone(phone string) bool {
	return customerPhonePattern.MatchString(phone)
}

// NormalizeEmail trims and lower-cases an email for storage and lookup.
func NormalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

// ValidCustomerEmail checks the login email format (max 128 chars, same rule as the Android client).
func ValidCustomerEmail(email string) bool {
	return len(email) <= 128 && customerEmailPattern.MatchString(email)
}

// ValidEmail checks a staff/customer email format (max 128 chars).
func ValidEmail(email string) bool {
	return ValidCustomerEmail(email)
}

// LooksLikeEmail reports whether an account identifier is meant as an email (contains @).
func LooksLikeEmail(v string) bool {
	return strings.Contains(v, "@")
}

// MaskEmail keeps the first two local characters and the domain, e.g. ch***@example.com.
func MaskEmail(email string) string {
	email = strings.TrimSpace(email)
	at := strings.Index(email, "@")
	if at <= 0 {
		return email
	}
	local := email[:at]
	if len(local) > 2 {
		local = local[:2]
	}
	return local + "***" + email[at:]
}
