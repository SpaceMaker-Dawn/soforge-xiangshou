package domain

import (
	"context"
	"errors"
)

// Sentinel errors returned by Repository; the application layer maps them to 48001 / 48002 / 40900 /
// 48003 so the rules stay in one place instead of being re-derived from row counts.
var (
	ErrPatientLimitReached = errors.New("patient limit reached")
	ErrMemberLimitReached  = errors.New("member limit reached")
	ErrAlreadyMember       = errors.New("already an active member")
	ErrInvitationInvalid   = errors.New("invitation invalid")
)

// CustomerRef is the caller's customers row (auto-provisioned from users when missing).
type CustomerRef struct {
	ID        string
	Name      string
	CountyID  string
	PhoneEnc  string
	PhoneHash string
}

// PatientCardRow is the projection for GET /api/v1/app/patients.
type PatientCardRow struct {
	ID                string
	RelationCode      string
	RelationLabel     string
	Gender            string
	BirthYear         int
	CountyName        string
	IsDefault         bool
	MyRole            string
	SharedMemberCount int
	LastUsedAt        int64
	OwnerName         string
	Name              string
}

// MemberRow is one ACTIVE sharing member of a patient.
type MemberRow struct {
	MemberID      string
	Name          string
	RelationCode  string
	RelationLabel string
	Role          string
	JoinedAt      int64
}

// Repository is the persistence port of the patient archive. It is defined here (domain) and
// implemented by infrastructure; the application layer only depends on this interface.
type Repository interface {
	EnsureCustomer(ctx context.Context, userID string, now int64) (*CustomerRef, error)
	CustomerPhone(ctx context.Context, customerID string) (phoneEnc, phoneHash string, err error)
	ListVisible(ctx context.Context, customerID string, now int64) ([]PatientCardRow, error)
	CountCreated(ctx context.Context, customerID string) (int, error)
	GetPatient(ctx context.Context, patientID string) (*Patient, error)
	CountyName(ctx context.Context, countyID string) (string, error)
	GetRelation(ctx context.Context, patientID, customerID string) (*Relation, error)
	ListActiveMembers(ctx context.Context, patientID string) ([]MemberRow, error)
	CountActiveMembers(ctx context.Context, patientID string) (int, error)
	CreatePatientWithOwner(ctx context.Context, p *Patient, r *Relation) error
	UpdatePatient(ctx context.Context, p *Patient) error
	UpdateRelation(ctx context.Context, r *Relation) error
	SetRelationDefault(ctx context.Context, patientID, customerID string, now int64) error
	HasActiveOrders(ctx context.Context, patientID string) (bool, error)
	SoftDeletePatient(ctx context.Context, patientID string, now int64) error
	GetSensitive(ctx context.Context, patientID string) (enc []byte, keyVersion int, found bool, err error)
	UpsertSensitive(ctx context.Context, patientID string, enc []byte, keyVersion int, updatedBy string, now int64) error
	CreateInvitation(ctx context.Context, patientID, inviterCustomerID, codeHash string, now, expiresAt int64) error
	FindInvitationByHash(ctx context.Context, codeHash string) (*Invitation, error)
	AcceptInvitation(ctx context.Context, patientID, inviterCustomerID, invitationID, customerID, relationCode, relationLabel string, now int64) (*Relation, error)
	RemoveMember(ctx context.Context, patientID, memberID string, now int64) (int64, error)
	LeavePatient(ctx context.Context, patientID, customerID string, now int64) (int64, error)
}
