import { Loader2, Send, Sparkles } from 'lucide-react'
import { useCallback, useMemo, useState } from 'react'
import { ApiError } from '../../api/errors.ts'
import { createApiClient } from '../../api/client.ts'
import type { Condition, CreateRuleRequest } from '../../api/types.ts'
import {
  computeRuleMode,
  findInvalidIndicator,
  hasMixedIntervals,
} from '../../domain/rules.ts'
import { ensureRootGroup } from './ast.ts'
import { ConditionTree } from './ConditionTree.tsx'
import { JsonPanel } from './JsonPanel.tsx'
import { listPresets, applyPreset } from './presets.ts'
import { SymbolInput } from './SymbolInput.tsx'

type SubmitState =
  | { kind: 'idle' }
  | { kind: 'loading' }
  | { kind: 'success'; ruleId: string }
  | { kind: 'error'; message: string }

export function RuleBuilder(props: {
  userId: string
  onRuleCreated?: (ruleId: string, ownerId: string) => void
}) {
  const [name, setName] = useState('')
  const [symbols, setSymbols] = useState<string[]>(['EUR/USD'])
  const [condition, setCondition] = useState<Condition>(() =>
    ensureRootGroup({
      left: { price: {} },
      op: 'gt',
      right: { value: 0 },
    }),
  )
  const [submit, setSubmit] = useState<SubmitState>({ kind: 'idle' })
  const [visualRevision, setVisualRevision] = useState(0)

  const onConditionFromVisual = useCallback((next: Condition) => {
    setCondition(next)
    setVisualRevision((v) => v + 1)
  }, [])

  const mode = useMemo(() => computeRuleMode(condition), [condition])
  const mixed = useMemo(() => hasMixedIntervals(condition), [condition])

  const createDisabledReason =
    submit.kind === 'loading'
      ? 'Creating rule…'
      : mixed
        ? 'Cannot create: a rule cannot combine 1day indicators with intraday (1min, 5min, 1h) in one condition tree.'
        : undefined

  const applyPresetById = useCallback((id: string) => {
    const preset = applyPreset(id)
    if (!preset) return
    setName(preset.name)
    setSymbols(preset.symbols)
    setCondition(ensureRootGroup(preset.condition))
    setVisualRevision((v) => v + 1)
    setSubmit({ kind: 'idle' })
  }, [])

  const onSubmit = async () => {
    if (mixed) {
      setSubmit({
        kind: 'error',
        message:
          'Cannot mix 1day and intraday intervals in the same rule.',
      })
      return
    }
    if (!name.trim()) {
      setSubmit({ kind: 'error', message: 'Rule name is required.' })
      return
    }
    if (symbols.length === 0) {
      setSubmit({ kind: 'error', message: 'Add at least one symbol.' })
      return
    }
    const indicatorErr = findInvalidIndicator(condition)
    if (indicatorErr) {
      setSubmit({ kind: 'error', message: indicatorErr })
      return
    }

    const body: CreateRuleRequest = {
      name: name.trim(),
      symbols,
      condition,
    }
    setSubmit({ kind: 'loading' })
    try {
      const client = createApiClient()
      const ownerId = props.userId
      const res = await client.createRule(ownerId, body)
      setSubmit({ kind: 'success', ruleId: res.rule_id })
      props.onRuleCreated?.(res.rule_id, ownerId)
    } catch (e) {
      if (e instanceof ApiError) {
        setSubmit({ kind: 'error', message: e.body.error })
      } else if (e instanceof Error) {
        setSubmit({ kind: 'error', message: e.message })
      } else {
        setSubmit({ kind: 'error', message: 'Request failed' })
      }
    }
  }

  return (
    <div className="flex flex-col gap-6">
      <section className="rounded-xl border border-zinc-800 bg-zinc-900/40 p-5">
        <div className="mb-4 flex flex-wrap items-center justify-between gap-3">
          <h2 className="text-lg font-semibold text-zinc-100">Trader presets</h2>
          <span
            className={`rounded-full px-3 py-1 text-xs font-semibold uppercase tracking-wide ${
              mode === 'news'
                ? 'bg-rose-950 text-rose-300 ring-1 ring-rose-800'
                : mode === 'stream'
                  ? 'bg-sky-950 text-sky-300 ring-1 ring-sky-800'
                  : 'bg-violet-950 text-violet-300 ring-1 ring-violet-800'
            }`}
          >
            {mode === 'news' ? 'News' : mode === 'stream' ? 'Stream' : 'Daily'}{' '}
            mode
          </span>
        </div>
        {mixed && (
          <p className="mb-3 rounded-md border border-red-900/60 bg-red-950/40 px-3 py-2 text-sm text-red-300" role="alert">
            Mixed intervals detected: a rule cannot combine{' '}
            <code className="text-red-200">1day</code> indicators with
            intraday (<code className="text-red-200">1min</code>,{' '}
            <code className="text-red-200">5min</code>,{' '}
            <code className="text-red-200">1h</code>) in one condition tree.
          </p>
        )}
        <div className="grid gap-2 sm:grid-cols-2">
          {listPresets().map((p) => (
            <button
              key={p.id}
              type="button"
              onClick={() => applyPresetById(p.id)}
              className="flex flex-col items-start rounded-lg border border-zinc-800 bg-zinc-950/60 px-3 py-3 text-left transition-colors hover:border-emerald-800/60 hover:bg-zinc-900"
            >
              <span className="flex items-center gap-2 text-sm font-medium text-zinc-100">
                <Sparkles className="h-4 w-4 text-emerald-400" />
                {p.label}
              </span>
              <span className="mt-1 text-xs leading-relaxed text-zinc-500">
                {p.description}
              </span>
            </button>
          ))}
        </div>
      </section>

      <section className="rounded-xl border border-zinc-800 bg-zinc-900/40 p-5">
        <label className="flex flex-col gap-1 text-sm text-zinc-300">
          Rule name
          <input
            className="rounded-md border border-zinc-700 bg-zinc-950 px-3 py-2 text-zinc-100"
            value={name}
            onChange={(e) => setName(e.target.value)}
            placeholder="My alert rule"
          />
        </label>
        <div className="mt-4 flex flex-col gap-1 text-sm text-zinc-300">
          <span>Symbols</span>
          <SymbolInput symbols={symbols} onChange={setSymbols} />
        </div>
      </section>

      <section className="rounded-xl border border-zinc-800 bg-zinc-900/40 p-5">
        <h3 className="mb-4 text-sm font-semibold text-zinc-200">
          Condition tree
        </h3>
        <ConditionTree root={condition} onChange={onConditionFromVisual} />
        <div className="mt-4">
          <JsonPanel
            condition={condition}
            visualRevision={visualRevision}
            onApply={(c) => setCondition(ensureRootGroup(c))}
          />
        </div>
      </section>

      <section className="flex flex-col gap-3">
        <button
          type="button"
          disabled={submit.kind === 'loading' || mixed}
          title={createDisabledReason}
          onClick={() => void onSubmit()}
          className="inline-flex items-center justify-center gap-2 rounded-lg bg-emerald-600 px-4 py-3 text-sm font-semibold text-zinc-950 hover:bg-emerald-500 disabled:cursor-not-allowed disabled:opacity-50"
        >
          {submit.kind === 'loading' ? (
            <Loader2 className="h-4 w-4 animate-spin" />
          ) : (
            <Send className="h-4 w-4" />
          )}
          Create rule
        </button>
        {submit.kind === 'success' && (
          <p className="text-sm text-emerald-400" role="status">
            Created rule{' '}
            <code className="rounded bg-zinc-900 px-1 font-mono text-emerald-200">
              {submit.ruleId}
            </code>
            . Opening Dashboard…
          </p>
        )}
        {submit.kind === 'error' && (
          <p className="text-sm text-red-400" role="alert">
            {submit.message}
          </p>
        )}
      </section>
    </div>
  )
}
