# Alert Engine — ISTQB Test Plan (Risk-Based)

Hackathon backend track (`carpick/hackathon-2026-12-12`). Contract: [`api/openapi.yaml`](../api/openapi.yaml). Public cases: [`evals/public_cases.json`](../evals/public_cases.json) (in-repo). Runner: `evals/run_evals.py` (Python 3.8+, no deps) from the hackathon spec pack — copy it into `evals/` next to `public_cases.json`, or run from the spec pack’s `evals/` directory with `--cases` pointing at this repo’s `evals/public_cases.json`.

**Executable scenarios (curl, JSON batches, UI checklists):** [`test-scenarios.md`](test-scenarios.md)

---

## 1. Test Plan Overview

### 1.1 Test object

The **Alert Engine**: a Go HTTP service that stores per-user rules (`daily` | `stream` | `news`), evaluates conditions on Twelve Data daily REST + live WebSocket (and on injected `POST /eval/ticks` ticks via the **same** pipeline), persists alerts with edge-triggered deduplication, and exposes OpenAPI at `/openapi.yaml` and `/docs`.

Implemented surfaces relevant to QA (foundation through issue #4):

| Area | Location / behavior |
| --- | --- |
| Rule CRUD | `POST/GET/DELETE /users/{user_id}/rules` |
| Alerts | `GET /users/{user_id}/alerts?since=` (RFC 3339 UTC, oldest first) |
| Backtest | `GET .../backtest?days=` — daily / price-only stream; rejects news and intraday-indicator stream rules (`400`) |
| Eval ticks | `POST /eval/ticks` — public (no auth); `DisallowUnknownFields` on body |
| Validation | `app/engine/validate.go` — field paths in `{"error":"..."}`; intervals `1min`,`5min`,`1h`,`1day`; no mixing `1day` + intraday |
| Modes | `app/engine/mode.go` — `daily` / `stream` / `news` classification |
| Errors | Single-key JSON `{"error": "..."}` for `400` / `404` |
| Persistence | SQLite WAL; deterministic `alert_id` + `INSERT OR IGNORE` |

### 1.2 Scope

**In scope (7-hour hackathon + pre-demo QA)**

- Levels **1–9** acceptance behavior per hackathon README and hidden evals of the same shape as public cases.
- **All-or-nothing** level scoring: a level passes only if every check in that level passes.
- **Live demo reliability**: `kill -9`, restart, no duplicate alerts, WebSocket recovery ≤ 30 s.
- Public HTTPS deployment, Trader UI (Level 9), CI green on `main` and release branch.

**Out of scope**

- Performance tuning beyond stated thresholds (`< 1s` tick-to-alert, `≤ 0.5%` indicator error, 610 credits/min).
- Non-tested Twelve Data intervals, operators, or operands outside OpenAPI enums.
- Security beyond user_id path isolation (no auth product; `POST /eval/ticks` is public per hackathon spec).
- Load testing beyond “hundreds of users / thousands of rules” scenario in Level 5.
- Mobile native apps; only responsive web viewports.

### 1.3 Test objectives

1. **Maximize scored levels** — pass public `evals/run_evals.py` and equivalent hidden checks.
2. **Prove correctness** — validation, CRUD isolation, backtest exactness, stream semantics, restart persistence.
3. **Prove operational readiness** — public URL, `kill -9` demo, clean README, UI without console noise.
4. **Regress early** — run eval sections continuously against dev/staging URLs during implementation.

### 1.4 Test design techniques

| Technique | Application |
| --- | --- |
| **Equivalence partitioning** | Valid vs invalid rule shapes; operand types (`value`, `price`, `indicator`, `field`); operators; intervals; user workspaces; `EVAL:` vs live symbols; stock vs crypto/forex calendars. |
| **Boundary value analysis** | `time_period` > 0; credit budget **610/min**; indicator tolerance **≤ 0.5%**; latency **< 1s**; WS recovery **≤ 30s**; `since` at alert boundaries; first/last day of 30-day backtest window; candle close on first tick of next bucket. |
| **State transition testing** | Rule satisfaction: `false → true` (fire once) → stay `true` (no dup) → `true → false` (re-arm) → `true` (fire again). `crosses_above` / `crosses_below`: no fire without prior comparison state. Restart: persisted rule + per-rule “armed” state + `EVAL:` candle state. |
| **Risk-based prioritization** | **P0** = levels 1–3 + contract violations (blocks scoring). **P1** = levels 4–8 + scale/credits. **P2** = UI + submission polish. |

### 1.5 Entry criteria

- Feature branches merged only after local: `make fmt vet test` (or `gofmt`, `go vet`, `go test -race ./...`).
- GitHub **Go CI** green: `gofmt`, `go vet`, `go build`, `go test -race`, `golangci-lint` (see [`.github/workflows/go-ci.yml`](../.github/workflows/go-ci.yml)).
- **Web CI** green when present (frontend build/lint for `web/`).
- Deployed engine URL reachable over HTTPS with `GET /healthz` → `{"status":"ok"}`.
- `POST /eval/ticks` reachable without `Authorization` (public API per updated hackathon spec). **Blocked on `main` until** the backend PR lands that removes eval `BearerAuth` (`internal/server/server.go`), updates `api/openapi.yaml` / `TestEvalTicksAuth`, and drops `EVAL_TOKEN` for `/eval/ticks`.
- `evals/public_cases.json` in this repo; `evals/run_evals.py` from the spec pack (see §4.3). Run from an `evals/` directory that contains both (default `--cases public_cases.json`).

### 1.6 Exit / Go–No-Go criteria (before **12:10 UTC-3** = 15:10 UTC)

| Gate | Criterion |
| --- | --- |
| **Go** | All **P0** scenarios pass on public HTTPS URL; full `run_evals.py` exits 0; `kill -9` + `--after-restart` pass; zero open P0 defects; CI green. |
| **No-Go** | Any P0 fail, duplicate alerts after restart, stream not live within 30 s, or eval script non-zero with no accepted waiver. |
| **Conditional Go** | P1 fail only on levels not claimed in README; documented with team sign-off (not for demo-critical paths). |

QA issue **#14** owns the formal Go/No-Go report in team chat.

---

## 2. Level-to-Test Coverage Matrix

| Level | Requirement summary | Public `evals/` | Custom manual / exploratory | QA issue |
| --- | --- | --- | --- | --- |
| **Code** | Domain layout, `gin` middleware, `slog`, `go test -race`, lint | — | CI job pass; spot-check `main.go` / `cmd/` cobra | #11 (plan), engineering |
| **OpenAPI** | Machine-readable contract, `/docs` | — | `GET /openapi.yaml`, `/docs`; schema matches validation | #14 |
| **1 — Daily** | Price + `1day` indicators, `all`/`any`, `backtest?days=30` | `D01–D13` (`--only daily`) | US trading days vs crypto/forex calendar; exclude today; nested logic; multi-symbol | #13 |
| **2 — Stream** | WebSocket prices, one alert per crossing, public URL | `S01–S05` (`--only stream`) | Live forex/crypto Saturday; not REST polling; `triggered_at` = tick/candle time | #12 |
| **2 — Eval ticks** | Same pipeline as WS; public endpoint | Part of stream section | No `Authorization` header → `200` on valid batch; out-of-order batch `400` all-or-nothing; `EVAL:` no WS | #12 |
| **3 — Restart** | Rules survive; no dup alerts; WS ≤ 30 s | `R01–R03` (`--save-state` / `--after-restart`) | Real `kill -9`; `EVAL:` state survives | #12 |
| **4 — Stream indicators** | Candles `1min`/`5min`/`1h`; incremental indicators ≤ 0.5% | Hidden + `EVAL:` scenarios | Warm-up `/time_series` vs no warm-up on `EVAL:`; `macd`/`bbands` `output` | #13 |
| **5 — Scale** | Per-symbol rule index; < 1 s latency; bounded memory | Hidden load | Burst ticks; `go test -race`; no `SQLITE_BUSY` in logs | #13 |
| **6 — Fundamentals** | `field` in daily rules | `F01–F03` (`--only fundamentals`) | ETF missing path → false; `field` vs `field` compare | #13 |
| **7 — Credits** | 610/min; wait on minute budget exhaustion | Hidden | HTTP 200 JSON body with `429` semantics; cache daily/fundamentals | #13 |
| **8 — News / earnings** | `{"news":{...}}` once per article; earnings `field` | Partial in `F*` / hidden | Restart without duplicate news alerts | #13 |
| **9 — UI** | Trader-first UX | — | Presets, builder, backtest modal, feeds, responsive | #14 |
| **Validation** | `400` with path | `V01–V08` (`--only validation`) | `DisallowUnknownFields`; interval mix; mode guards | #12 |
| **CRUD** | Create, list, delete, isolation | `C01–C05` (`--only crud`) | Delete stops future alerts | #12 |

---

## 3. Prioritized Test Scenarios

**Conventions**

- **Base URL** = `$URL` (local `http://localhost:8080` or public HTTPS).
- **`POST /eval/ticks`**: no `Authorization` header required (public).
- **User paths**: `/users/{user_id}/...` — no cross-user data leakage.
- Errors: HTTP status as stated; body always `{"error":"<message>"}` with JSON field path where applicable.

### P0 — Core & must-pass (Levels 1–3)

#### Validation & CRUD

| ID | Priority | Preconditions | Steps | Expected result |
| --- | --- | --- | --- | --- |
| V-API-01 | P0 | Engine up | `cd evals && python3 run_evals.py --url $URL --only validation` | All `V01–V08` pass; failures exit non-zero. |
| V-API-02 | P0 | Engine up | `POST /users/u1/rules` with body containing top-level `"extra": 1` | `400`; `error` mentions unknown field (decoder `DisallowUnknownFields`). |
| V-API-03 | P0 | Engine up | Rule with `all` containing both `1day` and `5min` RSI indicators | `400`; `error` contains `cannot mix 1day and intraday`. |
| V-API-04 | P0 | Stream rule with `5min` RSI created | `GET .../backtest?days=30` | `400`; reason: stream rules with intraday indicators cannot be backtested. |
| V-API-05 | P0 | Engine up | `POST` news-only rule (if claiming Level 8) then `GET .../backtest` | `400`; news rules cannot be backtested. |
| C-API-01 | P0 | Engine up | `cd evals && python3 run_evals.py --url $URL --only crud` | `C01–C05` pass. |
| C-API-02 | P0 | User `alice` has stream rule on `EUR/USD` | `DELETE` same `rule_id` as user `bob` | `404` for bob; alice rule unchanged. |
| C-API-03 | P0 | Active stream rule | `DELETE` rule; inject ticks that would have fired | No new alerts for deleted `rule_id`. |

#### Stream & `POST /eval/ticks`

| ID | Priority | Preconditions | Steps | Expected result |
| --- | --- | --- | --- | --- |
| S-API-01 | P0 | Live WS + engine up | `cd evals && python3 run_evals.py --url $URL --only stream` | `S01–S05` pass (script waits ~`--stream-wait` + 30s). Manual eval ticks: [`test-scenarios.md`](test-scenarios.md). |
| S-API-02 | P0 | Engine up | `POST /eval/ticks` with valid body (e.g. `{"ticks":[]}`) and **no** `Authorization` header | `200 OK` (e.g. `{"accepted":0}` for empty batch). |
| S-API-03 | — | — | *(Retired — Bearer auth removed from hackathon spec)* | — |
| S-API-04 | P0 | Rule on `EVAL:A`; prior tick at `T0` | Batch: valid tick `T1`, then out-of-order `T0.5` | `400`; `error` cites tick index/path; **no** alerts from batch; prior state unchanged (all-or-nothing). |
| S-API-05 | P0 | Always-true price rule on `EVAL:A` | Send ticks while condition stays true | Exactly **one** alert; none while condition remains true. |
| S-API-06 | P0 | Rule was true, then false, then true again | Sequence of ticks | Second transition fires **one** new alert (re-arm). |
| S-API-07 | P0 | `crosses_above` rule | First tick only (no prior sample) | **No** alert. |
| S-API-08 | P0 | Alert fired | Inspect `GET /users/u/alerts?since=...` | `triggered_at` ≤ `detected_at`; both RFC 3339 UTC; required fields present. |
| S-API-09 | P0 | `S01` user isolation case | List alerts as other user | No cross-user alerts. |

#### Kill-9 crash recovery

| ID | Priority | Preconditions | Steps | Expected result |
| --- | --- | --- | --- | --- |
| R-API-01 | P0 | Stream section running | `cd evals && python3 run_evals.py --url $URL --only stream --save-state state.json` | State file written; stream passes pre-kill. |
| R-API-02 | P0 | After R-API-01 | `kill -9` server PID; restart same `DB_PATH` / env | Process up; `GET /healthz` OK. |
| R-API-03 | P0 | Immediately after restart | `cd evals && python3 run_evals.py --url $URL --after-restart state.json` | `R01–R03` pass: rules listed; alert count unchanged (no duplicates); stream/live checks pass. |
| R-API-04 | P0 | `EVAL:` rules mid-candle | Save state, kill, restart, continue tick sequence | Candle/indicator state consistent; no duplicate alerts. |
| R-API-05 | P0 | Live WS connected pre-kill | After restart, watch timestamps | New WS ticks within **30 s**; stream rules evaluate. |

#### Daily backtest

| ID | Priority | Preconditions | Steps | Expected result |
| --- | --- | --- | --- | --- |
| D-API-01 | P0 | Twelve Data key valid | `cd evals && python3 run_evals.py --url $URL --only daily` | `D01–D13` pass; no misses/extras/repeats. |
| D-API-02 | P0 | Stock symbol rule | Compare window to `public_cases.json` `daily_window.stocks_etfs` | 30 **US trading days**; today excluded. |
| D-API-03 | P0 | Crypto/forex rule | Same for `crypto_forex` window | 30 **calendar** days with daily candles. |
| D-API-04 | P0 | Nested `all`/`any` cases `D07+` | Backtest each | Matches expected alert set per case id. |
| D-API-05 | P0 | Multi-symbol rule | Backtest | Per-symbol alerts; correct `triggered_at` date strings. |

---

### P1 — Hidden checks & scale (Levels 4–8)

#### Stream candles & indicators

| ID | Priority | Preconditions | Steps | Expected result |
| --- | --- | --- | --- | --- |
| I-STR-01 | P1 | `EVAL:A` rule with `5min` SMA | Ticks spanning bucket boundary | Candle closes on **first** tick of next `5min` bucket; alerts match reference. |
| I-STR-02 | P1 | Each of `1min`, `5min`, `1h` | Scripted `EVAL:` tick files | Closing semantics consistent per interval. |
| I-STR-03 | P1 | `sma`, `ema`, `rsi`, `roc` rules | Compare `values` at fire to Twelve Data | Relative error ≤ **0.5%** on same closed candles. |
| I-STR-04 | P1 | `macd` with `output` | Stream rule | Correct series selected; tolerance ≤ 0.5%. |
| I-STR-05 | P1 | `bbands` with `output` | Stream rule | Same as I-STR-04. |
| I-STR-06 | P1 | Live `EUR/USD` symbol | After deploy, before ticks | Indicator warm-up from `/time_series` (not on `EVAL:`). |
| I-STR-07 | P1 | `EVAL:A` | Indicators from tick-only history | No `/time_series` warm-up; still meets tolerance after enough ticks. |

#### High-load stream

| ID | Priority | Preconditions | Steps | Expected result |
| --- | --- | --- | --- | --- |
| L-STR-01 | P1 | Load script or eval harness | Create 100+ users, 1000+ rules across symbols | Create succeeds; memory stable over 10 min soak. |
| L-STR-02 | P1 | L-STR-01 | Burst ticks on one symbol | Only that symbol’s rules run; p99 tick-to-alert **< 1s**. |
| L-STR-03 | P1 | Concurrent `POST /eval/ticks` + WS | `go test -race ./...` on CI | No data races; no `SQLITE_BUSY` in server logs. |

#### Fundamentals & earnings

| ID | Priority | Preconditions | Steps | Expected result |
| --- | --- | --- | --- | --- |
| F-API-01 | P1 | Engine up | `cd evals && python3 run_evals.py --url $URL --only fundamentals` | `F01–F03` pass. |
| F-API-02 | P1 | ETF symbol | Rule with `earnings.*` path | Comparisons false; backtest stable (no false fires from missing path). |
| F-API-03 | P1 | Two `field` operands | e.g. trailing P/E vs forward P/E | Backtest matches case `F02` semantics. |

#### Credit budget & caching

| ID | Priority | Preconditions | Steps | Expected result |
| --- | --- | --- | --- | --- |
| CR-API-01 | P1 | Many daily rules / symbols | Monitor outbound Twelve Data calls for 2+ minutes | ≤ **610** credits per rolling minute. |
| CR-API-02 | P1 | Artificially exhaust minute budget | Observe engine behavior | On minute cap (`429` in API JSON with HTTP 200 per TD docs), engine **waits** until next minute — no tight retry loop. |
| CR-API-03 | P1 | Repeated backtest same day | Second request within cache TTL | No redundant full refetch of unchanged daily/fundamental data. |

#### News rules

| ID | Priority | Preconditions | Steps | Expected result |
| --- | --- | --- | --- | --- |
| N-API-01 | P1 | `{"news":{"contains":"..."}}` rule | Poll news feed until article matches | **One** alert per distinct article id. |
| N-API-02 | P1 | After N-API-01 alert | Restart server; poll again | Same article does **not** re-alert. |
| N-API-03 | P1 | Mixed mode attempt | `news` + intraday indicator in one rule | Validation/mode rules per implementation (news-only mode when isolated). |

---

### P2 — Trader UI & submission readiness (Level 9)

| ID | Priority | Preconditions | Steps | Expected result |
| --- | --- | --- | --- | --- |
| UI-01 | P2 | UI deployed at `/` | Switch `user_id` workspace | Rules/alerts lists isolated per user. |
| UI-02 | P2 | UI open | Create via presets: Stream, Daily, Fundamentals, News | One-click creates valid API payloads; `201` + appears in active list. |
| UI-03 | P2 | Visual builder | Build nested `all`/`any`; toggle JSON view | Two-way sync; API payload matches builder. |
| UI-04 | P2 | Builder | Attempt `1day` + `5min` mix or disallowed stream indicator | Inline `400` with server `error` text; no silent failure. |
| UI-05 | P2 | Daily rule | Open 30-day backtest modal | Results match `GET .../backtest?days=30`; intraday stream rule disabled with explanation. |
| UI-06 | P2 | Active rules + live feed | Wait for stream firing | Alerts poll `since` correctly; delete rule stops new entries. |
| UI-07 | P2 | DevTools Console + Network | Full smoke walk | No errors/warnings; no unexpected 4xx/5xx on happy path. |
| UI-08 | P2 | Viewports **1440×900**, **768×1024**, **390×844** | Same flows | No horizontal scroll; controls tappable; no clipped modals. |
| REL-01 | P2 | Public HTTPS | `GET /`, `/healthz`, `/openapi.yaml`, `/docs` | All `200` (UI `/` may redirect once). |
| REL-02 | P2 | Clean clone | Follow `README.md` run/migrate/docker steps | Server starts; health OK. |
| REL-03 | P2 | Pre-submission | Full `run_evals.py` + restart against **public** URL | Exit 0; README level claims honest. |

---

## 4. Execution Runbook (Quick Commands)

### 4.1 Local engine

```bash
cd /path/to/hackathon-2026-12-12
export TWELVEDATA_API_KEY='your-key'   # when daily/stream levels wired
go run . migrate
go run . serve
# health: curl -sS "$URL/healthz"
```

Docker:

```bash
docker compose up --build
```

### 4.2 Unit / integration (no deploy)

```bash
make fmt vet test
# or: gofmt -l . && go vet ./... && go test -race ./...
```

Validation cases from repo (subset of V01–V08):

```bash
go test -race ./internal/server/ -run 'TestPublicValidationCases|TestValidationExtras|TestCRUD|TestBacktestStreamIntradayRejected'
```

### 4.3 Public eval runner (`evals/run_evals.py`)

This repository includes [`evals/public_cases.json`](../evals/public_cases.json) only; `run_evals.py` ships with the hackathon spec pack. Place the script in `evals/` beside `public_cases.json`, or `cd` to the spec pack’s `evals/` and pass `--cases` / an absolute path to this repo’s `public_cases.json`.

Run from an `evals/` directory so the default `--cases public_cases.json` resolves. Python 3.8+, stdlib only. **CLI flags** (no `--token`; stream cases use live WebSocket, not `POST /eval/ticks`):

| Flag | Required | Default | Purpose |
| --- | --- | --- | --- |
| `--url` | yes | — | Engine base URL (e.g. `https://your-engine.example.com`) |
| `--cases` | no | `public_cases.json` | Case file path |
| `--only` | no | `validation,crud,daily,fundamentals,stream` | Comma-separated subset of those five section names |
| `--stream-wait` | no | `60` | Seconds to wait for stream alerts before asserting |
| `--user` | no | random `eval-<hex>` | Fixed user id for the whole run |
| `--save-state` | no | — | After a run that includes **stream**, write restart state JSON here |
| `--after-restart` | no | — | Path to state from `--save-state`; runs R01–R03 only (uses `--url`) |

Exits `0` when all executed checks pass; otherwise `1`.

Full pass:

```bash
cd evals
python3 run_evals.py --url https://your-engine.example.com
```

Per section (`validation` | `crud` | `daily` | `fundamentals` | `stream`):

```bash
cd evals
python3 run_evals.py --url https://your-engine.example.com --only validation
python3 run_evals.py --url https://your-engine.example.com --only crud
python3 run_evals.py --url https://your-engine.example.com --only daily
python3 run_evals.py --url https://your-engine.example.com --only fundamentals
python3 run_evals.py --url https://your-engine.example.com --only stream
```

Optional flags (examples):

```bash
python3 run_evals.py --url https://your-engine.example.com --cases public_cases.json --stream-wait 60 --user eval-qa-1
```

Manual `POST /eval/ticks` checks (no `Authorization` header) — see [`test-scenarios.md`](test-scenarios.md).

### 4.4 Level 3 restart sequence

Requires `run_evals.py` from the spec pack (§4.3). Matches the script docstring: save state during a run that executes stream, `kill -9`, restart, then `--after-restart`.

```bash
cd evals
python3 run_evals.py --url https://your-engine.example.com --save-state state.json
```

Or stream-only before kill:

```bash
cd evals
python3 run_evals.py --url https://your-engine.example.com --only stream --save-state state.json
```

Then on the server host:

```bash
kill -9 <pid>    # real SIGKILL on the engine process
# restart: go run . serve, docker compose up, systemd, etc.
```

Immediately after the engine answers `GET /healthz`:

```bash
cd evals
python3 run_evals.py --url https://your-engine.example.com --after-restart state.json
```

### 4.5 Manual spot checks (curl)

```bash
# Public eval ticks (no Authorization header)
curl -sS -o /tmp/out -w '%{http_code}\n' -X POST "$URL/eval/ticks" \
  -H 'Content-Type: application/json' -d '{"ticks":[]}'

# OpenAPI
curl -sS "$URL/openapi.yaml" | head
```

### 4.6 QA issue ownership

| Issue | Focus |
| --- | --- |
| **#11** | This document + [`test-scenarios.md`](test-scenarios.md) |
| **#12** | Execute P0 API, stream, eval ticks, restart |
| **#13** | Execute P0 daily + P1 indicators, load, fundamentals, news, credits |
| **#14** | UI, public URL, README, Go/No-Go before 12:10 UTC-3 |

### 4.7 Defect handling

- File GitHub issues with: scenario ID, `$URL`, request/response bodies, log excerpt, level impacted.
- **P0** blocks merge and demo; fix before re-running affected `run_evals.py --only` section.

---

*Document version: `run_evals.py` CLI per hackathon spec pack (`--url`, `--cases`, `--only`, `--stream-wait`, `--user`, `--save-state`, `--after-restart`); cases file in-repo at `evals/public_cases.json`. Public `/eval/ticks` per updated spec — requires matching backend PR on `main`.*