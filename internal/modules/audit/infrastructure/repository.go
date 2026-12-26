package infrastructure

import (
	"context"
	"errors"

	"gorm.io/gorm"

	auditapp "guard-care/internal/modules/audit/application"
)

type AuditLogModel struct {
	ID         string `gorm:"column:id;type:char(26);primaryKey"`
	ActorType  string `gorm:"column:actor_type;size:16;not null"`
	ActorID    string `gorm:"column:actor_id;size:32;not null"`
	ActorName  string `gorm:"column:actor_name;size:64;not null;default:''"`
	Action     string `gorm:"column:action;size:64;not null"`
	Resource   string `gorm:"column:resource;size:48;not null"`
	ResourceID string `gorm:"column:resource_id;size:64;not null;default:''"`
	CountyID   string `gorm:"column:county_id;type:char(26);not null;default:''"`
	RequestID  string `gorm:"column:request_id;size:64;not null;default:''"`
	IP         string `gorm:"column:ip;size:64;not null;default:''"`
	Detail     string `gorm:"column:detail;type:jsonb;not null;default:'{}'"`
	CreatedAt  int64  `gorm:"column:created_at;not null"`
}

func (AuditLogModel) TableName() string { return "audit_logs" }

type AuditRepo struct{ DB *gorm.DB }

func NewAuditRepo(db *gorm.DB) *AuditRepo { return &AuditRepo{DB: db} }

func (r *AuditRepo) Insert(ctx context.Context, item auditapp.Item) error {
	m := &AuditLogModel{
		ID: item.ID, ActorType: item.ActorType, ActorID: item.ActorID, ActorName: item.ActorName,
		Action: item.Action, Resource: item.Resource, ResourceID: item.ResourceID, CountyID: item.CountyID,
		RequestID: item.RequestID, IP: item.IP, Detail: item.DetailJSON, CreatedAt: item.CreatedAt,
	}
	return r.DB.WithContext(ctx).Create(m).Error
}

func (r *AuditRepo) List(ctx context.Context, countyID, actorType, cursor string, limit int) ([]auditapp.Item, string, bool, error) {
	q := r.DB.WithContext(ctx).Model(&AuditLogModel{})
	if countyID != "" {
		q = q.Where("county_id = ?", countyID)
	}
	if actorType != "" {
		q = q.Where("actor_type = ?", actorType)
	}
	if cursor != "" {
		var cur AuditLogModel
		if err := r.DB.WithContext(ctx).Where("id = ?", cursor).First(&cur).Error; err == nil {
			q = q.Where("(created_at < ?) OR (created_at = ? AND id < ?)", cur.CreatedAt, cur.CreatedAt, cur.ID)
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, "", false, err
		}
	}
	var rows []AuditLogModel
	if err := q.Order("created_at DESC, id DESC").Limit(limit + 1).Find(&rows).Error; err != nil {
		return nil, "", false, err
	}
	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}
	items := make([]auditapp.Item, 0, len(rows))
	for _, m := range rows {
		items = append(items, auditapp.Item{
			ID: m.ID, ActorType: m.ActorType, ActorID: m.ActorID, ActorName: m.ActorName,
			Action: m.Action, Resource: m.Resource, ResourceID: m.ResourceID, CountyID: m.CountyID,
			RequestID: m.RequestID, IP: m.IP, DetailJSON: m.Detail, CreatedAt: m.CreatedAt,
		})
	}
	nextCursor := ""
	if hasMore && len(items) > 0 {
		nextCursor = items[len(items)-1].ID
	}
	return items, nextCursor, hasMore, nil
}
