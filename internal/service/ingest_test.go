package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"runtime"
	"sync"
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

func TestIngestEventRoutesLargeNestedPayloadUnderConcurrentStart(t *testing.T) {
	previousProcs := runtime.GOMAXPROCS(4)
	t.Cleanup(func() { runtime.GOMAXPROCS(previousProcs) })

	const callers = 4
	type fixture struct {
		ingest *IngestService
		query  *QueryService
	}
	fixtures := make([]fixture, callers)
	for i := 0; i < callers; i++ {
		db, err := store.Open(fmt.Sprintf("file:nested-payload-%d?mode=memory&cache=shared", i))
		if err != nil {
			t.Fatalf("open store %d: %v", i, err)
		}
		t.Cleanup(func() { _ = db.Close() })

		repo := store.NewRepository(db)
		logger := log.New(os.Stderr, "", 0)
		fixtures[i] = fixture{
			ingest: NewIngestService(
				repo,
				ingest.NewVerifier(repo, "nmea-event-router"),
				router.NewEngine(repo, logger),
				logger,
			),
			query: NewQueryService(repo),
		}
	}

	payloads := make([]map[string]interface{}, callers)
	for caller := 0; caller < callers; caller++ {
		payload := map[string]interface{}{"ignition": true}
		for object := 0; object < 4; object++ {
			nested := make(map[string]interface{}, 300)
			for field := 0; field < 300; field++ {
				nested[fmt.Sprintf("field_%03d", field)] = fmt.Sprintf("value-%02d-%03d-xxxx", object, field)
			}
			payload[fmt.Sprintf("nested_%d", object)] = nested
		}
		encoded, err := json.Marshal(payload)
		if err != nil {
			t.Fatalf("marshal payload %d: %v", caller, err)
		}
		if len(encoded) >= 64*1024 {
			t.Fatalf("payload %d exceeds 64KB: %d bytes", caller, len(encoded))
		}
		payloads[caller] = payload
	}

	type result struct {
		caller  int
		eventID string
		err     error
	}
	ready := sync.WaitGroup{}
	ready.Add(callers)
	start := make(chan struct{})
	results := make(chan result, callers)
	var finished sync.WaitGroup
	finished.Add(callers)
	for caller := 0; caller < callers; caller++ {
		go func(caller int) {
			defer finished.Done()
			ready.Done()
			<-start
			expectedID := fmt.Sprintf("evt_nested_concurrent_%d", caller)
			_, eventID, err := fixtures[caller].ingest.IngestEvent(ingest.EventRequest{
				DeviceID:    "dev-demo",
				DeviceToken: "demo-token-0123456789abcdef",
				EventID:     expectedID,
				EventType:   "ignition_on",
				OccurredAt:  time.Now().UTC().Format(time.RFC3339),
				Payload:     payloads[caller],
			})
			results <- result{caller: caller, eventID: eventID, err: err}
		}(caller)
	}
	ready.Wait()
	close(start)
	finished.Wait()
	close(results)

	for got := range results {
		expectedID := fmt.Sprintf("evt_nested_concurrent_%d", got.caller)
		if got.err != nil {
			t.Fatalf("ingest caller %d: %v", got.caller, got.err)
		}
		if got.eventID != expectedID {
			t.Fatalf("caller %d returned event ID %q, want %q", got.caller, got.eventID, expectedID)
		}

		evt, err := fixtures[got.caller].query.GetEvent(expectedID)
		if err != nil {
			t.Fatalf("get event for caller %d: %v", got.caller, err)
		}
		if len(evt.RoutingResults) == 0 {
			t.Fatalf("caller %d persisted no routing results", got.caller)
		}
		matched := false
		for _, routeResult := range evt.RoutingResults {
			if routeResult.Matched {
				matched = true
				break
			}
		}
		if !matched {
			t.Fatalf("caller %d persisted no matched routing result", got.caller)
		}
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
