import { Loader2, Sparkles } from 'lucide-react'
import {
  forwardRef,
  useCallback,
  useEffect,
  useImperativeHandle,
  useRef,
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
  const [deletingIds, setDeletingIds] = useState<ReadonlySet<string>>(
    () => new Set(),
  )
  const loadRequestRef = useRef(0)

  const load = useCallback(async () => {
    const requestId = ++loadRequestRef.current
    setError(null)
    try {
      const client = createApiClient()
      const res = await client.listRules(userId)
      if (requestId !== loadRequestRef.current) {
        return
      }
      setRules(res.rules)
    } catch (e) {
      if (requestId !== loadRequestRef.current) {
        return
      }
      if (e instanceof ApiError) {
        setError(e.body.error)
      } else if (e instanceof Error) {
        setError(e.message)
      } else {
        setError('Failed to load rules')
      }
    } finally {
      if (requestId === loadRequestRef.current) {
        setLoading(false)
      }
    }
  }, [userId])

  useImperativeHandle(ref, () => ({
    refresh: async () => {
      setLoading(true)
      await load()
    },
  }))

  useEffect(() => {
    setLoading(true)
    void load()
    return () => {
      loadRequestRef.current += 1
    }
  }, [load])

  useEffect(() => {
    if (!loading) {
      onRulesChange?.(rules)
    }
  }, [rules, loading, onRulesChange])

  const onDelete = async (rule: Rule) => {
    const ok = window.confirm(
      `Delete rule "${rule.name}" (${rule.rule_id})? This cannot be undone.`,
    )
    if (!ok) return

    setDeletingIds((prev) => new Set(prev).add(rule.rule_id))
    setRules((prev) => prev.filter((x) => x.rule_id !== rule.rule_id))
    try {
      const client = createApiClient()
      await client.deleteRule(userId, rule.rule_id)
      onRuleDeleted?.(rule.rule_id)
    } catch (e) {
      setRules((prev) => {
        if (prev.some((x) => x.rule_id === rule.rule_id)) {
          return prev
        }
        return [...prev, rule]
      })
      const msg =
        e instanceof ApiError
          ? e.body.error
          : e instanceof Error
            ? e.message
            : 'Delete failed'
      window.alert(msg)
    } finally {
      setDeletingIds((prev) => {
        const next = new Set(prev)
        next.delete(rule.rule_id)
        return next
      })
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
              deleting={deletingIds.has(rule.rule_id)}
            />
          </li>
        ))}
      </ul>
    </section>
  )
})