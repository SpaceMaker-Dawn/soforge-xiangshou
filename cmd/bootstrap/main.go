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
	out, _ := json.Marshal(map[string]any{
		"systemActorsSeeded": res.SystemActorsSeeded,
		"adminCreated":       res.AdminCreated,
		"adminId":            res.AdminID,
		"adminUsername":      res.AdminUsername,
		"adminEmail":         res.AdminEmail,
	})
	log.Printf("bootstrap ok: %s", string(out))
}
