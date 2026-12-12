# hackathon-2026-12-12

Go alert engine (hackathon backend track) with an embedded Vite + React UI.

## Quick Start (local dev)

```bash
cp .env.example .env   # set TWELVEDATA_API_KEY for live data / backtests
make dev               # Go backend (air hot reload) + Vite UI on :5173
```

| Command | Purpose |
| --- | --- |
| `make help` | List all make targets |
| `make dev` | Full-stack development with hot reload |
| `make start` | Build web + Go and run a production-like server on `PORT` |
| `make docker-up` | `docker compose up --build` |
| `make check` | Go + web checks before opening a PR |

Vite proxies API routes to the Go server (`/users`, `/eval`, `/healthz`, `/openapi.yaml`, `/docs`). Use `http://localhost:5173` during `make dev`, or `http://localhost:8080` for `make start` / Docker.

## Run locally (Go only)

```bash
go run . serve
```

Environment:

| Variable | Default | Description |
| --- | --- | --- |
| `PORT` | `8080` | HTTP port |
| `DB_PATH` | `./data/alerts.db` | SQLite file |
| `TWELVEDATA_API_KEY` | — | Twelve Data API key (backtest / daily data) |
| `TWELVEDATA_CREDIT_LIMIT` | `610` | Max Twelve Data credits per UTC minute |
| `EVAL_TOKEN` | — | Bearer token for `POST /eval/ticks` |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error` |

Apply migrations:

```bash
go run . migrate
```

## API

- `GET /healthz`
- `GET /openapi.yaml`, `GET /docs`
- `POST /users/{user_id}/rules`, `GET`, `DELETE`
- `GET /users/{user_id}/alerts?since=<RFC3339>`
- `GET /users/{user_id}/rules/{rule_id}/backtest?days=30` (daily / price-only stream; full logic in later issues)
- `POST /eval/ticks` (Bearer `EVAL_TOKEN`; synchronous all-or-nothing tick ingestion)

## Development

```bash
make fmt vet test build   # Go only
make check                # Go + web (matches CI)
```

Refresh local candle fixtures (all symbols for `D01–D13`):

```bash
TWELVEDATA_API_KEY=... go run ./evals/cmd/fetchcandles
```

CI daily backtests use `TWELVEDATA_API_KEY` when set; otherwise `evals/public_candles.json` covers a fixture subset (`D01`, `D04`, `D08`, `D09`, `D10`, `D12`).

## Docker

```bash
docker compose up --build
```

## Foundation (issue #4)

- SQLite WAL (`modernc.org/sqlite`), separate read/write pools
- Deterministic `alert_id` via SHA-256 + `INSERT OR IGNORE`
- Rule AST validation, mode classification (`daily` / `stream` / `news`)
- Embedded UI stub at `/` with SPA fallback only for non-API paths

## Stream pipeline (issue #5)

- Sharded in-memory evaluation (16 shards) with copy-on-write `symbol → rules` index
- Pure `engine.Eval(prevCtx, curCtx)` and per `(rule_id, symbol)` `matched` edge triggering
- `POST /eval/ticks`: validates the full batch, then commits `symbol_state`, `rule_states`, and alerts in one transaction before `200`
- Twelve Data WebSocket worker for non-`EVAL:` symbols (group-committed live writes every ~30ms)
- Restart loads rules, `symbol_state`, and `rule_states` before serving; alert+`matched=true` commit is atomic — a crash before commit may lose one alert, not create duplicates