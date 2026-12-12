import { X } from 'lucide-react'
import { useState } from 'react'
import { EVAL_HINT, SYMBOL_CHIPS } from './constants.ts'
import { hasEvalSymbol } from './symbols.ts'

export function SymbolInput(props: {
  symbols: string[]
  onChange: (symbols: string[]) => void
}) {
  const [draft, setDraft] = useState('')
  const showEvalHint = hasEvalSymbol(props.symbols)

  const addSymbol = (raw: string) => {
    const sym = raw.trim()
    if (!sym) return
    if (props.symbols.includes(sym)) {
      setDraft('')
      return
    }
    props.onChange([...props.symbols, sym])
    setDraft('')
  }

  return (
    <div className="flex flex-col gap-2">
      <div className="flex flex-wrap gap-1">
        {SYMBOL_CHIPS.map((chip) => (
          <button
            key={chip}
            type="button"
            className="rounded-full border border-zinc-700 px-2 py-0.5 text-xs text-zinc-300 hover:bg-zinc-800"
            onClick={() => addSymbol(chip)}
          >
            {chip}
          </button>
        ))}
      </div>
      <div className="flex flex-wrap gap-2 rounded-md border border-zinc-800 bg-zinc-950/60 p-2">
        {props.symbols.map((sym) => (
          <span
            key={sym}
            className="inline-flex items-center gap-1 rounded-full bg-zinc-800 px-2 py-0.5 font-mono text-xs text-zinc-100"
          >
            {sym}
            <button
              type="button"
              className="text-zinc-400 hover:text-zinc-200"
              aria-label={`Remove ${sym}`}
              onClick={() =>
                props.onChange(props.symbols.filter((s) => s !== sym))
              }
            >
              <X className="h-3 w-3" />
            </button>
          </span>
        ))}
        <input
          className="min-w-[8rem] flex-1 bg-transparent text-sm text-zinc-100 outline-none"
          value={draft}
          placeholder="Add symbol…"
          onChange={(e) => setDraft(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === 'Enter' || e.key === ',') {
              e.preventDefault()
              addSymbol(draft)
            }
          }}
          onBlur={() => addSymbol(draft)}
          spellCheck={false}
          aria-label="Symbol"
        />
      </div>
      {showEvalHint && (
        <p className="text-xs leading-relaxed text-amber-300/90" role="note">
          {EVAL_HINT}
        </p>
      )}
    </div>
  )
}