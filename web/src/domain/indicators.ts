import type { IndicatorOperand, Interval } from '../api/types.ts'

const STREAM = new Set(['1min', '5min', '1h'])
const STREAM_NAMES = new Set(['sma', 'ema', 'rsi', 'macd', 'bbands', 'roc'])

export function indicatorForApi(ind: IndicatorOperand): IndicatorOperand {
  const err = validateIndicatorParams(ind)
  if (err) {
    throw new Error(err)
  }
  const base: IndicatorOperand = {
    name: ind.name.trim(),
    interval: ind.interval,
    time_period: ind.time_period!,
  }
  if (ind.output !== undefined) {
    base.output = ind.output
  }
  return base
}

export function isStreamInterval(interval: Interval): boolean {
  return STREAM.has(interval)
}

export function isAllowedStreamIndicator(name: string): boolean {
  return STREAM_NAMES.has(name)
}

export function validateIndicatorParams(ind: IndicatorOperand): string | null {
  if (
    ind.time_period === undefined ||
    !Number.isFinite(ind.time_period) ||
    ind.time_period <= 0
  ) {
    return 'time_period must be greater than 0'
  }
  if (isStreamInterval(ind.interval) && !isAllowedStreamIndicator(ind.name)) {
    return 'indicator not allowed for stream intervals'
  }
  return null
}