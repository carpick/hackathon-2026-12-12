import { describe, expect, it } from 'vitest'
import {
  computeRuleMode,
  findInvalidIndicator,
  hasIntradayIndicator,
  hasMixedIntervals,
  strictConditionJson,
} from './rules.ts'

const streamCond = {
  left: { indicator: { name: 'rsi', interval: '5min' as const, time_period: 14 } },
  op: 'lt' as const,
  right: { value: 30 },
}

const dailyCond = {
  left: { indicator: { name: 'rsi', interval: '1day' as const, time_period: 14 } },
  op: 'lt' as const,
  right: { value: 30 },
}

describe('rules domain', () => {
  it('computeRuleMode classifies daily vs stream vs news', () => {
    expect(computeRuleMode(streamCond)).toBe('stream')
    expect(computeRuleMode(dailyCond)).toBe('daily')
    expect(
      computeRuleMode({
        left: { field: 'close' },
        op: 'gt',
        right: { value: 0 },
      }),
    ).toBe('daily')
    expect(computeRuleMode({ news: {} })).toBe('news')
    expect(computeRuleMode({ news: { contains: 'earnings' } })).toBe('news')
    expect(
      computeRuleMode({
        all: [{ news: {} }, streamCond],
      }),
    ).toBe('news')
  })

  it('detects intraday indicators and mixed intervals', () => {
    expect(hasIntradayIndicator(streamCond)).toBe(true)
    expect(hasIntradayIndicator(dailyCond)).toBe(false)
    expect(
      hasMixedIntervals({
        all: [dailyCond, streamCond],
      }),
    ).toBe(true)
  })

  it('findInvalidIndicator walks the tree', () => {
    expect(
      findInvalidIndicator({
        all: [
          streamCond,
          {
            left: {
              indicator: { name: 'rsi', interval: '5min', time_period: 0 },
            },
            op: 'lt',
            right: { value: 1 },
          },
        ],
      }),
    ).toContain('greater than 0')
  })

  it('strictConditionJson matches serializer output', () => {
    expect(strictConditionJson(streamCond)).toMatchObject({ op: 'lt' })
  })
})