import { describe, expect, it } from 'vitest'
import {
  BACKTEST_NEWS_REASON,
  canRunBacktest,
  backtestDisabledReason,
} from './backtestEligibility.ts'

describe('canRunBacktest', () => {
  it('allows daily and price-only stream rules', () => {
    expect(
      canRunBacktest({
        left: { indicator: { name: 'rsi', interval: '1day', time_period: 14 } },
        op: 'lt',
        right: { value: 30 },
      }),
    ).toBe(true)

    expect(
      canRunBacktest({
        left: { price: {} },
        op: 'gt',
        right: { value: 1.1 },
      }),
    ).toBe(true)
  })

  it('blocks stream rules with intraday indicators', () => {
    expect(
      canRunBacktest({
        left: {
          indicator: { name: 'rsi', interval: '5min', time_period: 14 },
        },
        op: 'lt',
        right: { value: 40 },
      }),
    ).toBe(false)
  })

  it('blocks news rules with backend-aligned reason', () => {
    expect(
      canRunBacktest({
        news: {},
      }),
    ).toBe(false)
    expect(
      backtestDisabledReason({
        news: { contains: 'earnings' },
      }),
    ).toBe(BACKTEST_NEWS_REASON)
  })
})