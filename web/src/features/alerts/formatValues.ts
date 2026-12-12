import type { AlertValues } from '../../api/types.ts'

const numericDisplay = new Intl.NumberFormat('en-US', {
  maximumSignificantDigits: 8,
  notation: 'standard',
})

/** Format a numeric alert value without scientific notation. */
export function formatAlertNumber(raw: number): string {
  if (Number.isInteger(raw)) {
    return String(raw)
  }
  return numericDisplay.format(raw)
}

/** Display chips for alert `values` objects from the API. */
export function formatValueChips(values: AlertValues): { key: string; text: string }[] {
  return Object.entries(values).map(([key, raw]) => {
    let text: string
    if (raw === null) {
      text = 'null'
    } else if (typeof raw === 'number') {
      text = formatAlertNumber(raw)
    } else {
      text = String(raw)
    }
    return { key, text }
  })
}