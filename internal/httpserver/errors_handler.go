package httpserver

import (
	"net/http"

	"nmea-event-router/internal/model"
)

func (s *Server) handleListErrorLogs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, model.CodeValidationError, "method not allowed", "")
		return
	}
	q := r.URL.Query()
	requestID := q.Get("request_id")
	limit := parseIntDefault(q.Get("limit"), 100)
	if limit < 1 {
		limit = 100
	}
	if limit > 500 {
		limit = 500
	}
	resp, err := s.query.ListErrorLogs(requestID, limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, model.CodeInternalError, "internal error", "")
		return
	}
	writeJSON(w, http.StatusOK, resp)
}
