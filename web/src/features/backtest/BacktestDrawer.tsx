import { Loader2, X } from 'lucide-react'
import { useCallback, useState } from 'react'
import { ApiError } from '../../api/errors.ts'
import { createApiClient } from '../../api/client.ts'
import type { BacktestAlert, Rule } from '../../api/types.ts'
import { formatCalendarDate } from '../../api/dates.ts'
import { formatValueChips } from '../alerts/formatValues.ts'

export type BacktestDays = 7 | 14 | 30

type BacktestState =
  | { kind: 'idle' }
  | { kind: 'loading' }
  | {
      kind: 'done'
      alerts: BacktestAlert[]
      days: BacktestDays
    }
  | { kind: 'error'; status: number; error: string }

export function BacktestDrawer(props: {
  open: boolean
  rule: Rule | null
  userId: string
  onClose: () => void
}) {
  const [days, setDays] = useState<BacktestDays>(30)
  const [state, setState] = useState<BacktestState>({ kind: 'idle' })

  const run = useCallback(async () => {
    if (!props.rule) {
      return
    }
    setState({ kind: 'loading' })
    try {
      const client = createApiClient()
      const res = await client.runBacktest(
        props.userId,
        props.rule.rule_id,
        days,
      )
      setState({ kind: 'done', alerts: res.alerts, days })
    } catch (e) {
      if (e instanceof ApiError) {
        setState({
          kind: 'error',
          status: e.status,
          error: e.body.error,
        })
      } else if (e instanceof Error) {
        setState({ kind: 'error', status: 500, error: e.message })
      } else {
        setState({ kind: 'error', status: 500, error: 'request failed' })
      }
    }
  }, [days, props.rule, props.userId])

  if (!props.open || !props.rule) {
    return null
  }

  const loading = state.kind === 'loading'
  const count =
    state.kind === 'done' ? state.alerts.length : undefined

  return (
    <div
      className="fixed inset-0 z-50 flex justify-end bg-black/60 p-0 sm:p-4"
      role="presentation"
      onClick={(e) => {
        if (e.target === e.currentTarget) props.onClose()
      }}
    >
      <div
        className="flex h-full w-full max-w-lg flex-col border-zinc-800 bg-zinc-950 shadow-xl sm:rounded-xl sm:border"
        role="dialog"
        aria-labelledby="backtest-title"
        aria-modal="true"
      >
        <header className="flex items-start justify-between gap-3 border-b border-zinc-800 px-4 py-3">
          <div className="min-w-0">
            <h2
              id="backtest-title"
              className="truncate text-lg font-semibold text-zinc-100"
            >
              Backtest preview
            </h2>
            <p className="truncate text-xs text-zinc-500">{props.rule.name}</p>
            <p className="mt-1 font-mono text-xs text-zinc-600">
              {props.rule.rule_id}
            </p>
          </div>
          <button
            type="button"
            onClick={props.onClose}
            className="rounded-md p-2 text-zinc-400 hover:bg-zinc-900 hover:text-zinc-100"
            aria-label="Close backtest"
          >
            <X className="h-5 w-5" />
          </button>
        </header>

        <div className="flex flex-wrap items-center gap-3 border-b border-zinc-800 px-4 py-3">
          <label className="flex items-center gap-2 text-sm text-zinc-400">
            <span>Days</span>
            <select
              className="rounded-md border border-zinc-700 bg-zinc-900 px-2 py-1 text-sm text-zinc-100"
              value={days}
              disabled={loading}
              onChange={(e) =>
                setDays(Number(e.target.value) as BacktestDays)
              }
            >
              <option value={7}>7</option>
              <option value={14}>14</option>
              <option value={30}>30</option>
            </select>
          </label>
          <button
            type="button"
            disabled={loading}
            onClick={() => {
              if (!loading) void run()
            }}
            className="inline-flex items-center gap-2 rounded-lg bg-emerald-600 px-3 py-2 text-sm font-semibold text-zinc-950 hover:bg-emerald-500 disabled:opacity-50"
          >
            {loading && <Loader2 className="h-4 w-4 animate-spin" />}
            Run backtest
          </button>
        </div>

        <div className="min-h-0 flex-1 overflow-y-auto overflow-x-hidden px-4 py-4">
          {state.kind === 'error' && (
            <pre
              className="mb-4 whitespace-pre-wrap break-words rounded-md border border-red-900/60 bg-red-950/40 px-3 py-2 font-mono text-xs text-red-200"
              role="alert"
            >
              {JSON.stringify({ error: state.error })}
            </pre>
          )}

          {state.kind === 'done' && count === 0 && (
            <>
              <p className="text-sm text-zinc-400">
                0 triggers in last {state.days} trading days
              </p>
              <BacktestDataHint className="mt-3" />
            </>
          )}

          {state.kind === 'done' && count !== undefined && count > 0 && (
            <>
              <p className="mb-2 text-sm text-zinc-300">
                <span className="font-semibold text-zinc-100">{count}</span>{' '}
                trigger{count === 1 ? '' : 's'} in last {state.days} trading
                days
              </p>
              <BacktestDataHint className="mb-3" />
              <div className="overflow-x-auto">
                <table className="w-full min-w-[280px] text-left text-sm">
                  <thead>
                    <tr className="border-b border-zinc-800 text-xs text-zinc-500">
                      <th className="py-2 pr-2 font-medium">Symbol</th>
                      <th className="py-2 pr-2 font-medium">Triggered</th>
                      <th className="py-2 font-medium">Values</th>
                    </tr>
                  </thead>
                  <tbody>
                    {state.alerts.map((row, i) => (
                      <tr
                        key={`${row.symbol}-${row.triggered_at}-${i}`}
                        className="border-b border-zinc-900/80"
                      >
                        <td className="py-2 pr-2 text-zinc-200">
                          {row.symbol}
                        </td>
                        <td className="py-2 pr-2 whitespace-nowrap text-zinc-300">
                          {formatCalendarDate(row.triggered_at)}
                        </td>
                        <td className="py-2">
                          <ValueChips values={row.values} />
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </>
          )}

          {state.kind === 'idle' && (
            <>
              <p className="text-sm text-zinc-500">
                Choose a window and click Run backtest. Results are not fetched
                automatically.
              </p>
              <BacktestDataHint className="mt-3" />
            </>
          )}

          {loading && (
            <p className="mt-2 flex items-center gap-2 text-sm text-zinc-400">
              <Loader2 className="h-4 w-4 animate-spin" />
              Running backtest…
            </p>
          )}
        </div>
      </div>
    </div>
  )
}

function BacktestDataHint(props: { className?: string }) {
  return (
    <p
      className={`text-xs leading-relaxed text-zinc-500 ${props.className ?? ''}`}
    >
      Backtests replay historical <strong className="font-medium text-zinc-400">daily OHLCV</strong>{' '}
      candles (end-of-day bars), not live stream ticks. Stream and price rules
      are evaluated on daily data here, so zero triggers can be normal for tight
      conditions.
    </p>
  )
}

function ValueChips(props: {
  values: BacktestAlert['values']
}) {
  const chips = formatValueChips(props.values)
  if (chips.length === 0) {
    return <span className="text-zinc-600">—</span>
  }
  return (
    <div className="flex flex-wrap gap-1">
      {chips.map((c) => (
        <span
          key={c.key}
          className="rounded bg-zinc-900 px-1.5 py-0.5 font-mono text-xs text-zinc-300"
        >
          {c.key}={c.text}
        </span>
      ))}
    </div>
  )
}