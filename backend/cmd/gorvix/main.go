// Command gorvix runs the Gorvix backend.
package main

import (
	"log"

	"github.com/jochris/gorvix/backend/internal/config"
	"github.com/jochris/gorvix/backend/internal/database"
	"github.com/jochris/gorvix/backend/internal/server"
)

func main() {
	cfg := config.FromEnv()

	db, err := database.Open(cfg.DBPath)
	if err != nil {
		log.Fatalf("gorvix: %v", err)
	}
	defer db.Close()

	if err := db.SeedAdmin(cfg.AdminEmail, cfg.AdminPassword); err != nil {
		log.Fatalf("gorvix: %v", err)
	}

	srv := server.New(cfg, db)
	log.Printf("gorvix %s listening on %s (db=%s images=%s)", server.Version, cfg.Addr, cfg.DBPath, cfg.ImagesDir)
	if err := srv.Start(); err != nil {
		log.Fatalf("gorvix: %v", err)
	}
}
