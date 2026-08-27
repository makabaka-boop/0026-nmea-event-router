package httpserver

import (
	"encoding/json"
	"net/http"
)

// APIError is the uniform error envelope.
type APIError struct {
	Error ErrorBody `json:"error"`
}

// ErrorBody contains the error details.
type ErrorBody struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	RequestID string `json:"request_id"`
}

type responseReleaser interface {
	ReleaseResponse()
}

// writeError writes an APIError with the given status code.
func writeError(w http.ResponseWriter, status int, code, message, requestID string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(APIError{Error: ErrorBody{
		Code:      code,
		Message:   message,
		RequestID: requestID,
	}})
}

// writeJSON writes a JSON success response.
func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	releaser, releasesResponse := v.(responseReleaser)
	if releasesResponse {
		defer releaser.ReleaseResponse()
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err == nil && releasesResponse {
		releaser.ReleaseResponse()
	}
}
