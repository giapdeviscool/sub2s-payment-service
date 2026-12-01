package middleware

import (
	"context"
	"net/http"
	"strings"

	"sub2s-payment-service/internal/identity"
	"sub2s-payment-service/internal/util/apperror"
	"sub2s-payment-service/internal/util/httpx"
)

type SessionVerifier interface {
	Verify(string) (identity.User, error)
}
type ClientAuthenticator interface {
	Authenticate(context.Context, string, string) (identity.Client, error)
}

func SessionAuth(verifier SessionVerifier) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			parts := strings.Fields(r.Header.Get("Authorization"))
			if len(r.Header.Values("Authorization")) != 1 || len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
				httpx.LegacyError(w, apperror.New(apperror.Authentication, "Truy cập bị từ chối. Thiếu Token xác thực Bearer trên Header Authorization."))
				return
			}
			user, err := verifier.Verify(parts[1])
			if err != nil || !user.Valid() {
				httpx.LegacyError(w, apperror.New(apperror.Authentication, "Token đã hết hạn hoặc chữ ký số không hợp lệ."))
				return
			}
			next.ServeHTTP(w, r.WithContext(identity.WithUser(r.Context(), user)))
		})
	}
}

// AdminOnly follows SessionAuth; ownership checks stay with each use case.
func AdminOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, ok := identity.UserFrom(r.Context())
		if !ok {
			httpx.LegacyError(w, apperror.New(apperror.Authentication, "Authentication required"))
			return
		}
		if user.Role != identity.Admin {
			httpx.LegacyError(w, apperror.New(apperror.Forbidden, "Từ chối truy cập. Bạn không có quyền Admin."))
			return
		}
		next.ServeHTTP(w, r)
	})
}

func ClientAuth(authenticator ClientAuthenticator) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			credentialID, secret := r.Header.Get("X-Client-Id"), r.Header.Get("X-Secret-Key")
			if credentialID == "" || secret == "" || len(r.Header.Values("X-Client-Id")) != 1 || len(r.Header.Values("X-Secret-Key")) != 1 {
				httpx.Error(w, r, apperror.New(apperror.Authentication, "Truy cập bị từ chối. Thiếu thông tin xác thực X-Client-Id hoặc X-Secret-Key trên Header."))
				return
			}
			client, err := authenticator.Authenticate(r.Context(), credentialID, secret)
			if err != nil {
				httpx.Error(w, r, err)
				return
			}
			if client.ID == "" || client.CredentialID == "" {
				httpx.Error(w, r, apperror.New(apperror.Authentication, "Invalid client credentials"))
				return
			}
			next.ServeHTTP(w, r.WithContext(identity.WithClient(r.Context(), client)))
		})
	}
}
