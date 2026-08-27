package httpserver

import (
	"context"
	"net/http"
	"strings"

	"nmea-event-router/internal/model"
	"nmea-event-router/internal/service"
)

func (s *Server) handleTraceRequest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, model.CodeValidationError, "method not allowed", "")
		return
	}
	requestID := strings.TrimPrefix(r.URL.Path, "/trace/")
	if requestID == "" {
		writeError(w, http.StatusBadRequest, model.CodeValidationError, "request_id required", "")
		return
	}
	ctx, cancel := context.WithCancel(r.Context())
	cancel()
	resp, err := s.query.TraceRequest(ctx, requestID)
	if err != nil {
		if service.IsRawMessageNotFound(err) {
			writeError(w, http.StatusNotFound, model.CodeEventNotFound, "trace not found", "")
			return
		}
		writeError(w, http.StatusInternalServerError, model.CodeInternalError, "internal error", "")
		return
	}
	writeJSON(w, http.StatusOK, resp)
}
