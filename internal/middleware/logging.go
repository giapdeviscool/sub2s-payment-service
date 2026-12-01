package middleware

import (
	"log/slog"
	"net/http"
	"time"

	"sub2s-payment-service/internal/util/httpx"
)

type responseWriter struct {
	http.ResponseWriter
	status int
}

func (w *responseWriter) WriteHeader(status int) {
	if w.status != 0 {
		return
	}
	// Informational responses do not commit the final response.
	if status >= 100 && status < 200 {
		w.ResponseWriter.WriteHeader(status)
		return
	}
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

func (w *responseWriter) Write(body []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(body)
}

func (w *responseWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func Logging(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		response := &responseWriter{ResponseWriter: w}
		defer func() {
			status := response.status
			if status == 0 {
				status = http.StatusOK
			}
			// Do not log headers, bodies, query strings or config secrets.
			logger.Info("http request", "method", r.Method, "path", r.URL.Path,
				"status", status, "duration", time.Since(started), "requestId", httpx.RequestID(r.Context()))
		}()
		next.ServeHTTP(response, r)
	})
}
