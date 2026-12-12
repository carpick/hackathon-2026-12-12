import { ALERTS_QUERY_EPOCH } from '../../api/dates.ts'
import type { Alert, Rfc3339UtcTimestamp } from '../../api/types.ts'
import type { RuleMode } from '../../domain/rules.ts'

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
  const ta = Date.parse(a.detected_at)
  const tb = Date.parse(b.detected_at)
  if (!Number.isNaN(ta) && !Number.isNaN(tb) && ta !== tb) {
    return tb - ta
  }
  if (!Number.isNaN(ta) && Number.isNaN(tb)) {
    return -1
  }
  if (Number.isNaN(ta) && !Number.isNaN(tb)) {
    return 1
  }
  return b.alert_id.localeCompare(a.alert_id)
}

/** `since` for the next incremental poll (`detected_at >= since`). */
export function latestDetectedAt(alerts: Alert[]): Rfc3339UtcTimestamp | undefined {
  if (alerts.length === 0) {
    return undefined
  }
  let newest = alerts[0]!
  for (const a of alerts) {
    if (compareAlertsNewestFirst(a, newest) < 0) {
      newest = a
    }
  }
  return newest.detected_at
}

/** Required API `since` for initial load vs incremental poll. */
export function alertsSinceForQuery(
  incremental: boolean,
  alerts: Alert[],
): Rfc3339UtcTimestamp {
  if (incremental) {
    return latestDetectedAt(alerts) ?? ALERTS_QUERY_EPOCH
  }
  return ALERTS_QUERY_EPOCH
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
  mode: RuleMode | undefined,
): boolean {
  return mode === 'stream'
}

export function formatLatencyBadge(ms: number): string {
  if (ms < 1000) {
    return `${ms} ms`
  }
  return `${(ms / 1000).toFixed(2)} s`
}