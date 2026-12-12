import { describe, expect, it } from 'vitest'
import { formatAlertNumber, formatValueChips } from './formatValues.ts'

describe('formatValues', () => {
  it('formats large prices without scientific notation', () => {
    expect(formatAlertNumber(65432.1)).toBe('65,432.1')
  })

  it('keeps enough precision for FX rates', () => {
    expect(formatAlertNumber(1.08537)).toBe('1.08537')
  })

  it('formats value chips for mixed types', () => {
    const chips = formatValueChips({ price: 65432.1, rsi: 42 })
    expect(chips).toEqual([
      { key: 'price', text: '65,432.1' },
      { key: 'rsi', text: '42' },
    ])
  })
})