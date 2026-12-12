import type {
  Condition,
  IndicatorOperand,
  NewsCondition,
  Operand,
} from './types.ts'
import { indicatorForApi } from '../domain/indicators.ts'

const INDICATOR_KEYS_ALLOWED = new Set([
  'name',
  'interval',
  'time_period',
  'output',
])

function serializeIndicator(ind: IndicatorOperand): Record<string, unknown> {
  const out: Record<string, unknown> = {
    name: ind.name,
    interval: ind.interval,
  }
  if (ind.time_period !== undefined) {
    out.time_period = ind.time_period
  }
  if (ind.output !== undefined) {
    out.output = ind.output
  }
  return out
}

export function serializeOperand(operand: Operand): Record<string, unknown> {
  if ('value' in operand) {
    return { value: operand.value }
  }
  if ('price' in operand) {
    return { price: {} }
  }
  if ('field' in operand) {
    return { field: operand.field }
  }
  if ('indicator' in operand) {
    return { indicator: serializeIndicator(indicatorForApi(operand.indicator)) }
  }
  const _exhaustive: never = operand
  return _exhaustive
}

function serializeNews(news: NewsCondition): Record<string, unknown> {
  const out: Record<string, unknown> = {}
  if (news.contains !== undefined) {
    out.contains = news.contains
  }
  return out
}

/** Strict JSON shape for rule conditions (omits undefined / disallowed keys). */
export function serializeCondition(condition: Condition): Record<string, unknown> {
  if ('all' in condition) {
    return { all: condition.all.map(serializeCondition) }
  }
  if ('any' in condition) {
    return { any: condition.any.map(serializeCondition) }
  }
  if ('news' in condition) {
    return { news: serializeNews(condition.news) }
  }
  if ('left' in condition && 'op' in condition && 'right' in condition) {
    return {
      left: serializeOperand(condition.left),
      op: condition.op,
      right: serializeOperand(condition.right),
    }
  }
  throw new Error('invalid condition shape')
}

export function validateIndicatorShapeForApi(ind: IndicatorOperand): void {
  for (const key of Object.keys(ind) as (keyof IndicatorOperand)[]) {
    if (
      ind[key] !== undefined &&
      !INDICATOR_KEYS_ALLOWED.has(key as string)
    ) {
      throw new Error(
        `indicator field ${key} is not accepted by the API serializer`,
      )
    }
  }
}