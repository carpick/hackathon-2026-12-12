import { describe, expect, it } from 'vitest'
import { serializeCondition, serializeOperand } from './serialize.ts'

describe('serializeCondition', () => {
  it('omits undefined indicator fields and extra operand keys', () => {
    const json = serializeCondition({
      left: {
        indicator: {
          name: 'rsi',
          interval: '5min',
          time_period: 14,
        },
      },
      op: 'lt',
      right: { value: 30 },
    })
    expect(json).toEqual({
      left: {
        indicator: { name: 'rsi', interval: '5min', time_period: 14 },
      },
      op: 'lt',
      right: { value: 30 },
    })
    expect(serializeOperand({ price: {} })).toEqual({ price: {} })
  })

  it('serializes nested all/any without unknown keys', () => {
    const json = serializeCondition({
      all: [
        {
          left: { price: {} },
          op: 'gt',
          right: { value: 1 },
        },
      ],
    })
    expect(json).toEqual({
      all: [
        {
          left: { price: {} },
          op: 'gt',
          right: { value: 1 },
        },
      ],
    })
  })
})