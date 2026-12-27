package outbox

import (
	"context"
	"log"

	"guard-care/internal/shared/kernel/clock"
)

// Handler is configured by the caller (worker wiring); with no downstream consumer yet the handler
// is a no-op that marks the event published, so the relay is a working pipeline and a future
// consumer only replaces the handler (docs/后端DDD架构.md §7 "首版如果暂不引入 Streams … 在应用内同步/异步处理").

// RelayService is the worker-side runner over a Store: it relays pending events through a handler
// and purges old PUBLISHED rows (retention 30 days, docs/数据库设计.md §6).
type RelayService struct {
	store     Store
	handler   Handler
	now       func() int64
	retention int64 // milliseconds a PUBLISHED row is kept before purge
}

// DefaultPublishedRetention is the 30-day retention of PUBLISHED events.
const DefaultPublishedRetention = int64(30 * 24 * 60 * 60 * 1000)

func NewRelayService(store Store, handler Handler) *RelayService {
	return &RelayService{store: store, handler: handler, now: clock.NowMillis, retention: DefaultPublishedRetention}
}

// SetClock overrides the clock in tests.
func (r *RelayService) SetClock(now func() int64) { r.now = now }

// SetRetention overrides the PUBLISHED retention in tests.
func (r *RelayService) SetRetention(ms int64) { r.retention = ms }

// RunOnce relays one batch. Returns how many events the store claimed (processed) and an error if
// the store itself failed (a handler error is absorbed by the store as retry/FAILED, not returned).
func (r *RelayService) RunOnce(ctx context.Context) (int, error) {
	if r.store == nil || r.handler == nil {
		return 0, nil
	}
	return r.store.Relay(ctx, r.now(), 100, r.handler)
}

// Purge removes PUBLISHED rows older than the retention window.
func (r *RelayService) Purge(ctx context.Context) (int64, error) {
	if r.store == nil {
		return 0, nil
	}
	return r.store.PurgePublished(ctx, r.now()-r.retention)
}

// RunLoopLogging is used by cmd/worker: log each relay failure once per tick instead of spamming.
func (r *RelayService) RunLoopLogging(ctx context.Context) {
	if n, err := r.RunOnce(ctx); err != nil {
		log.Printf("[worker] outbox relay failed: %v", err)
	} else if n > 0 {
		log.Printf("[worker] outbox relayed %d events", n)
	}
	if n, err := r.Purge(ctx); err != nil {
		log.Printf("[worker] outbox purge failed: %v", err)
	} else if n > 0 {
		log.Printf("[worker] outbox purged %d published events", n)
	}
}
