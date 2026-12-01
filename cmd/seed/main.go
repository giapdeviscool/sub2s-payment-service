package main

import (
	"context"
	"errors"
	"flag"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"sub2s-payment-service/internal/config"
	"sub2s-payment-service/internal/database"
	"sub2s-payment-service/internal/modules/session"
	"sub2s-payment-service/internal/util/apperror"
)

func main() {
	if err := run(); err != nil {
		slog.Error("admin seed failed", "error", err)
		os.Exit(1)
	}
}

func run() error {
	flags := flag.NewFlagSet("seed", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	reset := flags.Bool("reset-password", false, "explicitly reset an existing admin password")
	if err := flags.Parse(os.Args[1:]); err != nil || flags.NArg() != 0 {
		return errors.New("usage: seed [--reset-password]")
	}
	cfg, err := config.Load(config.Seed)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, cfg.StartupTimeout)
	defer cancel()
	pool, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	changed, err := session.SeedAdmin(ctx, session.NewPostgresRepository(pool), cfg.AdminUsername, cfg.AdminPassword, *reset)
	if err != nil {
		var business *apperror.Error
		if errors.As(err, &business) {
			return err
		}
		return errors.New("cannot seed admin; check username/password limits, migrations and database permissions")
	}
	if changed {
		slog.Info("admin seed completed")
	} else {
		slog.Info("admin already exists; password unchanged")
	}
	return nil
}
