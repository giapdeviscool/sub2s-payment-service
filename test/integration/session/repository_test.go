//go:build integration

package session_test

import (
	"context"
	"io"
	"testing"
	"time"

	"sub2s-payment-service/internal/database"
	"sub2s-payment-service/internal/migration"
	"sub2s-payment-service/internal/modules/session"
	"sub2s-payment-service/internal/security"
	"sub2s-payment-service/test/testutil"
)

func TestSeedIsExplicitAndNeverPromotesDeveloper(t *testing.T) {
	dsn := testutil.Database(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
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
	repo := session.NewPostgresRepository(pool)
	if changed, err := session.SeedAdmin(ctx, repo, "admin", "first-password", false); err != nil || !changed {
		t.Fatalf("seed: %v", err)
	}
	if changed, err := session.SeedAdmin(ctx, repo, "admin", "second-password", false); err != nil || changed {
		t.Fatalf("repeat seed changed password: %v", err)
	}
	user, err := repo.FindByUsername(ctx, "admin")
	if err != nil || !security.VerifyPassword(user.PasswordHash, "first-password") {
		t.Fatal("original admin password lost")
	}
	if changed, err := session.SeedAdmin(ctx, repo, "admin", "second-password", true); err != nil || !changed {
		t.Fatalf("explicit reset: %v", err)
	}
	user, err = repo.FindByUsername(ctx, "admin")
	if err != nil || !security.VerifyPassword(user.PasswordHash, "second-password") || security.VerifyPassword(user.PasswordHash, "first-password") {
		t.Fatal("explicit password reset not applied")
	}
	if _, err := pool.Exec(ctx, `INSERT INTO users (id, username, password, role) VALUES ($1, 'developer', $2, 'client')`, security.NewUUID(), user.PasswordHash); err != nil {
		t.Fatal(err)
	}
	if _, err := session.SeedAdmin(ctx, repo, "developer", "third-password", true); err == nil {
		t.Fatal("seed promoted a developer")
	}
	dev, err := repo.FindByUsername(ctx, "developer")
	if err != nil || dev.Role != session.RoleClient || !security.VerifyPassword(dev.PasswordHash, "second-password") {
		t.Fatal("developer was changed by admin seed")
	}
}
