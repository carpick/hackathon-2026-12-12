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
export LOG_LEVEL="${LOG_LEVEL:-debug}"

mkdir -p "$(dirname "$DB_PATH")"

if [[ ! -d web/node_modules ]]; then
  echo "Installing web dependencies (npm ci)…"
  npm --prefix web ci
fi

pids=()

cleanup() {
  local code="${1:-0}"
  trap - SIGINT SIGTERM EXIT
  for pid in "${pids[@]}"; do
    if kill -0 "$pid" 2>/dev/null; then
      kill -TERM "$pid" 2>/dev/null || true
    fi
  done
  for pid in "${pids[@]}"; do
    wait "$pid" 2>/dev/null || true
  done
  exit "$code"
}

on_signal() {
  cleanup 0
}

trap on_signal SIGINT SIGTERM
trap 'cleanup $?' EXIT

if command -v air >/dev/null 2>&1; then
  echo "Starting Go backend with air (PORT=$PORT)…"
  air &
else
  echo "air not found; starting Go backend with go run (PORT=$PORT)…"
  go run . serve &
fi
pids+=($!)

echo "Starting Vite dev server (proxy → http://localhost:$PORT)…"
PORT="$PORT" npm --prefix web run dev &
pids+=($!)

wait -n
status=$?
cleanup "$status"