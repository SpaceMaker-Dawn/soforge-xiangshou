package application

import "encoding/json"

type ListInput struct {
	CountyID string
	Status   string
	Cursor   string
	Limit    int
	Overdue  bool
}

type ListResult struct {
	Items      []OrderListItem `json:"items"`
	NextCursor string          `json:"nextCursor"`
	HasMore    bool            `json:"hasMore"`
}

type OrderListItem struct {
	ID                  string `json:"id"`
	OrderNo             string `json:"orderNo"`
	CountyID            string `json:"countyId"`
	CountyName          string `json:"countyName"`
	SkuCode             string `json:"skuCode"`
	SkuName             string `json:"skuName"`
	Category            string `json:"category"`
	Status              string `json:"status"`
	PaymentStatus       string `json:"paymentStatus"`
	TotalCents          int64  `json:"totalCents"`
	PaidCents           int64  `json:"paidCents"`
	RefundedCents       int64  `json:"refundedCents"`
	ScheduledStartAt    int64  `json:"scheduledStartAt"`
	ScheduledEndAt      int64  `json:"scheduledEndAt"`
	ActualCheckinAt     int64  `json:"actualCheckinAt"`
	ActualCheckoutAt    int64  `json:"actualCheckoutAt"`
	CreatedAt           int64  `json:"createdAt"`
	UpdatedAt           int64  `json:"updatedAt"`
	CaregiverID         string `json:"caregiverId"`
	CaregiverName       string `json:"caregiverName"`
	AssignmentStatus    string `json:"assignmentStatus"`
	AssignmentExpiresAt int64  `json:"assignmentExpiresAt"`
}

type OrderItemDTO struct {
	SkuCode        string `json:"skuCode"`
	Name           string `json:"name"`
	Quantity       int    `json:"quantity"`
	UnitPriceCents int64  `json:"unitPriceCents"`
	AmountCents    int64  `json:"amountCents"`
}

type PriceSnapshotDTO struct {
	PriceBookID      string          `json:"priceBookId"`
	PriceBookVersion string          `json:"priceBookVersion"`
	Snapshot         json.RawMessage `json:"snapshot"`
	CreatedAt        int64           `json:"createdAt"`
}

type AssignmentDTO struct {
	ID            string `json:"id"`
	CaregiverID   string `json:"caregiverId"`
	CaregiverName string `json:"caregiverName"`
	Status        string `json:"status"`
	OfferedAt     int64  `json:"offeredAt"`
	ExpiresAt     int64  `json:"expiresAt"`
	AcceptedAt    int64  `json:"acceptedAt"`
	CreatedAt     int64  `json:"createdAt"`
}

type StatusLogDTO struct {
	ID           string `json:"id"`
	FromStatus   string `json:"fromStatus"`
	ToStatus     string `json:"toStatus"`
	OperatorType string `json:"operatorType"`
	OperatorID   string `json:"operatorId"`
	OperatorName string `json:"operatorName"`
	Channel      string `json:"channel"`
	Reason       string `json:"reason"`
	RequestID    string `json:"requestId"`
	CreatedAt    int64  `json:"createdAt"`
}

type OrderDetail struct {
	OrderListItem
	CustomerID      string            `json:"customerId"`
	Version         int               `json:"version"`
	Items           []OrderItemDTO    `json:"items"`
	PatientSnapshot json.RawMessage   `json:"patientSnapshot"`
	PriceSnapshot   *PriceSnapshotDTO `json:"priceSnapshot"`
	Assignments     []AssignmentDTO   `json:"assignments"`
	StatusLogs      []StatusLogDTO    `json:"statusLogs"`
}

type StatusLogsResult struct {
	Items []StatusLogDTO `json:"items"`
}

type AssignInput struct {
	CaregiverID string `json:"caregiverId"`
	Reason      string `json:"reason"`
}

type ReassignInput struct {
	CaregiverID string `json:"caregiverId"`
	Reason      string `json:"reason"`
}

type IncidentInput struct {
	Type        string `json:"type"`
	Level       string `json:"level"`
	Description string `json:"description"`
	// Sos marks the one-tap emergency report from the caregiver app (Android IncidentRequest.sos).
	Sos bool `json:"sos"`
}

type IncidentTicket struct {
	ID          string `json:"id"`
	OrderID     string `json:"orderId"`
	OrderNo     string `json:"orderNo"`
	Type        string `json:"type"`
	Level       string `json:"level"`
	Description string `json:"description"`
	FrozenCents int64  `json:"frozenCents"`
	CreatedAt   int64  `json:"createdAt"`
}

type ForceCompleteInput struct {
	Reason  string `json:"reason"`
	Confirm bool   `json:"confirm"`
}

// ---------------- Customer app (/api/v1/app) order DTOs ----------------

type CreateCustomerOrderInput struct {
	SkuCode              string `json:"skuCode"`
	PatientID            string `json:"patientId"`
	HospitalID           string `json:"hospitalId"`
	HospitalName         string `json:"hospitalName"`
	ScheduledStartAt     int64  `json:"scheduledStartAt"`
	ScheduledEndAt       int64  `json:"scheduledEndAt"`
	Remark               string `json:"remark"`
	ConsentVersion       string `json:"consentVersion"`
	ContractVersion      string `json:"contractVersion"`
	AuthorizationVersion string `json:"authorizationVersion"`
}

type CancelOrderInput struct {
	Reason string `json:"reason"`
}

// RescheduleInput is POST /api/v1/app/orders/:id/reschedule (and /mini alias): the customer moves
// the appointment window while the order has not entered service.
type RescheduleInput struct {
	ScheduledStartAt int64  `json:"scheduledStartAt"`
	ScheduledEndAt   int64  `json:"scheduledEndAt"`
	Reason           string `json:"reason"`
	// HospitalID is optional: the ordering customer may also change the chosen hospital before service.
	HospitalID string `json:"hospitalId"`
}

type ReviewInput struct {
	Stars int      `json:"stars"`
	Tags  []string `json:"tags"`
	Text  string   `json:"text"`
}

type OrderTimelineItem struct {
	TimeLabel string `json:"timeLabel"`
	Title     string `json:"title"`
	Desc      string `json:"desc"`
	Done      bool   `json:"done"`
	Current   bool   `json:"current"`
}

type HandoverTask struct {
	Name      string `json:"name"`
	TimeLabel string `json:"timeLabel"`
	Done      bool   `json:"done"`
}

type ServicePhoto struct {
	TimeLabel string `json:"timeLabel"`
	Label     string `json:"label"`
}

type HandoverSheet struct {
	OrderNo       string         `json:"orderNo"`
	DateLabel     string         `json:"dateLabel"`
	PatientLine   string         `json:"patientLine"`
	CaregiverLine string         `json:"caregiverLine"`
	TimeRange     string         `json:"timeRange"`
	DurationLabel string         `json:"durationLabel"`
	Tasks         []HandoverTask `json:"tasks"`
	Photos        []ServicePhoto `json:"photos"`
	Note          string         `json:"note"`
	SignerName    string         `json:"signerName"`
	SignedAtLabel string         `json:"signedAtLabel"`
	LocationLine  string         `json:"locationLine"`
	StatusLabel   string         `json:"statusLabel"`
	RetainYears   int            `json:"retainYears"`
}

// CustomerOrder is the /api/v1/app/orders* payload (matches Android CustomerOrder).
type CustomerOrder struct {
	ID                   string              `json:"id"`
	OrderNo              string              `json:"orderNo"`
	SkuCode              string              `json:"skuCode"`
	SkuName              string              `json:"skuName"`
	Category             string              `json:"category"`
	Status               string              `json:"status"`
	PaymentStatus        string              `json:"paymentStatus"`
	PatientID            string              `json:"patientId"`
	PatientName          string              `json:"patientName"`
	PatientRelation      string              `json:"patientRelation"`
	PatientAge           int                 `json:"patientAge"`
	PatientGender        string              `json:"patientGender"`
	HospitalName         string              `json:"hospitalName"`
	HospitalID           string              `json:"hospitalId"`
	HospitalCountyID     string              `json:"hospitalCountyId"`
	Campus               string              `json:"campus"`
	ScheduledDateLabel   string              `json:"scheduledDateLabel"`
	ScheduledSlotLabel   string              `json:"scheduledSlotLabel"`
	ScheduledStartAt     int64               `json:"scheduledStartAt"`
	ScheduledEndAt       int64               `json:"scheduledEndAt"`
	TotalCents           int64               `json:"totalCents"`
	PaidCents            int64               `json:"paidCents"`
	Remark               string              `json:"remark"`
	CaregiverID          *string             `json:"caregiverId,omitempty"`
	CaregiverName        *string             `json:"caregiverName,omitempty"`
	CaregiverTitle       *string             `json:"caregiverTitle,omitempty"`
	CaregiverStats       *string             `json:"caregiverStats,omitempty"`
	CaregiverPhoneMasked *string             `json:"caregiverPhoneMasked,omitempty"`
	CaregiverTags        []string            `json:"caregiverTags"`
	CheckinAt            *int64              `json:"checkinAt,omitempty"`
	CheckinDistanceM     *int                `json:"checkinDistanceM,omitempty"`
	DutyTitle            *string             `json:"dutyTitle,omitempty"`
	DutyFoot             *string             `json:"dutyFoot,omitempty"`
	DutyTimeLabel        *string             `json:"dutyTimeLabel,omitempty"`
	Timeline             []OrderTimelineItem `json:"timeline"`
	Handover             *HandoverSheet      `json:"handover,omitempty"`
	Photos               []ServicePhoto      `json:"photos"`
	ReviewStars          *int                `json:"reviewStars,omitempty"`
	ReviewText           *string             `json:"reviewText,omitempty"`
	ReviewTags           []string            `json:"reviewTags"`
	ContractVersion      string              `json:"contractVersion"`
	// Shared-order visibility (§3.9.7): present on every customer order payload.
	IsOwnOrder        bool              `json:"isOwnOrder"`
	ReadOnly          bool              `json:"readOnly"`
	OrderedBy         *OrderedByInfo    `json:"orderedBy,omitempty"`
	PatientMaskedName string            `json:"patientMaskedName"`
	CreatedAt         int64             `json:"createdAt"`
	UpdatedAt         int64             `json:"updatedAt"`
}

// OrderedByInfo is who placed a (possibly shared) order, as seen by the current viewer.
type OrderedByInfo struct {
	NameMasked    string `json:"nameMasked"`
	RelationLabel string `json:"relationLabel"`
}

type CustomerOrderList struct {
	Items      []CustomerOrder `json:"items"`
	NextCursor string          `json:"nextCursor"`
	HasMore    bool            `json:"hasMore"`
}

type CustomerOrderWrapper struct {
	Order CustomerOrder `json:"order"`
}
