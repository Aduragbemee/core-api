SHELL := /usr/bin/env bash
.DEFAULT_GOAL := help

APP_NAME      := core-api
APP_BIN       := bin/$(APP_NAME)
MIGRATE_BIN   := bin/migrate
VERSION       ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")
LDFLAGS       := -s -w -X main.version=$(VERSION)
COMPOSE_DEV   := docker compose -f docker-compose.yml
COMPOSE_PROD  := docker compose -f docker-compose.prod.yml

.PHONY: help setup run dev build clean tidy fmt vet lint test test-cover \
        migrate db-shell check \
        dev-up dev-down dev-logs dev-restart \
        obs-up obs-down \
        prod-build prod-up prod-down prod-logs

help: ## Show this help menu
	@echo ""
	@echo "AduragbemeeSings Core API ($(VERSION))"
	@echo "------------------------------------------------------------"
	@awk 'BEGIN {FS = ":.*## "} /^[a-zA-Z0-9_-]+:.*?## / {printf "  \033[36m%-20s\033[0m %s\n", $$1, $$2}' $(MAKEFILE_LIST)
	@echo ""

## --- Local Development ---
setup: ## Copy .env.example to .env and download Go dependencies
	@test -f .env || cp .env.example .env
	go mod download

run: ## Run the API server locally
	go run ./cmd/api

dev: ## Run the API server locally with Air hot-reload
	@command -v air >/dev/null 2>&1 || (echo "Installing air..." && go install github.com/air-verse/air@latest)
	air -c .air.toml

migrate: ## Run embedded PostgreSQL migrations standalone
	go run ./cmd/migrate

db-shell: ## Open a psql shell into the dev PostgreSQL container
	$(COMPOSE_DEV) exec postgres psql -U aduragbemee -d aduragbemee_db

## --- Code Quality & Testing ---
tidy: ## Tidy and verify go.mod / go.sum
	go mod tidy && go mod verify

fmt: ## Format all Go source files
	gofmt -s -w .

vet: ## Run go vet static analysis
	go vet ./...

lint: ## Run golangci-lint if installed, otherwise fall back to go vet
	@if command -v golangci-lint >/dev/null 2>&1; then \
		golangci-lint run ./...; \
	else \
		echo "golangci-lint not found, running go vet..."; \
		go vet ./...; \
	fi

test: ## Run full test suite with race detector
	go test -race -v ./...

test-cover: ## Run tests and generate HTML coverage report
	go test -race -coverprofile=coverage.out ./...
	go tool cover -func=coverage.out
	go tool cover -html=coverage.out -o coverage.html

check: fmt vet test build ## Run full pre-commit quality gate (fmt, vet, test, build)

## --- Build & Release ---
build: ## Build stripped local binaries (core-api & migrate)
	@mkdir -p bin
	go build -trimpath -ldflags="$(LDFLAGS)" -o $(APP_BIN) ./cmd/api
	go build -trimpath -ldflags="$(LDFLAGS)" -o $(MIGRATE_BIN) ./cmd/migrate

clean: ## Remove build artifacts and coverage files
	rm -rf bin/ tmp/ coverage.out coverage.html

## --- Docker (Development) ---
dev-up: ## Start dev stack (hot-reload API + Postgres + Redis + MinIO)
	$(COMPOSE_DEV) up -d --build

dev-down: ## Stop dev stack
	$(COMPOSE_DEV) down

dev-logs: ## Tail dev API logs
	$(COMPOSE_DEV) logs -f api

dev-restart: ## Restart dev API container
	$(COMPOSE_DEV) restart api

## --- Observability (Prometheus + Grafana) ---
obs-up: ## Start dev stack + Prometheus (9090) & Grafana (3001)
	docker compose -f docker-compose.yml -f docker-compose.observability.yml up -d --build

obs-down: ## Stop dev + observability stack
	docker compose -f docker-compose.yml -f docker-compose.observability.yml down

## --- Docker (Production) ---
prod-build: ## Build hardened production Docker image
	docker build --build-arg VERSION=$(VERSION) -t aduragbemee/$(APP_NAME):$(VERSION) -t aduragbemee/$(APP_NAME):latest .

prod-up: ## Start hardened production stack (requires .env)
	@test -f .env || (echo "ERROR: .env file is required for production!" && exit 1)
	$(COMPOSE_PROD) up -d --build

prod-down: ## Stop production stack
	$(COMPOSE_PROD) down

prod-logs: ## Tail production API logs
	$(COMPOSE_PROD) logs -f api
