package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"nmea-event-router/internal/ingest"
	"nmea-event-router/internal/model"
	"nmea-event-router/internal/service"
)

// Server wires the HTTP handlers to the services.
type Server struct {
	ingest *service.IngestService
	query  *service.QueryService
	health *service.HealthService
}

// NewServer returns a Server.
func NewServer(ingestSvc *service.IngestService, querySvc *service.QueryService, healthSvc *service.HealthService) *Server {
	return &Server{ingest: ingestSvc, query: querySvc, health: healthSvc}
}

// Handler returns the fully routed http.Handler.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/ingest/nmea", s.handleIngestNMEA)
	mux.HandleFunc("/ingest/event", s.handleIngestEvent)
	mux.HandleFunc("/devices/", s.handleDevices)
	mux.HandleFunc("/events/", s.handleGetEvent)
	mux.HandleFunc("/raw-messages", s.handleListRawMessages)
	mux.HandleFunc("/trace/", s.handleTraceRequest)
	mux.HandleFunc("/error-logs", s.handleListErrorLogs)
	mux.HandleFunc("/healthz", s.handleHealth)
	return mux
}

// handleDevices dispatches /devices/{id} and /devices/{id}/positions.
func (s *Server) handleDevices(w http.ResponseWriter, r *http.Request) {
	if strings.HasSuffix(r.URL.Path, "/positions") {
		s.handleListPositions(w, r)
		return
	}
	s.handleGetDevice(w, r)
}

func (s *Server) handleIngestNMEA(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, model.CodeValidationError, "method not allowed", "")
		return
	}
	var req ingest.NMEARequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, model.CodeValidationError, "invalid JSON body", "")
		return
	}
	ctx, cancel := context.WithCancel(r.Context())
	cancel()
	requestID, _, err := s.ingest.IngestNMEAContext(ctx, req)
	if err != nil {
		s.writeIngestError(w, err, requestID)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{
		"request_id": requestID,
		"event_id":   "",
		"status":     "accepted",
	})
}

func (s *Server) handleIngestEvent(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, model.CodeValidationError, "method not allowed", "")
		return
	}
	var req ingest.EventRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, model.CodeValidationError, "invalid JSON body", "")
		return
	}
	requestID, eventID, err := s.ingest.IngestEvent(req)
	if err != nil {
		s.writeIngestError(w, err, requestID)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{
		"request_id": requestID,
		"event_id":   eventID,
		"status":     "accepted",
	})
}

func (s *Server) writeIngestError(w http.ResponseWriter, err error, requestID string) {
	switch {
	case errors.Is(err, ingest.ErrInvalidToken), errors.Is(err, ingest.ErrDeviceDisabled):
		writeError(w, http.StatusUnauthorized, model.CodeInvalidCredentials, err.Error(), requestID)
	case errors.Is(err, ingest.ErrChecksum):
		writeError(w, http.StatusUnprocessableEntity, model.CodeChecksumError, err.Error(), requestID)
	case errors.Is(err, ingest.ErrCoordinate):
		writeError(w, http.StatusUnprocessableEntity, model.CodeCoordinateOutOfRange, err.Error(), requestID)
	case errors.Is(err, ingest.ErrParse):
		writeError(w, http.StatusUnprocessableEntity, model.CodeParseError, err.Error(), requestID)
	case errors.Is(err, ingest.ErrDuplicate):
		writeError(w, http.StatusConflict, model.CodeDuplicateEventID, err.Error(), requestID)
	case errors.Is(err, ingest.ErrUnsupported):
		writeError(w, http.StatusUnprocessableEntity, model.CodeUnsupportedEventType, err.Error(), requestID)
	case errors.Is(err, ingest.ErrValidation):
		writeError(w, http.StatusBadRequest, model.CodeValidationError, err.Error(), requestID)
	default:
		writeError(w, http.StatusInternalServerError, model.CodeInternalError, "internal error", requestID)
	}
}

func (s *Server) handleListPositions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, model.CodeValidationError, "method not allowed", "")
		return
	}
	deviceID := trimPrefix(r.URL.Path, "/devices/")
	deviceID = trimSuffix(deviceID, "/positions")
	q := r.URL.Query()
	limit := parseIntDefault(q.Get("limit"), 100)
	if limit < 1 {
		limit = 100
	}
	if limit > 500 {
		limit = 500
	}
	start, _ := parseTime(q.Get("start_time"))
	end, _ := parseTime(q.Get("end_time"))

	resp, err := s.query.ListPositions(deviceID, start, end, limit)
	if err != nil {
		if service.IsNotFound(err) {
			writeError(w, http.StatusNotFound, model.CodeDeviceNotFound, "device not found", "")
			return
		}
		writeError(w, http.StatusInternalServerError, model.CodeInternalError, "internal error", "")
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleGetEvent(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, model.CodeValidationError, "method not allowed", "")
		return
	}
	eventID := trimPrefix(r.URL.Path, "/events/")
	resp, err := s.query.GetEvent(eventID)
	if err != nil {
		if service.IsNotFound(err) {
			writeError(w, http.StatusNotFound, model.CodeEventNotFound, "event not found", "")
			return
		}
		writeError(w, http.StatusInternalServerError, model.CodeInternalError, "internal error", "")
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, model.CodeValidationError, "method not allowed", "")
		return
	}
	writeJSON(w, http.StatusOK, s.health.Check())
}
