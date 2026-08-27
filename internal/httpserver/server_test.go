package httpserver

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"nmea-event-router/internal/ingest"
	"nmea-event-router/internal/router"
	"nmea-event-router/internal/service"
	"nmea-event-router/internal/store"
)

type accessLogEntry struct {
	method string
	status int
}

func parseAccessLogs(t *testing.T, output string) map[string][]accessLogEntry {
	t.Helper()

	entries := make(map[string][]accessLogEntry)
	for _, line := range strings.Split(strings.TrimSpace(output), "\n") {
		if line == "" {
			continue
		}
		var entry accessLogEntry
		var path string
		if _, err := fmt.Sscanf(line, "%s %s -> %d", &entry.method, &path, &entry.status); err != nil {
			t.Errorf("parse access log %q: %v", line, err)
			continue
		}
		entries[path] = append(entries[path], entry)
	}
	return entries
}

func assertLoggedResponse(t *testing.T, entries map[string][]accessLogEntry, path string, wantStatus int) {
	t.Helper()

	got := entries[path]
	if len(got) != 1 {
		t.Errorf("access logs for %s = %v, want exactly one entry", path, got)
		return
	}
	if got[0].method != http.MethodGet || got[0].status != wantStatus {
		t.Errorf("access log for %s = method %q status %d, want GET status %d", path, got[0].method, got[0].status, wantStatus)
	}
}

func newTestServer(t *testing.T) http.Handler {
	t.Helper()
	db, err := store.Open("file:httptest?mode=memory&cache=shared")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	repo := store.NewRepository(db)
	verifier := ingest.NewVerifier(repo, "nmea-event-router")
	discard := log.New(os.Stderr, "", 0)
	engine := router.NewEngine(repo, discard)
	ingestSvc := service.NewIngestService(repo, verifier, engine, discard)
	querySvc := service.NewQueryService(repo)
	healthSvc := service.NewHealthService()
	srv := NewServer(ingestSvc, querySvc, healthSvc)
	return srv.Handler()
}

func TestHealthz(t *testing.T) {
	h := newTestServer(t)
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["status"] != "ok" {
		t.Fatalf("unexpected status %q", body["status"])
	}
}

func TestIngestNMEAHTTP(t *testing.T) {
	h := newTestServer(t)
	body := "GPRMC,123519,A,4807.038,N,01131.000,E,022.4,084.4,230394,003.1,W"
	sentence := "$" + body + "*" + ingest.Checksum(body)
	payload, _ := json.Marshal(map[string]string{
		"device_id":     "dev-demo",
		"device_token":  "demo-token-0123456789abcdef",
		"nmea_sentence": sentence,
	})
	req := httptest.NewRequest(http.MethodPost, "/ingest/nmea", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("expected 202, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestIngestNMEABadChecksumHTTP(t *testing.T) {
	h := newTestServer(t)
	payload, _ := json.Marshal(map[string]string{
		"device_id":     "dev-demo",
		"device_token":  "demo-token-0123456789abcdef",
		"nmea_sentence": "$GPRMC,123519,A,4807.038,N,01131.000,E,022.4,084.4,230394,003.1,W*00",
	})
	req := httptest.NewRequest(http.MethodPost, "/ingest/nmea", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422, got %d", rec.Code)
	}
}

func TestIngestEventDuplicateHTTP(t *testing.T) {
	h := newTestServer(t)
	payload, _ := json.Marshal(map[string]interface{}{
		"device_id":    "dev-demo",
		"device_token": "demo-token-0123456789abcdef",
		"event_id":     "evt_http_1",
		"event_type":   "ignition_on",
		"occurred_at":  "2024-01-01T00:00:00Z",
		"payload":      map[string]interface{}{"ignition": true},
	})
	req := httptest.NewRequest(http.MethodPost, "/ingest/event", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("expected 202, got %d", rec.Code)
	}
	rec2 := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodPost, "/ingest/event", bytes.NewReader(payload))
	req2.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d", rec2.Code)
	}
}

func TestIngestEventUnsupportedTypeHTTP(t *testing.T) {
	h := newTestServer(t)
	payload, _ := json.Marshal(map[string]interface{}{
		"device_id":    "dev-demo",
		"device_token": "demo-token-0123456789abcdef",
		"event_id":     "evt_http_unsupported",
		"event_type":   "unknown_type",
		"occurred_at":  "2024-01-01T00:00:00Z",
		"payload":      map[string]interface{}{},
	})
	req := httptest.NewRequest(http.MethodPost, "/ingest/event", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestGetEventNotFoundHTTP(t *testing.T) {
	h := newTestServer(t)
	req := httptest.NewRequest(http.MethodGet, "/events/does_not_exist", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}
}

func TestWithLoggingConcurrent(t *testing.T) {
	t.Run("forced_interleaving_keeps_responses_and_logs_isolated", func(t *testing.T) {
		enteredA := make(chan struct{})
		enteredB := make(chan struct{})
		releaseA := make(chan struct{})
		releaseB := make(chan struct{})
		completedA := make(chan struct{})
		completedB := make(chan struct{})

		var calls atomic.Int32
		var logOutput bytes.Buffer
		handler := WithLogging(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			switch r.URL.Path {
			case "/A":
				close(enteredA)
				<-releaseA
				w.WriteHeader(http.StatusCreated)
				_, _ = w.Write([]byte("A"))
			case "/B":
				close(enteredB)
				<-releaseB
				w.WriteHeader(http.StatusAccepted)
				_, _ = w.Write([]byte("B"))
			default:
				t.Errorf("unexpected request path %q", r.URL.Path)
			}
		}), log.New(&logOutput, "", 0))

		recorderA := httptest.NewRecorder()
		recorderB := httptest.NewRecorder()
		requestA := httptest.NewRequest(http.MethodGet, "/A", nil)
		requestB := httptest.NewRequest(http.MethodGet, "/B", nil)

		var requests sync.WaitGroup
		requests.Add(2)
		go func() {
			defer requests.Done()
			handler.ServeHTTP(recorderA, requestA)
			close(completedA)
		}()
		<-enteredA
		go func() {
			defer requests.Done()
			handler.ServeHTTP(recorderB, requestB)
			close(completedB)
		}()
		<-enteredB

		close(releaseA)
		<-completedA
		close(releaseB)
		<-completedB
		requests.Wait()

		if got := calls.Load(); got != 2 {
			t.Errorf("endpoint call count = %d, want 2", got)
		}
		if recorderA.Code != http.StatusCreated || recorderA.Body.String() != "A" {
			t.Errorf("request A response = status %d body %q, want status 201 body %q", recorderA.Code, recorderA.Body.String(), "A")
		}
		if recorderB.Code != http.StatusAccepted || recorderB.Body.String() != "B" {
			t.Errorf("request B response = status %d body %q, want status 202 body %q", recorderB.Code, recorderB.Body.String(), "B")
		}

		entries := parseAccessLogs(t, logOutput.String())
		if len(entries) != 2 {
			t.Errorf("logged request path count = %d, want 2; logs: %q", len(entries), logOutput.String())
		}
		assertLoggedResponse(t, entries, "/A", http.StatusCreated)
		assertLoggedResponse(t, entries, "/B", http.StatusAccepted)
		if got := entries["/A"]; len(got) == 1 && got[0].status != recorderA.Code {
			t.Errorf("request A access log status %d differs from client status %d", got[0].status, recorderA.Code)
		}
		if got := entries["/B"]; len(got) == 1 && got[0].status != recorderB.Code {
			t.Errorf("request B access log status %d differs from client status %d", got[0].status, recorderB.Code)
		}
	})

	t.Run("simultaneous_release_is_race_free_and_isolated", func(t *testing.T) {
		var ready sync.WaitGroup
		ready.Add(2)
		release := make(chan struct{})

		var calls atomic.Int32
		var logOutput bytes.Buffer
		handler := WithLogging(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			ready.Done()
			<-release
			switch r.URL.Path {
			case "/A":
				w.WriteHeader(http.StatusCreated)
				_, _ = w.Write([]byte("A"))
			case "/B":
				w.WriteHeader(http.StatusAccepted)
				_, _ = w.Write([]byte("B"))
			default:
				t.Errorf("unexpected request path %q", r.URL.Path)
			}
		}), log.New(&logOutput, "", 0))

		recorderA := httptest.NewRecorder()
		recorderB := httptest.NewRecorder()
		requestA := httptest.NewRequest(http.MethodGet, "/A", nil)
		requestB := httptest.NewRequest(http.MethodGet, "/B", nil)

		var requests sync.WaitGroup
		requests.Add(2)
		go func() {
			defer requests.Done()
			handler.ServeHTTP(recorderA, requestA)
		}()
		go func() {
			defer requests.Done()
			handler.ServeHTTP(recorderB, requestB)
		}()
		ready.Wait()
		close(release)
		requests.Wait()

		if got := calls.Load(); got != 2 {
			t.Errorf("endpoint call count = %d, want 2", got)
		}
		if recorderA.Code != http.StatusCreated || recorderA.Body.String() != "A" {
			t.Errorf("request A response = status %d body %q, want status 201 body %q", recorderA.Code, recorderA.Body.String(), "A")
		}
		if recorderB.Code != http.StatusAccepted || recorderB.Body.String() != "B" {
			t.Errorf("request B response = status %d body %q, want status 202 body %q", recorderB.Code, recorderB.Body.String(), "B")
		}

		entries := parseAccessLogs(t, logOutput.String())
		if len(entries) != 2 {
			t.Errorf("logged request path count = %d, want 2; logs: %q", len(entries), logOutput.String())
		}
		assertLoggedResponse(t, entries, "/A", http.StatusCreated)
		assertLoggedResponse(t, entries, "/B", http.StatusAccepted)
	})
}
