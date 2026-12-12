# hackathon-2026-12-12

Go alert engine (hackathon backend track).

## Run locally

```bash
go run . serve
```

Environment:

| Variable | Default | Description |
| --- | --- | --- |
| `PORT` | `8080` | HTTP port |
| `DB_PATH` | `./data/alerts.db` | SQLite file |
| `TWELVEDATA_API_KEY` | — | Twelve Data API key (later levels) |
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
make fmt vet test build
```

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