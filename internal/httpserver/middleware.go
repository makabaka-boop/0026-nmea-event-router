package httpserver

import (
	"net/http"
	"time"
)

// statusRecorder captures the HTTP status for logging.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

type middleware func(http.Handler) http.Handler

// logMiddleware logs requests with their status and duration.
func logMiddleware(rec *statusRecorder, logf func(format string, args ...interface{})) middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			rec.ResponseWriter = w
			rec.status = http.StatusOK
			next.ServeHTTP(rec, r)
			logf("%s %s -> %d (%s)", r.Method, r.URL.Path, rec.status, time.Since(start))
		})
	}
}

// chain applies middlewares in order.
func chain(h http.Handler, mws ...middleware) http.Handler {
	for i := len(mws) - 1; i >= 0; i-- {
		h = mws[i](h)
	}
	return h
}
