package application

// Caregiver payloads (接单端 /api/v1/caregiver). Field names and nullability follow
// packages/android/data/src/main/kotlin/com/guardcare/data/model/Models.kt
// (Offer / CaregiverTask / CaregiverTaskItem / Eligibility-free).

// OfferDTO is one row of GET /api/v1/caregiver/offers.
type OfferDTO struct {
	ID               string   `json:"id"`
	CategoryLabel    string   `json:"categoryLabel"`
	CategoryFilter   string   `json:"categoryFilter"`
	Title            string   `json:"title"`
	TimeLabel        string   `json:"timeLabel"`
	Location         string   `json:"location"`
	DistanceKm       float64  `json:"distanceKm"`
	Tags             []string `json:"tags"`
	UrgentTag        *string  `json:"urgentTag,omitempty"`
	PayCents         int64    `json:"payCents"`
	PayNote          string   `json:"payNote"`
	PatientName      string   `json:"patientName"`
	PatientLine      string   `json:"patientLine"`
	RequirementLine  string   `json:"requirementLine"`
	ExpiresAtMs      int64    `json:"expiresAtMs"`
	SkuName          string   `json:"skuName"`
	DurationHours    int      `json:"durationHours"`
	RequiresCareAide bool     `json:"requiresCareAide"`
	OrderPaidCents   int64    `json:"orderPaidCents"`
	PlatformFeeCents int64    `json:"platformFeeCents"`
}

// CaregiverTaskItemDTO matches Android CaregiverTaskItem. A段 returns no items (task checklists
// belong to the fulfilment slice, B段); the type is declared so the list is typed and empty.
type CaregiverTaskItemDTO struct {
	ID          string  `json:"id"`
	Title       string  `json:"title"`
	Hint        string  `json:"hint"`
	Done        bool    `json:"done"`
	DoneAtLabel *string `json:"doneAtLabel,omitempty"`
}

// CaregiverTaskDTO is the task list/detail payload (also returned by accept/reject-free writes).
type CaregiverTaskDTO struct {
	ID                string                 `json:"id"`
	OrderNo           string                 `json:"orderNo"`
	SkuName           string                 `json:"skuName"`
	PatientName       string                 `json:"patientName"`
	PatientLine       string                 `json:"patientLine"`
	PatientNote       string                 `json:"patientNote"`
	FamilyLine        string                 `json:"familyLine"`
	FamilyPhoneMasked string                 `json:"familyPhoneMasked"`
	HospitalName      string                 `json:"hospitalName"`
	Campus            string                 `json:"campus"`
	AddressLine       string                 `json:"addressLine"`
	TimeLabel         string                 `json:"timeLabel"`
	ScheduledStartAt  int64                  `json:"scheduledStartAt"`
	ScheduledEndAt    int64                  `json:"scheduledEndAt"`
	Status            string                 `json:"status"`
	StatusLabel       string                 `json:"statusLabel"`
	PayCents          int64                  `json:"payCents"`
	OrderPaidCents    int64                  `json:"orderPaidCents"`
	PlatformFeeCents  int64                  `json:"platformFeeCents"`
	CheckinAt         *int64                 `json:"checkinAt,omitempty"`
	CheckinDistanceM  *int                   `json:"checkinDistanceM,omitempty"`
	Tasks             []CaregiverTaskItemDTO `json:"tasks"`
	Photos            []ServicePhoto         `json:"photos"`
	Note              string                 `json:"note"`
	NotifyWay         string                 `json:"notifyWay"`
	HandoverNote      string                 `json:"handoverNote"`
	SignedAtLabel     string                 `json:"signedAtLabel"`
	HandoverSubmitted bool                   `json:"handoverSubmitted"`
	ReviewStars       *int                   `json:"reviewStars,omitempty"`
	ReviewText        *string                `json:"reviewText,omitempty"`
	History           bool                   `json:"history"`
	SettlementStatus  string                 `json:"settlementStatus"`
	Timeline          []OrderTimelineItem    `json:"timeline"`
	LocationLine      string                 `json:"locationLine"`
	DistanceM         int                    `json:"distanceM"`
}

// CaregiverTaskList is the GET /api/v1/caregiver/orders page payload (Android CaregiverTaskPage).
type CaregiverTaskList struct {
	Items      []CaregiverTaskDTO `json:"items"`
	NextCursor string             `json:"nextCursor"`
	HasMore    bool               `json:"hasMore"`
}

// RejectInput is the POST /api/v1/caregiver/offers/:id/reject body (Android RejectOfferRequest).
type RejectInput struct {
	Reason string `json:"reason"`
}

// RejectResult matches Android ApiMessage.
type RejectResult struct {
	Message string `json:"message"`
}
