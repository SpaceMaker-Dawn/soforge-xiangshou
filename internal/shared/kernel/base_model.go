package kernel

import (
	"gorm.io/gorm"

	"guard-care/internal/shared/kernel/clock"
	"guard-care/internal/shared/kernel/id"
)

// BaseModel is embedded by business tables.
// ID: ULID(26); CreatedAt/UpdatedAt/DeletedAt: Unix milliseconds (0 means not deleted).
type BaseModel struct {
	ID        string `gorm:"column:id;type:char(26);primaryKey" json:"id"`
	CreatedAt int64  `gorm:"column:created_at;type:bigint;not null;default:0" json:"createdAt"`
	UpdatedAt int64  `gorm:"column:updated_at;type:bigint;not null;default:0" json:"updatedAt"`
	DeletedAt int64  `gorm:"column:deleted_at;type:bigint;not null;default:0;index" json:"deletedAt"`
}

func (m *BaseModel) BeforeCreate(_ *gorm.DB) error {
	now := clock.NowMillis()
	if m.ID == "" {
		m.ID = id.New()
	}
	if m.CreatedAt == 0 {
		m.CreatedAt = now
	}
	m.UpdatedAt = now
	m.DeletedAt = 0
	return nil
}

func (m *BaseModel) BeforeUpdate(_ *gorm.DB) error {
	m.UpdatedAt = clock.NowMillis()
	return nil
}

// MarkDeleted sets soft-delete columns explicitly.
func (m *BaseModel) MarkDeleted(nowMs int64) {
	m.DeletedAt = nowMs
	m.UpdatedAt = nowMs
}
