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

  it('keeps nested AND/OR grouping', () => {
    expect(
      summarizeCondition({
        all: [
          {
            left: {
              indicator: { name: 'sma', interval: '1min', time_period: 2 },
            },
            op: 'crosses_above',
            right: { value: 15 },
          },
          {
            any: [
              { left: { price: {} }, op: 'gt', right: { value: 25 } },
              {
                left: {
                  indicator: { name: 'roc', interval: '1min', time_period: 2 },
                },
                op: 'gt',
                right: { value: 0 },
              },
            ],
          },
        ],
      }),
    ).toBe('SMA(1m, 2) crosses above 15 AND (price > 25 OR ROC(1m, 2) > 0)')

    expect(
      summarizeCondition({
        any: [
          {
            all: [
              { left: { price: {} }, op: 'gt', right: { value: 1 } },
              { left: { price: {} }, op: 'lt', right: { value: 2 } },
            ],
          },
          { left: { price: {} }, op: 'gt', right: { value: 3 } },
        ],
      }),
    ).toBe('(price > 1 AND price < 2) OR price > 3')
  })

  it('does not parenthesize single-child groups', () => {
    expect(
      summarizeCondition({
        all: [
          { any: [{ left: { price: {} }, op: 'gt', right: { value: 1 } }] },
          { left: { price: {} }, op: 'lt', right: { value: 2 } },
        ],
      }),
    ).toBe('price > 1 AND price < 2')
  })
})