package application

import (
	"context"
	"log"

	"guard-care/internal/shared/kernel/clock"
)

const (
	// autoConfirmAfterMs: PENDING_CONFIRM orders whose handover was submitted more than 24h ago are
	// confirmed automatically (docs/API契约 §2.4 "24h 自动确认由 Worker 执行").
	autoConfirmAfterMs = int64(24 * 60 * 60 * 1000)
	// autoConfirmBatch bounds one sweep so a backlog is drained over several ticks instead of one
	// long-running statement.
	autoConfirmBatch = 100
)

// OrderMaintenanceStore is the persistence surface of the worker's periodic rules. It lives in the
// order module; the worker process wires it to the order repository + transaction manager.
type OrderMaintenanceStore interface {
	// ExpireOffers marks OFFERED assignments whose expires_at <= now as EXPIRED and returns their
	// order ids (each order then goes back to DISPATCHING when it is still ASSIGNED).
	ExpireOffers(ctx context.Context, now int64, limit int) ([]OfferExpiry, error)
	// PendingAutoConfirm returns PENDING_CONFIRM orders whose service record was submitted before
	// the cutoff (submitted_at > 0 AND submitted_at <= cutoff).
	PendingAutoConfirm(ctx context.Context, cutoffMs int64, limit int) ([]AutoConfirmCandidate, error)
	// AutoConfirm transitions orderID PENDING_CONFIRM -> COMPLETED under the version guard and
	// inserts the SYSTEM status log in one transaction. ok=false means it lost a race.
	AutoConfirm(ctx context.Context, orderID string, expectedVersion int, nowMs int64) (bool, error)
}

type OfferExpiry struct {
	AssignmentID string
	OrderID      string
}

type AutoConfirmCandidate struct {
	OrderID   string
	Version   int
	OrderNo   string
	Submitted int64
}

// OrderMaintenanceService runs the time-driven order rules (PRE-32 / ISS-21). Each method is one
// idempotent sweep and safe to call on every worker tick.
type OrderMaintenanceService struct {
	store   OrderMaintenanceStore
	confirm func(ctx context.Context, orderID string) // completion hook (settlement accrual), optional
	now     func() int64
}

func NewOrderMaintenanceService(store OrderMaintenanceStore, confirm func(ctx context.Context, orderID string)) *OrderMaintenanceService {
	return &OrderMaintenanceService{store: store, confirm: confirm, now: clock.NowMillis}
}

// ExpireOffers: OFFERED -> EXPIRED past expires_at, and any order still ASSIGNED with no live offer
// goes back to DISPATCHING. Returns the number of assignments expired.
func (s *OrderMaintenanceService) ExpireOffers(ctx context.Context) (int, error) {
	now := s.now()
	expired, err := s.store.ExpireOffers(ctx, now, 200)
	if err != nil {
		return 0, err
	}
	if len(expired) > 0 {
		log.Printf("[worker] expired %d offers at %d", len(expired), now)
	}
	return len(expired), nil
}

// AutoConfirm: PENDING_CONFIRM orders older than 24h since handover submission are completed as
// SYSTEM (sys.timeout), then the settlement accrual hook runs outside the transaction.
func (s *OrderMaintenanceService) AutoConfirm(ctx context.Context) (int, error) {
	now := s.now()
	candidates, err := s.store.PendingAutoConfirm(ctx, now-autoConfirmAfterMs, autoConfirmBatch)
	if err != nil {
		return 0, err
	}
	done := 0
	for _, c := range candidates {
		ok, err := s.store.AutoConfirm(ctx, c.OrderID, c.Version, now)
		if err != nil {
			log.Printf("[worker] auto-confirm order=%s failed: %v", c.OrderID, err)
			continue
		}
		if !ok {
			continue // a family confirm or another worker won the race
		}
		if s.confirm != nil {
			s.confirm(ctx, c.OrderID)
		}
		done++
	}
	if done > 0 {
		log.Printf("[worker] auto-confirmed %d orders at %d", done, now)
	}
	return done, nil
}
