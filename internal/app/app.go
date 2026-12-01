package app

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"sub2s-payment-service/internal/config"
	"sub2s-payment-service/internal/database"
	"sub2s-payment-service/internal/middleware"
	"sub2s-payment-service/internal/modules/client"
	"sub2s-payment-service/internal/modules/session"
	"sub2s-payment-service/internal/security"
)

type App struct {
	config config.Config
	logger *slog.Logger
	pool   *pgxpool.Pool
	server *http.Server
}

func New(ctx context.Context, cfg config.Config, logger *slog.Logger) (*App, error) {
	keys, err := security.LoadKeys(cfg.PrivateKeyPath, cfg.PublicKeyPath)
	if err != nil {
		return nil, err
	}
	startup, cancel := context.WithTimeout(ctx, cfg.StartupTimeout)
	defer cancel()
	pool, err := database.Open(startup, cfg.DatabaseURL)
	if err != nil {
		return nil, err
	}
	tokens := security.NewTokens(keys)
	login := session.NewHandler(session.NewService(session.NewPostgresRepository(pool), tokens), cfg.MaxBodyBytes)
	clients := client.NewHandler(client.NewService(client.NewPostgresRepository(pool)), cfg.MaxBodyBytes)
	handler := config.NewRouter(pool, logger, cfg.MaxBodyBytes, func(router chi.Router) {
		session.RegisterRoutes(router, login)
		client.RegisterRoutes(router, clients, middleware.SessionAuth(tokens))
	})
	return &App{config: cfg, logger: logger, pool: pool, server: config.NewHTTPServer(cfg, handler, logger)}, nil
}
