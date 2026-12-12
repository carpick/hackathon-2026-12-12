import { describe, expect, it } from 'vitest'
import { summarizeCondition } from './conditionSummary.ts'

describe('summarizeCondition', () => {
  it('formats comparisons and groups', () => {
    expect(
      summarizeCondition({
        left: { price: {} },
        op: 'crosses_above',
        right: { value: 1.085 },
      }),
    ).toBe('price crosses above 1.085')

    expect(
      summarizeCondition({
        all: [
          {
            left: { price: {} },
            op: 'crosses_above',
            right: { value: 1.085 },
          },
          {
            left: {
              indicator: {
                name: 'rsi',
                interval: '5min',
                time_period: 14,
              },
            },
            op: 'lt',
            right: { value: 40 },
          },
        ],
      }),
    ).toBe('price crosses above 1.085 AND RSI(5m, 14) < 40')
  })
})