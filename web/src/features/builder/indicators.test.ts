import { describe, expect, it } from 'vitest'
import { indicatorForApi } from '../../domain/indicators.ts'
import {
  indicatorOptionsForInterval,
  isAllowedStreamIndicatorName,
  validateIndicatorParams,
} from './indicators.ts'

describe('indicator restrictions', () => {
  it('limits stream interval dropdown to local indicators', () => {
    const opts = indicatorOptionsForInterval('5min')
    expect(opts).toEqual([
      'sma',
      'ema',
      'rsi',
      'macd',
      'bbands',
      'roc',
    ])
    expect(isAllowedStreamIndicatorName('stoch')).toBe(false)
  })

  it('allows free-text names on 1day', () => {
    const opts = indicatorOptionsForInterval('1day')
    expect(opts).toContain('stoch')
  })

  it('maps macd UI params to API time_period via slow_period', () => {
    const api = indicatorForApi({
      name: 'macd',
      interval: '5min',
      fast_period: 12,
      slow_period: 26,
      signal_period: 9,
    })
    expect(api).toEqual({
      name: 'macd',
      interval: '5min',
      time_period: 26,
    })
  })

  it('validates period constraints', () => {
    expect(
      validateIndicatorParams({
        name: 'rsi',
        interval: '5min',
        time_period: 0,
      }),
    ).toContain('greater than 0')
  })
})