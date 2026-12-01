package migration

import (
	"context"
	"crypto/rand"
	"database/sql"
	"database/sql/driver"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	goosedb "github.com/pressly/goose/v3/database"
	"sub2s-payment-service/migrations"
)

// baseline verifies the legacy schema against a reference built from migrations
// 1–10 in a disposable schema within the same transaction. Existing application
// tables and Prisma history are never modified. Drift aborts the entire adoption.
func (r *Runner) baseline(ctx context.Context) error {
	conn, err := r.db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if err := r.locker.SessionLock(ctx, conn); err != nil {
		return err
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if err := r.locker.SessionUnlock(cleanup, conn); err != nil {
			// Discard the session so an advisory lock cannot remain in the pool.
			_ = conn.Raw(func(any) error { return driver.ErrBadConn })
		}
	}()
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var target string
	if err := tx.QueryRowContext(ctx, "SELECT current_schema()").Scan(&target); err != nil {
		return err
	}
	// A baseline applies only to an unversioned legacy database (status/version
	// may already have initialized a version-zero table).
	var historyExists bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM pg_tables WHERE schemaname = $1 AND tablename = 'goose_db_version')`, target).Scan(&historyExists); err != nil {
		return err
	}
	store, err := goosedb.NewStore(goosedb.DialectPostgres, "goose_db_version")
	if err != nil {
		return err
	}
	if historyExists {
		history, err := store.ListMigrations(ctx, tx)
		if err != nil {
			return err
		}
		for _, item := range history {
			if item.Version != 0 {
				return errors.New("baseline requires a database without Goose migration history")
			}
		}
	}
	// Prevent concurrent writes and DDL to the legacy tables during inspection.
	if _, err := tx.ExecContext(ctx, `LOCK TABLE users, clients, plans, customers, customer_mappings, subscriptions, checkout_sessions, webhook_deliveries, idempotency_records IN ACCESS EXCLUSIVE MODE`); err != nil {
		return errors.New("legacy baseline requires all nine original tables")
	}
	actual, err := schemaDefinition(ctx, tx, target)
	if err != nil {
		return err
	}
	var nonce [8]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return err
	}
	reference := "sub2s_baseline_" + hex.EncodeToString(nonce[:])
	quoted := pgx.Identifier{reference}.Sanitize()
	if _, err := tx.ExecContext(ctx, "CREATE SCHEMA "+quoted); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "SET LOCAL search_path TO "+quoted); err != nil {
		return err
	}
	sources := r.provider.ListSources()
	count := 0
	for _, source := range sources {
		if source.Version > 10 {
			continue
		}
		content, err := migrations.Files.ReadFile(source.Path)
		if err != nil {
			return err
		}
		_, sections, ok := strings.Cut(string(content), "-- +goose Up\n")
		if !ok {
			return errors.New("invalid baseline migration")
		}
		up, _, ok := strings.Cut(sections, "-- +goose Down\n")
		if !ok {
			return errors.New("invalid baseline migration")
		}
		if _, err := tx.ExecContext(ctx, up); err != nil {
			return fmt.Errorf("build baseline reference: %w", err)
		}
		count++
	}
	if count != 10 {
		return errors.New("baseline requires exactly ten reference migrations")
	}
	expected, err := schemaDefinition(ctx, tx, reference)
	if err != nil {
		return err
	}
	if actual != expected {
		return errors.New("legacy schema differs from migrations 1–10 (tables, columns, defaults, constraints, indexes or enum values); baseline was not recorded")
	}
	if _, err := tx.ExecContext(ctx, "SET LOCAL search_path TO "+pgx.Identifier{target}.Sanitize()); err != nil {
		return err
	}
	// Only the reference schema created by this transaction is dropped.
	if _, err := tx.ExecContext(ctx, "DROP SCHEMA "+quoted+" CASCADE"); err != nil {
		return err
	}
	if !historyExists {
		if err := store.CreateVersionTable(ctx, tx); err != nil {
			return err
		}
		if err := store.Insert(ctx, tx, goosedb.InsertRequest{Version: 0}); err != nil {
			return err
		}
	}
	for version := int64(1); version <= 10; version++ {
		if err := store.Insert(ctx, tx, goosedb.InsertRequest{Version: version}); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func schemaDefinition(ctx context.Context, tx *sql.Tx, schema string) (string, error) {
	// Keep type/foreign-key rendering local to each inspected schema. Exclude
	// migration metadata only; additional application objects count as drift.
	if _, err := tx.ExecContext(ctx, "SET LOCAL search_path TO "+pgx.Identifier{schema}.Sanitize()); err != nil {
		return "", err
	}
	const query = `SELECT COALESCE(jsonb_agg(definition ORDER BY definition), '[]'::jsonb)::text FROM (
		SELECT jsonb_build_array('table', c.relname, c.relkind::text, c.relrowsecurity, c.relforcerowsecurity)::text AS definition
		FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = $1 AND c.relkind IN ('r', 'p', 'v', 'm', 'f') AND c.relname NOT IN ('_prisma_migrations', 'goose_db_version')
		UNION ALL
		SELECT jsonb_build_array('column', c.relname, a.attname, format_type(a.atttypid, a.atttypmod), a.attnotnull,
			COALESCE(pg_get_expr(d.adbin, d.adrelid), ''), a.attidentity::text, a.attgenerated::text, a.attcollation::text)::text
		FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
		JOIN pg_attribute a ON a.attrelid = c.oid LEFT JOIN pg_attrdef d ON d.adrelid = c.oid AND d.adnum = a.attnum
		WHERE n.nspname = $1 AND c.relkind IN ('r', 'p') AND a.attnum > 0 AND NOT a.attisdropped
			AND c.relname NOT IN ('_prisma_migrations', 'goose_db_version')
		UNION ALL
		SELECT jsonb_build_array('constraint', c.relname, con.conname, pg_get_constraintdef(con.oid), con.convalidated)::text
		FROM pg_constraint con JOIN pg_class c ON c.oid = con.conrelid JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = $1 AND c.relname NOT IN ('_prisma_migrations', 'goose_db_version')
		UNION ALL
		SELECT jsonb_build_array('index', c.relname, i.relname,
			replace(pg_get_indexdef(i.oid), quote_ident($1) || '.', ''), x.indisvalid)::text
		FROM pg_index x JOIN pg_class i ON i.oid = x.indexrelid JOIN pg_class c ON c.oid = x.indrelid
		JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = $1 AND c.relname NOT IN ('_prisma_migrations', 'goose_db_version')
		UNION ALL
		SELECT jsonb_build_array('enum', t.typname, e.enumlabel, e.enumsortorder)::text
		FROM pg_type t JOIN pg_namespace n ON n.oid = t.typnamespace JOIN pg_enum e ON e.enumtypid = t.oid WHERE n.nspname = $1
		UNION ALL
		SELECT jsonb_build_array('trigger', c.relname, t.tgname, pg_get_triggerdef(t.oid))::text
		FROM pg_trigger t JOIN pg_class c ON c.oid = t.tgrelid JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = $1 AND NOT t.tgisinternal AND c.relname NOT IN ('_prisma_migrations', 'goose_db_version')
	) definitions`
	var definition string
	err := tx.QueryRowContext(ctx, query, schema).Scan(&definition)
	return definition, err
}
