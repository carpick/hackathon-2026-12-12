import type { Alert, Rfc3339UtcTimestamp } from '../../api/types.ts'

/** Merge incremental poll results; newest `detected_at` first. */
export function mergeAlerts(
  existing: Alert[],
  incoming: Alert[],
): Alert[] {
  const byId = new Map<string, Alert>()
  for (const a of existing) {
    byId.set(a.alert_id, a)
  }
  for (const a of incoming) {
    byId.set(a.alert_id, a)
  }
  return [...byId.values()].sort(compareAlertsNewestFirst)
}

export function compareAlertsNewestFirst(a: Alert, b: Alert): number {
  return b.detected_at.localeCompare(a.detected_at)
}

/** `since` for the next incremental poll (`detected_at >= since`). */
export function latestDetectedAt(alerts: Alert[]): Rfc3339UtcTimestamp | undefined {
  if (alerts.length === 0) {
    return undefined
  }
  let max = alerts[0]!.detected_at
  for (const a of alerts) {
    if (a.detected_at > max) {
      max = a.detected_at
    }
  }
  return max
}

export type TimeWindow = '1h' | '24h' | 'all'

export function filterAlertsByTimeWindow(
  alerts: Alert[],
  window: TimeWindow,
  nowMs: number = Date.now(),
): Alert[] {
  if (window === 'all') {
    return alerts
  }
  const ms =
    window === '1h' ? 60 * 60 * 1000 : 24 * 60 * 60 * 1000
  const cutoff = nowMs - ms
  return alerts.filter((a) => {
    const t = Date.parse(a.detected_at)
    return !Number.isNaN(t) && t >= cutoff
  })
}

/** Detection latency in milliseconds (stream alerts only in UI). */
export function detectionLatencyMs(
  triggeredAt: Rfc3339UtcTimestamp,
  detectedAt: Rfc3339UtcTimestamp,
): number | null {
  const t0 = Date.parse(triggeredAt)
  const t1 = Date.parse(detectedAt)
  if (Number.isNaN(t0) || Number.isNaN(t1)) {
    return null
  }
  return Math.max(0, t1 - t0)
}

export function showDetectionLatencyForRuleMode(
  mode: 'stream' | 'daily' | undefined,
): boolean {
  return mode === 'stream'
}

export function formatLatencyBadge(ms: number): string {
  if (ms < 1000) {
    return `${ms} ms`
  }
  return `${(ms / 1000).toFixed(2)} s`
}