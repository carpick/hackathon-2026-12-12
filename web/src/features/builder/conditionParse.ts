import type {
  Condition,
  IndicatorOperand,
  Interval,
  NewsCondition,
  Operand,
  Operator,
} from '../../api/types.ts'
import {
  INTRADAY_INTERVALS,
  STREAM_INDICATORS,
} from './constants.ts'

const OPERATORS: ReadonlySet<Operator> = new Set([
  'gt',
  'gte',
  'lt',
  'lte',
  'crosses_above',
  'crosses_below',
])

const INTERVALS: ReadonlySet<Interval> = new Set([
  '1min',
  '5min',
  '1h',
  '1day',
])

function isRecord(v: unknown): v is Record<string, unknown> {
  return typeof v === 'object' && v !== null && !Array.isArray(v)
}

function parseOperand(raw: unknown, path: string): Operand {
  if (!isRecord(raw)) {
    throw new Error(`${path}: invalid operand`)
  }
  const keys = Object.keys(raw)
  if (keys.length !== 1) {
    throw new Error(`${path}: operand must have exactly one key`)
  }
  const key = keys[0]
  switch (key) {
    case 'value': {
      const v = raw.value
      if (typeof v !== 'number' || !Number.isFinite(v)) {
        throw new Error(`${path}.value: must be a finite number`)
      }
      return { value: v }
    }
    case 'price': {
      if (isRecord(raw.price) && Object.keys(raw.price).length > 0) {
        throw new Error(`${path}.price: unexpected fields`)
      }
      return { price: {} }
    }
    case 'field': {
      if (typeof raw.field !== 'string' || raw.field.trim() === '') {
        throw new Error(`${path}.field: must be a non-empty string`)
      }
      return { field: raw.field }
    }
    case 'indicator':
      return { indicator: parseIndicator(raw.indicator, `${path}.indicator`) }
    default:
      throw new Error(`${path}: unknown operand "${key}"`)
  }
}

function parseIndicator(raw: unknown, path: string): IndicatorOperand {
  if (!isRecord(raw)) {
    throw new Error(`${path}: invalid indicator`)
  }
  const allowed = new Set([
    'name',
    'interval',
    'time_period',
    'output',
    'fast_period',
    'slow_period',
    'signal_period',
    'sd',
  ])
  for (const k of Object.keys(raw)) {
    if (!allowed.has(k)) {
      throw new Error(`${path}: unknown field "${k}"`)
    }
  }
  if (typeof raw.name !== 'string' || raw.name.trim() === '') {
    throw new Error(`${path}.name: is required`)
  }
  if (typeof raw.interval !== 'string' || !INTERVALS.has(raw.interval as Interval)) {
    throw new Error(`${path}.interval: unsupported interval`)
  }
  const interval = raw.interval as Interval
  const timePeriod = raw.time_period
  if (typeof timePeriod !== 'number' || timePeriod <= 0) {
    throw new Error(`${path}.time_period: must be greater than 0`)
  }
  if (
    INTRADAY_INTERVALS.has(interval) &&
    !(STREAM_INDICATORS as readonly string[]).includes(raw.name)
  ) {
    throw new Error(
      `${path}.name: not allowed for stream intervals (use ${STREAM_INDICATORS.join(', ')})`,
    )
  }
  const ind: IndicatorOperand = {
    name: raw.name,
    interval,
    time_period: timePeriod,
  }
  if (raw.output !== undefined) {
    if (typeof raw.output !== 'string') {
      throw new Error(`${path}.output: must be a string`)
    }
    ind.output = raw.output as IndicatorOperand['output']
  }
  if (raw.fast_period !== undefined) {
    ind.fast_period = numberField(raw.fast_period, `${path}.fast_period`)
  }
  if (raw.slow_period !== undefined) {
    ind.slow_period = numberField(raw.slow_period, `${path}.slow_period`)
  }
  if (raw.signal_period !== undefined) {
    ind.signal_period = numberField(raw.signal_period, `${path}.signal_period`)
  }
  if (raw.sd !== undefined) {
    ind.sd = numberField(raw.sd, `${path}.sd`)
  }
  return ind
}

function numberField(v: unknown, path: string): number {
  if (typeof v !== 'number' || !Number.isFinite(v) || v <= 0) {
    throw new Error(`${path}: must be greater than 0`)
  }
  return v
}

function parseNews(raw: unknown, path: string): NewsCondition {
  if (raw === null || raw === undefined) {
    return {}
  }
  if (!isRecord(raw)) {
    throw new Error(`${path}.news: invalid news condition`)
  }
  if (raw.contains !== undefined && typeof raw.contains !== 'string') {
    throw new Error(`${path}.news.contains: must be a string`)
  }
  if (Object.keys(raw).some((k) => k !== 'contains')) {
    throw new Error(`${path}.news: unknown field`)
  }
  return raw.contains !== undefined ? { contains: raw.contains } : {}
}

export function parseConditionNode(raw: unknown, path = 'condition'): Condition {
  if (!isRecord(raw)) {
    throw new Error(`${path}: invalid condition`)
  }
  const keys = Object.keys(raw)
  if (keys.length === 0) {
    throw new Error(`${path}: condition must not be empty`)
  }

  if ('all' in raw) {
    if (keys.length !== 1) {
      throw new Error(`${path}: condition must have exactly one shape`)
    }
    if (!Array.isArray(raw.all) || raw.all.length === 0) {
      throw new Error(`${path}.all: must be a non-empty array`)
    }
    return {
      all: raw.all.map((c, i) => parseConditionNode(c, `${path}.all[${i}]`)),
    }
  }

  if ('any' in raw) {
    if (keys.length !== 1) {
      throw new Error(`${path}: condition must have exactly one shape`)
    }
    if (!Array.isArray(raw.any) || raw.any.length === 0) {
      throw new Error(`${path}.any: must be a non-empty array`)
    }
    return {
      any: raw.any.map((c, i) => parseConditionNode(c, `${path}.any[${i}]`)),
    }
  }

  if ('news' in raw) {
    if (keys.length !== 1) {
      throw new Error(`${path}: condition must have exactly one shape`)
    }
    return { news: parseNews(raw.news, path) }
  }

  if ('left' in raw || 'op' in raw || 'right' in raw) {
    if (!('left' in raw && 'op' in raw && 'right' in raw)) {
      throw new Error(`${path}: comparison requires left, op, and right`)
    }
    const op = raw.op
    if (typeof op !== 'string' || !OPERATORS.has(op as Operator)) {
      throw new Error(`${path}.op: unsupported operator`)
    }
    return {
      left: parseOperand(raw.left, `${path}.left`),
      op: op as Operator,
      right: parseOperand(raw.right, `${path}.right`),
    }
  }

  throw new Error(`${path}: unknown condition shape`)
}

export function parseConditionJson(text: string): {
  condition?: Condition
  error?: string
} {
  let parsed: unknown
  try {
    parsed = JSON.parse(text) as unknown
  } catch (e) {
    return {
      error: e instanceof Error ? e.message : 'invalid JSON',
    }
  }
  try {
    return { condition: parseConditionNode(parsed) }
  } catch (e) {
    return {
      error: e instanceof Error ? e.message : 'invalid condition',
    }
  }
}