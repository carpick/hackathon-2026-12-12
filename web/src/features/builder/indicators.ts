import type { IndicatorOperand, Interval } from '../../api/types.ts'
import {
  isAllowedStreamIndicator,
  isStreamInterval,
  validateIndicatorParams as validateIndicatorParamsDomain,
} from '../../domain/indicators.ts'
import {
  DAILY_INDICATOR_SUGGESTIONS,
  STREAM_INDICATORS,
  type StreamIndicatorName,
} from './constants.ts'

export { isStreamInterval, isAllowedStreamIndicator }

export function isAllowedStreamIndicatorName(
  name: string,
): name is StreamIndicatorName {
  return isAllowedStreamIndicator(name)
}

export function indicatorOptionsForInterval(interval: Interval): readonly string[] {
  if (isStreamInterval(interval)) {
    return STREAM_INDICATORS
  }
  return DAILY_INDICATOR_SUGGESTIONS
}

export function defaultIndicatorOperand(
  interval: Interval = '5min',
): IndicatorOperand {
  const name = isStreamInterval(interval) ? 'rsi' : 'sma'
  const base: IndicatorOperand = {
    name,
    interval,
    time_period: 14,
  }
  return base
}

export function validateIndicatorParams(ind: IndicatorOperand): string | null {
  if (
    ind.time_period !== undefined &&
    (!Number.isFinite(ind.time_period) || ind.time_period <= 0)
  ) {
    return 'time_period must be greater than 0'
  }
  const base = validateIndicatorParamsDomain(ind)
  if (base) return base
  if (ind.name === 'macd') {
    for (const [label, v] of [
      ['fast_period', ind.fast_period],
      ['slow_period', ind.slow_period],
      ['signal_period', ind.signal_period],
    ] as const) {
      if (v !== undefined && (!Number.isFinite(v) || v <= 0)) {
        return `${label} must be greater than 0`
      }
    }
  }
  if (ind.name === 'bbands' && ind.sd !== undefined) {
    if (!Number.isFinite(ind.sd) || ind.sd <= 0) {
      return 'sd must be greater than 0'
    }
  }
  return null
}