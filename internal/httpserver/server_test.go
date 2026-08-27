package httpserver

import (
	"bytes"
	"encoding/json"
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

func TestTraceHTTPReturnsCompleteDataAndRemainsAvailable(t *testing.T) {
	h := newTestServer(t)
	payload, err := json.Marshal(map[string]interface{}{
		"device_id":    "dev-demo",
		"device_token": "demo-token-0123456789abcdef",
		"event_id":     "evt_http_trace_stability",
		"event_type":   "ignition_on",
		"occurred_at":  "2024-01-01T00:00:00Z",
		"payload":      map[string]interface{}{"ignition": true},
	})
	if err != nil {
		t.Fatalf("marshal ingest request: %v", err)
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
		t.Fatal("ingest response did not contain request_id")
	}

	assertTrace := func(rec *httptest.ResponseRecorder) {
		t.Helper()
		if rec.Code != http.StatusOK {
			t.Errorf("expected trace status 200, got %d: %s", rec.Code, rec.Body.String())
			return
		}
		var trace service.TraceResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &trace); err != nil {
			t.Errorf("decode trace response: %v", err)
			return
		}
		if trace.RequestID != accepted.RequestID {
			t.Errorf("expected request_id %q, got %q", accepted.RequestID, trace.RequestID)
		}
		if trace.DeviceID != "dev-demo" {
			t.Errorf("expected device_id dev-demo, got %q", trace.DeviceID)
		}
		if trace.Protocol == "" {
			t.Error("trace protocol is empty")
		}
		if trace.ProcessingStatus == "" {
			t.Error("trace processing_status is empty")
		}
		if trace.ErrorCode != "" {
			t.Errorf("expected empty error_code for successful event, got %q", trace.ErrorCode)
		}
		if trace.ReceivedAt == "" {
			t.Error("trace received_at is empty")
		}
		if trace.RouteResults == nil {
			t.Error("trace route_results is missing")
		}
		if len(trace.RouteResults) == 0 {
			t.Error("expected trace to include routing results")
		}
		matched := false
		for _, result := range trace.RouteResults {
			if result.Matched {
				matched = true
				if result.RuleID == 0 || result.Action == "" || result.Target == "" || result.Delivered == "" {
					t.Errorf("matched route result is incomplete: %+v", result)
				}
			}
		}
		if !matched {
			t.Error("expected at least one matched routing result")
		}
		if trace.ErrorLogs == nil {
			t.Error("trace error_logs is missing")
		}
		if len(trace.ErrorLogs) != 0 {
			t.Errorf("expected no error logs for successful event, got %+v", trace.ErrorLogs)
		}
	}

	assertHealthy := func() {
		t.Helper()
		healthReq := httptest.NewRequest(http.MethodGet, "/healthz", nil)
		healthRec := httptest.NewRecorder()
		h.ServeHTTP(healthRec, healthReq)
		if healthRec.Code != http.StatusOK {
			t.Errorf("expected service to remain healthy with status 200, got %d: %s", healthRec.Code, healthRec.Body.String())
		}
	}

	tracePath := "/trace/" + accepted.RequestID
	var activeTraceRec *httptest.ResponseRecorder
	defer func() {
		if recovered := recover(); recovered != nil {
			if activeTraceRec != nil {
				assertTrace(activeTraceRec)
			}
			assertHealthy()
			panic(recovered)
		}
	}()

	for attempt := 0; attempt < 2; attempt++ {
		traceReq := httptest.NewRequest(http.MethodGet, tracePath, nil)
		activeTraceRec = httptest.NewRecorder()
		h.ServeHTTP(activeTraceRec, traceReq)
		assertTrace(activeTraceRec)
	}
	assertHealthy()
}
