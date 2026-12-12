import type { CalendarDate, Rfc3339UtcTimestamp } from './types.ts'

const CALENDAR_DATE_RE = /^\d{4}-\d{2}-\d{2}$/

/** Format an RFC 3339 UTC timestamp for display (locale-aware, UTC). */
export function formatRfc3339UtcTimestamp(
  ts: Rfc3339UtcTimestamp,
  locale?: string,
): string {
  const date = new Date(ts)
  if (Number.isNaN(date.getTime())) {
    return ts
  }
  return new Intl.DateTimeFormat(locale ?? undefined, {
    dateStyle: 'medium',
    timeStyle: 'medium',
    timeZone: 'UTC',
  }).format(date)
}

/** Format a backtest calendar date for display. */
export function formatCalendarDate(
  d: CalendarDate,
  locale?: string,
): string {
  if (!CALENDAR_DATE_RE.test(d)) {
    return d
  }
  const [y, m, day] = d.split('-').map((part) => Number(part))
  const date = new Date(Date.UTC(y!, m! - 1, day!))
  return new Intl.DateTimeFormat(locale ?? undefined, {
    dateStyle: 'medium',
    timeZone: 'UTC',
  }).format(date)
}

export function asRfc3339UtcTimestamp(raw: string): Rfc3339UtcTimestamp {
  return raw as Rfc3339UtcTimestamp
}

export function asCalendarDate(raw: string): CalendarDate {
  return raw as CalendarDate
}

/** Default `since` for alert list queries when no cursor exists yet. */
export const ALERTS_QUERY_EPOCH: Rfc3339UtcTimestamp = asRfc3339UtcTimestamp(
  '1970-01-01T00:00:00.000Z',
)