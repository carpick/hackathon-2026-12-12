import { Loader2, Pause, Play, RefreshCw } from 'lucide-react'
import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { ApiError } from '../../api/errors.ts'
import { createApiClient } from '../../api/client.ts'
import { formatRfc3339UtcTimestamp } from '../../api/dates.ts'
import type { Alert, Rule } from '../../api/types.ts'
import { computeRuleMode, type RuleMode } from '../../domain/rules.ts'
import {
  detectionLatencyMs,
  filterAlertsByTimeWindow,
  formatLatencyBadge,
  alertsSinceForQuery,
  mergeAlerts,
  showDetectionLatencyForRuleMode,
  type TimeWindow,
} from './alertsState.ts'
import { formatValueChips } from './formatValues.ts'

const POLL_MS = 3000

export function LiveAlertsFeed(props: {
  userId: string
  rules: Rule[]
}) {
  const [alerts, setAlerts] = useState<Alert[]>([])
  const [paused, setPaused] = useState(false)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [timeWindow, setTimeWindow] = useState<TimeWindow>('all')
  const alertsRef = useRef(alerts)
  useEffect(() => {
    alertsRef.current = alerts
  }, [alerts])
  const [symbolFilter, setSymbolFilter] = useState('')
  const [ruleFilter, setRuleFilter] = useState('')

  const ruleById = useMemo(() => {
    const m = new Map<string, Rule>()
    for (const r of props.rules) {
      m.set(r.rule_id, r)
    }
    return m
  }, [props.rules])

  const ruleModeById = useMemo(() => {
    const m = new Map<string, RuleMode>()
    for (const r of props.rules) {
      m.set(r.rule_id, computeRuleMode(r.condition))
    }
    return m
  }, [props.rules])

  const fetchAlerts = useCallback(
    async (incremental: boolean) => {
      setError(null)
      try {
        const client = createApiClient()
        const since = alertsSinceForQuery(
          incremental,
          alertsRef.current,
        )
        const res = await client.listAlerts(props.userId, since)
        setAlerts((prev) =>
          incremental
            ? mergeAlerts(prev, res.alerts)
            : mergeAlerts([], res.alerts),
        )
      } catch (e) {
        if (e instanceof ApiError) {
          setError(e.body.error)
        } else if (e instanceof Error) {
          setError(e.message)
        } else {
          setError('Failed to load alerts')
        }
      } finally {
        setLoading(false)
      }
    },
    [props.userId],
  )

  useEffect(() => {
    // Initial load when feed mounts (e.g. user switch via `key`).
    // eslint-disable-next-line react-hooks/set-state-in-effect -- async fetch updates alert state
    void fetchAlerts(false)
  }, [fetchAlerts])

  useEffect(() => {
    if (paused) return
    const id = globalThis.setInterval(() => {
      void fetchAlerts(true)
    }, POLL_MS)
    return () => globalThis.clearInterval(id)
  }, [paused, fetchAlerts])

  const displayed = useMemo(() => {
    let list = filterAlertsByTimeWindow(alerts, timeWindow)
    const sym = symbolFilter.trim().toUpperCase()
    if (sym) {
      list = list.filter((a) => a.symbol.toUpperCase().includes(sym))
    }
    const rid = ruleFilter.trim()
    if (rid) {
      list = list.filter(
        (a) =>
          a.rule_id.includes(rid) ||
          (ruleById.get(a.rule_id)?.name ?? '')
            .toLowerCase()
            .includes(rid.toLowerCase()),
      )
    }
    return list
  }, [alerts, timeWindow, symbolFilter, ruleFilter, ruleById])

  const symbols = useMemo(() => {
    const s = new Set<string>()
    for (const a of alerts) s.add(a.symbol)
    return [...s].sort()
  }, [alerts])

  return (
    <section className="flex min-w-0 flex-col gap-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 className="text-lg font-semibold text-zinc-100">Live alerts</h2>
        <span className="text-xs text-zinc-500">
          {paused ? 'Paused' : `Polling every ${POLL_MS / 1000}s`}
        </span>
      </div>

      <div className="flex flex-wrap gap-2">
        <button
          type="button"
          onClick={() => setPaused((p) => !p)}
          className="inline-flex items-center gap-1.5 rounded-md border border-zinc-700 px-3 py-1.5 text-xs text-zinc-300 hover:bg-zinc-900"
        >
          {paused ? (
            <Play className="h-3.5 w-3.5" />
          ) : (
            <Pause className="h-3.5 w-3.5" />
          )}
          {paused ? 'Resume' : 'Pause'}
        </button>
        <button
          type="button"
          onClick={() => void fetchAlerts(true)}
          className="inline-flex items-center gap-1.5 rounded-md border border-zinc-700 px-3 py-1.5 text-xs text-zinc-300 hover:bg-zinc-900"
        >
          <RefreshCw className="h-3.5 w-3.5" />
          Refresh
        </button>
        <select
          className="rounded-md border border-zinc-700 bg-zinc-900 px-2 py-1.5 text-xs text-zinc-200"
          value={timeWindow}
          onChange={(e) => setTimeWindow(e.target.value as TimeWindow)}
          aria-label="Time window"
        >
          <option value="1h">Last 1h</option>
          <option value="24h">Last 24h</option>
          <option value="all">All</option>
        </select>
      </div>

      <div className="grid gap-2 sm:grid-cols-2">
        <label className="flex flex-col gap-1 text-xs text-zinc-500">
          Filter symbol
          <input
            list="alert-symbols"
            className="rounded-md border border-zinc-700 bg-zinc-950 px-2 py-1.5 text-sm text-zinc-100"
            value={symbolFilter}
            onChange={(e) => setSymbolFilter(e.target.value)}
            placeholder="EUR/USD"
          />
          <datalist id="alert-symbols">
            {symbols.map((s) => (
              <option key={s} value={s} />
            ))}
          </datalist>
        </label>
        <label className="flex flex-col gap-1 text-xs text-zinc-500">
          Filter rule
          <input
            className="rounded-md border border-zinc-700 bg-zinc-950 px-2 py-1.5 text-sm text-zinc-100"
            value={ruleFilter}
            onChange={(e) => setRuleFilter(e.target.value)}
            placeholder="name or rule_id"
          />
        </label>
      </div>

      {error && (
        <p className="rounded-md border border-red-900/60 bg-red-950/40 px-3 py-2 text-sm text-red-300" role="alert">
          {error}
        </p>
      )}

      {loading && alerts.length === 0 && (
        <p className="flex items-center gap-2 text-sm text-zinc-400">
          <Loader2 className="h-4 w-4 animate-spin" />
          Loading alerts…
        </p>
      )}

      {!loading && !error && displayed.length === 0 && (
        <p className="text-sm text-zinc-500">
          {alerts.length > 0
            ? 'No alerts match your filters.'
            : 'No alerts yet.'}
        </p>
      )}

      <ul className="flex max-h-[min(70vh,640px)] flex-col gap-2 overflow-y-auto overflow-x-hidden">
        {displayed.map((a) => (
          <AlertRow
            key={a.alert_id}
            alert={a}
            ruleName={ruleById.get(a.rule_id)?.name}
            showLatency={showDetectionLatencyForRuleMode(
              ruleModeById.get(a.rule_id),
            )}
          />
        ))}
      </ul>
    </section>
  )
}

function AlertRow(props: {
  alert: Alert
  ruleName?: string
  showLatency: boolean
}) {
  const latency =
    props.showLatency
      ? detectionLatencyMs(props.alert.triggered_at, props.alert.detected_at)
      : null
  const chips = formatValueChips(props.alert.values)

  return (
    <li className="rounded-lg border border-zinc-800 bg-zinc-950/50 p-3">
      <div className="flex flex-wrap items-center gap-2">
        <span className="font-medium text-zinc-100">{props.alert.symbol}</span>
        <span className="text-xs text-zinc-500">
          {props.ruleName ?? props.alert.rule_id}
        </span>
        {latency !== null && (
          <span className="rounded-full bg-amber-950 px-2 py-0.5 text-xs font-medium text-amber-300 ring-1 ring-amber-900/80">
            +{formatLatencyBadge(latency)}
          </span>
        )}
      </div>
      <dl className="mt-2 grid gap-1 text-xs text-zinc-400 sm:grid-cols-2">
        <div>
          <dt className="inline text-zinc-600">Triggered </dt>
          <dd className="inline text-zinc-300">
            {formatRfc3339UtcTimestamp(props.alert.triggered_at)}
          </dd>
        </div>
        <div>
          <dt className="inline text-zinc-600">Detected </dt>
          <dd className="inline text-zinc-300">
            {formatRfc3339UtcTimestamp(props.alert.detected_at)}
          </dd>
        </div>
      </dl>
      {chips.length > 0 && (
        <div className="mt-2 flex flex-wrap gap-1">
          {chips.map((c) => (
            <span
              key={c.key}
              className="rounded bg-zinc-900 px-1.5 py-0.5 font-mono text-xs text-zinc-300"
            >
              {c.key}={c.text}
            </span>
          ))}
        </div>
      )}
    </li>
  )
}