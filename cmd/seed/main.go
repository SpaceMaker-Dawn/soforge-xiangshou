package main

import (
	"context"
	"encoding/json"
	"log"
	"strings"
	"time"

	"guard-care/internal/bootstrap"
	"guard-care/internal/devseed"
	"guard-care/internal/shared/kernel/clock"
)

func main() {
	cfg, err := bootstrap.Load()
	if err != nil {
		log.Fatalf("load config: %v", err)
	}
	if !cfg.IsDev() && !strings.EqualFold(cfg.App.Env, "staging") {
		log.Fatalf("cmd/seed is dev/staging only (current env=%s)", cfg.App.Env)
	}
	db, sqlDB, err := bootstrap.OpenDatabase(cfg)
	if err != nil {
		log.Fatalf("open database: %v", err)
	}
	defer sqlDB.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	sum, err := devseed.Run(ctx, db)
	if err != nil {
		log.Fatalf("seed failed: %v", err)
	}
	out, _ := json.Marshal(map[string]any{
		"env": cfg.App.Env, "insertedRows": sum.Inserted,
		"county": "青禾县", "orders": 10, "caregivers": 4, "generatedAt": clock.NowMillis(),
	})
	log.Printf("seed ok: %s", string(out))
}
