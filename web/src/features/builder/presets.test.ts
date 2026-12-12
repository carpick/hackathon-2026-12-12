import { describe, expect, it } from 'vitest'
import { serializeCondition } from '../../api/serialize.ts'
import { computeRuleMode } from '../../domain/rules.ts'
import { applyPreset, listPresets } from './presets.ts'

describe('trader presets', () => {
  it('serializes without unknown keys', () => {
    for (const preset of listPresets()) {
      const json = serializeCondition(preset.request.condition)
      expect(JSON.stringify(json)).not.toMatch(/undefined/)
    }
  })

  it('includes core presets', () => {
    const ids = listPresets().map((p) => p.id)
    expect(ids).toContain('stream-breakout-rsi')
    expect(ids).toContain('crypto-momentum')
  })

  it('ships the one-click News preset by default (level 9 UI-02)', () => {
    const ids = listPresets().map((p) => p.id)
    expect(ids).toContain('breaking-news')
    const req = applyPreset('breaking-news')
    expect(req?.symbols).toEqual(['TSLA'])
    expect(req && computeRuleMode(req.condition)).toBe('news')
  })
})
