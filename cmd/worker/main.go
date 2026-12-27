package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"guard-care/internal/bootstrap"
)

func main() {
	cfg, err := bootstrap.Load()
	if err != nil {
		log.Fatalf("load config: %v", err)
	}
	db, sqlDB, err := bootstrap.OpenDatabase(cfg)
	if err != nil {
		log.Fatalf("open database: %v", err)
	}
	defer sqlDB.Close()
	rdb, err := bootstrap.OpenRedis(cfg)
	if err != nil {
		log.Fatalf("open redis: %v", err)
	}
	defer rdb.Close()

	deps := bootstrap.NewWorkerDeps(cfg, db, rdb)
	log.Printf("guard-care worker started (env=%s): offer expiry + 24h auto-confirm + outbox relay sweeps every 30s", cfg.App.Env)

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	ctx := context.Background()
	sweep := func() {
		if _, err := deps.Orders.ExpireOffers(ctx); err != nil {
			log.Printf("[worker] expire offers failed: %v", err)
		}
		if _, err := deps.Orders.AutoConfirm(ctx); err != nil {
			log.Printf("[worker] auto confirm failed: %v", err)
		}
		if deps.Outbox != nil {
			deps.Outbox.RunLoopLogging(ctx)
		}
	}
	// one sweep right away so a restart does not wait a full tick
	sweep()
	for {
		select {
		case <-sigCh:
			log.Printf("guard-care worker shutting down")
			return
		case <-ticker.C:
			sweep()
		}
	}
}
