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
	// GC_RESET_DEV=1 is the development/test "clean start": wipe casbin_rule and re-seed from
	// config/casbin/policy.csv so every test run begins from a deterministic permission state.
	// Production must never set it (cmd/bootstrap is not an API request path).
	// T18（docs/待办清单 T18，2026-12-27）：部署规范之外的代码级硬保护——非 dev 环境强制忽略并告警，
	// 防止误配的环境变量在生产清空 casbin_rule（权限态）后重种。
	resetDev := os.Getenv("GC_RESET_DEV") == "1"
	if resetDev && !cfg.IsDev() {
		log.Printf("[warn] 环境非 dev（env=%s），已强制忽略 GC_RESET_DEV=1（T18 硬保护：生产禁止重置 Casbin 策略）", cfg.App.Env)
		resetDev = false
	}
	res, err := svc.Run(context.Background(), iamapp.BootstrapOptions{
		Username:      os.Getenv("GC_BOOTSTRAP_ADMIN_USERNAME"),
		Email:         os.Getenv("GC_BOOTSTRAP_ADMIN_EMAIL"),
		Phone:         os.Getenv("GC_BOOTSTRAP_ADMIN_PHONE"),
		Password:      os.Getenv("GC_BOOTSTRAP_ADMIN_PASSWORD"),
		ResetPolicies: resetDev,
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
		"policiesReset":      res.PoliciesReset,
		"feeConfigSeeded":    feeSeeded,
		"adminCreated":       res.AdminCreated,
		"adminId":            res.AdminID,
		"adminUsername":      res.AdminUsername,
		"adminEmail":         res.AdminEmail,
	})
	log.Printf("bootstrap ok: %s", string(out))
}
