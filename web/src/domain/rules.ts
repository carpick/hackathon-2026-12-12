import type { Condition, Interval, Operand } from '../api/types.ts'
import { serializeCondition } from '../api/serialize.ts'
import { validateIndicatorParams } from './indicators.ts'

const INTRADAY: ReadonlySet<Interval> = new Set(['1min', '5min', '1h'])

export type RuleMode = 'daily' | 'stream' | 'news'

function operandInterval(operand: Operand): Interval | undefined {
  if ('indicator' in operand) {
    return operand.indicator.interval
  }
  return undefined
}

function operandIsField(operand: Operand): boolean {
  return 'field' in operand
}

function operandIs1Day(operand: Operand): boolean {
  return operandInterval(operand) === '1day'
}

function isComparison(
  c: Condition,
): c is Condition & { left: Operand; right: Operand } {
  return 'left' in c && 'op' in c && 'right' in c
}

function condHasNews(condition: Condition): boolean {
  if ('news' in condition) return true
  if ('all' in condition) {
    return condition.all.some(condHasNews)
  }
  if ('any' in condition) {
    return condition.any.some(condHasNews)
  }
  return false
}

function condHasDailyOperand(condition: Condition): boolean {
  if (isComparison(condition)) {
    return (
      operandIs1Day(condition.left) || operandIs1Day(condition.right)
    )
  }
  if ('all' in condition) {
    return condition.all.some(condHasDailyOperand)
  }
  if ('any' in condition) {
    return condition.any.some(condHasDailyOperand)
  }
  return false
}

function condHasField(condition: Condition): boolean {
  if (isComparison(condition)) {
    return (
      operandIsField(condition.left) || operandIsField(condition.right)
    )
  }
  if ('all' in condition) {
    return condition.all.some(condHasField)
  }
  if ('any' in condition) {
    return condition.any.some(condHasField)
  }
  return false
}

/** Mirrors backend `engine.ClassifyMode`. */
export function computeRuleMode(condition: Condition): RuleMode {
  const hasNews = condHasNews(condition)
  if (hasNews && !condHasDailyOperand(condition) && !condHasField(condition)) {
    return 'news'
  }
  if (condHasDailyOperand(condition) || condHasField(condition)) {
    return 'daily'
  }
  return 'stream'
}

export function hasIntradayIndicator(condition: Condition): boolean {
  return walkCondition(condition, (c) => {
    if (!isComparison(c)) return false
    const left = operandInterval(c.left)
    const right = operandInterval(c.right)
    return (
      (left !== undefined && INTRADAY.has(left)) ||
      (right !== undefined && INTRADAY.has(right))
    )
  })
}

export function hasMixedIntervals(condition: Condition): boolean {
  let saw1Day = false
  let sawIntra = false
  walkOperands(condition, (op) => {
    const iv = operandInterval(op)
    if (iv === '1day') saw1Day = true
    if (iv !== undefined && INTRADAY.has(iv)) sawIntra = true
  })
  return saw1Day && sawIntra
}

export function findInvalidIndicator(condition: Condition): string | null {
  let message: string | null = null
  walkOperands(condition, (op) => {
    if (message !== null) return
    if ('indicator' in op) {
      message = validateIndicatorParams(op.indicator)
    }
  })
  return message
}

function walkCondition(
  condition: Condition,
  pred: (c: Condition) => boolean,
): boolean {
  if (pred(condition)) return true
  if ('all' in condition) {
    return condition.all.some((c) => walkCondition(c, pred))
  }
  if ('any' in condition) {
    return condition.any.some((c) => walkCondition(c, pred))
  }
  return false
}

function walkOperands(condition: Condition, fn: (op: Operand) => void): void {
  if ('all' in condition) {
    condition.all.forEach((c) => walkOperands(c, fn))
    return
  }
  if ('any' in condition) {
    condition.any.forEach((c) => walkOperands(c, fn))
    return
  }
  if (isComparison(condition)) {
    fn(condition.left)
    fn(condition.right)
  }
}

/** Re-export strict serializer for create-rule payloads. */
export function strictConditionJson(
  condition: Condition,
): Record<string, unknown> {
  return serializeCondition(condition)
}