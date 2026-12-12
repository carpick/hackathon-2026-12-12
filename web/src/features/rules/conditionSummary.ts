import type { Condition, IndicatorOperand, Operand, Operator } from '../../api/types.ts'

const OP_LABEL: Record<Operator, string> = {
  gt: '>',
  gte: '≥',
  lt: '<',
  lte: '≤',
  crosses_above: 'crosses above',
  crosses_below: 'crosses below',
}

function intervalShort(iv: string): string {
  switch (iv) {
    case '1min':
      return '1m'
    case '5min':
      return '5m'
    case '1h':
      return '1h'
    case '1day':
      return '1d'
    default:
      return iv
  }
}

function formatIndicator(ind: IndicatorOperand): string {
  const base = ind.name.toUpperCase()
  const iv = intervalShort(ind.interval)
  const period = ind.time_period
  const periodPart =
    period !== undefined ? `, ${period}` : ''
  if (ind.output) {
    return `${base}(${iv}${periodPart}, ${ind.output})`
  }
  return `${base}(${iv}${periodPart})`
}

function formatOperand(op: Operand): string {
  if ('value' in op) {
    return String(op.value)
  }
  if ('price' in op) {
    return 'price'
  }
  if ('field' in op) {
    return op.field
  }
  if ('indicator' in op) {
    return formatIndicator(op.indicator)
  }
  return '?'
}

function formatComparison(c: {
  left: Operand
  op: Operator
  right: Operand
}): string {
  const op = OP_LABEL[c.op]
  if (c.op === 'crosses_above' || c.op === 'crosses_below') {
    return `${formatOperand(c.left)} ${op} ${formatOperand(c.right)}`
  }
  return `${formatOperand(c.left)} ${op} ${formatOperand(c.right)}`
}

/** Human-readable one-line condition summary for rule cards. */
export function summarizeCondition(condition: Condition): string {
  if ('news' in condition) {
    const q = condition.news.contains
    return q ? `news contains "${q}"` : 'news condition'
  }
  if ('all' in condition) {
    return condition.all.map(summarizeCondition).join(' AND ')
  }
  if ('any' in condition) {
    return condition.any.map(summarizeCondition).join(' OR ')
  }
  if ('left' in condition && 'op' in condition && 'right' in condition) {
    return formatComparison(condition)
  }
  return 'condition'
}