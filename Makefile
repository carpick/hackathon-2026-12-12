.DEFAULT_GOAL := help

ifneq (,$(wildcard ./.env))
include .env
export
endif

PORT ?= 8080
DB_PATH ?= ./data/alerts.db
LOG_LEVEL ?= info
APP_VERSION ?= dev

export PORT DB_PATH LOG_LEVEL APP_VERSION

.PHONY: help dev start docker-up docker-down check fmt vet lint test build run web-install web-check go-check

help: ## Show available make targets
	@echo "Alert Engine — local development"
	@echo ""
	@grep -E '^[a-zA-Z0-9_.-]+:.*?## ' $(MAKEFILE_LIST) | sort | awk 'BEGIN {FS = ":.*?## "}; {printf "  %-16s %s\n", $$1, $$2}'

dev: ## Full-stack dev: Go backend (air or go run) + Vite hot reload
	@chmod +x scripts/dev.sh
	@scripts/dev.sh

start: ## Production-like local run: build web + Go, then serve on PORT
	@chmod +x scripts/start.sh
	@scripts/start.sh

docker-up: ## Build and start services with Docker Compose
	@if [ -f docker-compose.yml ] || [ -f compose.yml ]; then \
		docker compose up --build; \
	else \
		echo "No docker-compose.yml or compose.yml found; skipping."; \
	fi

docker-down: ## Stop Docker Compose services
	@if [ -f docker-compose.yml ] || [ -f compose.yml ]; then \
		docker compose down; \
	else \
		echo "No docker-compose.yml or compose.yml found; skipping."; \
	fi

check: go-check web-check ## Run Go and web checks (pre-PR verification)

go-check: ## Go: gofmt, vet, golangci-lint (if installed), race tests
	@test -z "$$(gofmt -l .)" || (echo "gofmt: files need formatting:"; gofmt -l .; exit 1)
	go vet ./...
	@if command -v golangci-lint >/dev/null 2>&1; then \
		golangci-lint run; \
	else \
		echo "golangci-lint not in PATH; skipping"; \
	fi
	go test -race ./...

web-check: web-install ## Web: typecheck, lint, test, build
	npm --prefix web run typecheck
	npm --prefix web run lint
	npm --prefix web test
	npm --prefix web run build

web-install: ## Install web dependencies if node_modules is missing
	@if [ ! -d web/node_modules ]; then npm --prefix web ci; fi

fmt: ## Format Go sources with gofmt
	gofmt -w .

vet: ## Run go vet
	go vet ./...

lint: ## Run golangci-lint
	golangci-lint run

test: ## Run Go tests with race detector
	go test -race ./...

build: ## Build Go binary to bin/alert-engine (APP_VERSION via -ldflags)
	mkdir -p bin
	go build -ldflags "-s -w -X github.com/carpick/hackathon-2026-12-12/internal/version.Version=$(APP_VERSION)" -o bin/alert-engine .

run: ## Run Go API server (go run . serve)
	go run . serve