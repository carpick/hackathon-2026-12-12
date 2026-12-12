# Alert Engine — Executable Test Scenarios

Companion to [`test-plan.md`](test-plan.md). Copy-paste **curl** and JSON for edge cases beyond `evals/public_cases.json`. Public suite: run from `evals/` per [Section 4.3](test-plan.md#43-public-eval-runner-evalsrunevalspy).

## Variables

```bash
export URL='https://your-engine.example.com'   # no trailing slash required
export USER='qa-manual-1'
```

Create rule template:

```bash
create_rule() {
  curl -sS -w '\nHTTP %{http_code}\n' -X POST "$URL/users/$USER/rules" \
    -H 'Content-Type: application/json' -d "$1"
}
```

Post eval ticks:

```bash
post_ticks() {
  curl -sS -w '\nHTTP %{http_code}\n' -X POST "$URL/eval/ticks" \
    -H 'Content-Type: application/json' -d "$1"
}
```

List alerts:

```bash
alerts_since() {
  curl -sS "$URL/users/$USER/alerts?since=$(python3 -c 'import urllib.parse; print(urllib.parse.quote("'"$1"'"))')"
}
```

---

## 1. Validation boundary cases

All failures: HTTP `400`, body `{"error":"<message>"}` (single key). Success: `201` + `{"rule_id":"..."}`.

### 1.1 `DisallowUnknownFields` (top-level)

```bash
create_rule '{"name":"x","symbols":["EUR/USD"],"extra":1,"condition":{"left":{"price":{}},"op":"gt","right":{"value":1}}}'
```

**Expect:** `400`; `error` mentions unknown field / `DisallowUnknownFields`.

### 1.2 Unknown field on comparison

```bash
create_rule '{"name":"x","symbols":["EUR/USD"],"condition":{"left":{"price":{}},"op":"gt","right":{"value":1},"note":"nope"}}'
```

**Expect:** `400`; path `condition` or unknown field.

### 1.3 Unknown field on indicator

```bash
create_rule '{"name":"x","symbols":["EUR/USD"],"condition":{"left":{"indicator":{"name":"rsi","interval":"5min","time_period":14,"fast_period":12}},"op":"lt","right":{"value":30}}}'
```

**Expect:** `400`; `unknown field` on indicator.

### 1.4 Mix `1day` + intraday (`5min`) in one rule

```bash
create_rule '{"name":"mix","symbols":["EUR/USD"],"condition":{"all":[{"left":{"indicator":{"name":"rsi","interval":"1day","time_period":14}},"op":"lt","right":{"value":30}},{"left":{"indicator":{"name":"rsi","interval":"5min","time_period":14}},"op":"lt","right":{"value":30}}]}}'
```

**Expect:** `400`; `cannot mix 1day and intraday`.

### 1.5 `time_period` ≤ 0

```bash
create_rule '{"name":"x","symbols":["EUR/USD"],"condition":{"left":{"indicator":{"name":"rsi","interval":"5min","time_period":0}},"op":"lt","right":{"value":1}}}'
```

**Expect:** `400`; `time_period: must be greater than 0`.

### 1.6 Empty `all` / `any`

```bash
create_rule '{"name":"x","symbols":["EUR/USD"],"condition":{"all":[]}}'
create_rule '{"name":"x","symbols":["EUR/USD"],"condition":{"any":[]}}'
```

**Expect:** `400`; `must not be empty`.

### 1.7 Intraday indicator not computed locally (`stoch`)

```bash
create_rule '{"name":"x","symbols":["EUR/USD"],"condition":{"left":{"indicator":{"name":"stoch","interval":"5min","time_period":14}},"op":"lt","right":{"value":1}}}'
```

**Expect:** `400`; `not computed locally` … `sma, ema, rsi, macd, bbands, roc`.

### 1.8 `macd` / `bbands` with unknown `output` key on indicator object

Validation allows optional `output` string; reject unknown sibling keys:

```bash
create_rule '{"name":"x","symbols":["EUR/USD"],"condition":{"left":{"indicator":{"name":"macd","interval":"5min","time_period":12,"output":"macd","signal_period":9}},"op":"gt","right":{"value":0}}}'
```

**Expect:** `400`; `unknown field` on indicator.

### 1.9 `macd` / `bbands` with invalid `output` value (runtime / eval)

Create succeeds; at eval time wrong series or `400` if engine validates outputs:

```bash
create_rule '{"name":"macd-bad-out","symbols":["EVAL:A"],"condition":{"left":{"indicator":{"name":"macd","interval":"5min","time_period":12,"output":"not_a_series"}},"op":"gt","right":{"value":0}}}'
```

**Expect (pick one, file bug if wrong):** `400` on create, or rule never fires / indicator error in logs; valid outputs per Twelve Data (`macd`, `macd_signal`, `macd_hist` / band names).

### 1.10 `crosses_above` with non-numeric operand (`field` in stream rule)

Stream mode with intraday price + invalid cross operand:

```bash
create_rule '{"name":"x","symbols":["EUR/USD"],"condition":{"left":{"price":{}},"op":"crosses_above","right":{"field":"statistics.valuations_metrics.trailing_pe"}}}'
```

**Expect:** `201` (daily `field` forces **daily** mode) or `400` if mode guard forbids; if created as daily, `crosses_*` on static `field` should not spuriously fire on backtest.

### 1.11 `crosses_above` with unknown operand

```bash
create_rule '{"name":"x","symbols":["EUR/USD"],"condition":{"left":{"price":{}},"op":"crosses_above","right":{"vibes":{}}}}'
```

**Expect:** `400`; `unknown operand`.

### 1.12 `backtest` on intraday stream rule

```bash
R=$(create_rule '{"name":"intraday","symbols":["EUR/USD"],"condition":{"left":{"indicator":{"name":"rsi","interval":"5min","time_period":14}},"op":"lt","right":{"value":30}}}' | head -1)
RULE_ID=$(echo "$R" | python3 -c "import sys,json; print(json.load(sys.stdin)['rule_id'])")
curl -sS -w '\nHTTP %{http_code}\n' "$URL/users/$USER/rules/$RULE_ID/backtest?days=30"
```

**Expect:** `400`; message contains `stream rules with intraday indicators cannot be backtested`.

### 1.13 `backtest` on news-only rule

```bash
R=$(create_rule '{"name":"news","symbols":["AAPL"],"condition":{"news":{"contains":"earnings"}}}' | head -1)
RULE_ID=$(echo "$R" | python3 -c "import sys,json; print(json.load(sys.stdin)['rule_id'])")
curl -sS -w '\nHTTP %{http_code}\n' "$URL/users/$USER/rules/$RULE_ID/backtest?days=30"
```

**Expect:** `400`; `news rules cannot be backtested`.

### 1.14 Eval ticks body: unknown field

```bash
post_ticks '{"ticks":[],"extra":1}'
```

**Expect:** `400`; invalid JSON / unknown field.

---

## 2. `POST /eval/ticks` — public access, all-or-nothing, state transitions

Use dedicated user `USER=eval-ticks-qa`. Create rules via normal API on `EVAL:*` symbols.

Public `POST /eval/ticks` (no `Authorization` / no `EVAL_TOKEN`) matches the updated hackathon spec; execute §2 against a build where the backend has removed eval `BearerAuth` (`internal/server/server.go`, `api/openapi.yaml`, `TestEvalTicksAuth`). Until that PR merges to `main`, expect `401` from current servers.

### 2.1 Public access without `Authorization` → `200`

```bash
curl -sS -w '\nHTTP %{http_code}\n' -X POST "$URL/eval/ticks" \
  -H 'Content-Type: application/json' -d '{"ticks":[]}'
```

**Expect:** `200` `{"accepted":0}`.

### 2.2 *(Retired)* — Missing Bearer → `401`

*(2.2–2.3 retired: Bearer auth removed from hackathon spec.)*

### 2.3 *(Retired)* — Bad Bearer → `401`

### 2.4 Out-of-order mid-batch — all-or-nothing

**Setup:** Rule `EVAL:ORD` — `price gt 0`. Send one good tick, note alert count, then poisoned batch.

```bash
export USER='eval-ord-qa'
create_rule '{"name":"ord","symbols":["EVAL:ORD"],"condition":{"left":{"price":{}},"op":"gt","right":{"value":0}}}'
post_ticks '{"ticks":[{"symbol":"EVAL:ORD","price":1.0,"timestamp":"2026-12-12T15:00:00.000Z"}]}'
BEFORE=$(alerts_since "2026-12-12T14:00:00Z")
post_ticks '{"ticks":[
  {"symbol":"EVAL:ORD","price":1.1,"timestamp":"2026-12-12T15:01:00.000Z"},
  {"symbol":"EVAL:ORD","price":1.2,"timestamp":"2026-12-12T15:00:30.000Z"}
]}'
AFTER=$(alerts_since "2026-12-12T14:00:00Z")
```

**Expect:** Second request `400` with `ticks[1]:` or similar timestamp before previous; `BEFORE` equals `AFTER` (no extra alerts / no partial candle state).

### 2.5 Edge-trigger dedup: `false → true → true` (no duplicate)

**Rule:** always true after first tick — `price gt -1` on `EVAL:DEDUP`.

```bash
export USER='eval-dedup-qa'
create_rule '{"name":"dedup","symbols":["EVAL:DEDUP"],"condition":{"left":{"price":{}},"op":"gt","right":{"value":-1}}}'
post_ticks '{"ticks":[
  {"symbol":"EVAL:DEDUP","price":1.0,"timestamp":"2026-12-12T16:00:00.000Z"},
  {"symbol":"EVAL:DEDUP","price":2.0,"timestamp":"2026-12-12T16:00:01.000Z"},
  {"symbol":"EVAL:DEDUP","price":3.0,"timestamp":"2026-12-12T16:00:02.000Z"}
]}'
alerts_since "2026-12-12T15:00:00Z" | python3 -c "import sys,json; a=json.load(sys.stdin).get('alerts',[]); print(len(a), [x['triggered_at'] for x in a])"
```

**Expect:** Exactly **1** alert for this `rule_id`; further ticks while true do not add alerts.

### 2.6 Re-arm: `true → false → true`

**Rule:** `crosses_above` `1.085` on `EVAL:REARM`.

```bash
export USER='eval-rearm-qa'
create_rule '{"name":"rearm","symbols":["EVAL:REARM"],"condition":{"left":{"price":{}},"op":"crosses_above","right":{"value":1.085}}}'
post_ticks '{"ticks":[
  {"symbol":"EVAL:REARM","price":1.084,"timestamp":"2026-12-12T17:00:00.000Z"},
  {"symbol":"EVAL:REARM","price":1.086,"timestamp":"2026-12-12T17:00:01.000Z"},
  {"symbol":"EVAL:REARM","price":1.084,"timestamp":"2026-12-12T17:00:02.000Z"},
  {"symbol":"EVAL:REARM","price":1.086,"timestamp":"2026-12-12T17:00:03.000Z"}
]}'
```

**Expect:** **2** alerts with different `triggered_at`; not 3 or 4.

### 2.7 `crosses_above` — no fire on first tick

**Rule:** same as 2.6, only first tick below threshold.

```bash
export USER='eval-cross-qa'
create_rule '{"name":"cross","symbols":["EVAL:CROSS"],"condition":{"left":{"price":{}},"op":"crosses_above","right":{"value":1.085}}}'
post_ticks '{"ticks":[{"symbol":"EVAL:CROSS","price":1.090,"timestamp":"2026-12-12T18:00:00.000Z"}]}'
```

**Expect:** **0** alerts (no prior sample to cross from).

### 2.8 `crosses_below` — symmetric

```bash
create_rule '{"name":"cross-below","symbols":["EVAL:CB"],"condition":{"left":{"price":{}},"op":"crosses_below","right":{"value":1.085}}}'
post_ticks '{"ticks":[
  {"symbol":"EVAL:CB","price":1.086,"timestamp":"2026-12-12T18:10:00.000Z"},
  {"symbol":"EVAL:CB","price":1.084,"timestamp":"2026-12-12T18:10:01.000Z"}
]}'
```

**Expect:** **1** alert on second tick only.

### 2.9 `triggered_at` ≤ `detected_at`

After any firing batch, parse alerts and assert for each: `triggered_at` and `detected_at` RFC 3339 UTC; `triggered_at` ≤ `detected_at`.

---

## 3. `EVAL:` candle close on first tick of next bucket

Candle closes when the **first** tick whose timestamp falls in the **next** interval bucket arrives.

### 3.1 `5min` bucket

**Rule:** `5min` `sma` `time_period` 3 `gt` `0` on `EVAL:5M` (or price rule tied to closed candle — adjust once indicators wired).

```json
{"ticks":[
  {"symbol":"EVAL:5M","price":1.00,"timestamp":"2026-12-12T15:00:00.100Z"},
  {"symbol":"EVAL:5M","price":1.01,"timestamp":"2026-12-12T15:04:59.900Z"},
  {"symbol":"EVAL:5M","price":1.02,"timestamp":"2026-12-12T15:05:00.050Z"}
]}
```

**Expect:** Bucket `15:00–15:04:59.999…` closes on third tick; indicator/backtest uses closes `1.00`, `1.01` then new bucket starts at `1.02`.

### 3.2 `1min` bucket

```json
{"ticks":[
  {"symbol":"EVAL:1M","price":10,"timestamp":"2026-12-12T12:00:00.000Z"},
  {"symbol":"EVAL:1M","price":11,"timestamp":"2026-12-12T12:00:59.999Z"},
  {"symbol":"EVAL:1M","price":12,"timestamp":"2026-12-12T12:01:00.000Z"}
]}
```

### 3.3 `1h` bucket

```json
{"ticks":[
  {"symbol":"EVAL:1H","price":100,"timestamp":"2026-12-12T14:00:00.000Z"},
  {"symbol":"EVAL:1H","price":101,"timestamp":"2026-12-12T14:59:59.000Z"},
  {"symbol":"EVAL:1H","price":102,"timestamp":"2026-12-12T15:00:00.000Z"}
]}
```

**Verification:** Log or debug endpoint for last closed candle per symbol; or fire rule comparing `sma` to known hand-calculated value after third tick.

---

## 4. `kill -9` crash recovery checklist

### 4.1 Automated prelude (`evals/run_evals.py`)

```bash
cd evals
python3 run_evals.py --url "$URL" --only stream --save-state /tmp/eval-state.json
```

**Pre-kill record:**

- [ ] Script printed `State saved to /tmp/eval-state.json`
- [ ] Stream section all `PASS` (including `S01–S05`, `S-FIELDS`, `S-ORDER`, `S-UNIQUE`, `S-ISOLATION`)
- [ ] Save `state.json` contents: `user`, `since`, per-`rule_id` alert counts

Optional manual `EVAL:` state:

- [ ] Mid-sequence ticks applied on `EVAL:*`; note last timestamp and open candle

### 4.2 Kill and restart

```bash
kill -9 <engine-pid>
# Restart with same DB_PATH, TWELVEDATA_API_KEY, etc.
curl -sS "$URL/healthz"
```

### 4.3 Post-restart automated

```bash
cd evals
python3 run_evals.py --url "$URL" --after-restart /tmp/eval-state.json
```

**Assert:**

| Check | ID | Pass criterion |
| --- | --- | --- |
| Rules persist | R01 | All `rule_id`s from state still in `GET /users/{user}/rules` |
| No dup / lost alerts | R02 | Per-rule alert counts unchanged after 30s wait |
| WS live | R03 | New `BTC/USD` `price gt 0` rule fires within 30s |
| `EVAL:` state | Manual | Resume tick sequence; no duplicate alerts; candle continuity |
| WS reconnect | Manual | Live symbol tick arrives ≤ **30s** after restart (watch logs / alerts) |

---

## 5. Stream indicator accuracy (≤ 0.5% vs Twelve Data)

### 5.1 Reference

- `evals/public_candles.json` (daily reference for backtest cases).
- Live: Twelve Data indicator endpoint for same symbol, interval, `time_period`, and `output` on the **same closed candle timestamps**.

### 5.2 Protocol (`EVAL:` — no `/time_series` warm-up)

1. Create stream rule on `EVAL:ACC` with one indicator (repeat per name).
2. Drive enough ticks to close ≥ `time_period` buckets.
3. On alert (or internal probe), read engine `values` vs TD API value \(V_{ref}\).
4. Pass if \(|V_{engine} - V_{ref}| / \max(|V_{ref}|, \epsilon) \leq 0.005\).

| Indicator | Sample rule operand | Notes |
| --- | --- | --- |
| `sma` | `{"name":"sma","interval":"5min","time_period":20}` | |
| `ema` | `{"name":"ema","interval":"5min","time_period":20}` | |
| `rsi` | `{"name":"rsi","interval":"5min","time_period":14}` | |
| `macd` | `{"name":"macd","interval":"5min","time_period":12,"output":"macd"}` | Also test `macd_signal`, `macd_hist` |
| `bbands` | `{"name":"bbands","interval":"5min","time_period":20,"output":"upper_band"}` | Also `lower_band`, `middle_band` |
| `roc` | `{"name":"roc","interval":"5min","time_period":10}` | |

### 5.3 Live symbol warm-up

1. Create same rule on `EUR/USD` (or `BTC/USD`).
2. **Before** first WS tick, engine may call `/time_series` to warm indicators.
3. Compare first **closed** intraday candle after warm-up to TD within 0.5%.

### 5.4 `EVAL:` control

Same indicator on `EVAL:ACC2` with **only** injected ticks: must reach accuracy without warm-up after sufficient history.

---

## 6. Fundamentals, news, credit budget

### 6.1 `field` with array index (earnings)

```bash
create_rule '{"name":"earn","symbols":["AAPL"],"condition":{"left":{"field":"earnings.earnings.0.surprise_prc"},"op":"gt","right":{"value":-100}}}'
```

Run `cd evals && python3 run_evals.py --url "$URL" --only fundamentals` — must match `F01–F03`.

### 6.2 `field` vs `field`

```bash
create_rule '{"name":"pe","symbols":["AAPL"],"condition":{"left":{"field":"statistics.valuations_metrics.trailing_pe"},"op":"lt","right":{"field":"statistics.valuations_metrics.forward_pe"}}}'
```

Backtest `GET .../backtest?days=30` — stable false/true per `F02` expectation.

### 6.3 ETF missing earnings path → false

```bash
create_rule '{"name":"etf","symbols":["SPY"],"condition":{"left":{"field":"earnings.earnings.0.surprise_prc"},"op":"gt","right":{"value":0}}}'
```

**Expect:** No false-positive alerts; comparisons involving missing path evaluate **false**.

### 6.4 Credit budget 610/min + HTTP 200 JSON `429`

**Observe** outbound Twelve Data traffic (logs / proxy) for 2+ minutes under hundreds of daily rules:

- [ ] ≤ **610** requests per rolling 60s
- [ ] On minute exhaustion, engine **waits** until next minute (no tight retry loop)
- [ ] Twelve Data may return HTTP 200 with JSON error / `429` code in body — engine backs off

### 6.5 News deduplication

```bash
create_rule '{"name":"news","symbols":["AAPL"],"condition":{"news":{"contains":"dividend"}}}'
```

- [ ] First matching article → **one** alert
- [ ] Same article on next poll → **no** second alert
- [ ] `kill -9` + restart + poll → still **no** duplicate for same article id

---

## 7. Trader UI (Level 9) — checklist by viewport

Test at **`1440×900`**, **`768×1024`**, **`390×844`** (DevTools device mode). At each size:

### 7.1 Workspace isolation

- [ ] Change `user_id` / workspace
- [ ] Rules list and alerts feed show only that user’s data

### 7.2 One-click presets

- [ ] **Stream** preset creates valid intraday rule (`1min`/`5min`/`1h`, allowed indicators only)
- [ ] **Daily** preset uses `1day` / price
- [ ] **Fundamentals** preset uses `field`
- [ ] **News** preset uses `{"news":{...}}`

### 7.3 Visual `all` / `any` builder

- [ ] Add nested groups; matches API JSON
- [ ] Switch to JSON editor and back — **two-way sync** without data loss

### 7.4 Mode guards & errors

- [ ] Attempt `1day` + `5min` mix → inline **400** with server `error` text
- [ ] Disallowed stream indicator name blocked in UI or surfaces API `400`

### 7.5 Backtest modal

- [ ] Daily rule: 30-day preview matches `GET .../backtest?days=30`
- [ ] Intraday stream rule: backtest disabled or clear message (matches API `400`)

### 7.6 Live feeds

- [ ] Active rules list updates on create/delete
- [ ] Alerts poll uses `since` and shows new rows oldest-first

### 7.7 DevTools Console / Network

- [ ] No uncaught exceptions or error-level console noise on happy path
- [ ] No unexpected `4xx`/`5xx` on happy path
- [ ] **Zero horizontal scroll** on primary pages

---

## 8. Pre-submission Go / No-Go scorecard (Issue #14)

**Deadline:** 12:10 **UTC-3** (15:10 UTC). **Deployment URL:** _______________

| # | Gate | Pass (✓) | Notes |
| --- | --- | --- | --- |
| 1 | `cd evals && python3 run_evals.py --url $URL` exit 0 | | |
| 2 | Restart: `--save-state` → `kill -9` → `--after-restart` exit 0 | | |
| 3 | P0 manual scenarios §1–4 complete | | |
| 4 | Claimed levels 4–8: §5–6 spot checks | | |
| 5 | `GET /healthz`, `/openapi.yaml`, `/docs`, `/` on public HTTPS | | |
| 6 | UI §7 at 3 viewports | | |
| 7 | README clean-start matches `go run . migrate` / `serve` / docker | | |
| 8 | Zero open **P0** GitHub defects | | |
| 9 | `go test -race ./...` / CI green on release commit | | |

**Levels claimed in README:** L1 __ L2 __ L3 __ L4 __ L5 __ L6 __ L7 __ L8 __ L9 __

**Decision:** ☐ **GO** — demo ready  ☐ **NO-GO** — blockers: _______________

**Sign-off:** QA _______________ Time (UTC-3) _______________

---

*Aligned with `api/openapi.yaml` and `app/engine/validate.go` once the backend public-API PR merges (`POST /eval/ticks` without Bearer). `evals/run_evals.py` is from the hackathon spec pack (this repo has `evals/public_cases.json` only).*