package main

import (
	"log"
	"net/http"
	"os"

	"nmea-event-router/internal/config"
	"nmea-event-router/internal/httpserver"
	"nmea-event-router/internal/ingest"
	"nmea-event-router/internal/router"
	"nmea-event-router/internal/service"
	"nmea-event-router/internal/store"
)

func main() {
	cfg := config.Load()
	flags := log.LstdFlags
	if cfg.LogLevel == "debug" {
		flags = log.LstdFlags | log.Lmicroseconds
	}
	logger := log.New(os.Stdout, "nmea-event-router ", flags)

	db, err := store.Open(cfg.DBPath)
	if err != nil {
		logger.Fatalf("open store: %v", err)
	}
	defer db.Close()

	repo := store.NewRepository(db)
	verifier := ingest.NewVerifier(repo, cfg.TokenPepper)
	engine := router.NewEngine(repo, logger)

	ingestSvc := service.NewIngestService(repo, verifier, engine, logger)
	querySvc := service.NewQueryService(repo)
	healthSvc := service.NewHealthService()

	srv := httpserver.NewServer(ingestSvc, querySvc, healthSvc)

	handler := httpserver.WithLogging(srv.Handler(), logger)

	logger.Printf("listening on %s", cfg.HTTPAddr)
	if err := http.ListenAndServe(cfg.HTTPAddr, handler); err != nil {
		logger.Fatalf("server error: %v", err)
	}
}
