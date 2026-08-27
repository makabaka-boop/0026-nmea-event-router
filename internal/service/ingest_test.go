package service

import (
	"errors"
	"log"
	"os"
	"testing"
	"time"

	"nmea-event-router/internal/ingest"
	"nmea-event-router/internal/router"
	"nmea-event-router/internal/store"
)

func newTestService(t *testing.T) (*store.Repository, *IngestService, *QueryService, func()) {
	t.Helper()
	db, err := store.Open("file:test?mode=memory&cache=shared")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	repo := store.NewRepository(db)
	verifier := ingest.NewVerifier(repo, "nmea-event-router")
	discard := log.New(os.Stderr, "", 0)
	engine := router.NewEngine(repo, discard)
	ingestSvc := NewIngestService(repo, verifier, engine, discard)
	querySvc := NewQueryService(repo)
	cleanup := func() { db.Close() }
	return repo, ingestSvc, querySvc, cleanup
}

func TestIngestNMEAEndToEnd(t *testing.T) {
	_, ingestSvc, querySvc, cleanup := newTestService(t)
	defer cleanup()

	body := "GPRMC,123519,A,4807.038,N,01131.000,E,022.4,084.4,230394,003.1,W"
	sentence := "$" + body + "*" + ingest.Checksum(body)
	req := ingest.NMEARequest{
		DeviceID:     "dev-demo",
		DeviceToken:  "demo-token-0123456789abcdef",
		NMEASentence: sentence,
	}
	_, _, err := ingestSvc.IngestNMEA(req)
	if err != nil {
		t.Fatalf("ingest nmea: %v", err)
	}

	resp, err := querySvc.ListPositions("dev-demo", time.Time{}, time.Time{}, 100)
	if err != nil {
		t.Fatalf("list positions: %v", err)
	}
	if len(resp.Positions) != 1 {
		t.Fatalf("expected 1 position, got %d", len(resp.Positions))
	}
}

func TestIngestNMEABadChecksum(t *testing.T) {
	_, ingestSvc, _, cleanup := newTestService(t)
	defer cleanup()

	req := ingest.NMEARequest{
		DeviceID:     "dev-demo",
		DeviceToken:  "demo-token-0123456789abcdef",
		NMEASentence: "$GPRMC,123519,A,4807.038,N,01131.000,E,022.4,084.4,230394,003.1,W*00",
	}
	_, _, err := ingestSvc.IngestNMEA(req)
	if err != ingest.ErrChecksum {
		t.Fatalf("expected ErrChecksum, got %v", err)
	}
}

func TestIngestNMEACoordinateOutOfRange(t *testing.T) {
	_, ingestSvc, _, cleanup := newTestService(t)
	defer cleanup()

	// Latitude 91 (as 9100.000 N).
	body := "GPRMC,123519,A,9100.000,N,01131.000,E,022.4,084.4,230394,003.1,W"
	sentence := "$" + body + "*" + ingest.Checksum(body)
	req := ingest.NMEARequest{
		DeviceID:     "dev-demo",
		DeviceToken:  "demo-token-0123456789abcdef",
		NMEASentence: sentence,
	}
	_, _, err := ingestSvc.IngestNMEA(req)
	if err != ingest.ErrCoordinate {
		t.Fatalf("expected ErrCoordinate, got %v", err)
	}
}

func TestIngestEventDuplicate(t *testing.T) {
	_, ingestSvc, _, cleanup := newTestService(t)
	defer cleanup()

	req := ingest.EventRequest{
		DeviceID:    "dev-demo",
		DeviceToken: "demo-token-0123456789abcdef",
		EventID:     "evt_test_1",
		EventType:   "ignition_on",
		OccurredAt:  time.Now().UTC().Format(time.RFC3339),
		Payload:     map[string]interface{}{"ignition": true},
	}
	if _, _, err := ingestSvc.IngestEvent(req); err != nil {
		t.Fatalf("first ingest: %v", err)
	}
	if _, _, err := ingestSvc.IngestEvent(req); err != ingest.ErrDuplicate {
		t.Fatalf("expected ErrDuplicate, got %v", err)
	}
}

func TestIngestEventRouting(t *testing.T) {
	_, ingestSvc, querySvc, cleanup := newTestService(t)
	defer cleanup()

	req := ingest.EventRequest{
		DeviceID:    "dev-demo",
		DeviceToken: "demo-token-0123456789abcdef",
		EventID:     "evt_routing_1",
		EventType:   "ignition_on",
		OccurredAt:  time.Now().UTC().Format(time.RFC3339),
		Payload:     map[string]interface{}{"ignition": true},
	}
	_, _, err := ingestSvc.IngestEvent(req)
	if err != nil {
		t.Fatalf("ingest: %v", err)
	}
	evt, err := querySvc.GetEvent("evt_routing_1")
	if err != nil {
		t.Fatalf("get event: %v", err)
	}
	if len(evt.RoutingResults) == 0 {
		t.Fatal("expected routing results")
	}
	foundMatched := false
	for _, r := range evt.RoutingResults {
		if r.Matched {
			foundMatched = true
		}
	}
	if !foundMatched {
		t.Fatal("expected at least one matched route result")
	}
}

func TestIngestUnsupportedEventType(t *testing.T) {
	_, ingestSvc, _, cleanup := newTestService(t)
	defer cleanup()

	req := ingest.EventRequest{
		DeviceID:    "dev-demo",
		DeviceToken: "demo-token-0123456789abcdef",
		EventID:     "evt_unsupported_1",
		EventType:   "totally_unknown_type",
		OccurredAt:  time.Now().UTC().Format(time.RFC3339),
		Payload:     map[string]interface{}{},
	}
	if _, _, err := ingestSvc.IngestEvent(req); !errors.Is(err, ingest.ErrUnsupported) {
		t.Fatalf("expected ErrUnsupported, got %v", err)
	}
}

func TestIngestInvalidCredentials(t *testing.T) {
	_, ingestSvc, _, cleanup := newTestService(t)
	defer cleanup()

	req := ingest.NMEARequest{
		DeviceID:     "dev-demo",
		DeviceToken:  "wrong-token-0123456789abc",
		NMEASentence: "$GPRMC,123519,A,4807.038,N,01131.000,E,022.4,084.4,230394,003.1,W*00",
	}
	_, _, err := ingestSvc.IngestNMEA(req)
	if err != ingest.ErrInvalidToken {
		t.Fatalf("expected ErrInvalidToken, got %v", err)
	}
}
