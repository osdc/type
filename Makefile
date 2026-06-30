.DEFAULT_GOAL := help
SHELL := /bin/bash

# The server and migrate command derive the DB connection from .env: DATABASE_URL
# if set, otherwise assembled from the POSTGRES_* vars (same password as the docker
# DB). Export DATABASE_URL in your shell to point at an external/managed database.
MIGRATIONS_DIR := backend/migrations

.PHONY: help up down logs migrate migrate-down migrate-create sqlc run test seed tidy fe-install fe-dev \
	build build-backend build-frontend install uninstall

help: ## Show this help
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | sort | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-16s\033[0m %s\n", $$1, $$2}'

up: ## Start Postgres + Redis
	docker compose up -d

down: ## Stop containers
	docker compose down

logs: ## Tail container logs
	docker compose logs -f

migrate: ## Apply all up migrations
	cd backend && go run ./cmd/migrate up

migrate-down: ## Roll back one migration
	cd backend && go run ./cmd/migrate down 1

migrate-version: ## Print current migration version
	cd backend && go run ./cmd/migrate version

sqlc: ## Generate type-safe DB code from SQL
	cd backend && go tool sqlc generate

run: ## Run the API/WS server
	cd backend && go run ./cmd/server

test: ## Run Go tests
	cd backend && go test ./...

tidy: ## go mod tidy
	cd backend && go mod tidy

fe-install: ## Install frontend deps
	cd frontend && pnpm install

fe-dev: ## Run SvelteKit dev server
	cd frontend && pnpm dev

build: build-backend build-frontend ## Build the server+migrate binaries and the static frontend

build-backend: ## Compile server and migrate binaries into backend/bin/
	cd backend && go build -o bin/server ./cmd/server && go build -o bin/migrate ./cmd/migrate

build-frontend: ## Build the static SPA into frontend/build/
	cd frontend && pnpm install --frozen-lockfile && pnpm build

