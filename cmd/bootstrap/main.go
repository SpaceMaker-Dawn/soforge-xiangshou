package main

import (
	"context"
	"encoding/json"
	"log"
	"os"

	"guard-care/internal/bootstrap"
	iamapp "guard-care/internal/modules/iam/application"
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

	svc, err := bootstrap.NewBootstrapService(cfg, db)
	if err != nil {
		log.Fatalf("init bootstrap service: %v", err)
	}
	res, err := svc.Run(context.Background(), iamapp.BootstrapOptions{
		Username: os.Getenv("GC_BOOTSTRAP_ADMIN_USERNAME"),
		Email:    os.Getenv("GC_BOOTSTRAP_ADMIN_EMAIL"),
		Phone:    os.Getenv("GC_BOOTSTRAP_ADMIN_PHONE"),
		Password: os.Getenv("GC_BOOTSTRAP_ADMIN_PASSWORD"),
	})
	if err != nil {
		log.Fatalf("bootstrap failed: %v", err)
	}
	// platform_fee_settings 的首次 seed：表里已有活行时什么都不做，
	// 所以重跑 cmd/bootstrap 不会把运营在工作台调过的费率冲回 config.yaml 缺省值。
	feeSeeded, err := bootstrap.NewSettlementFeeService(cfg, db).SeedFeeConfig(context.Background())
	if err != nil {
		log.Fatalf("seed platform fee config: %v", err)
	}

	out, _ := json.Marshal(map[string]any{
		"systemActorsSeeded": res.SystemActorsSeeded,
		"feeConfigSeeded":    feeSeeded,
		"adminCreated":       res.AdminCreated,
		"adminId":            res.AdminID,
		"adminUsername":      res.AdminUsername,
		"adminEmail":         res.AdminEmail,
	})
	log.Printf("bootstrap ok: %s", string(out))
}
