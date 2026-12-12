import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { useState } from 'react'
import { describe, expect, it } from 'vitest'
import type { Condition } from '../../api/types.ts'
import { ensureRootGroup } from './ast.ts'
import { JsonPanel } from './JsonPanel.tsx'

function Harness() {
  const [condition, setCondition] = useState<Condition>(() =>
    ensureRootGroup({
      left: { price: {} },
      op: 'gt',
      right: { value: 1 },
    }),
  )
  const [visualRevision, setVisualRevision] = useState(0)
  return (
    <div>
      <button
        type="button"
        onClick={() => {
          setCondition(
            ensureRootGroup({
              left: { price: {} },
              op: 'gt',
              right: { value: 99 },
            }),
          )
          setVisualRevision((v) => v + 1)
        }}
      >
        visual-edit
      </button>
      <JsonPanel
        condition={condition}
        visualRevision={visualRevision}
        onApply={setCondition}
      />
    </div>
  )
}

describe('JsonPanel', () => {
  it('resets stale JSON when the visual condition changes while dirty', async () => {
    render(<Harness />)

    fireEvent.click(screen.getByRole('button', { name: /show json preview/i }))
    const area = screen.getByRole('textbox', {
      name: /raw condition json/i,
    }) as HTMLTextAreaElement

    fireEvent.change(area, {
      target: {
        value: '{"left":{"price":{}},"op":"gt","right":{"value":2}}',
      },
    })

    fireEvent.click(screen.getByRole('button', { name: 'visual-edit' }))

    await waitFor(() => {
      expect(screen.getByText(/draft JSON was reset/i)).toBeTruthy()
    })
    expect(area.value).toContain('"value": 99')
  })
})