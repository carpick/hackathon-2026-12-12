import { describe, expect, it } from 'vitest'
import { hasEvalSymbol } from './symbols.ts'

describe('EVAL symbol hint', () => {
  it('detects eval symbols case-insensitively', () => {
    expect(hasEvalSymbol(['AAPL'])).toBe(false)
    expect(hasEvalSymbol(['eval:FOO'])).toBe(true)
    expect(hasEvalSymbol(['  Eval:bar  '])).toBe(true)
  })
})