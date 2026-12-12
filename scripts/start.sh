#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

if [[ -f .env ]]; then
  set -a
  # shellcheck disable=SC1091
  source .env
  set +a
fi

export PORT="${PORT:-8080}"
export DB_PATH="${DB_PATH:-./data/alerts.db}"
export LOG_LEVEL="${LOG_LEVEL:-info}"
APP_VERSION="${APP_VERSION:-dev}"

mkdir -p "$(dirname "$DB_PATH")"

if [[ ! -d web/node_modules ]]; then
  echo "Installing web dependencies (npm ci)…"
  npm --prefix web ci
fi

echo "Building web UI…"
npm --prefix web run build

echo "Building Go binary (APP_VERSION=$APP_VERSION)…"
mkdir -p bin
go build -ldflags "-s -w -X github.com/carpick/hackathon-2026-12-12/internal/version.Version=${APP_VERSION}" -o bin/alert-engine .

echo "Starting server on http://localhost:$PORT …"
exec env PORT="$PORT" DB_PATH="$DB_PATH" LOG_LEVEL="$LOG_LEVEL" ./bin/alert-engine serve