// Package domain holds the hospital master-data rules the console writes through. The check-in
// geofence resolves an order's (county_id, hospital_name) pair against these rows
// (order/infrastructure/repo.go FenceCentre), so a row that is unique-but-dead (blank name, wrong
// status, 0/0 coordinate) silently turns every check-in of that hospital into 43011. The validation
// below is therefore about keeping the fence resolvable, not about tidiness.
package domain

import "strings"

// Hospital statuses. The column carries a CHECK constraint with exactly these two values
// (migrations/000008_hospital_service_locations.up.sql:18), so anything else fails at the database.
const (
	StatusActive    = "ACTIVE"
	StatusSuspended = "SUSPENDED"
)

// Field width limits mirror the column definitions of migrations/000008.
const (
	MaxNameLength    = 128
	MaxLevelLength   = 32
	MaxAddressLength = 255
)

// ValidStatus reports whether s is one of the two statuses the table accepts.
func ValidStatus(s string) bool {
	return s == StatusActive || s == StatusSuspended
}

// NormalizeName trims and collapses inner whitespace so the (county_id, name) pair the fence matches
// on is not at the mercy of a pasted line break or double space.
func NormalizeName(raw string) string {
	return strings.Join(strings.Fields(raw), " ")
}

// NormalizeText trims only (addresses and levels keep their inner spacing).
func NormalizeText(raw string) string {
	return strings.TrimSpace(raw)
}
