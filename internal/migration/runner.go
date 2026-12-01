package migration

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"path/filepath"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"
	"sub2s-payment-service/internal/database"
	"sub2s-payment-service/migrations"
)

type Runner struct {
	db       *sql.DB
	provider *goose.Provider
	locker   lock.SessionLocker
}

func New(ctx context.Context, dsn string) (*Runner, error) {
	cfg, err := database.ConnectionConfig(dsn)
	if err != nil {
		return nil, err
	}
	db := stdlib.OpenDB(*cfg)
	db.SetMaxOpenConns(2)
	db.SetMaxIdleConns(2)
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, errors.New("cannot connect to migration database")
	}
	locker, err := lock.NewPostgresSessionLocker()
	if err != nil {
		_ = db.Close()
		return nil, err
	}
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.Files,
		goose.WithSessionLocker(locker), goose.WithDisableGlobalRegistry(true))
	if err != nil {
		_ = db.Close()
		return nil, err
	}
	return &Runner{db: db, provider: provider, locker: locker}, nil
}

func (r *Runner) Close() error { return r.db.Close() }

func ValidCommand(command string) bool {
	switch command {
	case "up", "down", "status", "version", "baseline":
		return true
	}
	return false
}

func (r *Runner) Run(ctx context.Context, command string, output io.Writer) error {
	switch command {
	case "up":
		results, err := r.provider.Up(ctx)
		if err != nil {
			return err
		}
		for _, result := range results {
			if _, err := fmt.Fprintln(output, result); err != nil {
				return err
			}
		}
		if len(results) == 0 {
			_, err = fmt.Fprintln(output, "no pending migrations")
		}
		return err
	case "down":
		result, err := r.provider.Down(ctx)
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(output, result)
		return err
	case "status":
		statuses, err := r.provider.Status(ctx)
		if err != nil {
			return err
		}
		for _, status := range statuses {
			if _, err := fmt.Fprintf(output, "%05d\t%s\t%s\n", status.Source.Version, status.State, filepath.Base(status.Source.Path)); err != nil {
				return err
			}
		}
		return nil
	case "version":
		version, err := r.provider.GetDBVersion(ctx)
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(output, version)
		return err
	case "baseline":
		if err := r.baseline(ctx); err != nil {
			return err
		}
		_, err := fmt.Fprintln(output, "verified legacy schema; migrations 1–10 recorded without changing existing tables")
		return err
	default:
		return errors.New("unknown migration command; use up, down, status, version or baseline")
	}
}
