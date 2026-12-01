//go:build integration

package client_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"sub2s-payment-service/internal/app"
	"sub2s-payment-service/internal/config"
	"sub2s-payment-service/internal/database"
	"sub2s-payment-service/internal/identity"
	"sub2s-payment-service/internal/middleware"
	"sub2s-payment-service/internal/migration"
	"sub2s-payment-service/internal/modules/client"
	"sub2s-payment-service/internal/modules/session"
	"sub2s-payment-service/internal/security"
	"sub2s-payment-service/test/testutil"
)

func TestDashboardAndClientAuthenticationFlow(t *testing.T) {
	dsn := testutil.Database(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	runner, err := migration.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	if err := runner.Run(ctx, "up", io.Discard); err != nil {
		t.Fatal(err)
	}
	runner.Close()
	pool, err := database.Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	users := session.NewPostgresRepository(pool)
	if _, err := session.SeedAdmin(ctx, users, "admin", "admin-password", false); err != nil {
		t.Fatal(err)
	}
	devA, devB := security.NewUUID(), security.NewUUID()
	const legacyHash = "$2b$10$7m3IzaSuPUe3WP/x2zpE..fS.vTPtCbrodAqv/yRpJ7TPOHyzvg4G"
	if _, err := pool.Exec(ctx, `INSERT INTO users (id, username, password, role) VALUES ($1, 'dev-a', $3, 'client'), ($2, 'dev-b', $3, 'client')`, devA, devB, legacyHash); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Parse(config.API, func(key string) string {
		if key == "DATABASE_URL" {
			return dsn
		}
		return ""
	})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	cfg.PrivateKeyPath, cfg.PublicKeyPath = filepath.Join(dir, "private.key"), filepath.Join(dir, "public.key")
	if _, err := security.InitKeys(cfg.PrivateKeyPath, cfg.PublicKeyPath); err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	application, err := app.New(ctx, cfg, slog.New(slog.NewTextHandler(&logs, nil)))
	if err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	serverContext, stop := context.WithCancel(ctx)
	finished := make(chan error, 1)
	stopped := false
	go func() { finished <- application.Serve(serverContext, listener) }()
	t.Cleanup(func() {
		if stopped {
			return
		}
		stop()
		select {
		case err := <-finished:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(3 * time.Second):
			t.Error("server did not shut down")
		}
	})
	httpClient := &http.Client{Timeout: 3 * time.Second}
	defer httpClient.CloseIdleConnections()
	base := "http://" + listener.Addr().String()
	do := func(method, path, token string, input any, expected int) map[string]any {
		t.Helper()
		var body []byte
		if input != nil {
			body, err = json.Marshal(input)
			if err != nil {
				t.Fatal(err)
			}
		}
		request, err := http.NewRequestWithContext(ctx, method, base+path, bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		if input != nil {
			request.Header.Set("Content-Type", "application/json")
		}
		if token != "" {
			request.Header.Set("Authorization", "Bearer "+token)
		}
		response, err := httpClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		var result map[string]any
		if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
			t.Fatal(err)
		}
		if response.StatusCode != expected {
			t.Fatalf("%s %s: status=%d body=%v", method, path, response.StatusCode, result)
		}
		if response.Header.Get("X-Request-Id") == "" {
			t.Fatal("request ID header missing")
		}
		if expected != 405 && len(result) != 4 {
			t.Fatalf("dashboard legacy envelope changed: %v", result)
		}
		return result
	}
	login := func(username, password string) string {
		t.Helper()
		result := do("POST", "/api/v1/admin/login", "", map[string]string{"username": username, "password": password}, 200)
		return result["data"].(map[string]any)["token"].(string)
	}
	adminToken := login("admin", "admin-password")
	devAToken, devBToken := login("dev-a", "legacy-test-password"), login("dev-b", "legacy-test-password")
	do("POST", "/api/v1/admin/login", "", map[string]string{"username": "admin", "password": "wrong-password"}, 401)
	do("GET", "/api/v1/admin/clients", "", nil, 401)
	do("GET", "/api/v1/admin/clients", "invalid-token", nil, 401)
	do("DELETE", "/api/v1/admin/clients", adminToken, nil, 405)
	create := func(token, name, owner string) map[string]any {
		t.Helper()
		result := do("POST", "/api/v1/admin/clients", token, map[string]any{"name": name, "webhookUrl": "https://example.test/callback", "allowedOrigins": []string{"https://example.test"}, "userId": owner}, 201)
		return result["data"].(map[string]any)
	}
	a := create(devAToken, "App A", devB)
	if a["userId"] != devA {
		t.Fatal("developer assigned someone else as owner")
	}
	b := create(adminToken, "App B", devB)
	id, credential, originalSecret := a["id"].(string), a["clientId"].(string), a["secretKey"].(string)
	if !security.ValidUUID(id) || !strings.HasPrefix(credential, "client_") || !strings.HasPrefix(originalSecret, "sec_") || !strings.HasPrefix(a["webhookSecret"].(string), "whsec_") {
		t.Fatal("credential formats changed")
	}
	listA := do("GET", "/api/v1/admin/clients", devAToken, nil, 200)["data"].(map[string]any)["clients"].([]any)
	if len(listA) != 1 || listA[0].(map[string]any)["id"] != id {
		t.Fatal("developer list crossed owner boundary")
	}
	for _, item := range listA {
		entry := item.(map[string]any)
		for _, field := range []string{"secretKey", "secretKeyHash", "webhookSecret", "user"} {
			if _, exists := entry[field]; exists {
				t.Fatalf("developer list exposed %s", field)
			}
		}
	}
	listAdmin := do("GET", "/api/v1/admin/clients", adminToken, nil, 200)["data"].(map[string]any)["clients"].([]any)
	if len(listAdmin) != 2 || listAdmin[0].(map[string]any)["user"] == nil {
		t.Fatal("admin list omitted owner info")
	}
	legacyID := security.NewUUID()
	if _, err := pool.Exec(ctx, `INSERT INTO clients (id, name, client_id, secret_key_hash, webhook_url, webhook_secret)
		VALUES ($1, 'Legacy unowned', 'client_legacy', $2, 'https://example.test', 'whsec_legacy')`, legacyID, legacyHash); err != nil {
		t.Fatal(err)
	}
	legacyList := do("GET", "/api/v1/admin/clients", adminToken, nil, 200)["data"].(map[string]any)["clients"].([]any)
	if len(legacyList) != 3 {
		t.Fatal("admin cannot see unowned legacy client")
	}
	for _, item := range legacyList {
		entry := item.(map[string]any)
		if entry["id"] == legacyID {
			owner, present := entry["user"]
			origins, isArray := entry["allowedOrigins"].([]any)
			if !present || owner != nil || entry["userId"] != nil || !isArray || len(origins) != 0 {
				t.Fatal("legacy null-owner/empty-origins response changed")
			}
		}
	}
	do("PUT", "/api/v1/admin/clients/"+b["id"].(string), devAToken, map[string]any{"name": "stolen"}, 403)
	do("POST", "/api/v1/admin/clients/"+id+"/regenerate-key", devBToken, nil, 403)
	do("PUT", "/api/v1/admin/clients/"+id, devAToken, map[string]any{"userId": devB}, 403)
	do("PUT", "/api/v1/admin/clients/"+id, devAToken, map[string]any{"isActive": nil}, 400)
	do("PUT", "/api/v1/admin/clients/not-uuid", adminToken, map[string]any{"name": "bad"}, 400)
	do("PUT", "/api/v1/admin/clients/"+security.NewUUID(), adminToken, map[string]any{"name": "missing"}, 404)
	do("POST", "/api/v1/admin/clients", adminToken, map[string]any{"name": "bad", "webhookUrl": "javascript:invalid"}, 400)
	do("POST", "/api/v1/admin/clients", adminToken, map[string]any{"name": "missing owner", "webhookUrl": "https://example.test", "userId": security.NewUUID()}, 404)
	repo := client.NewPostgresRepository(pool)
	clients := client.NewService(repo)
	auth := func(secret string, expected int) {
		t.Helper()
		handler := middleware.ClientAuth(clients)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			principal, ok := identity.ClientFrom(r.Context())
			if !ok || principal.ID != id || principal.CredentialID != credential {
				t.Error("credential/internal ID confusion")
			}
			w.WriteHeader(204)
		}))
		request := httptest.NewRequest("GET", "/test-client", nil)
		request.Header.Set("X-Client-Id", credential)
		request.Header.Set("X-Secret-Key", secret)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != expected {
			t.Fatalf("client auth: status=%d body=%s", response.Code, response.Body.String())
		}
	}
	auth(originalSecret, 204)
	auth("wrong-secret", 401)
	rotation := do("POST", "/api/v1/admin/clients/"+id+"/regenerate-key", devAToken, nil, 200)["data"].(map[string]any)
	newSecret := rotation["secretKey"].(string)
	auth(originalSecret, 401)
	auth(newSecret, 204)
	updated := do("PUT", "/api/v1/admin/clients/"+id, devAToken, map[string]any{"isActive": false, "allowedOrigins": []string{}}, 200)["data"].(map[string]any)
	if updated["isActive"] != false || len(updated["allowedOrigins"].([]any)) != 0 {
		t.Fatal("false/empty patch values were lost")
	}
	auth(newSecret, 401)
	do("PUT", "/api/v1/admin/clients/"+id, adminToken, map[string]any{"isActive": true, "userId": devB}, 200)
	do("PUT", "/api/v1/admin/clients/"+id, devAToken, map[string]any{"name": "former owner"}, 403)
	former := identity.User{ID: devA, Username: "dev-a", Role: identity.Developer}
	name := "bypass service"
	if _, err := repo.Update(ctx, id, former, client.UpdateRequest{Name: &name}); err == nil {
		t.Fatal("SQL update bypassed current ownership")
	}
	if _, err := repo.Rotate(ctx, id, former, legacyHash); err == nil {
		t.Fatal("SQL key rotation bypassed current ownership")
	}
	if _, err := clients.Authenticate(ctx, id, newSecret); err == nil {
		t.Fatal("internal UUID accepted as public credential")
	}
	// Check logs only after stopping the concurrent HTTP writer.
	stop()
	select {
	case err := <-finished:
		if err != nil {
			t.Fatal(err)
		}
		stopped = true
	case <-time.After(3 * time.Second):
		t.Fatal("shutdown timed out")
	}
	for _, private := range []string{"admin-password", "legacy-test-password", adminToken, originalSecret, newSecret, a["webhookSecret"].(string)} {
		if strings.Contains(logs.String(), private) {
			t.Fatal("application log exposed a password/token/secret")
		}
	}
}
