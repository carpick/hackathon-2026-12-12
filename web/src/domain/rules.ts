import type { Condition, Interval, Operand } from '../api/types.ts'
import { serializeCondition } from '../api/serialize.ts'

const INTRADAY: ReadonlySet<Interval> = new Set(['1min', '5min', '1h'])

export type RuleMode = 'daily' | 'stream' | 'news'

function conditionHasNews(condition: Condition): boolean {
  if ('news' in condition) {
    return true
  }
  if ('all' in condition) {
    return condition.all.some((c) => conditionHasNews(c))
  }
  if ('any' in condition) {
    return condition.any.some((c) => conditionHasNews(c))
  }
  return false
}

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

export function computeRuleMode(condition: Condition): RuleMode {
  const hasNews = conditionHasNews(condition)
  const hasDailyOperand = walkCondition(condition, (c) => {
    if (!('left' in c)) return false
    return operandIs1Day(c.left) || operandIs1Day(c.right)
  })
  const hasField = walkCondition(condition, (c) => {
    if (!('left' in c)) return false
    return operandIsField(c.left) || operandIsField(c.right)
  })
  if (hasNews && !hasDailyOperand && !hasField) {
    return 'news'
  }
  if (hasDailyOperand || hasField) {
    return 'daily'
  }
  return 'stream'
}

export function hasIntradayIndicator(condition: Condition): boolean {
  return walkCondition(condition, (c) => {
    if (!('left' in c)) return false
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

function walkOperands(
  condition: Condition,
  fn: (op: Operand) => void,
): void {
  if ('all' in condition) {
    condition.all.forEach((c) => walkOperands(c, fn))
    return
  }
  if ('any' in condition) {
    condition.any.forEach((c) => walkOperands(c, fn))
    return
  }
  if ('left' in condition && 'right' in condition) {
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