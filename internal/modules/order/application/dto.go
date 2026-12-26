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

type ForceCompleteInput struct {
	Reason  string `json:"reason"`
	Confirm bool   `json:"confirm"`
}
