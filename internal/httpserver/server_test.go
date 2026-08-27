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

func TestIngestEventThenGetCompleteTraceHTTP(t *testing.T) {
	h := newTestServer(t)
	payload, err := json.Marshal(map[string]interface{}{
		"device_id":    "dev-demo",
		"device_token": "demo-token-0123456789abcdef",
		"event_id":     "evt_http_trace_lifecycle",
		"event_type":   "ignition_on",
		"occurred_at":  "2024-01-01T00:00:00Z",
		"payload":      map[string]interface{}{"ignition": true},
	})
	if err != nil {
		t.Fatalf("marshal event request: %v", err)
	}

	ingestReq := httptest.NewRequest(http.MethodPost, "/ingest/event", bytes.NewReader(payload))
	ingestReq.Header.Set("Content-Type", "application/json")
	ingestRec := httptest.NewRecorder()
	h.ServeHTTP(ingestRec, ingestReq)
	if ingestRec.Code != http.StatusAccepted {
		t.Fatalf("expected ingest status 202, got %d: %s", ingestRec.Code, ingestRec.Body.String())
	}
	var accepted struct {
		RequestID string `json:"request_id"`
	}
	if err := json.Unmarshal(ingestRec.Body.Bytes(), &accepted); err != nil {
		t.Fatalf("decode ingest response: %v", err)
	}
	if accepted.RequestID == "" {
		t.Fatalf("expected ingest response request_id, got %s", ingestRec.Body.String())
	}

	traceReq := httptest.NewRequest(http.MethodGet, "/trace/"+accepted.RequestID, nil)
	traceRec := httptest.NewRecorder()
	h.ServeHTTP(traceRec, traceReq)
	if traceRec.Code != http.StatusOK {
		t.Fatalf("expected trace status 200, got %d: %s", traceRec.Code, traceRec.Body.String())
	}

	var trace service.TraceResponse
	if err := json.Unmarshal(traceRec.Body.Bytes(), &trace); err != nil {
		t.Fatalf("decode trace response: %v", err)
	}
	if trace.RequestID != accepted.RequestID {
		t.Errorf("expected request_id %q, got %q", accepted.RequestID, trace.RequestID)
	}
	if trace.DeviceID != "dev-demo" {
		t.Errorf("expected device_id dev-demo, got %q", trace.DeviceID)
	}
	if trace.Protocol == "" {
		t.Error("expected trace protocol")
	}
	if trace.ProcessingStatus == "" {
		t.Error("expected processing_status")
	}
	if trace.ErrorCode != "" {
		t.Errorf("expected no error_code for accepted event, got %q", trace.ErrorCode)
	}
	if _, err := time.Parse(time.RFC3339Nano, trace.ReceivedAt); err != nil {
		t.Errorf("expected RFC3339 received_at, got %q: %v", trace.ReceivedAt, err)
	}
	if trace.RouteResults == nil {
		t.Fatal("expected route_results array in trace response")
	}
	if len(trace.RouteResults) == 0 {
		t.Fatal("expected saved routing results in trace response")
	}
	foundMatched := false
	for _, result := range trace.RouteResults {
		if result.Matched {
			foundMatched = true
			if result.RuleID == 0 {
				t.Error("expected matched route result rule_id")
			}
			if result.Action == "" || result.Target == "" || result.Delivered == "" {
				t.Errorf("expected complete matched route result, got %+v", result)
			}
		}
	}
	if !foundMatched {
		t.Fatal("expected at least one matched routing result")
	}
	if trace.ErrorLogs == nil {
		t.Fatal("expected error_logs array in trace response")
	}
	if len(trace.ErrorLogs) != 0 {
		t.Errorf("expected no error logs for valid accepted event, got %+v", trace.ErrorLogs)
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
