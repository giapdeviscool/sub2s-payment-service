//go:build integration

package migration_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

func TestMigrationSQLLifecycle(t *testing.T) {
	dsn, container := os.Getenv("MIGRATION_TEST_DATABASE_URL"), os.Getenv("MIGRATION_TEST_CONTAINER")
	if dsn == "" && container == "" {
		t.Skip("set MIGRATION_TEST_DATABASE_URL or MIGRATION_TEST_CONTAINER to a PostgreSQL test instance")
	}
	if dsn != "" && container != "" {
		t.Fatal("configure only one migration test connection")
	}
	root := filepath.Join("..", "..", "..")
	paths, err := filepath.Glob(filepath.Join(root, "migrations", "*.sql"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("find SQL migrations: %v (%d files)", err, len(paths))
	}
	sort.Strings(paths)
	type sqlMigration struct{ name, up, down string }
	var migrations []sqlMigration
	for _, path := range paths {
		content := readFile(t, path)
		if strings.Count(content, "-- +goose Up\n") != 1 || strings.Count(content, "-- +goose Down\n") != 1 {
			t.Fatalf("%s: require one Goose Up section followed by one Down section", path)
		}
		_, sections, _ := strings.Cut(content, "-- +goose Up\n")
		up, down, ok := strings.Cut(sections, "-- +goose Down\n")
		if !ok || strings.TrimSpace(up) == "" || strings.TrimSpace(down) == "" {
			t.Fatalf("%s: Up/Down sections must not be empty", path)
		}
		migrations = append(migrations, sqlMigration{filepath.Base(path), up, down})
	}
	const baselineCount = 10
	if len(migrations) != 15 {
		t.Fatalf("require all 15 implemented migrations, found %d", len(migrations))
	}
	var nonce [8]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		t.Fatal(err)
	}
	schema := "sub2s_migration_" + hex.EncodeToString(nonce[:])
	execute := func(sql string) (string, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		args := []string{"-X", "-qAt", "-v", "ON_ERROR_STOP=1"}
		var command *exec.Cmd
		if container != "" {
			args = append([]string{"exec", "-i", container, "psql", "-U", "postgres", "-d", "postgres"}, args...)
			command = exec.CommandContext(ctx, "docker", args...)
		} else {
			command = exec.CommandContext(ctx, "psql", args...)
			for _, entry := range os.Environ() {
				if !strings.HasPrefix(entry, "PGDATABASE=") {
					command.Env = append(command.Env, entry)
				}
			}
			command.Env = append(command.Env, "PGDATABASE="+dsn)
		}
		command.Stdin = strings.NewReader(fmt.Sprintf("SET search_path TO %q;\n", schema) + sql)
		var stdout, stderr bytes.Buffer
		command.Stdout, command.Stderr = &stdout, &stderr
		if err := command.Run(); err != nil {
			return "", fmt.Errorf("psql failed: %w: %s", err, stderr.String())
		}
		return strings.TrimSpace(stdout.String()), nil
	}
	run := func(sql string) string {
		t.Helper()
		output, err := execute(sql)
		if err != nil {
			t.Fatal(err)
		}
		return output
	}
	transaction := func(sql string) string { return "BEGIN;\n" + sql + "\nCOMMIT;\n" }
	run(fmt.Sprintf("CREATE SCHEMA %q;", schema))
	t.Cleanup(func() {
		if _, err := execute(fmt.Sprintf("DROP SCHEMA %q CASCADE;", schema)); err != nil {
			t.Errorf("cleanup test schema: %v", err)
		}
	})
	apply := func(migration sqlMigration, down bool) {
		t.Helper()
		sql := migration.up
		if down {
			sql = migration.down
		}
		if _, err := execute(transaction(sql)); err != nil {
			t.Fatalf("%s (down=%t): %v", migration.name, down, err)
		}
	}
	for _, migration := range migrations[:baselineCount] {
		apply(migration, false)
	}
	inventory := `SELECT
		(SELECT count(*) FROM information_schema.tables
		 WHERE table_schema = current_schema() AND table_type = 'BASE TABLE'),
		(SELECT count(*) FROM pg_type t JOIN pg_namespace n ON n.oid = t.typnamespace
		 WHERE n.nspname = current_schema() AND t.typtype = 'e');`
	if got := run(inventory); got != "9|4" {
		t.Fatalf("baseline tables/enums: got %q, want 9|4", got)
	}
	run(transaction(readFile(t, filepath.Join(root, "test", "testdata", "migration", "baseline_assertions.sql"))))
	run(transaction(readFile(t, filepath.Join(root, "test", "testdata", "migration", "legacy_upgrade_seed.sql"))))
	// Compare the original columns, constraints and indexes after reversing only
	// the additive migrations. OIDs and dropped-column slots are not schema drift.
	fingerprint := `SELECT md5(string_agg(definition, E'\n' ORDER BY definition)) FROM (
		SELECT 'column:' || c.relname || ':' || a.attname || ':' || format_type(a.atttypid, a.atttypmod)
			|| ':' || a.attnotnull::text || ':' || coalesce(pg_get_expr(d.adbin, d.adrelid), '') AS definition
		FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
		JOIN pg_attribute a ON a.attrelid = c.oid
		LEFT JOIN pg_attrdef d ON d.adrelid = c.oid AND d.adnum = a.attnum
		WHERE n.nspname = current_schema() AND c.relkind = 'r' AND a.attnum > 0 AND NOT a.attisdropped
		UNION ALL
		SELECT 'constraint:' || c.relname || ':' || con.conname || ':' || pg_get_constraintdef(con.oid)
		FROM pg_constraint con JOIN pg_class c ON c.oid = con.conrelid
		JOIN pg_namespace n ON n.oid = c.relnamespace WHERE n.nspname = current_schema()
		UNION ALL
		SELECT 'index:' || indexname || ':' || indexdef FROM pg_indexes WHERE schemaname = current_schema()
	) AS definitions;`
	baselineFingerprint := run(fingerprint)
	cachedResponse := `SELECT request_hash, status, http_status, response FROM idempotency_records WHERE key = 'cached_portal';`
	baselineCachedResponse := run(cachedResponse)
	for _, migration := range migrations[baselineCount:] {
		apply(migration, false)
	}
	if got := run(inventory); got != "11|4" {
		t.Fatalf("extended tables/enums: got %q, want 11|4", got)
	}
	if got := run(cachedResponse); got != baselineCachedResponse {
		t.Fatal("upgrade changed a completed idempotency response")
	}
	run(transaction(readFile(t, filepath.Join(root, "test", "testdata", "migration", "extensions_assertions.sql"))))
	if _, err := execute(transaction(migrations[0].up)); err == nil {
		t.Fatal("initial migration must reject an existing schema instead of hiding drift")
	}
	if got := run(`SELECT count(*) FROM customers;`); got != "1" {
		t.Fatalf("rejected replay changed existing data: customer count %q", got)
	}
	for i := len(migrations) - 1; i >= baselineCount; i-- {
		apply(migrations[i], true)
	}
	if got := run(inventory); got != "9|4" {
		t.Fatalf("extension rollback changed baseline tables/enums: %q", got)
	}
	if got := run(fingerprint); got != baselineFingerprint {
		t.Fatal("extension rollback did not restore baseline columns/constraints/indexes")
	}
	if got := run(cachedResponse); got != baselineCachedResponse {
		t.Fatal("extension rollback changed a completed idempotency response")
	}
	for i := baselineCount - 1; i >= 0; i-- {
		apply(migrations[i], true)
	}
	if got := run(inventory); got != "0|0" {
		t.Fatalf("rollback left tables/enums: %q", got)
	}
	for _, migration := range migrations {
		apply(migration, false)
	}
	if got := run(inventory); got != "11|4" {
		t.Fatalf("full migration set could not be reapplied: %q", got)
	}
	t.Logf("verified %d migrations: Up in order, Down in reverse order, Up again", len(migrations))
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}
