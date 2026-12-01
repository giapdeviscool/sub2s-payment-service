package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"sub2s-payment-service/internal/app"
	"sub2s-payment-service/internal/config"
)

// @title Sub2s Payment Service API
// @version 1.0
// @description Implemented endpoints for service health, dashboard login and client management.
// @BasePath /
// @securityDefinitions.apikey BearerAuth
// @in header
// @name Authorization
// @description Enter Bearer followed by a space and the token returned by POST /api/v1/admin/login.
func main() {
	if err := run(); err != nil {
		slog.Error("api stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load(config.API)
	if err != nil {
		return err
	}
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.LogLevel}))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	application, err := app.New(ctx, cfg, logger)
	if err != nil {
		return err
	}
	return application.Run(ctx)
}
