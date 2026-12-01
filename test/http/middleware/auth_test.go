package middleware_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"sub2s-payment-service/internal/identity"
	"sub2s-payment-service/internal/middleware"
)

type verifier struct {
	user identity.User
	err  error
}

func (v verifier) Verify(string) (identity.User, error) { return v.user, v.err }

type authenticator struct {
	result identity.Client
	err    error
}

func (a authenticator) Authenticate(context.Context, string, string) (identity.Client, error) {
	return a.result, a.err
}

func TestSessionAndAdminMiddleware(t *testing.T) {
	for _, test := range []struct {
		name, header string
		user         identity.User
		err          error
		admin        bool
		status       int
	}{
		{name: "missing", status: 401},
		{name: "malformed", header: "Bearer", status: 401},
		{name: "bad signature", header: "Bearer bad", err: errors.New("private-value"), status: 401},
		{name: "developer", header: "Bearer valid", user: identity.User{ID: "one", Username: "dev", Role: identity.Developer}, status: 204},
		{name: "developer denied admin", header: "Bearer valid", user: identity.User{ID: "one", Username: "dev", Role: identity.Developer}, admin: true, status: 403},
		{name: "admin", header: "Bearer valid", user: identity.User{ID: "one", Username: "admin", Role: identity.Admin}, admin: true, status: 204},
		{name: "unknown role", header: "Bearer valid", user: identity.User{ID: "one", Username: "dev", Role: "unknown"}, status: 401},
	} {
		t.Run(test.name, func(t *testing.T) {
			next := http.Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if user, ok := identity.UserFrom(r.Context()); !ok || user != test.user {
					t.Error("missing user identity")
				}
				w.WriteHeader(204)
			}))
			if test.admin {
				next = middleware.AdminOnly(next)
			}
			handler := middleware.SessionAuth(verifier{user: test.user, err: test.err})(next)
			request := httptest.NewRequest("GET", "/admin", nil)
			if test.header != "" {
				request.Header.Set("Authorization", test.header)
			}
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != test.status {
				t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
			}
			if strings.Contains(response.Body.String(), "private-value") || strings.Contains(response.Body.String(), `"code"`) {
				t.Fatal("session error does not match legacy envelope")
			}
		})
	}
}

func TestClientMiddlewareKeepsInternalID(t *testing.T) {
	identityValue := identity.Client{ID: "internal-uuid", CredentialID: "client_public"}
	handler := middleware.ClientAuth(authenticator{result: identityValue})(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		actual, ok := identity.ClientFrom(r.Context())
		if !ok || actual != identityValue {
			t.Error("client credential was confused with internal ID")
		}
		w.WriteHeader(204)
	}))
	for _, valid := range []bool{false, true} {
		request := httptest.NewRequest("GET", "/client", nil)
		if valid {
			request.Header.Set("X-Client-Id", "client_public")
			request.Header.Set("X-Secret-Key", "secret")
		}
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		expected := 401
		if valid {
			expected = 204
		}
		if response.Code != expected {
			t.Fatal(response.Body.String())
		}
		if !valid && !strings.Contains(response.Body.String(), `"code":"authentication_error"`) {
			t.Fatal("client API envelope changed")
		}
	}
}
