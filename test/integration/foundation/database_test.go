//go:build integration

package foundation_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"sub2s-payment-service/internal/database"
	"sub2s-payment-service/test/testutil"
)

func TestPoolUTCAndTransactionLifecycle(t *testing.T) {
	dsn := testutil.Database(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := database.Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	var timezone string
	if err := pool.QueryRow(ctx, "SHOW timezone").Scan(&timezone); err != nil || timezone != "UTC" {
		t.Fatalf("timezone=%q, error=%v", timezone, err)
	}
	if _, err := pool.Exec(ctx, `CREATE TABLE tx_test (id integer PRIMARY KEY)`); err != nil {
		t.Fatal(err)
	}
	if err := database.InTransaction(ctx, pool, pgx.TxOptions{}, func(tx pgx.Tx) error { _, err := tx.Exec(ctx, "INSERT INTO tx_test VALUES (1)"); return err }); err != nil {
		t.Fatal(err)
	}
	sentinel := errors.New("rollback")
	if err := database.InTransaction(ctx, pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "INSERT INTO tx_test VALUES (2)"); err != nil {
			return err
		}
		return sentinel
	}); !errors.Is(err, sentinel) {
		t.Fatalf("lost callback error: %v", err)
	}
	canceled, stop := context.WithCancel(ctx)
	if err := database.InTransaction(canceled, pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		if _, err := tx.Exec(canceled, "INSERT INTO tx_test VALUES (3)"); err != nil {
			return err
		}
		stop()
		return canceled.Err()
	}); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation: %v", err)
	}
	func() {
		defer func() {
			if recover() != "rollback-panic" {
				t.Error("panic not propagated")
			}
		}()
		_ = database.InTransaction(ctx, pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, "INSERT INTO tx_test VALUES (4)"); err != nil {
				return err
			}
			panic("rollback-panic")
		})
	}()
	var count int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM tx_test").Scan(&count); err != nil || count != 1 {
		t.Fatalf("rollback failed: count=%d, error=%v", count, err)
	}
}
