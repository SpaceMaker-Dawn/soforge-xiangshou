package bootstrap

import (
	"context"
	"log"

	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"

	orderapp "guard-care/internal/modules/order/application"
	orderinfra "guard-care/internal/modules/order/infrastructure"
	settlementapp "guard-care/internal/modules/settlement/application"
	settlementinfra "guard-care/internal/modules/settlement/infrastructure"
	"guard-care/internal/shared/integration/outbox"
)

// WorkerDeps is what cmd/worker needs from the wiring: the time-driven rules and their hooks.
// Building it here (not inside cmd/worker) keeps cmd/worker/main.go to config + start + loop.
type WorkerDeps struct {
	Orders *orderapp.OrderMaintenanceService
	// Outbox is the transactional outbox relay (docs/数据库设计.md §3.2, PRE-32). With no downstream
	// consumer wired yet the handler is a no-op that marks the event PUBLISHED; consumers plug in here.
	Outbox *outbox.RelayService
}

// NewWorkerDeps assembles the order maintenance service with the settlement accrual hook and the
// system-actor timestamps, so worker sweeps reuse the exact services the API uses.
func NewWorkerDeps(cfg *Config, db *gorm.DB, rdb *redis.Client) *WorkerDeps {
	settlementSvc := settlementapp.NewService(
		settlementinfra.NewRepo(db), nil, settlementinfra.NewRepo(db), nil,
		cfg.Settlement.PlatformFeeBps, cfg.Settlement.HoldDays,
	)
	orderRepo := orderinfra.NewRepo(db)
	maintenance := orderapp.NewOrderMaintenanceService(orderRepo, func(ctx context.Context, orderID string) {
		if err := settlementSvc.Accrue(ctx, orderID); err != nil {
			// Accrual failures are visible through the reconciliation/backfill entry (PRE-46).
			log.Printf("[worker] accrue order=%s failed: %v", orderID, err)
		}
	})
	relay := outbox.NewRelayService(outbox.NewGormStore(db), func(ctx context.Context, ev *outbox.Event) error {
		// The event has already been persisted (PENDING); today there is no subscriber beyond the DB
		// log, so the relay marks it PUBLISHED. Future subscribers (notification, analytics) plug in here.
		return nil
	})
	return &WorkerDeps{Orders: maintenance, Outbox: relay}
}
