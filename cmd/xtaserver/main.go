package main

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"

	"github.com/AnimatedGTVR/xta-server/internal/api"
	"github.com/AnimatedGTVR/xta-server/internal/config"
	"github.com/AnimatedGTVR/xta-server/internal/db"
)

func main() {
	if len(os.Args) > 1 && (os.Args[1] == "--version" || os.Args[1] == "-v") {
		fmt.Println("xta-server v1.0.0")
		return
	}

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	if err := os.MkdirAll(filepath.Dir(cfg.DBPath), 0750); err != nil {
		log.Fatalf("creating db directory: %v", err)
	}

	database, err := db.Open(cfg.DBPath)
	if err != nil {
		log.Fatalf("database: %v", err)
	}
	defer database.Close()

	handler := api.NewServer(cfg, database)

	log.Printf("xta-server listening on %s", cfg.ListenAddr)
	log.Printf("database: %s", cfg.DBPath)

	if err := http.ListenAndServe(cfg.ListenAddr, handler); err != nil {
		log.Fatalf("server: %v", err)
	}
}
