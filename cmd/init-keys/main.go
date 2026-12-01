package main

import (
	"errors"
	"log/slog"
	"os"

	"sub2s-payment-service/internal/config"
	"sub2s-payment-service/internal/security"
)

func main() {
	if err := run(); err != nil {
		slog.Error("key initialization failed", "error", err)
		os.Exit(1)
	}
}

func run() error {
	if len(os.Args) != 1 {
		return errors.New("usage: init-keys (paths come from SESSION_PRIVATE_KEY_PATH/SESSION_PUBLIC_KEY_PATH)")
	}
	cfg, err := config.Load(config.InitKeys)
	if err != nil {
		return err
	}
	created, err := security.InitKeys(cfg.PrivateKeyPath, cfg.PublicKeyPath)
	if err != nil {
		return err
	}
	if created {
		slog.Info("RSA key pair created")
	} else {
		slog.Info("existing RSA key pair verified; files unchanged")
	}
	return nil
}
