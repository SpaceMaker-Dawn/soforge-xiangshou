package application

import (
	"context"

	"guard-care/internal/modules/order/domain"
	"guard-care/internal/shared/kernel/actor"
	"guard-care/internal/shared/kernel/idem"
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

type IncidentRow struct {
	ID string
	// Sos is persisted to incidents.sos (migration 000007); it is orthogonal to Type/Severity.
	Sos        bool
	OrderID    string
	ReporterID string
	// ReporterType is incidents.reporter_type (migration 000012): the actor type of the session that
	// reported the ticket (STAFF/CAREGIVER/CUSTOMER/SYSTEM, AGENTS.md §6). The console shows this value as
	// the report source of the very ticket that deducts a caregiver earning, so it must come from the
	// caller and never from a default.
	ReporterType string
	Type         string
	Severity     string
	Description  string
	Status       string
	FrozenCents  int64
	CreatedAt    int64
	UpdatedAt    int64
}

// IncidentStore persists incident tickets. One producer serves both report endpoints (ops console and
// the caregiver app), so the incident surface has a single write shape (§2.4).
type IncidentStore interface {
	InsertIncident(ctx context.Context, row *IncidentRow) error
	// HasOtherOpenIncident reports whether orderID still carries an unclosed ticket other than
	// exceptID. It is the guard of the PRE-37 compensation: reverting a freeze must never release the
	// freeze another open incident is relying on. The predicate is the same one the settlement accrual
	// uses for has_open_incident (deleted_at = 0 AND status <> 'CLOSED'), so "open" has one meaning.
	HasOtherOpenIncident(ctx context.Context, orderID, exceptID string) (bool, error)
}

// CatalogPrice is the order module's view of a published price book entry.
type CatalogPrice struct {
	PriceBookID      string
	PriceBookVersion string
	SkuCode          string
	SkuName          string
	Category         string
	Unit             string
	PriceCents       int64
	Included         []string
	Excluded         []string
}

// PriceProvider is implemented by the catalog module (authoritative quote on order creation).
type PriceProvider interface {
	GetPublishedPrice(ctx context.Context, countyID, skuCode string) (*CatalogPrice, error)
}

// PhoneDecryptor decrypts caregiver phone ciphertext for masked display.
type PhoneDecryptor interface {
	Decrypt(enc string) (string, error)
	MaskPhone(phone string) string
}

type CustomerRef struct {
	ID       string
	Name     string
	CountyID string
}

type PatientRow struct {
	ID         string
	CustomerID string
	Name       string
	Gender     string
	BirthYear  int
	CountyID   string
	RiskLevel  string
}

type CustomerOrderRow struct {
	ID                string
	OrderNo           string
	CustomerID        string
	CountyID          string
	CountyName        string
	SkuCode           string
	SkuName           string
	Category          string
	Status            string
	PaymentStatus     string
	TotalCents        int64
	PaidCents         int64
	RefundedCents     int64
	ScheduledStartAt  int64
	ScheduledEndAt    int64
	ActualCheckinAt   int64
	ActualCheckoutAt  int64
	Version           int
	CreatedAt         int64
	UpdatedAt         int64
	PatientID         string
	HospitalID        string
	HospitalCountyID  string
	HospitalName      string
	Campus            string
	Remark            string
	ConsentVersion    string
	ContractVersion   string
	ReviewStars       int
	ReviewText        string
	ReviewTagsJSON    string
	CheckinDistanceM  int
	PatientSnapshot   string
	CaregiverID       string
	CaregiverName     string
	CaregiverPhoneEnc string
	CaregiverRating   int
	CaregiverDone     int
	AssignmentStatus  string
	// ServiceCents is the sum of order_items.amount_cents (the service amount snapshot).
	// The caregiver pay view reads it; the customer view keeps using TotalCents/PaidCents.
	ServiceCents int64
	// CustomerName/CustomerPhoneEnc feed the caregiver task family line; the customer payload ignores them.
	CustomerName     string
	CustomerPhoneEnc string
	// Shared visibility (§3.9.7): filled by the customer/shared order queries.
	ViewerRole         string // my relation role on the patient: OWNER / MEMBER ("" = none)
	ViewerRelationCode string // viewer's relation code on this patient (for orderedBy.relationLabel)
	ViewerRelationText string
	OrderOwnerName     string // the ordering customer's display name (masked server side)
}

// IdempotencyRecord / IdempotencyStore alias the shared kernel implementation (internal/shared/kernel/idem):
// the reserve-run-replay algorithm, the row shape and the key namespace live there, so every module that
// needs Idempotency-Key reaches the same idempotency_keys table through one semantic instead of writing a
// second one (AGENTS.md §4). The aliases keep this module's call sites and repository methods unchanged.
type (
	IdempotencyRecord = idem.Record
	IdempotencyStore  = idem.Store
)

// CustomerStore is the read/idempotency surface for /api/v1/app customer use cases.
type CustomerStore interface {
	FindCustomerByUser(ctx context.Context, userID string) (*CustomerRef, error)
	GetPatient(ctx context.Context, patientID string) (*PatientRow, error)
	// HospitalByID resolves a hospital chosen by the ordering customer (hospitalId -> county + name).
	// The hospital must exist and be ACTIVE; nil means unknown/disabled (422).
	HospitalByID(ctx context.Context, hospitalID string) (*HospitalRef, error)
	// PatientRelation returns the caller's ACTIVE relation on the patient (role OWNER/MEMBER), nil if none.
	// Shared members can place orders for the patient (each signs their own per-order authorization).
	PatientRelation(ctx context.Context, patientID, customerID string) (*PatientRelationRow, error)
	ListCustomerOrders(ctx context.Context, customerID, status, cursor string, limit int) ([]CustomerOrderRow, string, bool, error)
	// ListSharedOrders returns orders of other customers where the caller is an ACTIVE patient member
	// and the order was created after the caller joined (数据库设计 §3.9.7).
	ListSharedOrders(ctx context.Context, customerID, status, cursor string, limit int) ([]CustomerOrderRow, string, bool, error)
	GetCustomerOrder(ctx context.Context, id string) (*CustomerOrderRow, error)
	// SharedOrderVisible reports whether customerID may read orderID through an ACTIVE patient relation.
	SharedOrderVisible(ctx context.Context, customerID, orderID string) (bool, error)
	// VisibleOrderCounty returns the order's county (used to filter shared orders by county scope).
	VisibleOrderCounty(ctx context.Context, orderID string) (string, error)
	StatusLogs(ctx context.Context, orderID string) ([]StatusLogRow, error)
	FindIdempotency(ctx context.Context, actorType, actorID, route, key string) (*IdempotencyRecord, error)
	InsertIdempotency(ctx context.Context, rec *IdempotencyRecord) error
	UpdateIdempotencyResponse(ctx context.Context, id string, status int, body []byte) error
	DeleteIdempotency(ctx context.Context, id string) error
}

// CreateOrderTxRow carries everything inserted when a customer submits an order.
type CreateOrderTxRow struct {
	OrderID             string
	OrderNo             string
	CustomerID          string
	// CountyID is the ORDER OWNERSHIP county = patients.county_id (患者所在县区), never the hospital's.
	CountyID            string
	SkuCode             string
	SkuName             string
	Category            string
	Status              string
	PaymentStatus       string
	TotalCents          int64
	ScheduledStartAt    int64
	ScheduledEndAt      int64
	PatientID           string
	HospitalID          string
	HospitalCountyID    string
	HospitalName        string
	Campus              string
	Remark              string
	ConsentVersion      string
	ContractVersion     string
	PriceBookID         string
	PriceBookVersion    string
	PriceSnapshotJSON   []byte
	PatientSnapshotJSON []byte
	StatusLog           *StatusLogRow
	// Authorizer opens the per-order authorization letter in the same transaction (数据库设计 §3.9.6).
	Authorizer *AuthorizationRow
	CreatedAt  int64
	UpdatedAt  int64
}

// AuthorizationRow is the per-order proxy authorization letter (authorizations table).
type AuthorizationRow struct {
	ID            string
	OrderID       string
	PatientID     string
	CustomerID    string
	RelationCode  string
	RelationLabel string
	ScopeJSON     []byte
	Version       string
	EvidenceJSON  []byte
	Status        string
	SignedAt      int64
	ExpiresAt     int64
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
	GetAssignmentByID(ctx context.Context, id string) (*AssignmentRow, error)
	AcceptAssignment(ctx context.Context, assignmentID string, nowMs int64) (bool, error)
	RejectAssignment(ctx context.Context, assignmentID, reason string, nowMs int64) (bool, error)
	NextOrderNo(ctx context.Context, prefix string) (string, error)
	InsertCustomerOrder(ctx context.Context, row *CreateOrderTxRow) error
	MarkOrderReviewed(ctx context.Context, orderID string, stars int, text string, tagsJSON []byte, now int64) (bool, error)
	// VoidAuthorization marks the order's per-order authorization letter VOID (订单取消/全额退款时同事务).
	VoidAuthorization(ctx context.Context, orderID string, now int64) error
	// RescheduleOrder moves the order's scheduled window under the optimistic version guard; it does
	// not change status. ok=false means a concurrent writer won the version race.
	RescheduleOrder(ctx context.Context, orderID string, expectedVersion int, startAt, endAt, now int64) (bool, error)
	// UpdateOrderHospital replaces the chosen hospital (hospital_id / hospital_county_id / hospital_name)
	// under the optimistic version guard (reschedule with hospitalId). It never touches orders.county_id.
	UpdateOrderHospital(ctx context.Context, orderID string, expectedVersion int, hospitalID, hospitalCountyID, hospitalName string, now int64) (bool, error)
	// InsertAuthorization writes a new per-order authorization letter row (建单事务内首签).
	InsertAuthorization(ctx context.Context, a *AuthorizationRow) error
	// RenewAuthorization extends the order's existing authorization letter to the new rescheduled
	// window (authorizations.order_id 唯一、每单一份：改期续签不走 VOID+重插，见 §3.9.6).
	RenewAuthorization(ctx context.Context, orderID string, expiresAt, now int64) error
}

// HospitalRef is the hospital master row the order references (hospital_id / hospital_county_id).
type HospitalRef struct {
	ID       string
	CountyID string
	Name     string
}

// PatientRelationRow is the caller's ACTIVE relation on a patient (for shared ordering).
type PatientRelationRow struct {
	RelationID    string
	Role          string
	RelationCode  string
	RelationLabel string
	JoinedAt      int64
}

type TxRunner interface {
	WithinTx(ctx context.Context, fn func(tx TxStore) error) error
}

// OfferRow is one caregiver invitation: an order_assignments row plus the order fields the
// caregiver card renders. Keyed by the assignment id (that is what the client sends back).
type OfferRow struct {
	AssignmentID     string
	OrderID          string
	OrderNo          string
	CaregiverID      string
	Status           string
	OfferedAt        int64
	ExpiresAt        int64
	CreatedAt        int64
	SkuCode          string
	SkuName          string
	Category         string
	CountyID         string
	HospitalName     string
	Campus           string
	Remark           string
	TotalCents       int64
	PaidCents        int64
	ServiceCents     int64
	ScheduledStartAt int64
	ScheduledEndAt   int64
	PatientSnapshot  string
	RequiresCareAide bool
}

// CaregiverStore is the read surface for /api/v1/caregiver offers and tasks.
// Every method is keyed by caregivers.id: rows that belong to another caregiver are not returned
// (the handler turns that into 404), so no caller can widen the scope by arguments.
type CaregiverStore interface {
	ListOffers(ctx context.Context, caregiverID string, nowMs int64, cursor string, limit int) ([]OfferRow, string, bool, error)
	GetOffer(ctx context.Context, assignmentID, caregiverID string) (*OfferRow, error)
	ListCaregiverOrders(ctx context.Context, caregiverID string, statuses []string, cursor string, limit int) ([]CustomerOrderRow, string, bool, error)
	GetCaregiverOrder(ctx context.Context, orderID, caregiverID string) (*CustomerOrderRow, error)
	StatusLogs(ctx context.Context, orderID string) ([]StatusLogRow, error)
	// ServiceRecord is the order's fulfilment record (nil when the caregiver has not checked in).
	// It is order-keyed on purpose: ownership is established by the caller's CaregiverOrder read, so
	// this method stays a plain lookup and cannot be widened by arguments.
	ServiceRecord(ctx context.Context, orderID string) (*ServiceRecordRow, error)
}

// FulfillmentStore is the extra read surface the fulfilment writes need (fence centre + task template).
// Kept apart from CaregiverStore so offer/task reads never see fulfilment plumbing; both interfaces are
// satisfied by the same order repository.
type FulfillmentStore interface {
	// FenceCentre resolves the check-in geofence centre from hospital master data by
	// (county, hospital name). nil means "no coordinate on record": since C 段 the caller refuses the
	// check-in with 43011 instead of degrading to fence_checked=false.
	FenceCentre(ctx context.Context, countyID, hospitalName string, hospitalIDs ...string) (*FenceCentreRow, error)
	// TaskTemplate returns the raw service_skus.task_template JSON for a SKU.
	TaskTemplate(ctx context.Context, skuCode string) (string, error)
	// CaregiverOnOrder reports whether the caregiver holds the live ACCEPTED assignment on the order.
	// The task read surface also accepts OFFERED invitations, so fulfilment writes gate on this instead.
	CaregiverOnOrder(ctx context.Context, orderID, caregiverID string) (bool, error)
}

// FulfillmentTx is the transactional write surface of the fulfilment endpoints. It is a second view of
// the same txStore as TxStore (interface segregation) so the order state-machine use cases and the
// fulfilment use cases do not carry each other's methods into every fake.
type FulfillmentTx interface {
	// CheckinAdvance walks the documented edges into IN_SERVICE (ACCEPTED -> EN_ROUTE -> IN_SERVICE) and
	// writes actual_checkin_at / checkin_distance_m. It returns every status entered so the caller writes
	// one order_status_logs row per hop; ok=false means the version/status guard did not match.
	LockOrder(ctx context.Context, orderID string) (*domain.Order, error)
	InsertStatusLog(ctx context.Context, l *StatusLogRow) error
	CheckinAdvance(ctx context.Context, orderID string, expectedVersion int, distanceM int, nowMs int64) ([]domain.Status, bool, error)
	// CaregiverAssignmentOwned is the in-transaction re-check after 改派: it must run under the order
	// lock, because the read-side check can race with an ops reassign.
	CaregiverAssignmentOwned(ctx context.Context, orderID, caregiverID string) (bool, error)
	// AdvanceOrderStatus moves status from -> to under the optimistic version guard.
	AdvanceOrderStatus(ctx context.Context, orderID string, expectedVersion int, from, to domain.Status, nowMs int64) (bool, error)
	// LockServiceRecord reads the record under the order lock (nil when absent).
	LockServiceRecord(ctx context.Context, orderID string) (*ServiceRecordRow, error)
	InsertServiceRecord(ctx context.Context, row *ServiceRecordRow) error
	// UpdateServiceRecordTasks replaces the tasks snapshot and note of one record.
	UpdateServiceRecordTasks(ctx context.Context, recordID string, tasksJSON []byte, note string, nowMs int64) error
	// MarkRecordSubmitted freezes the handover: it applies only while the record is still CHECKED_IN and
	// unsubmitted, so a racing second submission reports the already-submitted state instead of twice.
	MarkRecordSubmitted(ctx context.Context, recordID, handoverNote, notifyWay string, nowMs int64) (bool, error)
	InsertLocations(ctx context.Context, rows []LocationInsertRow) error
}

// FulfillmentTxRunner opens the same transactions as TxRunner, handing out the fulfilment view.
type FulfillmentTxRunner interface {
	WithinFulfillmentTx(ctx context.Context, fn func(FulfillmentTx) error) error
}
