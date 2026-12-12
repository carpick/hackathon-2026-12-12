# Twelve Data Alert Engine

Per-user trading alert rules over Twelve Data daily REST, live WebSocket prices, and injected eval ticks. Rules compile to a stream index; firing is edge-triggered with SQLite WAL persistence. One Go binary embeds the React trader UI, OpenAPI spec, and Scalar API reference.

## Live deployment

| Surface | URL |
| --- | --- |
| Trader UI | https://hackathon20261212.alexhub.dev/ |
| Interactive API docs (Scalar) | https://hackathon20261212.alexhub.dev/docs |
| OpenAPI spec | https://hackathon20261212.alexhub.dev/openapi.yaml |
| Health check | https://hackathon20261212.alexhub.dev/healthz |

## Levels completed (1–9)

| Level | Capability | Status |
| --- | --- | --- |
| 1 | Daily price/indicators, `all`/`any`, backtest | Done |
| 2 | Live WebSocket stream, one alert per edge | Done |
| 3 | `kill -9` restart: rules, no duplicate alerts, stream recovers | Done |
| 4 | Stream candles + incremental indicators (`sma`, `ema`, `rsi`, `macd`, `bbands`, `roc`) | Done |
| 5 | Per-symbol rule index, bounded memory, sub-second eval path | Done |
| 6 | Fundamentals via `field` in daily rules | Done |
| 7 | Credit budget 610/min, SQLite-backed cache, 429 backoff | Done |
| 8 | Earnings `field` + news rules (`{"news": {"contains": "..."}}`) | Done |
| 9 | Embedded React UI at `/` | Done |

Public eval cases in `evals/public_cases.json` go stale after **2026-12-13 00:00 UTC** (crypto/forex windows) and **2026-12-14 00:00 UTC** (US stocks), per `valid_until` / `valid_note` in that file.

## Repository layout

| Path | Role |
| --- | --- |
| `cmd/` | Cobra CLI: `migrate`, `serve` |
| `app/alert/`, `app/rule/`, `app/stream/`, `app/daily/` | Domain packages (`controller`, `service`, `repository`, `worker` where applicable) |
| `app/engine/` | Rule validation, operands, mode classification |
| `app/indicators/`, `app/indicator/` | Daily vs stream indicator math and candle buckets |
| `app/backtest/` | Daily backtest runner |
| `internal/` | HTTP server, config, Twelve Data client, market cache, storage, IDs |
| `api/` | `openapi.yaml` + Go embed for `/openapi.yaml` |
| `web/` | Vite + React trader UI (`embed.go` serves `dist/`) |
| `evals/` | `public_cases.json`, `public_candles.json`, `run_evals.py`, `cmd/fetchcandles` |
| `docs/` | [test-plan.md](docs/test-plan.md), [test-scenarios.md](docs/test-scenarios.md) |
| `scripts/` | `dev.sh`, `start.sh` (used by `make dev` / `make start`) |
| `.github/workflows/` | `go-ci.yml`, `web-ci.yml`, `release.yml`, `deploy.yml` |

## How the product evolved

- **Levels 1–3:** Daily backtest and stream evaluation on live WebSocket ticks; deterministic `alert_id` and WAL transactions so `kill -9` never duplicates committed alerts; rules and stream state recover after restart.
- **Levels 4–5:** Intraday candle closing on bucket boundaries; incremental `sma`/`ema`/`rsi`/`macd`/`bbands`/`roc`; per-symbol rule index so each tick touches only relevant rules.
- **Levels 6–8:** Fundamental `field` operands on daily rules; shared Twelve Data client with **610/min** credit budget, SQLite response cache, and `429` backoff; earnings fields and `{"news":{"contains":"..."}}` rules polled on a scheduler.
- **Level 9:** Embedded React trader UI at `/`, workspace switcher, presets and visual rule builder, live alerts feed.
- **Release path:** SemVer tags from conventional commits on `main`; Docker image to GHCR; VPS deploy with DB backup, `/healthz` smoke check, and automatic `APP_VERSION` rollback on failure; Scalar interactive API reference at `/docs`.

## Quick start

```bash
cp .env.example .env   # set TWELVEDATA_API_KEY for live data / backtests
make dev               # Go backend (air hot reload) + Vite UI on :5173
```

| Command | Purpose |
| --- | --- |
| `make help` | List all make targets |
| `make dev` | Full-stack development with hot reload |
| `make start` | Build web + Go (with `APP_VERSION`) and run a production-like server on `PORT` |
| `make docker-up` | `docker compose up --build` (passes `APP_VERSION` to the image build) |
| `make docker-down` | `docker compose down` (does not remove volumes) |
| `make check` | Go + web checks before opening a PR |

Vite proxies API routes to the Go server (`/users`, `/eval`, `/healthz`, `/openapi.yaml`, `/docs`). Use `http://localhost:5173` during `make dev`, or `http://localhost:8080` for `make start` / Docker.

### Go server only

```bash
cp .env.example .env
go run . migrate
go run . serve
```

`migrate` and `serve` read `./.env` from the working directory; variables already set in the environment win over the file. Without `TWELVEDATA_API_KEY` the server logs a warning, the live stream and daily scheduler stay idle, and backtest returns `503`.

Open `http://127.0.0.1:8080/` (UI), `http://127.0.0.1:8080/openapi.yaml`, `http://127.0.0.1:8080/docs`.

Build with an injected version:

```bash
go build -ldflags "-s -w -X github.com/carpick/hackathon-2026-12-12/internal/version.Version=v0.1.0-test" -o bin/alert-engine .
```

`GET /healthz` returns `{"status":"ok","version":"<APP_VERSION>"}`.

### Environment variables

| Variable | Default | Description |
| --- | --- | --- |
| `PORT` | `8080` | HTTP listen port |
| `DB_PATH` | `./data/alerts.db` (local) | SQLite database (WAL mode); `/data/alerts.db` in Docker |
| `TWELVEDATA_API_KEY` | — | Twelve Data API key (stream WS + daily worker) |
| `TWELVEDATA_CREDIT_LIMIT` | `610` | Max API credits per UTC minute |
| `TWELVEDATA_NEWS_PATH` | `/news` | News endpoint path |
| `WORKER_POLL_INTERVAL` | `15s` | Daily/news scheduler poll interval |
| `LOG_LEVEL` | `info` / `debug` in `.env.example` | `debug`, `info`, `warn`, `error` |
| `DOMAIN` | `localhost` | Hostname for Caddy (compose / VPS) |
| `APP_IMAGE` | `ghcr.io/carpick/hackathon-2026-12-12` | Container image (compose) |
| `APP_VERSION` | `latest` / `dev` locally | Image tag or `-ldflags` version (`make start` defaults to `dev`) |

`POST /eval/ticks` is **unauthenticated** (matches the public eval runner).

Limits: rule bodies ≤ 1 MiB and tick batches ≤ 16 MiB (`413` above); indicator periods ≤ 500 for new rules; backtest `days` ≤ 1000.
A single rule cannot mix stream intervals (`1min`, `5min`, `1h`) with daily operands (`1day` indicators or `field` fundamentals); the API returns `400 Bad Request` with an explanatory error.
Alert `triggered_at` / `detected_at` are RFC 3339 UTC with milliseconds in every mode; `detected_at` is stamped at commit.

## Docker Compose (local or VPS)

```bash
cp .env.example .env
# Edit .env: TWELVEDATA_API_KEY, DOMAIN (real host for HTTPS on VPS), APP_VERSION for deploys
make docker-up
# or: docker compose up --build -d
```

Services:

- **app** — single Go binary (embedded `web/dist` + `api/openapi.yaml`), persistent volume `alert-data` at `/data`, `restart: always`, healthcheck on `/healthz`.
- **caddy** — automatic HTTPS reverse proxy to `app:8080` on ports 80/443.

Never run `docker compose down -v` in production; it deletes the SQLite WAL volume.

## Public evals

```bash
cd evals
python3 run_evals.py --url http://127.0.0.1:8080
python3 run_evals.py --url http://127.0.0.1:8080 --only validation,crud,stream --save-state /tmp/eval_state.json
# kill -9 the server, restart with the same DB_PATH, then:
python3 run_evals.py --url http://127.0.0.1:8080 --after-restart /tmp/eval_state.json
```

Refresh candle fixtures (optional):

```bash
TWELVEDATA_API_KEY=... go run ./evals/cmd/fetchcandles
```

## Architecture (judge questions)

### How rules are indexed for each tick

Stream rules are compiled into a **symbol → rules** map (`app/stream/index.go`). On every tick (WebSocket or `POST /eval/ticks`), the engine loads the current index snapshot and evaluates only `idx.BySymbol[tick.Symbol]` — not the full rule set. Live (non-`EVAL:`) symbols are tracked for WebSocket subscription; indicators needed per symbol are merged into `IndicatorSpecs`. The index is rebuilt when rules are created or deleted.

### How duplicate alerts are prevented (including `kill -9`)

- Each firing gets a deterministic `alert_id` (SHA-256 of rule, symbol, `triggered_at`) and is inserted with `INSERT OR IGNORE` (`internal/ids`, `app/alert/repository`).
- Stream **matched** state and new alerts are persisted in **one SQLite WAL transaction** (`app/stream/committer.go` → `WithTx` + `CommitBatch` + alert inserts).
- **kill -9 guarantee:** an uncommitted alert can be lost and may fire again after restart, but a committed alert and its `matched` transition are never duplicated — retries cannot create a second row with the same `alert_id`.

### Twelve Data credits (610/min) and `429`

The shared client (`internal/twelvedata/client.go`) uses a **credit counter** per UTC minute (`TWELVEDATA_CREDIT_LIMIT`, default 610). Each outbound call waits for budget before sending. On HTTP **429** or HTTP **200** JSON with `code: 429` / per-minute rate messages, the client backs off and **`WaitNextUTCMinute`** before retrying (no tight retry loop). Daily responses are cached in SQLite (`internal/marketcache`) to avoid repeat spends.

### News rules & OpenAPI

News rules use the same rules API with a condition leaf `{"news": {"contains": "substring"}}` (see `api/openapi.yaml` schemas `Condition` / `NewsCondition`). Machine-readable API: `/openapi.yaml`; interactive **Scalar API Reference** at `/docs`.

## CI / release

- **Go CI** / **Web CI** on pull requests and `main` (not on version tags).
- **`release.yml`** (push to `main`): runs Go + Web checks, computes the next SemVer tag from conventional commits since the last `v*.*.*` tag (no version commits to `main`), pushes an annotated tag + GitHub Release, then calls **`deploy.yml`**.
- **`deploy.yml`**: builds the multi-stage image with `APP_VERSION=<tag>`, pushes to `ghcr.io/carpick/hackathon-2026-12-12:<tag>` and `:latest`, rolls out on the VPS over SSH, **copies `/data/alerts.db` to `/data/alerts.db.bak`** in the app container before changing `APP_VERSION`, runs `docker compose pull` / `up -d`, and polls `/healthz` until `"version"` matches the tag. If pull, rollout, or smoke check fails, it **restores the previous `APP_VERSION`**, brings the prior image back up, and re-runs `/healthz` against the rolled-back version.

Manual rollback: GitHub Actions → **Deploy VPS** → `workflow_dispatch` with a previous `vX.Y.Z` tag.

## Development

```bash
make fmt vet test build   # Go only
make check                # Go + web (matches CI)
cd web && npm ci && npm run build   # refresh web/dist before committing UI changes
go test -race ./...
golangci-lint run
```

CI daily backtests use `TWELVEDATA_API_KEY` when set; otherwise `evals/public_candles.json` covers a fixture subset.

Backend conventions: `app/<domain>/{controller,service,repository,worker}`, `cmd/` cobra commands, `gin` middleware chain, `log/slog`. Web UI notes: [`web/AGENTS.md`](web/AGENTS.md).