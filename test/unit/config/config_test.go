package config_test

import (
	"strings"
	"testing"
	"time"

	"sub2s-payment-service/internal/config"
)

func TestCommandConfiguration(t *testing.T) {
	env := map[string]string{"DATABASE_URL": "postgres://test:test@localhost/test"}
	getenv := func(key string) string { return env[key] }
	cfg, err := config.Parse(config.API, getenv)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Address() != "0.0.0.0:8099" || cfg.StartupTimeout != 10*time.Second || cfg.ShutdownTimeout <= 0 || cfg.MaxBodyBytes != 1<<20 {
		t.Fatalf("unexpected API defaults")
	}
	env["HOST"], env["PORT"] = "::1", "8100"
	cfg, err = config.Parse(config.API, getenv)
	if err != nil || cfg.Address() != "[::1]:8100" {
		t.Fatalf("IPv6 address: %s, %v", cfg.Address(), err)
	}
	// Migrations must not require HTTP, admin, RSA or Paddle configuration.
	env["PORT"], env["HTTP_READ_TIMEOUT"], env["LOG_LEVEL"] = "invalid", "invalid", "invalid"
	cfg, err = config.Parse(config.Migrate, getenv)
	if err != nil || cfg.MigrationTimeout != 2*time.Minute {
		t.Fatalf("migration config: %v", err)
	}
}

func TestBootstrapConfigurationIsScoped(t *testing.T) {
	cfg, err := config.Parse(config.InitKeys, func(string) string { return "" })
	if err != nil || cfg.PrivateKeyPath != "keys/private.key" || cfg.PublicKeyPath != "keys/public.key" {
		t.Fatalf("init-keys config: %v", err)
	}
	env := map[string]string{"DATABASE_URL": "postgres://localhost/test", "ADMIN_USERNAME": "admin", "ADMIN_PASSWORD": "private-test", "PORT": "invalid"}
	cfg, err = config.Parse(config.Seed, func(key string) string { return env[key] })
	if err != nil || cfg.AdminUsername != "admin" {
		t.Fatalf("seed config: %v", err)
	}
	delete(env, "ADMIN_PASSWORD")
	if _, err := config.Parse(config.Seed, func(key string) string { return env[key] }); err == nil {
		t.Fatal("seed accepted missing password")
	}
}

func TestRejectInvalidConfigurationWithoutEchoingValues(t *testing.T) {
	for _, test := range []struct{ key, value string }{
		{"DATABASE_URL", ""}, {"PORT", "0"}, {"PORT", "65536"}, {"PORT", "secret-value"},
		{"STARTUP_TIMEOUT", "0s"}, {"SHUTDOWN_TIMEOUT", "-1s"}, {"HTTP_READ_TIMEOUT", "1s"},
		{"HTTP_WRITE_TIMEOUT", "not-a-duration"}, {"HTTP_MAX_BODY_BYTES", "0"}, {"LOG_LEVEL", "secret-value"},
	} {
		t.Run(test.key+test.value, func(t *testing.T) {
			env := map[string]string{"DATABASE_URL": "postgres://test:password-secret@localhost/test", test.key: test.value}
			_, err := config.Parse(config.API, func(key string) string { return env[key] })
			if err == nil {
				t.Fatal("expected invalid config to fail")
			}
			if strings.Contains(err.Error(), "secret-value") || strings.Contains(err.Error(), "password-secret") {
				t.Fatal("validation leaked configuration value")
			}
		})
	}
	if _, err := config.Parse(config.Migrate, func(key string) string {
		if key == "DATABASE_URL" {
			return "postgres://localhost/test"
		}
		if key == "MIGRATION_TIMEOUT" {
			return "-1s"
		}
		return ""
	}); err == nil {
		t.Fatal("negative migration timeout accepted")
	}
}
