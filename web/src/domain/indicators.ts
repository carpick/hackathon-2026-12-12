import type { IndicatorOperand, Interval } from '../api/types.ts'

const STREAM = new Set(['1min', '5min', '1h'])
const STREAM_NAMES = new Set(['sma', 'ema', 'rsi', 'macd', 'bbands', 'roc'])

export function indicatorForApi(ind: IndicatorOperand): IndicatorOperand {
  const base: IndicatorOperand = {
    name: ind.name.trim(),
    interval: ind.interval,
    time_period: resolveTimePeriod(ind),
  }
  if (ind.output !== undefined) {
    base.output = ind.output
  }
  return base
}

function resolveTimePeriod(ind: IndicatorOperand): number {
  if (ind.time_period !== undefined && ind.time_period > 0) {
    return ind.time_period
  }
  if (ind.name === 'macd' && ind.slow_period !== undefined && ind.slow_period > 0) {
    return ind.slow_period
  }
  return 14
}

export function isStreamInterval(interval: Interval): boolean {
  return STREAM.has(interval)
}

export function isAllowedStreamIndicator(name: string): boolean {
  return STREAM_NAMES.has(name)
}

export function validateIndicatorParams(ind: IndicatorOperand): string | null {
  const period = resolveTimePeriod(ind)
  if (!Number.isFinite(period) || period <= 0) {
    return 'time_period must be greater than 0'
  }
  if (isStreamInterval(ind.interval) && !isAllowedStreamIndicator(ind.name)) {
    return 'indicator not allowed for stream intervals'
  }
  return null
}