//go:build integration

package foundation_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"sub2s-payment-service/internal/app"
	"sub2s-payment-service/internal/config"
	"sub2s-payment-service/internal/security"
	"sub2s-payment-service/test/testutil"
)

func TestAppServesHealthAndShutsDown(t *testing.T) {
	dsn := testutil.Database(t)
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
	application, err := app.New(context.Background(), cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	finished := make(chan error, 1)
	go func() { finished <- application.Serve(ctx, listener) }()
	client := &http.Client{Timeout: 3 * time.Second}
	defer client.CloseIdleConnections()
	response, err := client.Get("http://" + listener.Addr().String() + "/health")
	if err != nil {
		t.Fatal(err)
	}
	var body struct {
		Status string `json:"status"`
	}
	err = json.NewDecoder(response.Body).Decode(&body)
	response.Body.Close()
	if err != nil || response.StatusCode != 200 || body.Status != "ok" {
		t.Fatalf("health: status=%d, error=%v", response.StatusCode, err)
	}
	cancel()
	select {
	case err := <-finished:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("app did not shut down")
	}
	if connection, err := net.DialTimeout("tcp", listener.Addr().String(), 100*time.Millisecond); err == nil {
		connection.Close()
		t.Fatal("listener still accepts connections after shutdown")
	}
}
