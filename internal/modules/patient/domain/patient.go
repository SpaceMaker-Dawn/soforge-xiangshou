// Package domain holds the pure patient-archive rules (docs/数据库设计.md §3.9,
// docs/API契约与接口清单.md §2.3.1): enumeration, masking, caps and permissions. No gin/gorm/redis.
package domain

import (
	"strings"
	"time"
	"unicode/utf8"
)

const (
	// MaxPatientsPerCustomer caps how many patients one customer may create (48001).
	MaxPatientsPerCustomer = 10
	// MaxActiveMembers caps ACTIVE relations per patient, OWNER included (48002).
	MaxActiveMembers = 6
	// InvitationTTLMs is the 24h lifetime of a sharing invitation code.
	InvitationTTLMs = int64(24 * 60 * 60 * 1000)
	// ActiveOrderStatuses is the order status set that blocks deleting a patient (48004). It mirrors
	// the order state machine's in-flight statuses.
	ActiveOrderStatuses = "('PAID','DISPATCHING','ASSIGNED','ACCEPTED','EN_ROUTE','IN_SERVICE','PENDING_CONFIRM','AFTER_SALES')"
)

// RelationCode is the customer-to-patient relation enumeration.
type RelationCode string

const (
	RelFather        RelationCode = "FATHER"
	RelMother        RelationCode = "MOTHER"
	RelSpouseFather  RelationCode = "SPOUSE_FATHER"
	RelSpouseMother  RelationCode = "SPOUSE_MOTHER"
	RelSpouse        RelationCode = "SPOUSE"
	RelChild         RelationCode = "CHILD"
	RelOtherRelative RelationCode = "OTHER_RELATIVE"
)

var relationLabels = map[RelationCode]string{
	RelFather: "父亲", RelMother: "母亲", RelSpouseFather: "配偶父亲", RelSpouseMother: "配偶母亲",
	RelSpouse: "配偶", RelChild: "子女", RelOtherRelative: "其他亲属",
}

// ParseRelationCode normalizes and validates a relation code.
func ParseRelationCode(raw string) (RelationCode, bool) {
	code := RelationCode(strings.ToUpper(strings.TrimSpace(raw)))
	_, ok := relationLabels[code]
	return code, ok
}

// RelationText is the display used by UIs: custom label wins, otherwise the enum's Chinese label.
func RelationText(code string, label string) string {
	if l := strings.TrimSpace(label); l != "" {
		return l
	}
	if v, ok := relationLabels[RelationCode(strings.ToUpper(strings.TrimSpace(code)))]; ok {
		return v
	}
	return ""
}

// Relation roles and statuses.
const (
	RoleOwner  = "OWNER"
	RoleMember = "MEMBER"

	StatusInvited = "INVITED"
	StatusActive  = "ACTIVE"
	StatusExited  = "EXITED"
	StatusRemoved = "REMOVED"
)

// MaskName renders the server-side display name: first rune followed by two asterisks (李**).
func MaskName(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	r, _ := utf8.DecodeRuneInString(name)
	return string(r) + "**"
}

// MaskIDCard keeps the first 6 and last 4 characters of an ID card number, masking the middle.
func MaskIDCard(id string) string {
	id = strings.TrimSpace(id)
	if id == "" {
		return ""
	}
	if len(id) < 10 {
		return "****"
	}
	return id[:6] + strings.Repeat("*", 8) + id[len(id)-4:]
}

// Permissions is the per-caller capability set returned by the detail endpoint.
type Permissions struct {
	CanEdit            bool `json:"canEdit"`
	CanManageSharing   bool `json:"canManageSharing"`
	CanDelete          bool `json:"canDelete"`
	CanRevealSensitive bool `json:"canRevealSensitive"`
	CanUpdateSensitive bool `json:"canUpdateSensitive"`
}

// PermissionsFor derives capabilities from the caller's role on the patient.
func PermissionsFor(role string) Permissions {
	if role == RoleOwner {
		return Permissions{CanEdit: true, CanManageSharing: true, CanDelete: true, CanRevealSensitive: true, CanUpdateSensitive: true}
	}
	return Permissions{CanRevealSensitive: true}
}

// Patient is the basic archive row (minimal necessary).
type Patient struct {
	ID                string
	CustomerID        string
	Name              string
	Gender            string
	BirthYear         int
	CountyID          string
	DefaultHospitalID string
	RiskLevel         string
	CareNote          string
	// IsDefault mirrors the creating OWNER relation's is_default for the create response.
	IsDefault bool
	CreatedAt int64
	UpdatedAt         int64
}

// Relation is one row of patient_relations.
type Relation struct {
	ID            string
	PatientID     string
	CustomerID    string
	RelationCode  string
	RelationLabel string
	Role          string
	Status        string
	IsDefault     bool
	InvitedBy     string
	JoinedAt      int64
	LeftAt        int64
	CreatedAt     int64
	UpdatedAt     int64
}

// IsActive reports whether the relation currently grants access to the patient.
func (r *Relation) IsActive() bool { return r != nil && r.Status == StatusActive }

// Invitation is one row of patient_invitations (plaintext code is never stored).
type Invitation struct {
	ID                string
	PatientID         string
	InviterCustomerID string
	CodeHash          string
	ExpiresAt         int64
	Status            string
	AcceptedBy        string
	AcceptedAt        int64
}

// SensitivePack is the plaintext of the encrypted sensitive bundle stored in patient_sensitive.
type SensitivePack struct {
	IDCardNo              string `json:"idCardNo"`
	MedicalSummary        string `json:"medicalSummary"`
	AllergyHistory        string `json:"allergyHistory"`
	InfectiousDisease     string `json:"infectiousDisease"`
	CognitiveImpairment   string `json:"cognitiveImpairment"`
	FallRisk              string `json:"fallRisk"`
	EmergencyContactName  string `json:"emergencyContactName"`
	EmergencyContactPhone string `json:"emergencyContactPhone"`
}

// FieldNames lists the non-empty field names of the pack, in the documented order. Logs and audit
// rows record only these names, never values.
func (p SensitivePack) FieldNames() []string {
	fields := make([]string, 0, 8)
	add := func(name, v string) {
		if strings.TrimSpace(v) != "" {
			fields = append(fields, name)
		}
	}
	add("idCardNo", p.IDCardNo)
	add("medicalSummary", p.MedicalSummary)
	add("allergyHistory", p.AllergyHistory)
	add("infectiousDisease", p.InfectiousDisease)
	add("cognitiveImpairment", p.CognitiveImpairment)
	add("fallRisk", p.FallRisk)
	add("emergencyContactName", p.EmergencyContactName)
	add("emergencyContactPhone", p.EmergencyContactPhone)
	return fields
}

// Age derives the approximate age from birthYear at nowMs (CST calendar year).
func Age(birthYear int, nowMs int64) int {
	if birthYear <= 0 {
		return 0
	}
	year := time.UnixMilli(nowMs).In(time.FixedZone("CST", 8*3600)).Year()
	if year <= birthYear {
		return 0
	}
	return year - birthYear
}
