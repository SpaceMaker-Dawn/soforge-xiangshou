// Package outbox is the transactional outbox shared by every module (docs/数据库设计.md §3.2,
// docs/后端DDD架构.md §7): an event row is written in the same DB transaction as the business
// tables, and the worker relay later moves PENDING rows to PUBLISHED (or FAILED after retries).
//
// The table is append-only: no updated_at / deleted_at. The relay claims rows with
// `FOR UPDATE SKIP LOCKED` so multiple worker replicas never process the same event twice.
package outbox

import (
	"context"
	"encoding/json"
	"errors"

	"guard-care/internal/shared/kernel/clock"
	"guard-care/internal/shared/kernel/id"
)

// Event statuses.
const (
	StatusPending   = "PENDING"
	StatusPublished = "PUBLISHED"
	StatusFailed    = "FAILED"
)

// Event types published on the stream (consumers route on these; unknown types are no-op acked).
const (
	// EventTypePaymentSucceeded is written in the payment webhook transaction (T8): the order just
	// turned PAID. Consumers: notification (订单支付成功推送) / analytics.
	EventTypePaymentSucceeded = "payment.succeeded"
)

// MaxAttempts is the delivery budget before an event moves to FAILED (operator-visible, never retried automatically).
const MaxAttempts = 5

// Event is one outbox row. Payload is the JSON document consumers parse.
type Event struct {
	ID            string `gorm:"column:id"`
	AggregateType string `gorm:"column:aggregate_type"`
	AggregateID   string `gorm:"column:aggregate_id"`
	EventType     string `gorm:"column:event_type"`
	Payload       []byte `gorm:"column:payload"`
	Status        string `gorm:"column:status"`
	Attempts      int    `gorm:"column:attempts"`
	AvailableAt   int64  `gorm:"column:available_at"`
	PublishedAt   int64  `gorm:"column:published_at"`
	CreatedAt     int64  `gorm:"column:created_at"`
}

// New builds a fresh PENDING event available immediately. The caller decides whether to pass it to
// Store.Enqueue (own transaction) or Store.EnqueueTx (inside a business transaction).
func New(aggregateType, aggregateID, eventType string, payload any, nowMs int64) (*Event, error) {
	if aggregateType == "" || aggregateID == "" || eventType == "" {
		return nil, errors.New("outbox: aggregateType, aggregateID and eventType are required")
	}
	raw := []byte("{}")
	if payload != nil {
		b, err := json.Marshal(payload)
		if err != nil {
			return nil, err
		}
		raw = b
	}
	if nowMs == 0 {
		nowMs = clock.NowMillis()
	}
	return &Event{
		ID: id.New(), AggregateType: aggregateType, AggregateID: aggregateID, EventType: eventType,
		Payload: raw, Status: StatusPending, Attempts: 0, AvailableAt: nowMs, CreatedAt: nowMs,
	}, nil
}

// Handler receives one claimed event. Returning an error increases attempts and schedules a retry
// (until MaxAttempts, then FAILED). Returning nil marks the event PUBLISHED.
type Handler func(ctx context.Context, ev *Event) error

// Store is the persistence port. EnqueueTx takes the transaction handle (a *gorm.DB in production,
// typed as any in this port so the shared kernel never imports an ORM): calling it with the
// business transaction handle is what makes the event row atomic with the business rows.
type Store interface {
	Enqueue(ctx context.Context, ev *Event) error
	EnqueueTx(tx any, ev *Event) error
	// ClaimPending claims up to limit PENDING rows whose available_at <= nowMs, locking them with
	// FOR UPDATE SKIP LOCKED, and calls handle for each inside the same transaction. A handler error
	// schedules retry / FAILED; a success marks PUBLISHED. Returns the number of events processed.
	Relay(ctx context.Context, nowMs int64, limit int, handle Handler) (processed int, err error)
	// PurgePublished deletes PUBLISHED rows created before cutoffMs and returns how many were removed.
	PurgePublished(ctx context.Context, cutoffMs int64) (int64, error)
}
