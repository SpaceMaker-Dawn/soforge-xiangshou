package application

import (
	"context"
	"encoding/json"

	"guard-care/internal/shared/kernel/actor"
	"guard-care/internal/shared/kernel/clock"
	"guard-care/internal/shared/kernel/errs"
	"guard-care/internal/shared/kernel/id"
)

type Entry struct {
	Actor      actor.Actor
	Action     string
	Resource   string
	ResourceID string
	CountyID   string
	RequestID  string
	IP         string
	Detail     map[string]any
}

type Item struct {
	ID         string
	ActorType  string
	ActorID    string
	ActorName  string
	Action     string
	Resource   string
	ResourceID string
	CountyID   string
	RequestID  string
	IP         string
	DetailJSON string
	CreatedAt  int64
}

type Repository interface {
	Insert(ctx context.Context, item Item) error
	List(ctx context.Context, countyID, actorType, cursor string, limit int) ([]Item, string, bool, error)
}

type Service struct {
	repo Repository
}

func NewService(repo Repository) *Service { return &Service{repo: repo} }

func (s *Service) Record(ctx context.Context, e Entry) error {
	detail := "{}"
	if len(e.Detail) > 0 {
		b, err := json.Marshal(e.Detail)
		if err != nil {
			return err
		}
		detail = string(b)
	}
	item := Item{
		ID: id.New(), ActorType: string(e.Actor.Type), ActorID: e.Actor.ID, ActorName: e.Actor.Name,
		Action: e.Action, Resource: e.Resource, ResourceID: e.ResourceID, CountyID: e.CountyID,
		RequestID: e.RequestID, IP: e.IP, DetailJSON: detail, CreatedAt: clock.NowMillis(),
	}
	return s.repo.Insert(ctx, item)
}

// List returns audit entries within the resolved DataScope county ("" = all counties, platform_admin only).
func (s *Service) List(ctx context.Context, countyID, actorType, cursor string, limit int) ([]Item, string, bool, error) {
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	if actorType != "" {
		switch actor.Type(actorType) {
		case actor.TypeStaff, actor.TypeCustomer, actor.TypeCaregiver, actor.TypeSystem:
		default:
			return nil, "", false, errs.Validation("actorType 不合法", nil)
		}
	}
	return s.repo.List(ctx, countyID, actorType, cursor, limit)
}
