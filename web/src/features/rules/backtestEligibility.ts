import type { Condition } from '../../api/types.ts'
import {
  computeRuleMode,
  hasIntradayIndicator,
} from '../../domain/rules.ts'

export const BACKTEST_INTRADAY_REASON =
  'Backtest unavailable for intraday indicator rules; daily and price-only stream rules supported'

export const BACKTEST_NEWS_REASON = 'news rules cannot be backtested'

/** Whether the UI should offer a backtest action for this rule's condition. */
export function canRunBacktest(condition: Condition): boolean {
  return backtestDisabledReason(condition) === null
}

/** Human-readable reason when backtest is disabled, or null if allowed. */
export function backtestDisabledReason(condition: Condition): string | null {
  if (computeRuleMode(condition) === 'news') {
    return BACKTEST_NEWS_REASON
  }
  if (computeRuleMode(condition) === 'daily') {
    return null
  }
  if (hasIntradayIndicator(condition)) {
    return BACKTEST_INTRADAY_REASON
  }
  return null
}