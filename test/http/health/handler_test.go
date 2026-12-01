package health_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"sub2s-payment-service/internal/config"
)

type pinger struct {
	err   error
	panic bool
}

func (p pinger) Ping(context.Context) error {
	if p.panic {
		panic("private-credential")
	}
	return p.err
}

func TestRouterHealthAndErrors(t *testing.T) {
	for _, test := range []struct {
		name, method, path string
		db                 pinger
		status             int
		code               string
	}{
		{"healthy", "GET", "/health", pinger{}, 200, ""},
		{"root", "GET", "/", pinger{}, 200, ""},
		{"unavailable", "GET", "/health", pinger{err: errors.New("private-credential")}, 503, "service_unavailable"},
		{"panic", "GET", "/health", pinger{panic: true}, 500, "internal_error"},
		{"missing", "GET", "/missing?secret=private-credential", pinger{}, 404, "not_found"},
		{"wrong method", "POST", "/health", pinger{}, 405, "validation_error"},
	} {
		t.Run(test.name, func(t *testing.T) {
			var logs bytes.Buffer
			router := config.NewRouter(test.db, slog.New(slog.NewJSONHandler(&logs, nil)), 1024)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(test.method, test.path, nil))
			if response.Code != test.status {
				t.Fatalf("status %d, body %s", response.Code, response.Body.String())
			}
			if test.status == http.StatusMethodNotAllowed && response.Header().Get("Allow") != "GET, HEAD" {
				t.Fatalf("incorrect allowed methods: %q", response.Header().Get("Allow"))
			}
			if response.Header().Get("X-Request-Id") == "" || !strings.HasPrefix(response.Header().Get("Content-Type"), "application/json") {
				t.Fatal("missing JSON/request-ID headers")
			}
			var body map[string]any
			if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if test.code != "" {
				if body["code"] != test.code || body["requestId"] != response.Header().Get("X-Request-Id") || body["data"] != nil {
					t.Fatalf("invalid error envelope: %v", body)
				}
			} else if body["status"] != "ok" {
				t.Fatalf("health response: %v", body)
			}
			if strings.Contains(response.Body.String()+logs.String(), "private-credential") {
				t.Fatal("private value leaked")
			}
		})
	}
}

func TestRouterRegistrationsAndBodyLimit(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil))
	router := config.NewRouter(pinger{}, logger, 8, func(router chi.Router) {
		router.Post("/api/v1/admin/clients/{id}", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Client-ID", r.PathValue("id"))
			w.WriteHeader(http.StatusCreated)
		})
	})
	for _, test := range []struct {
		name, method, path, body string
		status                   int
	}{
		{"registered route", http.MethodPost, "/api/v1/admin/clients/app-1", "{}", http.StatusCreated},
		{"body limit", http.MethodPost, "/api/v1/admin/clients/app-1", strings.Repeat("x", 9), http.StatusBadRequest},
		{"routing error before body limit", http.MethodGet, "/api/v1/admin/clients/app-1", strings.Repeat("x", 9), http.StatusMethodNotAllowed},
		{"missing route before body limit", http.MethodPost, "/missing", strings.Repeat("x", 9), http.StatusNotFound},
		{"root is exact", http.MethodGet, "/nested/path", "", http.StatusNotFound},
	} {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(test.method, test.path, strings.NewReader(test.body))
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != test.status {
				t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
			}
			if test.status == http.StatusCreated {
				if response.Header().Get("Client-ID") != "app-1" {
					t.Fatal("route parameter missing")
				}
				return
			}
			var body map[string]any
			if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if test.status == http.StatusBadRequest && (len(body) != 4 || body["status"] != "fail") {
				t.Fatalf("dashboard error envelope changed: %v", body)
			}
		})
	}
}
