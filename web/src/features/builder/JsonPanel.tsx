import { useState } from 'react'
import { serializeCondition } from '../../api/serialize.ts'
import type { Condition } from '../../api/types.ts'
import { parseConditionJson } from './conditionParse.ts'
import { jsonPanelDisplayText } from './jsonPanelState.ts'

export function JsonPanel(props: {
  condition: Condition
  visualRevision: number
  onApply: (condition: Condition) => void
}) {
  const [open, setOpen] = useState(false)
  const [draftText, setDraftText] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [dirty, setDirty] = useState(false)
  const [revisionWhenDirty, setRevisionWhenDirty] = useState(0)

  const canonical = JSON.stringify(serializeCondition(props.condition), null, 2)
  const { text: displayText, staleVisualEdits } = jsonPanelDisplayText({
    dirty,
    draftText,
    canonical,
    revisionWhenDirty,
    visualRevision: props.visualRevision,
  })

  const syncFromVisual = () => {
    setDraftText(canonical)
    setError(null)
    setDirty(false)
  }

  const tryApply = () => {
    const result = parseConditionJson(displayText)
    if (result.error || !result.condition) {
      setError(result.error ?? 'invalid condition')
      return
    }
    setError(null)
    setDirty(false)
    props.onApply(result.condition)
  }

  if (!open) {
    return (
      <button
        type="button"
        className="text-sm text-emerald-400 hover:underline"
        onClick={() => {
          setOpen(true)
          setDirty(false)
          setDraftText(canonical)
        }}
      >
        Show JSON preview / raw editor
      </button>
    )
  }

  return (
    <section className="rounded-xl border border-zinc-800 bg-zinc-950/50 p-4">
      <div className="mb-2 flex flex-wrap items-center justify-between gap-2">
        <h3 className="text-sm font-semibold text-zinc-200">Condition JSON</h3>
        <div className="flex flex-wrap gap-2">
          <button
            type="button"
            className="text-xs text-zinc-400 hover:text-zinc-200"
            onClick={syncFromVisual}
          >
            Reset from builder
          </button>
          <button
            type="button"
            className="text-xs text-zinc-400 hover:text-zinc-200"
            onClick={() => setOpen(false)}
          >
            Hide
          </button>
        </div>
      </div>
      <p className="mb-2 text-xs text-zinc-500">
        The visual tree is the source of truth until you apply valid JSON below.
      </p>
      {staleVisualEdits && (
        <p className="mb-2 text-xs text-amber-300/90" role="status">
          Visual edits updated the condition — draft JSON was reset to match the
          builder.
        </p>
      )}
      <textarea
        className="h-48 w-full resize-y rounded-md border border-zinc-700 bg-zinc-900 p-3 font-mono text-xs text-zinc-100"
        value={displayText}
        spellCheck={false}
        onChange={(e) => {
          setDraftText(e.target.value)
          setDirty(true)
          setRevisionWhenDirty(props.visualRevision)
          setError(null)
        }}
        aria-label="Raw condition JSON"
      />
      {error && (
        <p className="mt-2 text-sm text-red-400" role="alert">
          {error}
        </p>
      )}
      <button
        type="button"
        className="mt-3 rounded-md bg-zinc-800 px-3 py-1.5 text-sm text-zinc-100 hover:bg-zinc-700"
        onClick={tryApply}
      >
        Apply JSON to builder
      </button>
    </section>
  )
}