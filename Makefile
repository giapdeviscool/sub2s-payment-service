GO ?= go
SQLC ?= sqlc
SWAG ?= $(GO) run github.com/swaggo/swag/cmd/swag@v1.16.6
COMPOSE ?= docker compose -f docker-compose.local.yaml
VOLUME ?= docker volume rm

.PHONY: up down logs run build generate check-generated swagger test test-race test-coverage test-integration vet db-up db-down migrate-up migrate-status

up:
	$(COMPOSE) up -d --build --wait

down:
	$(COMPOSE) down

logs:
	$(COMPOSE) logs -f app

run:
	$(GO) run ./cmd/api

build:
	$(GO) build -o bin/api ./cmd/api
	$(GO) build -o bin/migrate ./cmd/migrate
	$(GO) build -o bin/seed ./cmd/seed
	$(GO) build -o bin/init-keys ./cmd/init-keys

generate:
	$(SQLC) generate

swagger:
	$(SWAG) init -g main.go -d cmd/api,internal --parseInternal -o docs

check-generated:
	SQLC=$(SQLC) sh scripts/check-generated.sh

test:
	$(GO) test ./test/...

test-race:
	$(GO) test -race ./test/...

test-coverage:
	$(GO) test -coverpkg=./internal/... ./test/...

test-integration:
	$(GO) test -tags=integration ./test/integration/... -count=1

vet:
	$(GO) vet ./...

db-up:
	$(COMPOSE) up -d --wait db

db-down:
	$(COMPOSE) down

rm-db:
	$(VOLUME) sub2s-payment-service_postgres_data

migrate-up:
	$(GO) run ./cmd/migrate up

migrate-status:
	$(GO) run ./cmd/migrate status
