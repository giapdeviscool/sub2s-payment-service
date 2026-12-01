package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"sub2s-payment-service/internal/config"
	"sub2s-payment-service/internal/migration"
)

func main() {
	if err := run(); err != nil {
		slog.Error("migration failed", "error", err)
		os.Exit(1)
	}
}

func run() error {
	if len(os.Args) != 2 || !migration.ValidCommand(os.Args[1]) {
		return errors.New("usage: migrate <up|down|status|version|baseline>")
	}
	cfg, err := config.Load(config.Migrate)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	startup, cancel := context.WithTimeout(ctx, cfg.StartupTimeout)
	runner, err := migration.New(startup, cfg.DatabaseURL)
	cancel()
	if err != nil {
		return err
	}
	defer runner.Close()
	ctx, cancel = context.WithTimeout(ctx, cfg.MigrationTimeout)
	defer cancel()
	return runner.Run(ctx, os.Args[1], os.Stdout)
}
