package application

import (
	"context"

	"guard-care/internal/shared/kernel/clock"
)

// ExpiringItem is one row of the console "expiring soon" list (GET /api/v1/admin/compliance/expiring).
// It moved out of caregiver/infrastructure with ExpiringService (2026-12-27 governance batch): the
// handler must depend on the application layer, and infrastructure keeps only the SQL read.
type ExpiringItem struct {
	Source    string `json:"source"`
	OwnerType string `json:"ownerType"`
	OwnerID   string `json:"ownerId"`
	OwnerName string `json:"ownerName"`
	CountyID  string `json:"countyId"`
	Type      string `json:"type"`
	ExpiresAt int64  `json:"expiresAt"`
	DaysLeft  int    `json:"daysLeft"`
	Expired   bool   `json:"expired"`
}

// ExpiringRepo lists credentials, partner licenses and vehicle insurance expiring before deadline.
type ExpiringRepo interface {
	List(ctx context.Context, countyID, source string, deadline, now int64) ([]ExpiringItem, error)
}

// ExpiringService backs GET /api/v1/admin/compliance/expiring (DataScope applied by the handler).
type ExpiringService struct {
	repo ExpiringRepo
	now  func() int64
}

func NewExpiringService(repo ExpiringRepo) *ExpiringService {
	return &ExpiringService{repo: repo, now: clock.NowMillis}
}

// List clamps the window to 1..180 days (default 30) and delegates to the repository.
func (s *ExpiringService) List(ctx context.Context, countyID, source string, days int) ([]ExpiringItem, error) {
	if days <= 0 {
		days = 30
	}
	if days > 180 {
		days = 180
	}
	now := s.now()
	deadline := now + int64(days)*24*60*60*1000
	return s.repo.List(ctx, countyID, source, deadline, now)
}
