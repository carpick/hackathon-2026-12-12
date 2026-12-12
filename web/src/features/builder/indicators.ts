import type { IndicatorOperand, Interval } from '../../api/types.ts'
import {
  isAllowedStreamIndicator,
  isStreamInterval,
  validateIndicatorParams,
} from '../../domain/indicators.ts'
import {
  DAILY_INDICATOR_SUGGESTIONS,
  STREAM_INDICATORS,
  type StreamIndicatorName,
} from './constants.ts'

export { isStreamInterval, isAllowedStreamIndicator, validateIndicatorParams }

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
  return {
    name,
    interval,
    time_period: 14,
  }
}

export function defaultIndicatorForName(
  name: string,
  interval: Interval,
): IndicatorOperand {
  const time_period = name === 'bbands' ? 20 : 14
  return { name, interval, time_period }
}