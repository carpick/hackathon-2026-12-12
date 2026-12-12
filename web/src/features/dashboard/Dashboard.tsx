import { X } from 'lucide-react'
import { useCallback, useEffect, useRef, useState } from 'react'
import type { Rule } from '../../api/types.ts'
import { BacktestDrawer } from '../backtest/BacktestDrawer.tsx'
import { LiveAlertsFeed } from '../alerts/LiveAlertsFeed.tsx'
import {
  ActiveRulesPanel,
  type ActiveRulesHandle,
} from '../rules/ActiveRulesPanel.tsx'

export function Dashboard(props: {
  userId: string
  onOpenBuilder: () => void
  rulesRefreshToken: number
  createdRuleId?: string | null
  onDismissCreatedRule?: () => void
}) {
  const rulesRef = useRef<ActiveRulesHandle>(null)
  const seenRefreshTokenRef = useRef<number | null>(null)
  const [rules, setRules] = useState<Rule[]>([])
  const [backtestRule, setBacktestRule] = useState<Rule | null>(null)

  const onRulesLoaded = useCallback((next: Rule[]) => {
    setRules(next)
  }, [])

  useEffect(() => {
    if (props.rulesRefreshToken === 0) return
    if (seenRefreshTokenRef.current === null) {
      seenRefreshTokenRef.current = props.rulesRefreshToken
      return
    }
    if (seenRefreshTokenRef.current === props.rulesRefreshToken) {
      return
    }
    seenRefreshTokenRef.current = props.rulesRefreshToken
    void rulesRef.current?.refresh()
  }, [props.rulesRefreshToken])

  return (
    <>
      {props.createdRuleId && (
        <p
          className="mb-6 flex flex-wrap items-center justify-between gap-2 rounded-lg border border-emerald-800/60 bg-emerald-950/40 px-4 py-3 text-sm text-emerald-200"
          role="status"
        >
          <span>
            Rule created:{' '}
            <code className="rounded bg-zinc-900 px-1 font-mono text-emerald-100">
              {props.createdRuleId}
            </code>
            . It appears in Active rules below.
          </span>
          {props.onDismissCreatedRule && (
            <button
              type="button"
              onClick={props.onDismissCreatedRule}
              className="inline-flex items-center gap-1 rounded-md border border-emerald-800/50 px-2 py-1 text-xs text-emerald-300 hover:bg-emerald-900/40"
              aria-label="Dismiss"
            >
              <X className="h-3.5 w-3.5" />
              Dismiss
            </button>
          )}
        </p>
      )}
      <div className="grid min-w-0 gap-8 lg:grid-cols-2 lg:items-start">
        <ActiveRulesPanel
          ref={rulesRef}
          userId={props.userId}
          onOpenBuilder={props.onOpenBuilder}
          onBacktest={setBacktestRule}
          onRulesChange={onRulesLoaded}
          onRuleDeleted={(ruleId) => {
            if (backtestRule?.rule_id === ruleId) {
              setBacktestRule(null)
            }
          }}
        />
        <LiveAlertsFeed key={props.userId} userId={props.userId} rules={rules} />
      </div>
      <BacktestDrawer
        key={backtestRule?.rule_id ?? 'closed'}
        open={backtestRule !== null}
        rule={backtestRule}
        userId={props.userId}
        onClose={() => setBacktestRule(null)}
      />
    </>
  )
}