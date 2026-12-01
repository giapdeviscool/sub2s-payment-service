package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

type Command string

const (
	API      Command = "api"
	Migrate  Command = "migrate"
	Seed     Command = "seed"
	InitKeys Command = "init-keys"
)

type Config struct {
	PrivateKeyPath    string
	PublicKeyPath     string
	AdminUsername     string
	AdminPassword     string
	DatabaseURL       string
	Host              string
	Port              int
	LogLevel          slog.Level
	StartupTimeout    time.Duration
	ShutdownTimeout   time.Duration
	MigrationTimeout  time.Duration
	ReadHeaderTimeout time.Duration
	ReadTimeout       time.Duration
	WriteTimeout      time.Duration
	IdleTimeout       time.Duration
	MaxBodyBytes      int64
}

// Load reads an optional .env without overwriting environment variables.
// Each command validates only the configuration it uses.
func Load(command Command) (Config, error) {
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return Config{}, errors.New("cannot read .env configuration")
	}
	return Parse(command, os.Getenv)
}

// Parse does not include configuration values in validation errors.
func Parse(command Command, getenv func(string) string) (Config, error) {
	cfg := Config{}
	if command != API && command != Migrate && command != Seed && command != InitKeys {
		return cfg, errors.New("unsupported configuration command")
	}
	if command == API || command == InitKeys {
		cfg.PrivateKeyPath, cfg.PublicKeyPath = getenv("SESSION_PRIVATE_KEY_PATH"), getenv("SESSION_PUBLIC_KEY_PATH")
		if cfg.PrivateKeyPath == "" {
			cfg.PrivateKeyPath = "keys/private.key"
		}
		if cfg.PublicKeyPath == "" {
			cfg.PublicKeyPath = "keys/public.key"
		}
		if cfg.PrivateKeyPath == cfg.PublicKeyPath {
			return cfg, errors.New("SESSION_PRIVATE_KEY_PATH and SESSION_PUBLIC_KEY_PATH must differ")
		}
	}
	if command == InitKeys {
		return cfg, nil
	}
	cfg.DatabaseURL = getenv("DATABASE_URL")
	if strings.TrimSpace(cfg.DatabaseURL) == "" {
		return cfg, errors.New("DATABASE_URL is required")
	}
	duration := func(name string, fallback time.Duration) (time.Duration, error) {
		value := getenv(name)
		if value == "" {
			return fallback, nil
		}
		d, err := time.ParseDuration(value)
		if err != nil || d <= 0 {
			return 0, fmt.Errorf("%s must be a positive duration", name)
		}
		return d, nil
	}
	var err error
	if cfg.StartupTimeout, err = duration("STARTUP_TIMEOUT", 10*time.Second); err != nil {
		return cfg, err
	}
	if command == Seed {
		cfg.AdminUsername, cfg.AdminPassword = getenv("ADMIN_USERNAME"), getenv("ADMIN_PASSWORD")
		if strings.TrimSpace(cfg.AdminUsername) == "" {
			return cfg, errors.New("ADMIN_USERNAME is required for seed")
		}
		if cfg.AdminPassword == "" {
			return cfg, errors.New("ADMIN_PASSWORD is required for seed")
		}
		return cfg, nil
	}
	if command == Migrate {
		cfg.MigrationTimeout, err = duration("MIGRATION_TIMEOUT", 2*time.Minute)
		return cfg, err
	}
	cfg.Host = getenv("HOST")
	if cfg.Host == "" {
		cfg.Host = "0.0.0.0"
	}
	cfg.Port = 8099
	if value := getenv("PORT"); value != "" {
		cfg.Port, err = strconv.Atoi(value)
		if err != nil || cfg.Port < 1 || cfg.Port > 65535 {
			return cfg, errors.New("PORT must be an integer between 1 and 65535")
		}
	}
	if value := getenv("LOG_LEVEL"); value != "" {
		if err := cfg.LogLevel.UnmarshalText([]byte(value)); err != nil {
			return cfg, errors.New("LOG_LEVEL must be debug, info, warn or error")
		}
	}
	for _, item := range []struct {
		name     string
		target   *time.Duration
		fallback time.Duration
	}{
		{"SHUTDOWN_TIMEOUT", &cfg.ShutdownTimeout, 10 * time.Second},
		{"HTTP_READ_HEADER_TIMEOUT", &cfg.ReadHeaderTimeout, 5 * time.Second},
		{"HTTP_READ_TIMEOUT", &cfg.ReadTimeout, 15 * time.Second},
		{"HTTP_WRITE_TIMEOUT", &cfg.WriteTimeout, 30 * time.Second},
		{"HTTP_IDLE_TIMEOUT", &cfg.IdleTimeout, 60 * time.Second},
	} {
		if *item.target, err = duration(item.name, item.fallback); err != nil {
			return cfg, err
		}
	}
	if cfg.ReadHeaderTimeout > cfg.ReadTimeout {
		return cfg, errors.New("HTTP_READ_HEADER_TIMEOUT must not exceed HTTP_READ_TIMEOUT")
	}
	cfg.MaxBodyBytes = 1 << 20
	if value := getenv("HTTP_MAX_BODY_BYTES"); value != "" {
		cfg.MaxBodyBytes, err = strconv.ParseInt(value, 10, 64)
		if err != nil || cfg.MaxBodyBytes <= 0 {
			return cfg, errors.New("HTTP_MAX_BODY_BYTES must be a positive integer")
		}
	}
	return cfg, nil
}

func (c Config) Address() string { return net.JoinHostPort(c.Host, strconv.Itoa(c.Port)) }
