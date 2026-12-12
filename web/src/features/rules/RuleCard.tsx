import { ChevronDown, LineChart, Trash2 } from 'lucide-react'
import { useState } from 'react'
import type { Rule } from '../../api/types.ts'
import { computeRuleMode, strictConditionJson } from '../../domain/rules.ts'
import {
  backtestDisabledReason,
  canRunBacktest,
} from './backtestEligibility.ts'
import { summarizeCondition } from './conditionSummary.ts'

export function RuleCard(props: {
  rule: Rule
  onBacktest: (rule: Rule) => void
  onDelete: (rule: Rule) => void
  deleting: boolean
}) {
  const [jsonOpen, setJsonOpen] = useState(false)
  const mode = computeRuleMode(props.rule.condition)
  const summary = summarizeCondition(props.rule.condition)
  const backtestOk = canRunBacktest(props.rule.condition)
  const backtestReason = backtestDisabledReason(props.rule.condition)

  const modeBadge =
    mode === 'news'
      ? 'bg-rose-950 text-rose-300 ring-1 ring-rose-800'
      : mode === 'stream'
        ? 'bg-sky-950 text-sky-300 ring-1 ring-sky-800'
        : 'bg-violet-950 text-violet-300 ring-1 ring-violet-800'
  const modeLabel =
    mode === 'news' ? 'News' : mode === 'stream' ? 'Stream' : 'Daily'

  return (
    <article className="rounded-lg border border-zinc-800 bg-zinc-950/60 p-4">
      <div className="flex flex-wrap items-start justify-between gap-2">
        <div className="min-w-0 flex-1">
          <h3 className="truncate text-sm font-semibold text-zinc-100">
            {props.rule.name}
          </h3>
          <p className="mt-0.5 font-mono text-xs text-zinc-600">
            {props.rule.rule_id}
          </p>
        </div>
        <span
          className={`shrink-0 rounded-full px-2.5 py-0.5 text-xs font-semibold uppercase tracking-wide ${modeBadge}`}
        >
          {modeLabel}
        </span>
      </div>

      <div className="mt-3 flex flex-wrap gap-1.5">
        {props.rule.symbols.map((s) => (
          <span
            key={s}
            className="rounded-md bg-zinc-900 px-2 py-0.5 text-xs text-zinc-300"
          >
            {s}
          </span>
        ))}
      </div>

      <p className="mt-3 text-sm leading-snug text-zinc-300">{summary}</p>

      <div className="mt-4 flex flex-wrap items-center gap-2">
        {backtestOk ? (
          <button
            type="button"
            onClick={() => props.onBacktest(props.rule)}
            className="inline-flex items-center gap-1.5 rounded-md border border-zinc-700 bg-zinc-900 px-3 py-1.5 text-xs font-medium text-zinc-200 hover:border-emerald-800 hover:text-emerald-300"
          >
            <LineChart className="h-3.5 w-3.5" />
            Backtest (30d)
          </button>
        ) : (
          <span className="max-w-full text-xs leading-relaxed text-zinc-500">
            {backtestReason}
          </span>
        )}
        <button
          type="button"
          disabled={props.deleting}
          onClick={() => props.onDelete(props.rule)}
          className="inline-flex items-center gap-1.5 rounded-md border border-red-900/50 bg-red-950/30 px-3 py-1.5 text-xs font-medium text-red-300 hover:bg-red-950/50 disabled:opacity-50"
        >
          <Trash2 className="h-3.5 w-3.5" />
          Delete
        </button>
      </div>

      <button
        type="button"
        onClick={() => setJsonOpen((v) => !v)}
        className="mt-3 flex w-full items-center gap-1 text-xs text-zinc-500 hover:text-zinc-300"
        aria-expanded={jsonOpen}
      >
        <ChevronDown
          className={`h-3.5 w-3.5 transition-transform ${jsonOpen ? 'rotate-180' : ''}`}
        />
        Raw JSON
      </button>
      {jsonOpen && (
        <pre className="mt-2 max-h-48 overflow-auto rounded-md border border-zinc-800 bg-zinc-900 p-2 text-xs text-zinc-400">
          {JSON.stringify(
            {
              name: props.rule.name,
              symbols: props.rule.symbols,
              condition: strictConditionJson(props.rule.condition),
            },
            null,
            2,
          )}
        </pre>
      )}
    </article>
  )
}