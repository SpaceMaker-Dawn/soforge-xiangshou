package application

import (
	"context"

	"guard-care/internal/modules/order/domain"
	"guard-care/internal/shared/kernel/actor"
)

type AuditEntry struct {
	Actor      actor.Actor
	Action     string
	Resource   string
	ResourceID string
	CountyID   string
	RequestID  string
	IP         string
	Detail     map[string]any
}

type AuditRecorder interface {
	Record(ctx context.Context, entry AuditEntry) error
}

type RequestMeta struct {
	IP        string
	RequestID string
}

type CaregiverBrief struct {
	ID       string
	Name     string
	CountyID string
	Status   string
}

// CaregiverChecker is implemented by the caregiver module (dispatch eligibility gate).
type CaregiverChecker interface {
	CheckAssignable(ctx context.Context, caregiverID, countyID string, requiresCareAide bool, nowMs int64) (*CaregiverBrief, error)
}

type ListFilter struct {
	CountyID        string
	Status          string
	Cursor          string
	Limit           int
	Overdue         bool
	OverdueBeforeMs int64
}

type OrderRow struct {
	ID                  string
	OrderNo             string
	CustomerID          string
	CountyID            string
	CountyName          string
	SkuCode             string
	SkuName             string
	Category            string
	Status              string
	PaymentStatus       string
	TotalCents          int64
	PaidCents           int64
	RefundedCents       int64
	ScheduledStartAt    int64
	ScheduledEndAt      int64
	ActualCheckinAt     int64
	ActualCheckoutAt    int64
	Version             int
	CreatedAt           int64
	UpdatedAt           int64
	AssignmentID        string
	CaregiverID         string
	CaregiverName       string
	AssignmentStatus    string
	AssignmentExpiresAt int64
	AssignmentOfferedAt int64
}

type ItemRow struct {
	ID             string
	OrderID        string
	SkuCode        string
	Name           string
	Quantity       int
	UnitPriceCents int64
	AmountCents    int64
}

type PatientSnapshotRow struct {
	PatientID    string
	SnapshotJSON string
	CreatedAt    int64
}

type PriceSnapshotRow struct {
	OrderID          string
	PriceBookID      string
	PriceBookVersion string
	SnapshotJSON     string
	CreatedAt        int64
}

type StatusLogRow struct {
	ID           string
	OrderID      string
	FromStatus   string
	ToStatus     string
	OperatorType string
	OperatorID   string
	OperatorName string
	Channel      string
	Reason       string
	RequestID    string
	CreatedAt    int64
}

type AssignmentRow struct {
	ID            string
	OrderID       string
	CaregiverID   string
	CaregiverName string
	Status        string
	OfferedAt     int64
	ExpiresAt     int64
	AcceptedAt    int64
	CreatedAt     int64
	UpdatedAt     int64
}

type QueryStore interface {
	List(ctx context.Context, f ListFilter) ([]OrderRow, string, bool, error)
	Get(ctx context.Context, id string) (*OrderRow, error)
	Items(ctx context.Context, orderID string) ([]ItemRow, error)
	PatientSnapshot(ctx context.Context, orderID string) (*PatientSnapshotRow, error)
	PriceSnapshot(ctx context.Context, orderID string) (*PriceSnapshotRow, error)
	StatusLogs(ctx context.Context, orderID string) ([]StatusLogRow, error)
	Assignments(ctx context.Context, orderID string) ([]AssignmentRow, error)
	SKURequiresCareAide(ctx context.Context, skuCode string) (bool, error)
}

// TxStore is the transactional write surface for order state transitions.
type TxStore interface {
	LockOrder(ctx context.Context, id string) (*domain.Order, error)
	UpdateOrderState(ctx context.Context, id string, expectedVersion int, newStatus domain.Status, actualCheckoutAt, updatedAt int64) (bool, error)
	InsertStatusLog(ctx context.Context, l *StatusLogRow) error
	CancelActiveAssignments(ctx context.Context, orderID string, nowMs int64) error
	InsertAssignment(ctx context.Context, a *AssignmentRow) error
}

type TxRunner interface {
	WithinTx(ctx context.Context, fn func(tx TxStore) error) error
}
