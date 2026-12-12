import { describe, expect, it } from 'vitest'
import {
  addChildComparison,
  addChildGroup,
  defaultComparison,
  defaultNews,
  ensureRootGroup,
  getNodeAtPath,
  groupChildren,
  removeChild,
  setGroupLogic,
  updateComparisonAt,
} from './ast.ts'

describe('ast mutations', () => {
  it('adds and removes nested comparisons', () => {
    let tree = ensureRootGroup(defaultComparison())
    tree = addChildComparison(tree, [])
    const root0 = getNodeAtPath(tree, [])
    expect('all' in root0 && root0.all).toHaveLength(2)
    tree = addChildGroup(tree, [], 'any')
    const nested = getNodeAtPath(tree, [2])
    expect('any' in nested && nested.any).toHaveLength(1)
    tree = removeChild(tree, [], 0)
    const root1 = getNodeAtPath(tree, [])
    expect('all' in root1 && root1.all).toHaveLength(2)
  })

  it('ensureRootGroup wraps comparison and news leaves', () => {
    const cmp = defaultComparison()
    const wrapped = ensureRootGroup(cmp)
    expect(groupChildren(wrapped)?.[0]).toEqual(cmp)
    const news = defaultNews()
    const wrappedNews = ensureRootGroup(news)
    expect(groupChildren(wrappedNews)?.[0]).toEqual(news)
  })

  it('switches group logic and updates comparison operands', () => {
    let tree = ensureRootGroup(defaultComparison())
    tree = setGroupLogic(tree, [], 'any')
    expect('any' in getNodeAtPath(tree, [])).toBe(true)
    tree = updateComparisonAt(tree, [0], {
      right: { value: 42 },
    })
    const leaf = getNodeAtPath(tree, [0])
    expect('right' in leaf && leaf.right).toEqual({ value: 42 })
  })
})