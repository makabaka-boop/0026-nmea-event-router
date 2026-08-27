package httpserver

import (
	"net/http"
	"strings"

	"nmea-event-router/internal/model"
	"nmea-event-router/internal/service"
)

func (s *Server) handleGetDevice(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, model.CodeValidationError, "method not allowed", "")
		return
	}
	deviceID := strings.TrimPrefix(r.URL.Path, "/devices/")
	deviceID = strings.TrimSuffix(deviceID, "/positions")
	resp, err := s.query.GetDeviceInfo(deviceID)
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

func (s *Server) handleListRawMessages(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, model.CodeValidationError, "method not allowed", "")
		return
	}
	q := r.URL.Query()
	deviceID := q.Get("device_id")
	limit := parseIntDefault(q.Get("limit"), 100)
	if limit < 1 {
		limit = 100
	}
	if limit > 500 {
		limit = 500
	}
	resp, err := s.query.ListRawMessages(deviceID, limit)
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
