package documentation_test

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"sub2s-payment-service/internal/config"
)

func TestSwaggerRoutes(t *testing.T) {
	// Documentation must work without a database connection or session.
	router := config.NewRouter(nil, slog.New(slog.NewTextHandler(io.Discard, nil)), 1024)
	for _, path := range []string{"/documentation", "/documentation/"} {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		if response.Code != http.StatusMovedPermanently || response.Header().Get("Location") != "/documentation/index.html" {
			t.Fatalf("%s: status=%d location=%q", path, response.Code, response.Header().Get("Location"))
		}
	}
	for _, asset := range []struct{ path, contentType string }{
		{"/documentation/index.html", "text/html"},
		{"/documentation/swagger-ui.css", "text/css"},
		{"/documentation/swagger-ui-bundle.js", "application/javascript"},
		{"/documentation/doc.json", "application/json"},
	} {
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			t.Run(method+asset.path, func(t *testing.T) {
				response := httptest.NewRecorder()
				router.ServeHTTP(response, httptest.NewRequest(method, asset.path, nil))
				if response.Code != http.StatusOK || !strings.HasPrefix(response.Header().Get("Content-Type"), asset.contentType) {
					t.Fatalf("status=%d content-type=%q", response.Code, response.Header().Get("Content-Type"))
				}
				if response.Header().Get("X-Request-Id") == "" {
					t.Fatal("missing request identifier")
				}
			})
		}
	}
}

func TestSwaggerDocumentsImplementedAPI(t *testing.T) {
	router := config.NewRouter(nil, slog.New(slog.NewTextHandler(io.Discard, nil)), 1024)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/documentation/doc.json", nil))
	var doc struct {
		Swagger string `json:"swagger"`
		Host    string `json:"host"`
		Paths   map[string]map[string]struct {
			Security []map[string][]string `json:"security"`
		} `json:"paths"`
		SecurityDefinitions map[string]struct {
			Type string `json:"type"`
			Name string `json:"name"`
			In   string `json:"in"`
		} `json:"securityDefinitions"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Swagger != "2.0" || doc.Host != "" {
		t.Fatalf("unexpected version or hardcoded host: %q %q", doc.Swagger, doc.Host)
	}
	count := 0
	for _, operations := range doc.Paths {
		count += len(operations)
	}
	if count != 7 {
		t.Fatalf("expected 7 documented operations, got %d", count)
	}
	for _, endpoint := range []struct {
		path, method string
		protected    bool
	}{
		{"/", "get", false},
		{"/health", "get", false},
		{"/api/v1/admin/login", "post", false},
		{"/api/v1/admin/clients", "get", true},
		{"/api/v1/admin/clients", "post", true},
		{"/api/v1/admin/clients/{id}", "put", true},
		{"/api/v1/admin/clients/{id}/regenerate-key", "post", true},
	} {
		op, ok := doc.Paths[endpoint.path][endpoint.method]
		if !ok {
			t.Fatalf("missing %s %s", endpoint.method, endpoint.path)
		}
		if endpoint.protected {
			if len(op.Security) != 1 {
				t.Fatalf("missing auth for %s %s", endpoint.method, endpoint.path)
			}
			if _, ok := op.Security[0]["BearerAuth"]; !ok {
				t.Fatalf("missing BearerAuth for %s %s", endpoint.method, endpoint.path)
			}
		} else if len(op.Security) != 0 {
			t.Fatalf("public endpoint requires auth: %s", endpoint.path)
		}
	}
	auth := doc.SecurityDefinitions["BearerAuth"]
	if auth.Type != "apiKey" || auth.Name != "Authorization" || auth.In != "header" {
		t.Fatalf("invalid BearerAuth: %+v", auth)
	}
}
