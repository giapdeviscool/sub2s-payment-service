package middleware

import (
	"log/slog"
	"net/http"

	"sub2s-payment-service/internal/util/apperror"
	"sub2s-payment-service/internal/util/httpx"
)

func Recovery(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if recovered := recover(); recovered != nil {
				if recovered == http.ErrAbortHandler {
					panic(recovered)
				}
				// Panic values may contain credentials or request data.
				logger.Error("request panicked", "requestId", httpx.RequestID(r.Context()))
				if response, ok := w.(*responseWriter); ok && response.status != 0 {
					panic(http.ErrAbortHandler)
				}
				httpx.Error(w, r, apperror.New(apperror.Internal, "Internal server error"))
			}
		}()
		next.ServeHTTP(w, r)
	})
}
