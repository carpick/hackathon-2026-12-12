import { ENABLE_NEWS_RULES } from '../../config.ts'
import type { Condition, CreateRuleRequest } from '../../api/types.ts'

export type TraderPreset = {
  id: string
  label: string
  description: string
  request: CreateRuleRequest
  requiresNews?: boolean
}

const streamBreakoutRsi: CreateRuleRequest = {
  name: 'Stream Breakout + RSI',
  symbols: ['EUR/USD'],
  condition: {
    all: [
      {
        left: { price: {} },
        op: 'crosses_above',
        right: { value: 1.085 },
      },
      {
        left: {
          indicator: { name: 'rsi', interval: '5min', time_period: 14 },
        },
        op: 'lt',
        right: { value: 40 },
      },
    ],
  },
}

const cryptoMomentum: CreateRuleRequest = {
  name: 'Crypto Momentum',
  symbols: ['BTC/USD'],
  condition: {
    left: { price: {} },
    op: 'crosses_above',
    right: { value: 90_000 },
  },
}

const dailyTrend: CreateRuleRequest = {
  name: 'Daily Trend',
  symbols: ['AAPL'],
  condition: {
    left: { price: {} },
    op: 'gt',
    right: {
      indicator: { name: 'sma', interval: '1day', time_period: 20 },
    },
  },
}

const valuationEarnings: CreateRuleRequest = {
  name: 'Valuation & Earnings',
  symbols: ['AAPL'],
  condition: {
    all: [
      {
        left: { field: 'statistics.valuations_metrics.trailing_pe' },
        op: 'lt',
        right: { value: 35 },
      },
      {
        left: { field: 'earnings.earnings.0.surprise_prc' },
        op: 'gt',
        right: { value: 0 },
      },
    ],
  },
}

const breakingNews: CreateRuleRequest = {
  name: 'Breaking News',
  symbols: ['TSLA'],
  condition: { news: {} },
}

const ALL_PRESETS: TraderPreset[] = [
  {
    id: 'stream-breakout-rsi',
    label: 'Stream Breakout + RSI',
    description: 'EUR/USD — price crosses above 1.085 AND RSI(5m,14) < 40',
    request: streamBreakoutRsi,
  },
  {
    id: 'crypto-momentum',
    label: 'Crypto Momentum',
    description: 'BTC/USD — price crosses above 90,000',
    request: cryptoMomentum,
  },
  {
    id: 'daily-trend',
    label: 'Daily Trend',
    description: 'AAPL — price > SMA(1day, 20)',
    request: dailyTrend,
  },
  {
    id: 'valuation-earnings',
    label: 'Valuation & Earnings',
    description:
      'AAPL — trailing P/E < 35 AND earnings surprise > 0',
    request: valuationEarnings,
  },
  {
    id: 'breaking-news',
    label: 'Breaking News',
    description: 'TSLA — symbol news alert (optional keyword)',
    request: breakingNews,
    requiresNews: true,
  },
]

export function listPresets(): TraderPreset[] {
  return ALL_PRESETS.filter((p) => !p.requiresNews || ENABLE_NEWS_RULES)
}

export function presetCondition(id: string): Condition | undefined {
  const preset = ALL_PRESETS.find((p) => p.id === id)
  if (!preset) return undefined
  if (preset.requiresNews && !ENABLE_NEWS_RULES) return undefined
  return structuredClone(preset.request.condition)
}

export function applyPreset(id: string): CreateRuleRequest | undefined {
  const preset = ALL_PRESETS.find((p) => p.id === id)
  if (!preset) return undefined
  if (preset.requiresNews && !ENABLE_NEWS_RULES) return undefined
  return structuredClone(preset.request)
}

/** Bodies for Go validation tests (enabled presets only). */
export function presetCreateBodiesForValidation(): CreateRuleRequest[] {
  return listPresets().map((p) => structuredClone(p.request))
}