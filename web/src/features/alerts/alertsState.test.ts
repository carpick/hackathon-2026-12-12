import { describe, expect, it } from 'vitest'
import type { Alert } from '../../api/types.ts'
import { asRfc3339UtcTimestamp } from '../../api/dates.ts'
import {
  compareAlertsNewestFirst,
  latestDetectedAt,
  mergeAlerts,
  showDetectionLatencyForRuleMode,
} from './alertsState.ts'

function alert(
  id: string,
  detected: string,
): Alert {
  const ts = asRfc3339UtcTimestamp(detected)
  return {
    alert_id: id,
    rule_id: 'r1',
    symbol: 'EUR/USD',
    triggered_at: ts,
    detected_at: ts,
    values: {},
  }
}

describe('alertsState', () => {
  it('deduplicates by alert_id when merging', () => {
    const a1 = alert('a1', '2026-12-12T10:00:00.000Z')
    const a1b = { ...a1, symbol: 'BTC/USD' }
    const a2 = alert('a2', '2026-12-12T11:00:00.000Z')
    const merged = mergeAlerts([a1, a2], [a1b])
    expect(merged).toHaveLength(2)
    expect(merged.find((x) => x.alert_id === 'a1')?.symbol).toBe('BTC/USD')
    expect(merged[0]?.alert_id).toBe('a2')
  })

  it('picks latest detected_at for incremental since', () => {
    const merged = mergeAlerts(
      [alert('a1', '2026-12-12T10:00:00.000Z')],
      [alert('a2', '2026-12-12T11:00:00.500Z')],
    )
    expect(latestDetectedAt(merged)).toBe('2026-12-12T11:00:00.500Z')
  })

  it('shows latency badge only for stream rules', () => {
    expect(showDetectionLatencyForRuleMode('stream')).toBe(true)
    expect(showDetectionLatencyForRuleMode('daily')).toBe(false)
    expect(showDetectionLatencyForRuleMode('news')).toBe(false)
    expect(showDetectionLatencyForRuleMode(undefined)).toBe(false)
  })

  it('sorts and picks latest by parsed time, not string compare', () => {
    const withFrac = alert('a-frac', '2026-12-12T10:00:00.5Z')
    const wholeSecond = alert('a-whole', '2026-12-12T10:00:00Z')
    expect(compareAlertsNewestFirst(withFrac, wholeSecond)).toBeLessThan(0)
    const merged = mergeAlerts([wholeSecond], [withFrac])
    expect(merged[0]?.alert_id).toBe('a-frac')
    expect(latestDetectedAt(merged)).toBe('2026-12-12T10:00:00.5Z')
  })

  it('tie-breaks equal timestamps by alert_id', () => {
    const a = alert('b-id', '2026-12-12T10:00:00Z')
    const b = alert('a-id', '2026-12-12T10:00:00Z')
    expect(compareAlertsNewestFirst(a, b)).toBeLessThan(0)
    expect(mergeAlerts([b], [a])[0]?.alert_id).toBe('b-id')
  })
})