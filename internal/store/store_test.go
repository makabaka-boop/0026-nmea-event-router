package store

import (
	"database/sql"
	"encoding/json"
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

func TestTraceReadsRequestRouteResultsAndErrorLogs(t *testing.T) {
	db, err := Open("file:trace-read-test?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	repo := NewRepository(db)

	requestID := "req-trace-diag-03"
	receivedAt := time.Date(2024, time.January, 1, 0, 0, 0, 0, time.UTC)
	rawPayload, err := json.Marshal(map[string]any{
		"device_id":    "dev-demo",
		"device_token": "demo-token-0123456789abcdef",
		"event_id":     "evt_trace_diag_03",
		"event_type":   "ignition_on",
		"occurred_at":  "2024-01-01T00:00:00Z",
		"payload": map[string]any{
			"ignition": true,
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	result, err := db.Exec(`
		INSERT INTO raw_messages
			(request_id, device_id, protocol, raw_payload, processing_status, error_code, received_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		requestID, "dev-demo", "http", rawPayload, "processed", "", receivedAt.Format(time.RFC3339Nano))
	if err != nil {
		t.Fatalf("insert raw message: %v", err)
	}
	rawID, err := result.LastInsertId()
	if err != nil {
		t.Fatalf("read raw message id: %v", err)
	}

	_, err = db.Exec(`
		INSERT INTO route_results
			(raw_message_id, event_id, rule_id, matched, action, target, delivered, detail, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		rawID, "evt_trace_diag_03", 1, true, "forward", "audit", "delivered", "accepted", receivedAt.Format(time.RFC3339Nano))
	if err != nil {
		t.Fatalf("insert route result: %v", err)
	}

	if err := repo.InsertErrorLog(&model.ErrorLog{
		RequestID: requestID,
		Stage:     "delivery",
		Code:      "AUDIT_RECORDED",
		Message:   "route outcome recorded",
		Context:   `{"target":"audit"}`,
		CreatedAt: receivedAt,
	}); err != nil {
		t.Fatalf("insert error log: %v", err)
	}

	raw, err := repo.GetRawMessageByRequestID(requestID)
	if err != nil {
		t.Fatalf("get trace request: %v", err)
	}
	if raw.RequestID != requestID || raw.DeviceID != "dev-demo" || raw.Protocol != "http" || raw.ProcessingStatus != "processed" {
		t.Fatalf("unexpected trace request: %+v", raw)
	}

	routes, err := repo.ListRouteResultsByMessage(raw.ID)
	if err != nil {
		t.Fatalf("list trace route results: %v", err)
	}
	if len(routes) != 1 {
		t.Fatalf("expected 1 route result, got %d", len(routes))
	}
	if routes[0].EventID != "evt_trace_diag_03" || routes[0].Action != "forward" || routes[0].Target != "audit" || routes[0].Delivered != "delivered" {
		t.Fatalf("unexpected route result: %+v", routes[0])
	}

	logs, err := repo.ListErrorLogsByRequest(requestID, 100)
	if err != nil {
		t.Fatalf("list trace error logs: %v", err)
	}
	if len(logs) != 1 {
		t.Fatalf("expected 1 error log, got %d", len(logs))
	}
	if logs[0].RequestID != requestID || logs[0].Stage != "delivery" || logs[0].Code != "AUDIT_RECORDED" || logs[0].Message != "route outcome recorded" {
		t.Fatalf("unexpected error log: %+v", logs[0])
	}
}
