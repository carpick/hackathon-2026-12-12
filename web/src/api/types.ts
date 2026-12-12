/** RFC 3339 UTC timestamp as returned by `/users/{id}/alerts` (`triggered_at`, `detected_at`). */
export type Rfc3339UtcTimestamp = string & {
  readonly __brand: 'Rfc3339UtcTimestamp'
}

/** Calendar date `YYYY-MM-DD` as returned by `/backtest` (`triggered_at`). */
export type CalendarDate = string & { readonly __brand: 'CalendarDate' }

export type Interval = '1min' | '5min' | '1h' | '1day'

export type IndicatorOutput =
  | 'macd'
  | 'macd_signal'
  | 'macd_hist'
  | 'upper_band'
  | 'middle_band'
  | 'lower_band'

export type Operator =
  | 'gt'
  | 'gte'
  | 'lt'
  | 'lte'
  | 'crosses_above'
  | 'crosses_below'

export type IndicatorOperand = {
  name: string
  interval: Interval
  time_period?: number
  fast_period?: number
  slow_period?: number
  signal_period?: number
  sd?: number
  output?: IndicatorOutput
}

export type ValueOperand = { value: number }
export type PriceOperand = { price: Record<string, never> }
export type FieldOperand = { field: string }
export type IndicatorRefOperand = { indicator: IndicatorOperand }

export type Operand =
  | ValueOperand
  | PriceOperand
  | FieldOperand
  | IndicatorRefOperand

export type NewsCondition = {
  contains?: string
}

export type ComparisonCondition = {
  left: Operand
  op: Operator
  right: Operand
}

export type AllCondition = { all: Condition[] }
export type AnyCondition = { any: Condition[] }
export type NewsRuleCondition = { news: NewsCondition }

export type Condition =
  | AllCondition
  | AnyCondition
  | ComparisonCondition
  | NewsRuleCondition

export type Rule = {
  rule_id: string
  name: string
  symbols: string[]
  condition: Condition
}

export type CreateRuleRequest = {
  name: string
  symbols: string[]
  condition: Condition
}

export type CreateRuleResponse = {
  rule_id: string
}

export type ListRulesResponse = {
  rules: Rule[]
}

export type AlertValues = Record<string, number | string | boolean | null>

export type Alert = {
  alert_id: string
  rule_id: string
  symbol: string
  triggered_at: Rfc3339UtcTimestamp
  detected_at: Rfc3339UtcTimestamp
  values: AlertValues
}

export type BacktestAlert = {
  symbol: string
  triggered_at: CalendarDate
  values: AlertValues
}

export type ListAlertsResponse = {
  alerts: Alert[]
}

export type BacktestResponse = {
  alerts: BacktestAlert[]
}

export type HealthResponse = {
  status: 'ok'
}

export type ErrorBody = {
  error: string
}