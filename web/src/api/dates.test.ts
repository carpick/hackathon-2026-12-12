import { describe, expect, it } from 'vitest'
import {
  asCalendarDate,
  asRfc3339UtcTimestamp,
  formatCalendarDate,
  formatRfc3339UtcTimestamp,
} from './dates.ts'

describe('date formatters', () => {
  it('formats RFC3339 UTC timestamps differently from calendar dates', () => {
    const ts = asRfc3339UtcTimestamp('2026-12-12T15:00:00.480Z')
    const day = asCalendarDate('2026-12-12')
    const tsText = formatRfc3339UtcTimestamp(ts, 'en-US')
    const dayText = formatCalendarDate(day, 'en-US')
    expect(tsText).toMatch(/3:00/)
    expect(dayText).not.toMatch(/3:00/)
    expect(dayText).toMatch(/Dec/)
  })
})