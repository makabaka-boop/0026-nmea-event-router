package httpserver

import (
	"log"
	"net/http"
)

// WithLogging wraps a handler with request logging and body limiting middleware.
func WithLogging(h http.Handler, logger *log.Logger) http.Handler {
	return chain(h,
		limitBodyMiddleware,
		requireJSONMiddleware,
		logMiddleware(func(format string, args ...interface{}) {
			logger.Printf(format, args...)
		}),
	)
}
