package main

import (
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
	_, sqlDB, err := bootstrap.OpenDatabase(cfg)
	if err != nil {
		log.Fatalf("open database: %v", err)
	}
	defer sqlDB.Close()
	rdb, err := bootstrap.OpenRedis(cfg)
	if err != nil {
		log.Fatalf("open redis: %v", err)
	}
	defer rdb.Close()

	log.Printf("guard-care worker started (env=%s); no background tasks are registered in this auth slice", cfg.App.Env)
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	ticker := time.NewTicker(60 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-sigCh:
			log.Printf("guard-care worker shutting down")
			return
		case <-ticker.C:
			log.Printf("guard-care worker idle: outbox/stream consumers not implemented in this slice")
		}
	}
}
