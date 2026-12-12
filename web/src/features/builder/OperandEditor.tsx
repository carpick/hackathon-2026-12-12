import type { IndicatorOperand, Interval, Operand } from '../../api/types.ts'
import {
  DAILY_INDICATOR_SUGGESTIONS,
  FIELD_SUGGESTIONS,
  INTERVALS,
  STREAM_INDICATORS,
} from './constants.ts'
import {
  defaultIndicatorOperand,
  indicatorOptionsForInterval,
  isStreamInterval,
  validateIndicatorParams,
} from './indicators.ts'
import { operandKind, type OperandKind } from './operandUtils.ts'

export function OperandEditor(props: {
  operand: Operand
  onChange: (next: Operand) => void
}) {
  const kind = operandKind(props.operand)

  return (
    <div className="flex min-w-0 flex-col gap-2 rounded-md border border-zinc-800 bg-zinc-950/80 p-2">
      <select
        className="w-full rounded border border-zinc-700 bg-zinc-900 px-2 py-1 text-xs text-zinc-100"
        value={kind}
        onChange={(e) => props.onChange(kindToDefault(e.target.value as OperandKind))}
        aria-label="Operand type"
      >
        <option value="value">Value</option>
        <option value="price">Price</option>
        <option value="indicator">Indicator</option>
        <option value="field">Field</option>
      </select>
      {kind === 'value' && 'value' in props.operand && (
        <ValueInput
          value={props.operand.value}
          onChange={(v) => props.onChange({ value: v })}
        />
      )}
      {kind === 'price' && (
        <p className="text-xs text-zinc-500">Latest tick / daily close</p>
      )}
      {kind === 'field' && 'field' in props.operand && (
        <FieldInput
          value={props.operand.field}
          onChange={(field) => props.onChange({ field })}
        />
      )}
      {kind === 'indicator' && 'indicator' in props.operand && (
        <IndicatorInput
          indicator={props.operand.indicator}
          onChange={(indicator) => props.onChange({ indicator })}
        />
      )}
    </div>
  )
}

function kindToDefault(kind: OperandKind): Operand {
  switch (kind) {
    case 'value':
      return { value: 0 }
    case 'price':
      return { price: {} }
    case 'field':
      return { field: FIELD_SUGGESTIONS[0] }
    case 'indicator':
      return { indicator: defaultIndicatorOperand() }
  }
}

function ValueInput(props: { value: number; onChange: (v: number) => void }) {
  return (
    <input
      type="number"
      step="any"
      className="w-full rounded border border-zinc-700 bg-zinc-900 px-2 py-1 font-mono text-sm tabular-nums text-zinc-100"
      value={Number.isFinite(props.value) ? props.value : ''}
      onChange={(e) => {
        const n = Number.parseFloat(e.target.value)
        if (!Number.isFinite(n)) {
          return
        }
        props.onChange(n)
      }}
      aria-label="Numeric value"
    />
  )
}

function FieldInput(props: { value: string; onChange: (v: string) => void }) {
  return (
    <div className="flex flex-col gap-1">
      <input
        list="field-suggestions"
        className="w-full rounded border border-zinc-700 bg-zinc-900 px-2 py-1 font-mono text-xs text-zinc-100"
        value={props.value}
        onChange={(e) => props.onChange(e.target.value)}
        spellCheck={false}
        aria-label="Fundamental field path"
      />
      <datalist id="field-suggestions">
        {FIELD_SUGGESTIONS.map((f) => (
          <option key={f} value={f} />
        ))}
      </datalist>
    </div>
  )
}

function IndicatorInput(props: {
  indicator: IndicatorOperand
  onChange: (ind: IndicatorOperand) => void
}) {
  const ind = props.indicator
  const stream = isStreamInterval(ind.interval)
  const validation = validateIndicatorParams(ind)

  const setInd = (patch: Partial<IndicatorOperand>) => {
    props.onChange({ ...ind, ...patch })
  }

  return (
    <div className="flex flex-col gap-2 text-xs">
      <label className="flex flex-col gap-1 text-zinc-400">
        Interval
        <select
          className="rounded border border-zinc-700 bg-zinc-900 px-2 py-1 text-zinc-100"
          value={ind.interval}
          onChange={(e) => {
            const interval = e.target.value as Interval
            const options = indicatorOptionsForInterval(interval)
            const name = options.includes(ind.name) ? ind.name : options[0]
            setInd({ interval, name: name ?? 'rsi' })
          }}
        >
          {INTERVALS.map((iv) => (
            <option key={iv} value={iv}>
              {iv}
            </option>
          ))}
        </select>
      </label>

      <label className="flex flex-col gap-1 text-zinc-400">
        Indicator
        {stream ? (
          <select
            className="rounded border border-zinc-700 bg-zinc-900 px-2 py-1 text-zinc-100"
            value={ind.name}
            onChange={(e) => setInd({ name: e.target.value })}
          >
            {STREAM_INDICATORS.map((n) => (
              <option key={n} value={n}>
                {n}
              </option>
            ))}
          </select>
        ) : (
          <>
            <input
              list="daily-indicators"
              className="rounded border border-zinc-700 bg-zinc-900 px-2 py-1 text-zinc-100"
              value={ind.name}
              onChange={(e) => setInd({ name: e.target.value })}
              spellCheck={false}
            />
            <datalist id="daily-indicators">
              {DAILY_INDICATOR_SUGGESTIONS.map((n) => (
                <option key={n} value={n} />
              ))}
            </datalist>
          </>
        )}
      </label>

      {ind.name === 'macd' ? (
        <div className="grid grid-cols-3 gap-2">
          <NumField
            label="Fast"
            value={ind.fast_period ?? 12}
            onChange={(fast_period) => setInd({ fast_period })}
          />
          <NumField
            label="Slow"
            value={ind.slow_period ?? 26}
            onChange={(slow_period) => setInd({ slow_period })}
          />
          <NumField
            label="Signal"
            value={ind.signal_period ?? 9}
            onChange={(signal_period) => setInd({ signal_period })}
          />
        </div>
      ) : ind.name === 'bbands' ? (
        <div className="grid grid-cols-2 gap-2">
          <NumField
            label="Period"
            value={ind.time_period ?? 20}
            onChange={(time_period) => setInd({ time_period })}
          />
          <NumField
            label="SD"
            value={ind.sd ?? 2}
            onChange={(sd) => setInd({ sd })}
          />
        </div>
      ) : (
        <NumField
          label="Period"
          value={ind.time_period ?? 14}
          onChange={(time_period) => setInd({ time_period })}
        />
      )}

      {(ind.name === 'macd' || ind.name === 'bbands') && (
        <label className="flex flex-col gap-1 text-zinc-400">
          Output (optional)
          <select
            className="rounded border border-zinc-700 bg-zinc-900 px-2 py-1 text-zinc-100"
            value={ind.output ?? ''}
            onChange={(e) => {
              const v = e.target.value
              setInd({ output: v === '' ? undefined : (v as IndicatorOperand['output']) })
            }}
          >
            <option value="">default</option>
            {ind.name === 'macd'
              ? (
                  <>
                    <option value="macd">macd</option>
                    <option value="macd_signal">macd_signal</option>
                    <option value="macd_hist">macd_hist</option>
                  </>
                )
              : (
                  <>
                    <option value="upper_band">upper_band</option>
                    <option value="middle_band">middle_band</option>
                    <option value="lower_band">lower_band</option>
                  </>
                )}
          </select>
        </label>
      )}

      {validation && (
        <p className="text-red-400" role="alert">
          {validation}
        </p>
      )}
    </div>
  )
}

function NumField(props: {
  label: string
  value: number
  onChange: (n: number) => void
}) {
  return (
    <label className="flex flex-col gap-1 text-zinc-400">
      {props.label}
      <input
        type="number"
        min={1}
        className="rounded border border-zinc-700 bg-zinc-900 px-2 py-1 font-mono tabular-nums text-zinc-100"
        value={props.value}
        onChange={(e) => {
          const n = Number.parseInt(e.target.value, 10)
          if (Number.isFinite(n)) props.onChange(n)
        }}
      />
    </label>
  )
}