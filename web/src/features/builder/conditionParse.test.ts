import { describe, expect, it } from 'vitest'
import { serializeCondition } from '../../api/serialize.ts'
import { parseConditionJson } from './conditionParse.ts'
import { defaultGroup } from './ast.ts'

describe('JSON two-way sync', () => {
  it('round-trips valid condition JSON', () => {
    const tree = defaultGroup('all')
    const text = JSON.stringify(serializeCondition(tree), null, 2)
    const parsed = parseConditionJson(text)
    expect(parsed.error).toBeUndefined()
    expect(parsed.condition).toEqual(tree)
  })

  it('rejects invalid JSON without mutating prior parse', () => {
    const good = parseConditionJson('{"left":{"price":{}},"op":"gt","right":{"value":1}}')
    const bad = parseConditionJson('{not json')
    expect(good.condition).toBeDefined()
    expect(bad.error).toBeDefined()
    expect(bad.condition).toBeUndefined()
  })

  it('rejects unsupported indicator fields', () => {
    const result = parseConditionJson(
      '{"left":{"indicator":{"name":"macd","interval":"5min","time_period":12,"fast_period":12}},"op":"gt","right":{"value":1}}',
    )
    expect(result.error).toMatch(/unknown field/)
  })

  it('rejects mixed-shape condition AST', () => {
    const result = parseConditionJson(
      '{"all":[],"left":{"price":{}},"op":"gt","right":{"value":1}}',
    )
    expect(result.error).toBeDefined()
  })
})