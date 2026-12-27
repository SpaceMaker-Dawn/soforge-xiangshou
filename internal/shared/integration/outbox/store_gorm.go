package outbox

import (
	"context"
	"time"

	"gorm.io/gorm"
)

// GormStore is the PostgreSQL implementation backed by outbox_events (migrations/000001_init.up.sql).
type GormStore struct{ DB *gorm.DB }

func NewGormStore(db *gorm.DB) *GormStore { return &GormStore{DB: db} }

const insertSQL = `INSERT INTO outbox_events
	(id, aggregate_type, aggregate_id, event_type, payload, status, attempts, available_at, published_at, created_at)
	VALUES (?, ?, ?, ?, CAST(? AS JSONB), ?, ?, ?, ?, ?)`

func (s *GormStore) Enqueue(ctx context.Context, ev *Event) error {
	return s.EnqueueTx(s.DB.WithContext(ctx), ev)
}

func (s *GormStore) EnqueueTx(tx any, ev *Event) error {
	db, ok := tx.(*gorm.DB)
	if !ok || db == nil {
		db = s.DB
	}
	payload := string(ev.Payload)
	if payload == "" {
		payload = "{}"
	}
	return db.Exec(insertSQL, ev.ID, ev.AggregateType, ev.AggregateID, ev.EventType, payload,
		ev.Status, ev.Attempts, ev.AvailableAt, ev.PublishedAt, ev.CreatedAt).Error
}

// Relay claims PENDING rows with SKIP LOCKED in a single transaction; each row is handled and updated
// in place. A handler error does not abort the batch: the row stays PENDING with an exponential
// backoff (or FAILED at MaxAttempts) so one poisoned event cannot stall the stream.
func (s *GormStore) Relay(ctx context.Context, nowMs int64, limit int, handle Handler) (int, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	processed := 0
	err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var rows []Event
		if err := tx.Raw(`SELECT id, aggregate_type, aggregate_id, event_type, payload::text AS payload,
				status, attempts, available_at, published_at, created_at
			FROM outbox_events
			WHERE status = 'PENDING' AND available_at <= ?
			ORDER BY id
			LIMIT ?
			FOR UPDATE SKIP LOCKED`, nowMs, limit).Scan(&rows).Error; err != nil {
			return err
		}
		for i := range rows {
			ev := &rows[i]
			processed++
			if herr := handle(ctx, ev); herr != nil {
				attempts := ev.Attempts + 1
				if attempts >= MaxAttempts {
					if err := tx.Exec(`UPDATE outbox_events SET status = 'FAILED', attempts = ? WHERE id = ?`,
						attempts, ev.ID).Error; err != nil {
						return err
					}
					continue
				}
				backoff := time.Duration(1<<uint(attempts-1)) * 30 * time.Second
				if err := tx.Exec(`UPDATE outbox_events SET attempts = ?, available_at = ? WHERE id = ?`,
					attempts, nowMs+int64(backoff/time.Millisecond), ev.ID).Error; err != nil {
					return err
				}
				continue
			}
			if err := tx.Exec(`UPDATE outbox_events SET status = 'PUBLISHED', attempts = attempts + 1, published_at = ? WHERE id = ?`,
				nowMs, ev.ID).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return processed, nil
}

func (s *GormStore) PurgePublished(ctx context.Context, cutoffMs int64) (int64, error) {
	res := s.DB.WithContext(ctx).Exec(`DELETE FROM outbox_events WHERE status = 'PUBLISHED' AND created_at < ?`, cutoffMs)
	return res.RowsAffected, res.Error
}
