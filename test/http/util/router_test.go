package util_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"sub2s-payment-service/internal/util"
)

func TestRouterMethodsAndAuthentication(t *testing.T) {
	router := util.NewRouter()
	router.Get("/clients/{id}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Client-ID", r.PathValue("id"))
		w.WriteHeader(http.StatusOK)
	})
	auth := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "Bearer test-token" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
	router.With(auth).Post("/clients/{id}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Client-ID", r.PathValue("id"))
		w.WriteHeader(http.StatusCreated)
	})

	for _, test := range []struct {
		name, method, path, token string
		status                    int
		clientID                  string
	}{
		{"get", http.MethodGet, "/clients/app-1", "", http.StatusOK, "app-1"},
		{"head uses get", http.MethodHead, "/clients/app-1", "", http.StatusOK, "app-1"},
		{"post requires auth", http.MethodPost, "/clients/app-1", "", http.StatusUnauthorized, ""},
		{"post with auth", http.MethodPost, "/clients/app-1", "Bearer test-token", http.StatusCreated, "app-1"},
		{"wrong method", http.MethodDelete, "/clients/app-1", "", http.StatusMethodNotAllowed, ""},
		{"missing route", http.MethodGet, "/missing", "", http.StatusNotFound, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(test.method, test.path, nil)
			request.Header.Set("Authorization", test.token)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != test.status || response.Header().Get("Client-ID") != test.clientID {
				t.Fatalf("status=%d, client ID=%q", response.Code, response.Header().Get("Client-ID"))
			}
		})
	}
}
