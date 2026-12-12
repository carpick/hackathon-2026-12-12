import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import App from '../../App.tsx'

function jsonResponse(body: unknown, status: number): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  })
}

function requestUrl(input: RequestInfo | URL): string {
  if (typeof input === 'string') return input
  if (input instanceof URL) return `${input.pathname}${input.search}`
  return input.url
}

function requestMethod(input: RequestInfo | URL, init?: RequestInit): string {
  if (init?.method) return init.method
  if (typeof input !== 'string' && 'method' in input) return input.method
  return 'GET'
}

const streamPriceRule = {
  rule_id: 'rule-stream',
  name: 'Price pop',
  symbols: ['EUR/USD'],
  condition: {
    left: { price: {} },
    op: 'gt',
    right: { value: 1.0 },
  },
}

describe('dashboard integration', () => {
  const fetchMock = vi.fn(
    async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = requestUrl(input)
      const method = requestMethod(input, init)
      if (url.includes('/healthz')) {
        return jsonResponse({ status: 'ok' }, 200)
      }
      if (url.includes('/backtest')) {
        return jsonResponse(
          {
            alerts: [
              {
                symbol: 'EUR/USD',
                triggered_at: '2026-12-10',
                values: { price: 1.05 },
              },
            ],
          },
          200,
        )
      }
      if (method === 'DELETE' && url.includes('/rules/')) {
        return new Response(null, { status: 204 })
      }
      if (url.endsWith('/rules') && method === 'GET') {
        return jsonResponse({ rules: [streamPriceRule] }, 200)
      }
      if (url.includes('/alerts')) {
        return jsonResponse({ alerts: [] }, 200)
      }
      return jsonResponse({ error: `unexpected ${method} ${url}` }, 500)
    },
  )

  beforeEach(() => {
    fetchMock.mockClear()
    vi.stubGlobal('fetch', fetchMock)
    vi.stubGlobal('confirm', () => true)
  })

  afterEach(() => {
    vi.unstubAllGlobals()
  })

  it('lists rules, runs backtest, polls alerts, deletes rule', async () => {
    render(<App />)

    await waitFor(() => {
      expect(screen.getByText('Price pop')).toBeTruthy()
    })

    fireEvent.click(screen.getByRole('button', { name: /Backtest \(30d\)/i }))
    await waitFor(() => {
      expect(screen.getByRole('dialog')).toBeTruthy()
    })

    fireEvent.click(screen.getByRole('button', { name: /Run backtest/i }))

    await waitFor(() => {
      expect(
        fetchMock.mock.calls.some((c) =>
          String(requestUrl(c[0] as RequestInfo)).includes('/backtest'),
        ),
      ).toBe(true)
    })

    await waitFor(() => {
      expect(screen.getByText(/trading days/i)).toBeTruthy()
    })

    expect(screen.getByText('Live alerts')).toBeTruthy()

    fireEvent.click(screen.getByRole('button', { name: /^Delete$/i }))
    await waitFor(() => {
      expect(screen.queryByText('Price pop')).toBeNull()
    })
  })
})