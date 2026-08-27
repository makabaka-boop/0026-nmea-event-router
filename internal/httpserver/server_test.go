package httpserver

import (
	"bytes"
	"encoding/json"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"nmea-event-router/internal/ingest"
	"nmea-event-router/internal/router"
	"nmea-event-router/internal/service"
	"nmea-event-router/internal/store"
)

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

func newObservedTestServer(t *testing.T) (http.Handler, *service.QueryService, *bytes.Buffer) {
	t.Helper()
	db, err := store.Open("file:httptest-context-lifecycle?mode=memory&cache=shared")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	repo := store.NewRepository(db)
	verifier := ingest.NewVerifier(repo, "nmea-event-router")
	var logs bytes.Buffer
	logger := log.New(&logs, "", 0)
	engine := router.NewEngine(repo, logger)
	ingestSvc := service.NewIngestService(repo, verifier, engine, logger)
	querySvc := service.NewQueryService(repo)
	healthSvc := service.NewHealthService()
	srv := NewServer(ingestSvc, querySvc, healthSvc)
	return srv.Handler(), querySvc, &logs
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

func TestIngestNMEAHTTPPersistsPositionAcrossRequestContext(t *testing.T) {
	h, querySvc, logs := newObservedTestServer(t)
	payload, err := json.Marshal(map[string]string{
		"device_id":     "dev-demo",
		"device_token":  "demo-token-0123456789abcdef",
		"nmea_sentence": "$GPRMC,123519,A,4807.038,N,01131.000,E,022.4,084.4,230394,003.1,W*6A",
	})
	if err != nil {
		t.Fatalf("marshal ingest request: %v", err)
	}

	postReq := httptest.NewRequest(http.MethodPost, "/ingest/nmea", bytes.NewReader(payload))
	postReq.Header.Set("Content-Type", "application/json")
	postRec := httptest.NewRecorder()
	h.ServeHTTP(postRec, postReq)

	var accepted struct {
		RequestID string `json:"request_id"`
		EventID   string `json:"event_id"`
		Status    string `json:"status"`
	}
	postDecodeErr := json.Unmarshal(postRec.Body.Bytes(), &accepted)

	getReq := httptest.NewRequest(http.MethodGet, "/devices/dev-demo/positions", nil)
	getRec := httptest.NewRecorder()
	h.ServeHTTP(getRec, getReq)

	var listed struct {
		Positions []json.RawMessage `json:"positions"`
	}
	getDecodeErr := json.Unmarshal(getRec.Body.Bytes(), &listed)

	queried, queryErr := querySvc.ListPositions("dev-demo", time.Time{}, time.Time{}, 100)
	queryCount := -1
	if queryErr == nil {
		queryCount = len(queried.Positions)
	}
	runtimeLogs := logs.String()
	if runtimeLogs == "" {
		runtimeLogs = "<empty>"
	}
	t.Logf("POST /ingest/nmea status=%d body=%s", postRec.Code, postRec.Body.String())
	t.Logf("GET /devices/dev-demo/positions status=%d body=%s", getRec.Code, getRec.Body.String())
	t.Logf("position query count=%d err=%v", queryCount, queryErr)
	t.Logf("ingest and routing logs=%s", runtimeLogs)

	if postRec.Code != http.StatusAccepted {
		t.Errorf("POST /ingest/nmea: expected status 202, got %d", postRec.Code)
	}
	if postDecodeErr != nil {
		t.Errorf("decode POST response: %v", postDecodeErr)
	} else {
		if accepted.Status != "accepted" {
			t.Errorf("POST /ingest/nmea: expected accepted status, got %q", accepted.Status)
		}
		if accepted.RequestID == "" {
			t.Error("POST /ingest/nmea: expected a non-empty request_id")
		}
		if accepted.EventID != "" {
			t.Errorf("POST /ingest/nmea: expected empty event_id, got %q", accepted.EventID)
		}
	}
	if getRec.Code != http.StatusOK {
		t.Errorf("GET /devices/dev-demo/positions: expected status 200, got %d", getRec.Code)
	}
	if getDecodeErr != nil {
		t.Errorf("decode GET response: %v", getDecodeErr)
	} else if len(listed.Positions) != 1 {
		t.Errorf("GET /devices/dev-demo/positions: expected 1 position, got %d", len(listed.Positions))
	}
	if queryErr != nil {
		t.Errorf("query persisted positions: %v", queryErr)
	} else if queryCount != 1 {
		t.Errorf("persisted position count: expected 1, got %d", queryCount)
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
