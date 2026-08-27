package service

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"reflect"
	"sync"
	"testing"
	"time"

	"nmea-event-router/internal/ingest"
	"nmea-event-router/internal/model"
	"nmea-event-router/internal/router"
	"nmea-event-router/internal/store"
)

func newTestService(t *testing.T) (*sql.DB, *store.Repository, *IngestService, *QueryService, func()) {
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
	return db, repo, ingestSvc, querySvc, cleanup
}

func TestIngestNMEAEndToEnd(t *testing.T) {
	_, _, ingestSvc, querySvc, cleanup := newTestService(t)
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
	_, _, ingestSvc, _, cleanup := newTestService(t)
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
	_, _, ingestSvc, _, cleanup := newTestService(t)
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
	_, _, ingestSvc, _, cleanup := newTestService(t)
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
	_, _, ingestSvc, querySvc, cleanup := newTestService(t)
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
	_, _, ingestSvc, _, cleanup := newTestService(t)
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
	_, _, ingestSvc, _, cleanup := newTestService(t)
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

func TestIngestEventConcurrentRequestIsolation(t *testing.T) {
	const concurrentRequests = 32

	db, _, ingestSvc, _, cleanup := newTestService(t)
	defer cleanup()

	// Keep SQLite writes deterministic while allowing callers to overlap before
	// transaction acquisition. The shared service instance is the concurrency
	// boundary under test, not SQLite's handling of simultaneous writers.
	db.SetMaxOpenConns(1)

	type callResult struct {
		requestID string
		eventID   string
		err       error
	}

	start := make(chan struct{})
	ready := sync.WaitGroup{}
	done := sync.WaitGroup{}
	ready.Add(concurrentRequests)
	done.Add(concurrentRequests)

	results := make([]callResult, concurrentRequests)
	expectedPayloads := make(map[string]map[string]interface{}, concurrentRequests)
	for i := 0; i < concurrentRequests; i++ {
		eventID := fmt.Sprintf("evt_concurrent_isolation_%02d", i)
		payload := map[string]interface{}{
			"ignition": true,
			"marker":   fmt.Sprintf("request-marker-%02d", i),
		}
		expectedPayloads[eventID] = payload

		req := ingest.EventRequest{
			DeviceID:    "dev-demo",
			DeviceToken: "demo-token-0123456789abcdef",
			EventID:     eventID,
			EventType:   "ignition_on",
			OccurredAt:  time.Date(2026, time.August, 27, 12, 0, i, 0, time.UTC).Format(time.RFC3339),
			Payload:     payload,
		}

		go func(index int, request ingest.EventRequest) {
			defer done.Done()
			ready.Done()
			<-start
			requestID, returnedEventID, err := ingestSvc.IngestEvent(request)
			results[index] = callResult{requestID: requestID, eventID: returnedEventID, err: err}
		}(i, req)
	}

	ready.Wait()
	close(start)
	done.Wait()

	requestIDByEventID := make(map[string]string, concurrentRequests)
	seenRequestIDs := make(map[string]struct{}, concurrentRequests)
	for i, result := range results {
		if result.err != nil {
			t.Errorf("call %02d failed: event_id=%q request_id=%q err=%v", i, result.eventID, result.requestID, result.err)
			continue
		}
		expectedEventID := fmt.Sprintf("evt_concurrent_isolation_%02d", i)
		if result.eventID != expectedEventID {
			t.Errorf("call %02d returned event_id %q, want %q", i, result.eventID, expectedEventID)
		}
		if result.requestID == "" {
			t.Errorf("call %02d returned an empty request_id", i)
		}
		if _, duplicate := seenRequestIDs[result.requestID]; duplicate {
			t.Errorf("request_id %q was returned by more than one call", result.requestID)
		}
		seenRequestIDs[result.requestID] = struct{}{}
		requestIDByEventID[expectedEventID] = result.requestID
	}

	rows, err := db.Query(`
		SELECT e.event_id,
		       e.device_id,
		       e.payload_json,
		       r.request_id,
		       r.device_id,
		       r.protocol,
		       r.raw_payload,
		       r.processing_status
		FROM events AS e
		JOIN raw_messages AS r ON r.id = e.raw_message_id
		WHERE e.event_id LIKE 'evt_concurrent_isolation_%'
		ORDER BY e.event_id`)
	if err != nil {
		t.Fatalf("query concurrent event audit records: %v", err)
	}
	defer rows.Close()

	seenEvents := make(map[string]struct{}, concurrentRequests)
	for rows.Next() {
		var eventID, eventDeviceID, eventPayload string
		var requestID, rawDeviceID, protocol, rawPayload, status string
		if err := rows.Scan(
			&eventID,
			&eventDeviceID,
			&eventPayload,
			&requestID,
			&rawDeviceID,
			&protocol,
			&rawPayload,
			&status,
		); err != nil {
			t.Fatalf("scan concurrent event audit record: %v", err)
		}

		expectedPayload, known := expectedPayloads[eventID]
		if !known {
			t.Errorf("unexpected event record %q", eventID)
			continue
		}
		if _, duplicate := seenEvents[eventID]; duplicate {
			t.Errorf("event %q has more than one joined audit record", eventID)
		}
		seenEvents[eventID] = struct{}{}

		if requestID != requestIDByEventID[eventID] {
			t.Errorf("event %q audit request_id=%q, want its call's request_id=%q", eventID, requestID, requestIDByEventID[eventID])
		}
		if eventDeviceID != "dev-demo" || rawDeviceID != "dev-demo" {
			t.Errorf("event %q device mismatch: event device=%q raw device=%q", eventID, eventDeviceID, rawDeviceID)
		}
		if protocol != model.ProtocolEvent {
			t.Errorf("event %q raw protocol=%q, want %q", eventID, protocol, model.ProtocolEvent)
		}
		if status != model.StatusSucceeded {
			t.Errorf("event %q raw status=%q, want %q", eventID, status, model.StatusSucceeded)
		}

		var storedEventPayload map[string]interface{}
		if err := json.Unmarshal([]byte(eventPayload), &storedEventPayload); err != nil {
			t.Errorf("event %q has invalid event payload JSON %q: %v", eventID, eventPayload, err)
		} else if !reflect.DeepEqual(storedEventPayload, expectedPayload) {
			t.Errorf("event %q payload=%v, want %v", eventID, storedEventPayload, expectedPayload)
		}

		var storedRawPayload map[string]interface{}
		if err := json.Unmarshal([]byte(rawPayload), &storedRawPayload); err != nil {
			t.Errorf("event %q has invalid raw payload JSON %q: %v", eventID, rawPayload, err)
		} else if !reflect.DeepEqual(storedRawPayload, expectedPayload) {
			t.Errorf("event %q raw payload=%v, want %v", eventID, storedRawPayload, expectedPayload)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate concurrent event audit records: %v", err)
	}
	if len(seenEvents) != concurrentRequests {
		t.Errorf("found %d event/raw-message record pairs, want %d", len(seenEvents), concurrentRequests)
	}
}
