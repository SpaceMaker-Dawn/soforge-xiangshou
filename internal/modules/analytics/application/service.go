package application

import (
	"context"
	"time"

	"guard-care/internal/shared/kernel/clock"
)

type Overview struct {
	CountyID         string `json:"countyId"`
	Date             string `json:"date"`
	StaffTotal       int64  `json:"staffTotal"`
	StaffActive      int64  `json:"staffActive"`
	SystemActorCount int64  `json:"systemActorCount"`
	CaregiversActive int64  `json:"caregiversActive"`
	PendingDispatch  int64  `json:"pendingDispatch"`
	InServiceOrders  int64  `json:"inServiceOrders"`
	OpenIncidents    int64  `json:"openIncidents"`
	TodayOrders      int64  `json:"todayOrders"`
	TodayGmvCents    int64  `json:"todayGmvCents"`
	GeneratedAt      int64  `json:"generatedAt"`
}

type Repository interface {
	Overview(ctx context.Context, countyID string, startMs, endMs int64) (Overview, error)
}

type Service struct {
	repo Repository
}

func NewService(repo Repository) *Service { return &Service{repo: repo} }

func (s *Service) Overview(ctx context.Context, countyID, date string) (Overview, error) {
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		loc = time.FixedZone("CST", 8*3600)
	}
	nowMs := clock.NowMillis()
	now := time.UnixMilli(nowMs).In(loc)
	day := now
	if date != "" {
		if parsed, err := time.ParseInLocation("2006-01-02", date, loc); err == nil {
			day = parsed
		}
	}
	start := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, loc)
	end := start.Add(24 * time.Hour)
	out, err := s.repo.Overview(ctx, countyID, start.UnixMilli(), end.UnixMilli())
	if err != nil {
		return Overview{}, err
	}
	out.CountyID = countyID
	out.Date = start.Format("2006-01-02")
	out.GeneratedAt = nowMs
	return out, nil
}
