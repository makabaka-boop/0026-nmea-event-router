package httpserver

import (
	"log"
	"net/http"
)

// WithLogging wraps a handler with request logging and body limiting middleware.
func WithLogging(h http.Handler, logger *log.Logger) http.Handler {
	rec := &statusRecorder{}
	return chain(h,
		limitBodyMiddleware,
		requireJSONMiddleware,
		logMiddleware(rec, func(format string, args ...interface{}) {
			logger.Printf(format, args...)
		}),
	)
}
