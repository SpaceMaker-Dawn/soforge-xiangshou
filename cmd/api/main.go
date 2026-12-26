package main

import (
	"log"

	"guard-care/internal/bootstrap"
)

func main() {
	cfg, err := bootstrap.Load()
	if err != nil {
		log.Fatalf("load config: %v", err)
	}
	app, err := bootstrap.NewApp(cfg)
	if err != nil {
		log.Fatalf("build app: %v", err)
	}
	if err := app.Run(); err != nil {
		log.Fatalf("run api: %v", err)
	}
}
