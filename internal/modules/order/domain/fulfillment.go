package domain

import (
	"strings"

	"guard-care/internal/shared/kernel/geo"
)

// Fulfilment constants (docs/数据库设计.md §3.6, docs/工程规范与约定.md §3.3 / §8).
const (
	// CheckinRadiusMeters is the arrival geofence: "签到 500m 校验" (docs/守伴-项目架构文档.md §履约).
	// It is a documented constant, not a config key: config/config.yaml has no fulfilment section yet.
	CheckinRadiusMeters = 500
)

// CheckinPath returns the statuses an order walks through when the caregiver checks in.
// design/caregiver/index.html:648 allows check-in from 「前往」 or 「已接单」, and the caregiver contract
// has no separate "departed" endpoint, so an ACCEPTED order takes the EN_ROUTE hop inside the same
// transaction. The hops stay on the documented edges of `transitions` (§5.2 of
// docs/守伴-项目架构文档.md), which keeps the state machine itself un-widened.
func CheckinPath(status string) ([]Status, bool) {
	switch Status(status) {
	case StatusAccepted:
		return []Status{StatusEnRoute, StatusInService}, true
	case StatusEnRoute:
		return []Status{StatusInService}, true
	}
	return nil, false
}

// StatusTaskItemAllowed reports whether task items may still be progressed.
// Only the live service window is writable; PENDING_CONFIRM and terminal states are read-only.
func StatusTaskItemAllowed(status string) bool {
	return status == string(StatusInService)
}

// LocationWindow is the server-side collection window for uploaded location points.
// Only points inside [FromMs, UntilMs] are persisted; anything else is rejected without storage.
type LocationWindow struct {
	FromMs  int64
	UntilMs int64
	Active  bool
}

// MaxLocationWindowFutureMs tolerates device clock skew for points reported "now".
const MaxLocationWindowFutureMs = int64(2 * 60 * 1000)

// LocationRetentionMs is the 90-day retention from docs/数据库设计.md §5; points older than that
// are refused at intake so the sweep job never has to interpret them.
const LocationRetentionMs = int64(90 * 24 * 60 * 60 * 1000)

// MaxLocationBatch caps one upload; the app batches background fixes and must not stream unbounded.
const MaxLocationBatch = 200

// NewLocationWindow derives the collection window from the fulfilment record:
// from check-in until handover submission (or "now" plus skew while the service is live).
// A record without a check-in has no window at all: location collection starts on arrival.
func NewLocationWindow(checkinAt, submittedAt, nowMs int64) LocationWindow {
	if checkinAt <= 0 {
		return LocationWindow{}
	}
	upper := nowMs + MaxLocationWindowFutureMs
	if submittedAt > 0 && submittedAt < upper {
		upper = submittedAt
	}
	lower := checkinAt - MaxLocationWindowFutureMs
	if floor := nowMs - LocationRetentionMs; floor > lower {
		lower = floor
	}
	return LocationWindow{FromMs: lower, UntilMs: upper, Active: true}
}

// Contains reports whether a sampled point may be stored.
func (w LocationWindow) Contains(atMs int64) bool {
	return w.Active && atMs >= w.FromMs && atMs <= w.UntilMs
}

// FenceVerdict is the outcome of the server-side geofence evaluation for a check-in.
type FenceVerdict struct {
	DistanceMeters int
	Checked        bool // false when no service coordinate is on record: the fence could not be evaluated
	Inside         bool
	CentreName     string
}

// EvaluateFence computes the distance from the reported point to the service place.
// centreFound=false means the hospital has no coordinates stored. Since C 段 the caller must refuse
// the check-in with 43011 in that case (docs/工程规范与约定.md §3.3): the earlier degraded pass-through
// let an arrival claim through with fence_checked=false, which made the fence untestable for any order
// whose hospital master data was not yet collected. EvaluateFence itself stays a pure computation and
// reports Checked=false without inventing a distance.
func EvaluateFence(centreFound bool, centreLat, centreLng, pointLat, pointLng float64, centreName string) FenceVerdict {
	if !geo.ValidCoordinates(pointLat, pointLng) {
		return FenceVerdict{CentreName: strings.TrimSpace(centreName)}
	}
	verdict := FenceVerdict{CentreName: strings.TrimSpace(centreName)}
	if !centreFound || !geo.ValidCoordinates(centreLat, centreLng) {
		return verdict
	}
	verdict.DistanceMeters = geo.DistanceMeters(centreLat, centreLng, pointLat, pointLng)
	verdict.Checked = true
	verdict.Inside = verdict.DistanceMeters <= CheckinRadiusMeters
	return verdict
}
