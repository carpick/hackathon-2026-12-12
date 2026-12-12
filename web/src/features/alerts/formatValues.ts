import type { AlertValues } from '../../api/types.ts'

/** Display chips for alert `values` objects from the API. */
export function formatValueChips(values: AlertValues): { key: string; text: string }[] {
  return Object.entries(values).map(([key, raw]) => {
    let text: string
    if (raw === null) {
      text = 'null'
    } else if (typeof raw === 'number') {
      text = Number.isInteger(raw) ? String(raw) : raw.toPrecision(4)
    } else {
      text = String(raw)
    }
    return { key, text }
  })
}