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
}) {
  const rulesRef = useRef<ActiveRulesHandle>(null)
  const [rules, setRules] = useState<Rule[]>([])
  const [backtestRule, setBacktestRule] = useState<Rule | null>(null)

  const onRulesLoaded = useCallback((next: Rule[]) => {
    setRules(next)
  }, [])

  useEffect(() => {
    if (props.rulesRefreshToken === 0) return
    void rulesRef.current?.refresh()
  }, [props.rulesRefreshToken])

  return (
    <>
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