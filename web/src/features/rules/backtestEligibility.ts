import type { Condition } from '../../api/types.ts'
import {
  computeRuleMode,
  hasIntradayIndicator,
} from '../../domain/rules.ts'

export const BACKTEST_INTRADAY_REASON =
  'Backtest unavailable for intraday indicator rules; daily and price-only stream rules supported'

/** Whether the UI should offer a backtest action for this rule's condition. */
export function canRunBacktest(condition: Condition): boolean {
  if (computeRuleMode(condition) === 'daily') {
    return true
  }
  return !hasIntradayIndicator(condition)
}