package httpserver

import (
	"net/http"
)

// maxBodyBytes limits request bodies to prevent unbounded reads.
const maxBodyBytes = 1 << 20 // 1 MiB

// limitBodyMiddleware wraps requests with a max-bytes reader.
func limitBodyMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Body != nil {
			r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
		}
		next.ServeHTTP(w, r)
	})
}
