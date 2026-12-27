package bootstrap

import (
	"context"
	"log"
	"time"

	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"

	auditapp "guard-care/internal/modules/audit/application"
	auditinfra "guard-care/internal/modules/audit/infrastructure"
	caregiverapp "guard-care/internal/modules/caregiver/application"
	caregiverinfra "guard-care/internal/modules/caregiver/infrastructure"
	orderapp "guard-care/internal/modules/order/application"
	orderinfra "guard-care/internal/modules/order/infrastructure"
	paymentapp "guard-care/internal/modules/payment/application"
	paymentinfra "guard-care/internal/modules/payment/infrastructure"
	settlementapp "guard-care/internal/modules/settlement/application"
	settlementinfra "guard-care/internal/modules/settlement/infrastructure"
	"guard-care/internal/shared/integration/outbox"
	"guard-care/internal/shared/kernel/clock"
)

// WorkerDeps is what cmd/worker needs from the wiring: the time-driven rules and their hooks.
// Building it here (not inside cmd/worker) keeps cmd/worker/main.go to config + start + loop.
type WorkerDeps struct {
	Orders *orderapp.OrderMaintenanceService
	// Outbox is the transactional outbox relay (docs/数据库设计.md §3.2, PRE-32): the relay marks
	// PENDING rows PUBLISHED only after the stream publisher accepted them (T8).
	Outbox *outbox.RelayService
	// Streams (T8): publish claimed events to Redis Streams and consume them with per-type routing.
	Publisher *outbox.StreamPublisher
	Consumer  *outbox.StreamConsumer
	// Expiry (T7 / PRE-32): expiry scan writing SYSTEM sys.expire audits (deduped per day).
	Expiry *caregiverapp.ExpiryScanService
	// Reconcile (T9): end-of-day payment reconciliation for yesterday's bill date.
	Reconcile *ReconcileSweeper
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

	// T7/PRE-32: expiry scanner reusing the console ExpiringRepo; dedupe via Redis; audit writes go
	// through the same audit Service the API uses (SYSTEM sys.expire actor, 写入时快照).
	auditSvc := auditapp.NewService(auditinfra.NewAuditRepo(db))
	expiry := caregiverapp.NewExpiryScanService(
		caregiverinfra.NewExpiringRepo(db),
		&redisDedupe{RDB: rdb},
		&expiryAuditRecorder{audit: auditSvc},
	)

	// T8: the outbox relay publishes into the Redis Stream before marking PUBLISHED; a failed
	// stream write keeps the row PENDING (store retry/backoff), so「已发布」必然已入流.
	publisher := outbox.NewStreamPublisher(rdb)
	consumer := outbox.NewStreamConsumer(rdb, streamHandlers())
	relay := outbox.NewRelayService(outbox.NewGormStore(db), func(ctx context.Context, ev *outbox.Event) error {
		_, err := publisher.Publish(ctx, ev)
		return err
	})

	// T9: day-close reconciliation reuses the payment module's core (same numbers & audit semantics
	// as the admin endpoint; the SYSTEM sys.settle audit entry goes through the shared audit svc).
	reconSvc := paymentapp.NewService(paymentinfra.NewRepo(db), &paymentAuditAdapter{svc: auditSvc}, nil, nil,
		"worker-recon-enc", "worker-recon-webhook")

	return &WorkerDeps{Orders: maintenance, Outbox: relay, Publisher: publisher, Consumer: consumer,
		Expiry: expiry, Reconcile: &ReconcileSweeper{svc: reconSvc, dedupe: &redisDedupe{RDB: rdb}, now: clock.NowMillis}}
}

// streamHandlers routes the known event types. Unknown types are acked no-op inside the consumer.
func streamHandlers() map[string]outbox.EventHandler {
	return map[string]outbox.EventHandler{
		outbox.EventTypePaymentSucceeded: func(ctx context.Context, ev *outbox.Event) error {
			// 首版消费者：落日志（运维可见）。通知/分析订阅在此追加，不回写 outbox。
			log.Printf("[worker] event %s: aggregate=%s/%s paid", ev.EventType, ev.AggregateType, ev.AggregateID)
			return nil
		},
	}
}

// redisDedupe adapts go-redis to the caregiverapp.DedupeStore port (T7 idempotency).
type redisDedupe struct{ RDB *redis.Client }

func (d *redisDedupe) SetNX(ctx context.Context, key string, ttlMs int64) (bool, error) {
	return d.RDB.SetNX(ctx, key, 1, time.Duration(ttlMs)*time.Millisecond).Result()
}

func (d *redisDedupe) Delete(ctx context.Context, key string) error {
	return d.RDB.Del(ctx, key).Err()
}

// ReconcileSweeper runs the day-close reconciliation for yesterday (T9) through the same service
// core the admin endpoint uses; rows are upserts, so re-running a bill date is safe. The daily
// Redis lock keeps the sweep from rewriting recon rows (and audit) every 30s tick.
type ReconcileSweeper struct {
	svc    *paymentapp.Service
	dedupe *redisDedupe
	now    func() int64
}

// RunOnce reconciles yesterday for both channels (CST day boundary, YYYY-MM-DD format). It runs
// at most once per bill date: SetNX claims the day for 48h, and a failed channel run releases the
// claim only if BOTH channels failed (partial success is a completed run for the day).
func (s *ReconcileSweeper) RunOnce(ctx context.Context) (int, error) {
	if s.svc == nil {
		return 0, nil
	}
	cst := time.FixedZone("CST", 8*3600)
	yesterday := time.UnixMilli(s.now()).In(cst).AddDate(0, 0, -1).Format("2006-01-02")
	claim, err := s.dedupe.SetNX(ctx, "gc:worker:daily-recon:"+yesterday, 48*60*60*1000)
	if err != nil {
		return 0, err
	}
	if !claim {
		return 0, nil // already reconciled for this bill date
	}
	count := 0
	var firstErr error
	for _, ch := range []string{"WECHAT", "ALIPAY"} {
		if err := s.svc.RunSystemReconciliation(ctx, yesterday, ch); err != nil {
			log.Printf("[worker] reconcile %s %s failed: %v", yesterday, ch, err)
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		count++
	}
	if count == 0 && firstErr != nil {
		// both channels failed: release the claim so the next sweep retries the same bill date
		_ = s.dedupe.Delete(ctx, "gc:worker:daily-recon:"+yesterday)
		return 0, firstErr
	}
	return count, nil
}

// RunAll executes one full worker sweep: order maintenance, expiry scan, outbox relay, stream
// consumption and day-close reconciliation. cmd/worker calls this every tick.
func (d *WorkerDeps) RunAll(ctx context.Context) {
	if _, err := d.Orders.ExpireOffers(ctx); err != nil {
		log.Printf("[worker] expire offers failed: %v", err)
	}
	if _, err := d.Orders.AutoConfirm(ctx); err != nil {
		log.Printf("[worker] auto confirm failed: %v", err)
	}
	if d.Expiry != nil {
		if n, err := d.Expiry.Scan(ctx); err != nil {
			log.Printf("[worker] expiry scan failed: %v", err)
		} else if n > 0 {
			log.Printf("[worker] expiry scan notified %d expired compliance rows", n)
		}
	}
	if d.Outbox != nil {
		d.Outbox.RunLoopLogging(ctx)
	}
	if d.Consumer != nil {
		if n, err := d.Consumer.ReclaimPending(ctx); err != nil {
			log.Printf("[worker] stream pending reclaim failed: %v", err)
		} else if n > 0 {
			log.Printf("[worker] stream reclaimed %d pending events", n)
		}
		if n, err := d.Consumer.ConsumeOnce(ctx); err != nil {
			log.Printf("[worker] stream consume failed: %v", err)
		} else if n > 0 {
			log.Printf("[worker] stream consumed %d events", n)
		}
	}
	if d.Reconcile != nil {
		if n, err := d.Reconcile.RunOnce(ctx); err != nil {
			log.Printf("[worker] reconcile failed: %v", err)
		} else if n > 0 {
			log.Printf("[worker] reconciled %d channel(s) for yesterday", n)
		}
	}
}
