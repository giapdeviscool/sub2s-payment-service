//go:build integration

package migration_test

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3/lock"
	"sub2s-payment-service/internal/database"
	"sub2s-payment-service/internal/migration"
	"sub2s-payment-service/migrations"
	"sub2s-payment-service/test/testutil"
)

func TestGooseRunnerLifecycle(t *testing.T) {
	dsn := testutil.Database(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	runner, err := migration.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer runner.Close()
	run := func(command string) string {
		t.Helper()
		var output bytes.Buffer
		if err := runner.Run(ctx, command, &output); err != nil {
			t.Fatal(err)
		}
		return output.String()
	}
	if got := run("version"); got != "0\n" {
		t.Fatalf("initial version %q", got)
	}
	if got := run("status"); strings.Count(got, "pending") != 15 {
		t.Fatalf("status: %s", got)
	}
	run("up")
	if got := run("version"); got != "15\n" {
		t.Fatalf("up version %q", got)
	}
	if got := run("up"); !strings.Contains(got, "no pending") {
		t.Fatalf("repeat up: %s", got)
	}
	run("down")
	if got := run("version"); got != "14\n" {
		t.Fatalf("down version %q", got)
	}
	run("up")
	if got := run("status"); strings.Count(got, "applied") != 15 {
		t.Fatalf("status: %s", got)
	}
	if err := runner.Run(ctx, "baseline", io.Discard); err == nil {
		t.Fatal("baseline accepted an already versioned schema")
	}
}

func TestMigrationLockHonorsCancellation(t *testing.T) {
	dsn := testutil.Database(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	// Two independent runners must use the same advisory lock as baseline/Goose.
	poolConfig, err := database.ConnectionConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	db := stdlib.OpenDB(*poolConfig)
	defer db.Close()
	conn, err := db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	locker, err := lock.NewPostgresSessionLocker()
	if err != nil {
		t.Fatal(err)
	}
	if err := locker.SessionLock(ctx, conn); err != nil {
		t.Fatal(err)
	}
	runner, err := migration.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer runner.Close()
	blocked, stop := context.WithTimeout(ctx, 100*time.Millisecond)
	defer stop()
	if err := runner.Run(blocked, "up", io.Discard); err == nil {
		t.Fatal("migration ignored another runner's lock")
	}
	if err := locker.SessionUnlock(ctx, conn); err != nil {
		t.Fatal(err)
	}
	if err := runner.Run(ctx, "up", io.Discard); err != nil {
		t.Fatalf("cannot migrate after lock is released: %v", err)
	}
}

func TestLegacyBaselineAndUpgradePreserveData(t *testing.T) {
	dsn := testutil.Database(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool, err := database.Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	applyLegacy(t, ctx, dsn)
	for _, name := range []string{"baseline_assertions.sql", "legacy_upgrade_seed.sql"} {
		seed, err := os.ReadFile(filepath.Join("..", "..", "testdata", "migration", name))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, string(seed)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := pool.Exec(ctx, `CREATE TABLE _prisma_migrations (id text PRIMARY KEY); INSERT INTO _prisma_migrations VALUES ('keep-history');`); err != nil {
		t.Fatal(err)
	}
	runner, err := migration.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer runner.Close()
	// Version/status may run before baseline; version zero must still be adoptable.
	if err := runner.Run(ctx, "status", io.Discard); err != nil {
		t.Fatal(err)
	}
	if err := runner.Run(ctx, "baseline", io.Discard); err != nil {
		t.Fatal(err)
	}
	var version bytes.Buffer
	if err := runner.Run(ctx, "version", &version); err != nil || version.String() != "10\n" {
		t.Fatalf("baseline version=%q, error=%v", version.String(), err)
	}
	if err := runner.Run(ctx, "up", io.Discard); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM customers`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("legacy customers lost: count=%d, error=%v", count, err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM _prisma_migrations WHERE id = 'keep-history'`).Scan(&count); err != nil || count != 1 {
		t.Fatal("Prisma history changed")
	}
	var recovery bool
	if err := pool.QueryRow(ctx, `SELECT recovery_required FROM idempotency_records WHERE status = 'processing' LIMIT 1`).Scan(&recovery); err != nil || !recovery {
		t.Fatalf("processing records not marked for recovery: %v", err)
	}
}

func TestBaselineRejectsDriftAtomically(t *testing.T) {
	for _, statement := range []string{
		`ALTER TABLE plans DROP COLUMN is_active`,
		`ALTER TABLE plans ALTER COLUMN currency SET DEFAULT 'eur'`,
		`DROP INDEX customers_email_key`,
		`ALTER TYPE "SubscriptionStatus" ADD VALUE 'unexpected'`,
		`ALTER TABLE subscriptions DROP CONSTRAINT subscriptions_plan_id_fkey`,
	} {
		t.Run(statement, func(t *testing.T) {
			dsn := testutil.Database(t)
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()
			applyLegacy(t, ctx, dsn)
			pool, err := database.Open(ctx, dsn)
			if err != nil {
				t.Fatal(err)
			}
			defer pool.Close()
			if _, err := pool.Exec(ctx, statement); err != nil {
				t.Fatal(err)
			}
			runner, err := migration.New(ctx, dsn)
			if err != nil {
				t.Fatal(err)
			}
			defer runner.Close()
			if err := runner.Run(ctx, "baseline", io.Discard); err == nil || !strings.Contains(err.Error(), "differs") {
				t.Fatalf("drift not rejected: %v", err)
			}
			var exists bool
			if err := pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pg_tables WHERE schemaname = current_schema() AND tablename = 'goose_db_version')`).Scan(&exists); err != nil || exists {
				t.Fatal("rejected baseline left migration history")
			}
		})
	}
}

func applyLegacy(t *testing.T, ctx context.Context, dsn string) {
	t.Helper()
	pool, err := database.Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	paths, err := migrations.Files.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range paths {
		if !strings.HasSuffix(path.Name(), ".sql") || path.Name() > "00010_create_idempotency_records.sql" {
			continue
		}
		content, err := migrations.Files.ReadFile(path.Name())
		if err != nil {
			t.Fatal(err)
		}
		_, sections, _ := strings.Cut(string(content), "-- +goose Up\n")
		up, _, _ := strings.Cut(sections, "-- +goose Down\n")
		if _, err := pool.Exec(ctx, up); err != nil {
			t.Fatalf("legacy %s: %v", path.Name(), err)
		}
	}
}
