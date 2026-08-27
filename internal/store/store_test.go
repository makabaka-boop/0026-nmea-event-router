package store

import (
	"database/sql"
	"errors"
	"testing"
	"time"

	"nmea-event-router/internal/model"
)

func TestTransactionRollback(t *testing.T) {
	db, err := Open("file:storetest?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	repo := NewRepository(db)

	sentinel := errors.New("boom")
	err = repo.WithTx(func(tx *sql.Tx) error {
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("expected sentinel error, got %v", err)
	}
}

func TestErrorLogRetention(t *testing.T) {
	db, err := Open("file:storetest2?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	repo := NewRepository(db)

	l := &model.ErrorLog{
		RequestID: "req-1",
		Stage:     "parse",
		Code:      "CHECKSUM_ERROR",
		Message:   "bad checksum",
		Context:   "sentence",
		CreatedAt: time.Now().UTC(),
	}
	if err := repo.InsertErrorLog(l); err != nil {
		t.Fatal(err)
	}
	logs, err := repo.ListErrorLogsByRequest("req-1", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(logs) != 1 {
		t.Fatalf("expected 1 error log, got %d", len(logs))
	}
	if logs[0].Code != "CHECKSUM_ERROR" {
		t.Fatalf("unexpected code %q", logs[0].Code)
	}
}

func TestSeedDemoDevice(t *testing.T) {
	db, err := Open("file:storetest3?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	repo := NewRepository(db)

	dev, err := repo.GetDeviceByID(SeedDemoDeviceID)
	if err != nil {
		t.Fatalf("seed device missing: %v", err)
	}
	if !dev.Enabled {
		t.Fatal("expected seed device enabled")
	}
	if dev.TokenHash != HashToken(SeedDemoToken, "nmea-event-router") {
		t.Fatal("unexpected token hash")
	}
}

func TestListEnabledRulesSeeded(t *testing.T) {
	db, err := Open("file:storetest4?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	repo := NewRepository(db)

	rules, err := repo.ListEnabledRules()
	if err != nil {
		t.Fatal(err)
	}
	if len(rules) != 3 {
		t.Fatalf("expected 3 seeded rules, got %d", len(rules))
	}
}
