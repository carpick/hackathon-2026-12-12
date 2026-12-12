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
      if (method === 'POST' && url.endsWith('/rules')) {
        return jsonResponse({ rule_id: 'rule-created-by-qa' }, 201)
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

  async function switchWorkspace(toUserId: string) {
    const triggers = screen.getAllByRole('button', { name: /^Workspace /i })
    const trigger = triggers[0]
    if (!trigger) {
      throw new Error('Workspace switcher trigger not found')
    }
    fireEvent.click(trigger)
    const input = await screen.findByLabelText(/switch or add user/i)
    fireEvent.change(input, { target: { value: toUserId } })
    fireEvent.click(screen.getByRole('button', { name: /^Switch$/i }))
    await waitFor(() => {
      expect(
        screen.getByRole('button', { name: `Workspace ${toUserId}` }),
      ).toBeTruthy()
    })
  }

  it('drops the rule-created banner when the user changes', async () => {
    render(<App />)
    await waitFor(() => {
      expect(
        screen.getByRole('button', { name: /Workspace trader-1/i }),
      ).toBeTruthy()
    })

    await switchWorkspace('qa-ui-1')

    fireEvent.click(screen.getByRole('button', { name: /Rule Builder/i }))
    fireEvent.click(screen.getByRole('button', { name: /Daily Trend/i }))
    fireEvent.click(screen.getByRole('button', { name: /Create rule/i }))

    await waitFor(() => {
      expect(screen.getByText(/Rule created:/)).toBeTruthy()
    })
    expect(
      fetchMock.mock.calls.some(
        (c) =>
          requestMethod(c[0] as RequestInfo, c[1] as RequestInit) === 'POST' &&
          requestUrl(c[0] as RequestInfo).includes('/users/qa-ui-1/rules'),
      ),
    ).toBe(true)

    await switchWorkspace('trader-1')
    expect(screen.queryByText(/Rule created:/)).toBeNull()
    expect(screen.queryByText('rule-created-by-qa')).toBeNull()
  })
})