package application

// Fulfilment write-surface payloads (接单端 B 段 /api/v1/caregiver/orders/:id/*).
// Field names follow packages/android/data/src/main/kotlin/com/guardcare/data/model/Models.kt
// (CheckinRequest / TaskItemUpdateRequest / HandoverRequest / IncidentRequest / LocationPoint)
// and the storage contract is docs/数据库设计.md §3.6.

// CheckinInput is POST /api/v1/caregiver/orders/:id/checkin (Android CheckinRequest).
// distanceM is accepted for comparison/logging only: the gate always uses the distance the server
// recomputes from lat/lng, never the client-reported value. orderId is taken from the path.
type CheckinInput struct {
	Lat         float64 `json:"lat"`
	Lng         float64 `json:"lng"`
	AccuracyM   int     `json:"accuracyM"`
	DistanceM   int     `json:"distanceM"`
	PhotoFileID string  `json:"photoFileId"`
}

// TaskItemInput is POST /api/v1/caregiver/orders/:id/tasks/:taskId (Android TaskItemUpdateRequest).
// Note carries the service note: the task-note endpoint was merged into this one (PRE-4 定稿).
type ServiceNoteInput struct {
	Note string `json:"note"`
}

type TaskItemInput struct {
	Done        bool   `json:"done"`
	Note        string `json:"note"`
	PhotoFileID string `json:"photoFileId"`
}

// HandoverInput is POST /api/v1/caregiver/orders/:id/records (Android HandoverRequest).
type HandoverInput struct {
	Note      string `json:"note"`
	NotifyWay string `json:"notifyWay"`
}

// LocationBatchInput is POST /api/v1/caregiver/orders/:id/locations (Android LocationBatchRequest).
type LocationBatchInput struct {
	Points []LocationPointInput `json:"points"`
}

// LocationPointInput is one sampled fix (Android LocationPoint). atMs is the sample time; the
// server stores it as recorded_at and stamps received_at itself.
type LocationPointInput struct {
	Lat       float64 `json:"lat"`
	Lng       float64 `json:"lng"`
	AtMs      int64   `json:"atMs"`
	AccuracyM int     `json:"accuracyM"`
}

// MessageResult is the Android ApiMessage payload ({message}); used by the location batch upload.
type MessageResult struct {
	Message string `json:"message"`
}

// ServiceRecordRow mirrors one service_records row (docs/数据库设计.md §3.6).
type ServiceRecordRow struct {
	ID                string
	OrderID           string
	CaregiverID       string
	Status            string
	CheckinAt         int64
	CheckoutAt        int64
	CheckinLat        float64
	CheckinLng        float64
	CheckinAccuracyM  int
	CheckinDistanceM  int
	FenceChecked      bool
	SubmittedAt       int64
	FamilyConfirmedAt int64
	TasksRaw          string
	Note              string
	HandoverNote      string
	NotifyWay         string
	CreatedAt         int64
	UpdatedAt         int64
}

// TaskItem is one entry of service_records.tasks. DoneAt is written by the server only.
type TaskItem struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Hint   string `json:"hint,omitempty"`
	Done   bool   `json:"done"`
	DoneAt int64  `json:"doneAt,omitempty"`
}

// FenceCentreRow is the check-in geofence centre resolved from hospital master data.
type FenceCentreRow struct {
	ID   string
	Name string
	Lat  float64
	Lng  float64
}

// LocationInsertRow is one accepted point for order_locations (append-only).
type LocationInsertRow struct {
	ID          string
	OrderID     string
	RecordID    string
	CaregiverID string
	Lat         float64
	Lng         float64
	AccuracyM   int
	RecordedAt  int64
	ReceivedAt  int64
	CreatedAt   int64
}

// CaregiverStatusCheckedIn / CaregiverStatusSubmitted are the service_records.status values
// (CHECK constraint in migrations/000001_init.up.sql).
const (
	StatusRecordCheckedIn = "CHECKED_IN"
	StatusRecordSubmitted = "SUBMITTED"
)
