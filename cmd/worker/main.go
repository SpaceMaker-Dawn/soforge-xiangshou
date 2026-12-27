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
	log.Printf("guard-care worker started (env=%s): offers/auto-confirm + expiry scan + outbox relay/streams + day-close reconcile, sweeps every 30s", cfg.App.Env)

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	// one sweep right away so a restart does not wait a full tick
	deps.RunAll(ctx)
	for {
		select {
		case <-sigCh:
			log.Printf("guard-care worker shutting down")
			return
		case <-ticker.C:
			deps.RunAll(ctx)
		}
	}
}
