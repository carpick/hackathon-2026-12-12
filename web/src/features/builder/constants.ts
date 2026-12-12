import type { Interval, Operator } from '../../api/types.ts'

export const SYMBOL_CHIPS = [
  'EUR/USD',
  'BTC/USD',
  'ETH/USD',
  'AAPL',
  'MSFT',
  'TSLA',
] as const

export const STREAM_INDICATORS = [
  'sma',
  'ema',
  'rsi',
  'macd',
  'bbands',
  'roc',
] as const

export type StreamIndicatorName = (typeof STREAM_INDICATORS)[number]

export const INTERVALS: Interval[] = ['1min', '5min', '1h', '1day']

export const INTRADAY_INTERVALS: ReadonlySet<Interval> = new Set([
  '1min',
  '5min',
  '1h',
])

export const OPERATORS: { value: Operator; label: string }[] = [
  { value: 'gt', label: '>' },
  { value: 'gte', label: '≥' },
  { value: 'lt', label: '<' },
  { value: 'lte', label: '≤' },
  { value: 'crosses_above', label: 'crosses above' },
  { value: 'crosses_below', label: 'crosses below' },
]

export const FIELD_SUGGESTIONS = [
  'statistics.valuations_metrics.trailing_pe',
  'earnings.earnings.0.surprise_prc',
  'income_statement.income_statement.0.sales',
] as const

export const DAILY_INDICATOR_SUGGESTIONS = [
  'sma',
  'ema',
  'rsi',
  'macd',
  'bbands',
  'roc',
  'stoch',
  'adx',
  'atr',
] as const

export const EVAL_HINT =
  'Symbols starting with EVAL: do not receive live market data. Ticks are only processed when sent to POST /eval/ticks.'