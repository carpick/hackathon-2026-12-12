# Alert Engine Web UI

Vite + React + TypeScript front-end embedded by `web/embed.go` (`//go:embed dist/*`).

## Layout

| Path | Purpose |
| --- | --- |
| `src/api/` | OpenAPI-aligned types, `ApiError`, typed `createApiClient`, date helpers |
| `src/domain/` | Rule mode / interval validation helpers and strict condition JSON |
| `src/features/rules/` | Active rules panel, condition summaries, backtest eligibility |
| `src/features/backtest/` | Backtest drawer (explicit run, days selector, calendar dates) |
| `src/features/alerts/` | Live alerts feed (incremental `since`, dedupe, filters, latency badge) |
| `src/features/dashboard/` | Dashboard layout wiring rules + alerts + backtest modal |
| `src/features/builder/` | Trader Rule Builder (presets, AST editor, JSON sync) |
| `src/lib/userRegistry.ts` | IndexedDB workspace registry (list, touch, remove users; active user metadata) |
| `src/components/UserSwitcher.tsx` | Header workspace switcher (dropdown + add/remove users via `userRegistry`) |
| `src/App.tsx` | Shell: health indicator, active `user_id`, Dashboard vs Rule Builder tabs |
| `src/config.ts` | Feature flags (`VITE_ENABLE_NEWS_RULES`) |
| `dist/` | Production build output consumed by Go embed (run `npm run build`) |

## Local full stack

From the repository root:

```bash
make dev    # air/go serve + Vite (preferred)
make start  # build dist + Go binary, serve on PORT
make check  # web + Go verification
```

## Scripts

```bash
npm run dev        # Vite dev server (proxies API routes → PORT or VITE_API_TARGET, default :8080)
npm run typecheck  # tsc --noEmit (strict, no any)
npm run lint       # ESLint
npm test           # Vitest unit tests
npm run build      # typecheck + Vite build → dist/
```

## API contract

Types mirror `api/openapi.yaml` and backend validation (`DisallowUnknownFields`):

- Rules: `POST /users/{user_id}/rules` → `201 {"rule_id"}`, `GET` → `{"rules":[...]}`, `DELETE` → `204`.
- Alerts: `GET /users/{user_id}/alerts?since=<RFC3339>` ( **`since` is required** ) — `triggered_at` / `detected_at` are RFC 3339 UTC strings.
- Backtest: `GET /users/{user_id}/rules/{rule_id}/backtest?days=` — `triggered_at` is `YYYY-MM-DD`.
- Health: `GET /healthz` → `{"status":"ok","version":"..."}`.

Use `formatRfc3339UtcTimestamp` vs `formatCalendarDate` — do not share parsers.

`POST /eval/ticks` is a public evaluation endpoint; the trader UI client intentionally does not call it (no Bearer auth; eval runner and curl only).

Serialize create-rule payloads with `serializeCondition` / `strictConditionJson` so only allowed keys are sent. Indicator operands require `name`, `interval`, and `time_period` (> 0 on the server).

`computeRuleMode` returns `daily` | `stream` | `news`, matching `engine.ClassifyMode`.

## Feature flags

| Variable | Default | Meaning |
| --- | --- | --- |
| `VITE_ENABLE_NEWS_RULES` | `true` | News preset and "News" condition chip (`{"news":{...}}`). Set to `false` at build time to hide them. |

## Verification

From repo root:

```bash
cd web && npm ci && npm run typecheck && npm run lint && npm test && npm run build
go test ./...
```