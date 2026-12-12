import { describe, expect, it } from 'vitest'
import { serializeCondition } from '../../api/serialize.ts'
import { listPresets } from './presets.ts'

describe('trader presets', () => {
  it('serializes without unknown keys', () => {
    for (const preset of listPresets()) {
      const json = serializeCondition(preset.request.condition)
      expect(JSON.stringify(json)).not.toMatch(/undefined/)
    }
  })

  it('includes core presets when news is disabled', () => {
    const ids = listPresets().map((p) => p.id)
    expect(ids).toContain('stream-breakout-rsi')
    expect(ids).toContain('crypto-momentum')
    expect(ids).not.toContain('breaking-news')
  })
})