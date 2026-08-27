package httpserver

import (
	"bytes"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"nmea-event-router/internal/ingest"
	"nmea-event-router/internal/router"
	"nmea-event-router/internal/service"
	"nmea-event-router/internal/store"
)

type writeFailingResponseWriter struct {
	header      http.Header
	statusCode  int
	writeCalls  int
	writeErr    error
}

func (w *writeFailingResponseWriter) Header() http.Header {
	return w.header
}

func (w *writeFailingResponseWriter) WriteHeader(statusCode int) {
	w.statusCode = statusCode
}

func (w *writeFailingResponseWriter) Write([]byte) (int, error) {
	w.writeCalls++
	return 0, w.writeErr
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

func TestHealthzWithOnlyHealthService(t *testing.T) {
	healthSvc := service.NewHealthService()
	h := NewServer(nil, nil, healthSvc).Handler()
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()

	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json" {
		t.Fatalf("expected application/json content type, got %q", got)
	}
	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode health response: %v", err)
	}
	if body["status"] != "ok" {
		t.Fatalf("expected healthy status, got %q", body["status"])
	}
}

func TestHealthzWriteFailureDoesNotPanic(t *testing.T) {
	healthSvc := service.NewHealthService()
	h := NewServer(nil, nil, healthSvc).Handler()
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	writeErr := errors.New("response stream write failed")
	w := &writeFailingResponseWriter{
		header:   make(http.Header),
		writeErr: writeErr,
	}

	h.ServeHTTP(w, req)

	if w.statusCode != http.StatusOK {
		t.Fatalf("expected attempted status 200, got %d", w.statusCode)
	}
	if got := w.header.Get("Content-Type"); got != "application/json" {
		t.Fatalf("expected application/json content type, got %q", got)
	}
	if w.writeCalls != 1 {
		t.Fatalf("expected one response body write attempt, got %d", w.writeCalls)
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
