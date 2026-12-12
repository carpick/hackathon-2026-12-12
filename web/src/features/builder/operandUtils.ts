import type { Operand } from '../../api/types.ts'

export type OperandKind = 'value' | 'price' | 'field' | 'indicator'

export function operandKind(operand: Operand): OperandKind {
  if ('value' in operand) return 'value'
  if ('price' in operand) return 'price'
  if ('field' in operand) return 'field'
  return 'indicator'
}