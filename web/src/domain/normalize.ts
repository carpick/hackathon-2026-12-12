import type { Condition, Operand } from '../api/types.ts'
import { indicatorForApi } from './indicators.ts'

function normalizeOperand(operand: Operand): Operand {
  if ('indicator' in operand) {
    return { indicator: indicatorForApi(operand.indicator) }
  }
  return operand
}

/** Apply API-safe indicator fields before POST. */
export function normalizeConditionForApi(condition: Condition): Condition {
  if ('all' in condition) {
    return { all: condition.all.map(normalizeConditionForApi) }
  }
  if ('any' in condition) {
    return { any: condition.any.map(normalizeConditionForApi) }
  }
  if ('news' in condition) {
    return condition
  }
  if ('left' in condition && 'right' in condition) {
    return {
      left: normalizeOperand(condition.left),
      op: condition.op,
      right: normalizeOperand(condition.right),
    }
  }
  return condition
}