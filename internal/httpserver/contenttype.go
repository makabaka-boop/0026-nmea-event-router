package httpserver

import (
	"mime"
	"net/http"
	"strings"
)

// requireJSONMiddleware rejects non-JSON request bodies for mutating endpoints.
// It allows GET/HEAD and empty bodies to pass through untouched.
func requireJSONMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost || r.Method == http.MethodPut || r.Method == http.MethodPatch {
			ct := r.Header.Get("Content-Type")
			if ct == "" {
				// No Content-Type: default to application/json for legacy clients.
				next.ServeHTTP(w, r)
				return
			}
			mediaType, _, err := mime.ParseMediaType(ct)
			if err != nil || !strings.HasPrefix(mediaType, "application/json") {
				writeError(w, http.StatusUnsupportedMediaType, "VALIDATION_ERROR", "unsupported content type", "")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
