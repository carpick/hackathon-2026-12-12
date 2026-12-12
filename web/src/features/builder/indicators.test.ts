import { describe, expect, it } from 'vitest'
import { indicatorForApi } from '../../domain/indicators.ts'
import {
  defaultIndicatorForName,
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

  it('uses time_period directly for macd API payloads', () => {
    const api = indicatorForApi({
      name: 'macd',
      interval: '5min',
      time_period: 26,
    })
    expect(api.time_period).toBe(26)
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

  it('sets bbands default period to 20', () => {
    expect(defaultIndicatorForName('bbands', '5min').time_period).toBe(20)
  })
})