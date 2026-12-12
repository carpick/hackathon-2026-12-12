import { Loader2, Sparkles } from 'lucide-react'
import {
  forwardRef,
  useCallback,
  useEffect,
  useImperativeHandle,
  useState,
} from 'react'
import { ApiError } from '../../api/errors.ts'
import { createApiClient } from '../../api/client.ts'
import type { Rule } from '../../api/types.ts'
import { RuleCard } from './RuleCard.tsx'

export type ActiveRulesHandle = {
  refresh: () => Promise<void>
}

export const ActiveRulesPanel = forwardRef<
  ActiveRulesHandle,
  {
    userId: string
    onOpenBuilder: () => void
    onBacktest: (rule: Rule) => void
    onRulesChange?: (rules: Rule[]) => void
    onRuleDeleted?: (ruleId: string) => void
  }
>(function ActiveRulesPanel(props, ref) {
  const { userId, onOpenBuilder, onBacktest, onRulesChange, onRuleDeleted } =
    props
  const [rules, setRules] = useState<Rule[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [deletingId, setDeletingId] = useState<string | null>(null)

  const load = useCallback(async () => {
    setError(null)
    try {
      const client = createApiClient()
      const res = await client.listRules(userId)
      setRules(res.rules)
      onRulesChange?.(res.rules)
    } catch (e) {
      if (e instanceof ApiError) {
        setError(e.body.error)
      } else if (e instanceof Error) {
        setError(e.message)
      } else {
        setError('Failed to load rules')
      }
    } finally {
      setLoading(false)
    }
  }, [userId, onRulesChange])

  useImperativeHandle(ref, () => ({
    refresh: async () => {
      setLoading(true)
      await load()
    },
  }))

  useEffect(() => {
    setLoading(true)
    void load()
  }, [load])

  const onDelete = async (rule: Rule) => {
    const ok = window.confirm(
      `Delete rule "${rule.name}" (${rule.rule_id})? This cannot be undone.`,
    )
    if (!ok) return

    const prev = rules
    setDeletingId(rule.rule_id)
    const next = prev.filter((x) => x.rule_id !== rule.rule_id)
    setRules(next)
    onRulesChange?.(next)
    try {
      const client = createApiClient()
      await client.deleteRule(userId, rule.rule_id)
      onRuleDeleted?.(rule.rule_id)
    } catch (e) {
      setRules(prev)
      const msg =
        e instanceof ApiError
          ? e.body.error
          : e instanceof Error
            ? e.message
            : 'Delete failed'
      window.alert(msg)
    } finally {
      setDeletingId(null)
    }
  }

  return (
    <section className="flex min-w-0 flex-col gap-4">
      <div className="flex items-center justify-between gap-2">
        <h2 className="text-lg font-semibold text-zinc-100">Active rules</h2>
        {!loading && (
          <span className="text-xs text-zinc-500">{rules.length} total</span>
        )}
      </div>

      {error && (
        <p className="rounded-md border border-red-900/60 bg-red-950/40 px-3 py-2 text-sm text-red-300" role="alert">
          {error}
        </p>
      )}

      {loading && (
        <p className="flex items-center gap-2 text-sm text-zinc-400">
          <Loader2 className="h-4 w-4 animate-spin" />
          Loading rules…
        </p>
      )}

      {!loading && rules.length === 0 && (
        <div className="rounded-xl border border-dashed border-zinc-800 bg-zinc-900/30 p-6 text-center">
          <p className="text-sm text-zinc-400">No rules yet for this user.</p>
          <button
            type="button"
            onClick={onOpenBuilder}
            className="mt-4 inline-flex items-center gap-2 rounded-lg bg-emerald-600 px-4 py-2 text-sm font-semibold text-zinc-950 hover:bg-emerald-500"
          >
            <Sparkles className="h-4 w-4" />
            Pick a preset in Rule Builder
          </button>
        </div>
      )}

      <ul className="flex flex-col gap-3">
        {rules.map((rule) => (
          <li key={rule.rule_id}>
            <RuleCard
              rule={rule}
              onBacktest={onBacktest}
              onDelete={(r) => void onDelete(r)}
              deleting={deletingId === rule.rule_id}
            />
          </li>
        ))}
      </ul>
    </section>
  )
})