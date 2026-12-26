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
	// devseed (另一棒的写面) 不写 hospitals；围栏中心缺失时签到会被 43011 拒绝，故本棒在 cmd/seed 侧补种。
	hospitalRows, err := seedHospitals(ctx, db)
	if err != nil {
		log.Fatalf("seed hospitals: %v", err)
	}
	out, _ := json.Marshal(map[string]any{
		"env": cfg.App.Env, "insertedRows": sum.Inserted,
		"county": "青禾县", "orders": 10, "caregivers": 4, "hospitals": hospitalRows,
		"generatedAt": clock.NowMillis(),
	})
	log.Printf("seed ok: %s", string(out))
}
