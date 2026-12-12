import type { Condition, Operand, Operator } from '../../api/types.ts'
import { defaultIndicatorOperand } from './indicators.ts'

export type GroupLogic = 'all' | 'any'

export function defaultComparison(): Condition {
  return {
    left: { price: {} },
    op: 'gt',
    right: { value: 0 },
  }
}

export function defaultGroup(logic: GroupLogic = 'all'): Condition {
  return logic === 'all'
    ? { all: [defaultComparison()] }
    : { any: [defaultComparison()] }
}

export function defaultNews(): Condition {
  return { news: {} }
}

export function isGroup(
  condition: Condition,
): condition is { all: Condition[] } | { any: Condition[] } {
  return 'all' in condition || 'any' in condition
}

export function groupLogic(condition: Condition): GroupLogic | null {
  if ('all' in condition) return 'all'
  if ('any' in condition) return 'any'
  return null
}

export function groupChildren(condition: Condition): Condition[] | null {
  if ('all' in condition) return condition.all
  if ('any' in condition) return condition.any
  return null
}

/** Indices into nested all/any children; empty = root node. */
export type ConditionPath = number[]

export function getNodeAtPath(root: Condition, path: ConditionPath): Condition {
  let node = root
  for (const idx of path) {
    const children = groupChildren(node)
    if (!children) {
      throw new Error('path crosses a non-group node')
    }
    const child = children[idx]
    if (child === undefined) {
      throw new Error('invalid path index')
    }
    node = child
  }
  return node
}

function updateAtPath(
  root: Condition,
  path: ConditionPath,
  updater: (node: Condition) => Condition,
): Condition {
  if (path.length === 0) {
    return updater(root)
  }

  function walk(node: Condition, depth: number): Condition {
    const logic = groupLogic(node)
    const children = groupChildren(node)
    if (!logic || !children) {
      throw new Error('path crosses a non-group node')
    }
    const idx = path[depth]
    if (idx === undefined) {
      throw new Error('invalid path')
    }
    if (depth === path.length - 1) {
      const next = children.map((c, i) => (i === idx ? updater(c) : c))
      return logic === 'all' ? { all: next } : { any: next }
    }
    const next = children.map((c, i) => (i === idx ? walk(c, depth + 1) : c))
    return logic === 'all' ? { all: next } : { any: next }
  }

  return walk(root, 0)
}

export function addChildComparison(
  root: Condition,
  groupPath: ConditionPath,
): Condition {
  return updateAtPath(root, groupPath, (node) => {
    const logic = groupLogic(node)
    const children = groupChildren(node)
    if (!logic || !children) {
      throw new Error('addChildComparison requires a group node')
    }
    return logic === 'all'
      ? { all: [...children, defaultComparison()] }
      : { any: [...children, defaultComparison()] }
  })
}

export function addChildGroup(
  root: Condition,
  groupPath: ConditionPath,
  logic: GroupLogic,
): Condition {
  return updateAtPath(root, groupPath, (node) => {
    const parentLogic = groupLogic(node)
    const children = groupChildren(node)
    if (!parentLogic || !children) {
      throw new Error('addChildGroup requires a group node')
    }
    const nested = defaultGroup(logic)
    return parentLogic === 'all'
      ? { all: [...children, nested] }
      : { any: [...children, nested] }
  })
}

export function addChildNews(root: Condition, groupPath: ConditionPath): Condition {
  return updateAtPath(root, groupPath, (node) => {
    const logic = groupLogic(node)
    const children = groupChildren(node)
    if (!logic || !children) {
      throw new Error('addChildNews requires a group node')
    }
    return logic === 'all'
      ? { all: [...children, defaultNews()] }
      : { any: [...children, defaultNews()] }
  })
}

export function removeChild(
  root: Condition,
  groupPath: ConditionPath,
  childIndex: number,
): Condition {
  return updateAtPath(root, groupPath, (node) => {
    const logic = groupLogic(node)
    const children = groupChildren(node)
    if (!logic || !children) {
      throw new Error('removeChild requires a group node')
    }
    if (children.length <= 1) {
      throw new Error('group must not be empty')
    }
    const next = children.filter((_, i) => i !== childIndex)
    return logic === 'all' ? { all: next } : { any: next }
  })
}

export function updateComparisonAt(
  root: Condition,
  path: ConditionPath,
  patch: Partial<{ left: Operand; op: Operator; right: Operand }>,
): Condition {
  return updateAtPath(root, path, (node) => {
    if (!('left' in node)) {
      throw new Error('not a comparison node')
    }
    return { ...node, ...patch }
  })
}

export function updateNewsAt(
  root: Condition,
  path: ConditionPath,
  contains: string | undefined,
): Condition {
  return updateAtPath(root, path, (node) => {
    if (!('news' in node)) {
      throw new Error('not a news node')
    }
    return {
      news: contains !== undefined && contains !== '' ? { contains } : {},
    }
  })
}

export function setGroupLogic(
  root: Condition,
  groupPath: ConditionPath,
  logic: GroupLogic,
): Condition {
  return updateAtPath(root, groupPath, (node) => {
    const children = groupChildren(node)
    if (!children) {
      throw new Error('setGroupLogic requires a group node')
    }
    return logic === 'all' ? { all: children } : { any: children }
  })
}

export function ensureRootGroup(root: Condition): Condition {
  if (isGroup(root)) {
    return root
  }
  return { all: [root] }
}

const FIELD_PLACEHOLDER = 'statistics.valuations_metrics.trailing_pe'

export function defaultOperandValue(): Operand {
  return { value: 0 }
}

export function defaultOperandPrice(): Operand {
  return { price: {} }
}

export function defaultOperandField(): Operand {
  return { field: FIELD_PLACEHOLDER }
}

export function defaultOperandIndicator() {
  return { indicator: defaultIndicatorOperand() }
}