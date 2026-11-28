.PHONY: up down logs migrate-up migrate-down sqlc gen-types dev-api dev-web dev test build

COMPOSE := docker compose

# Start backing services (PostgreSQL + Redis)
up:
	$(COMPOSE) up -d postgres redis

# Start full stack in Docker
up-all:
	$(COMPOSE) up -d --build

down:
	$(COMPOSE) down

logs:
	$(COMPOSE) logs -f

# Database migrations (Goose)
migrate-up:
	cd apps/api && goose postgres "$${DATABASE_URL:-postgres://erp:erp_secret@localhost:5432/erp_saas?sslmode=disable}" up

migrate-down:
	cd apps/api && goose postgres "$${DATABASE_URL:-postgres://erp:erp_secret@localhost:5432/erp_saas?sslmode=disable}" down

# Code generation
sqlc:
	cd apps/api && sqlc generate

gen-types:
	pnpm --filter @erp/api-contract generate

# Local development
dev-api:
	cd apps/api && go run ./cmd/server

dev-web:
	pnpm --filter @erp/web dev

dev:
	$(MAKE) up && pnpm dev

# Testing & building
test:
	cd apps/api && go test ./...
	pnpm typecheck

build:
	cd apps/api && go build -o ../../bin/api ./cmd/server
	pnpm build

