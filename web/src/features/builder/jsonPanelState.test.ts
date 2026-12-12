import { describe, expect, it } from 'vitest'
import { jsonPanelDisplayText } from './jsonPanelState.ts'

describe('jsonPanelDisplayText', () => {
  it('shows canonical when not dirty', () => {
    const r = jsonPanelDisplayText({
      dirty: false,
      draftText: '{"stale":true}',
      canonical: '{"fresh":true}',
      revisionWhenDirty: 1,
      visualRevision: 2,
    })
    expect(r).toEqual({
      text: '{"fresh":true}',
      staleVisualEdits: false,
    })
  })

  it('flags stale draft when visual revision advanced', () => {
    const r = jsonPanelDisplayText({
      dirty: true,
      draftText: '{"stale":true}',
      canonical: '{"fresh":true}',
      revisionWhenDirty: 1,
      visualRevision: 2,
    })
    expect(r).toEqual({
      text: '{"fresh":true}',
      staleVisualEdits: true,
    })
  })
})