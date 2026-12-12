import { describe, expect, it } from 'vitest'
import { indicatorForApi, validateIndicatorParams } from './indicators.ts'

describe('indicatorForApi', () => {
  it('requires a positive time_period and does not substitute defaults', () => {
    expect(
      validateIndicatorParams({
        name: 'rsi',
        interval: '5min',
        time_period: 0,
      }),
    ).toContain('greater than 0')

    expect(() =>
      indicatorForApi({
        name: 'macd',
        interval: '5min',
        time_period: 0,
      }),
    ).toThrow(/greater than 0/)
  })

  it('passes through valid indicators including macd time_period', () => {
    expect(
      indicatorForApi({
        name: 'macd',
        interval: '5min',
        time_period: 26,
      }),
    ).toEqual({
      name: 'macd',
      interval: '5min',
      time_period: 26,
    })
  })
})