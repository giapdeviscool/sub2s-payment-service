package middleware

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"

	"sub2s-payment-service/internal/util/httpx"
)

func RequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var nonce [16]byte
		if _, err := rand.Read(nonce[:]); err != nil {
			panic("cannot generate request ID")
		}
		id := hex.EncodeToString(nonce[:])
		w.Header().Set("X-Request-Id", id)
		next.ServeHTTP(w, r.WithContext(httpx.WithRequestID(r.Context(), id)))
	})
}
