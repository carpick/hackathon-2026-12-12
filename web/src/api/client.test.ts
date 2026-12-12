import { describe, expect, it, vi } from 'vitest'
import { asRfc3339UtcTimestamp } from './dates.ts'
import { ApiError, createApiClient } from './client.ts'

function jsonResponse(body: unknown, status: number): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  })
}

describe('createApiClient', () => {
  it('checkHealth parses 200', async () => {
    const fetchFn = vi.fn().mockResolvedValue(jsonResponse({ status: 'ok' }, 200))
    const client = createApiClient({ fetchFn })
    await expect(client.checkHealth()).resolves.toEqual({ status: 'ok' })
    expect(fetchFn).toHaveBeenCalledWith('/healthz')
  })

  it('createRule handles 201', async () => {
    const fetchFn = vi
      .fn()
      .mockResolvedValue(jsonResponse({ rule_id: 'r1' }, 201))
    const client = createApiClient({ fetchFn })
    const id = await client.createRule('u1', {
      name: 'n',
      symbols: ['EUR/USD'],
      condition: {
        left: { price: {} },
        op: 'gt',
        right: { value: 1 },
      },
    })
    expect(id).toEqual({ rule_id: 'r1' })
    const [, init] = fetchFn.mock.calls[0] as [string, RequestInit]
    expect(init?.method).toBe('POST')
    const sent = JSON.parse(String(init?.body)) as { condition: { op: string } }
    expect(sent.condition.op).toBe('gt')
  })

  it('deleteRule handles 204 without json', async () => {
    const fetchFn = vi.fn().mockResolvedValue(new Response(null, { status: 204 }))
    const client = createApiClient({ fetchFn })
    await client.deleteRule('u1', 'r1')
    expect(fetchFn).toHaveBeenCalledWith('/users/u1/rules/r1', {
      method: 'DELETE',
    })
  })

  it('rejects createRule with invalid indicator params client-side', async () => {
    const fetchFn = vi.fn()
    const client = createApiClient({ fetchFn })
    await expect(
      client.createRule('u1', {
        name: 'n',
        symbols: ['EUR/USD'],
        condition: {
          left: {
            indicator: { name: 'rsi', interval: '5min', time_period: 0 },
          },
          op: 'lt',
          right: { value: 1 },
        },
      }),
    ).rejects.toMatchObject({
      status: 400,
      message: 'time_period must be greater than 0',
    })
    expect(fetchFn).not.toHaveBeenCalled()
  })

  it('parses ApiError from 400', async () => {
    const fetchFn = vi
      .fn()
      .mockResolvedValue(jsonResponse({ error: 'condition.op: bad' }, 400))
    const client = createApiClient({ fetchFn })
    await expect(
      client.createRule('u1', {
        name: 'n',
        symbols: ['EUR/USD'],
        condition: {
          left: { price: {} },
          op: 'gt',
          right: { value: 1 },
        },
      }),
    ).rejects.toMatchObject({
      status: 400,
      message: 'condition.op: bad',
    } satisfies Partial<ApiError>)
  })

  it('parses 404 error verbatim', async () => {
    const fetchFn = vi
      .fn()
      .mockResolvedValue(jsonResponse({ error: 'rule not found' }, 404))
    const client = createApiClient({ fetchFn })
    await expect(client.deleteRule('u1', 'missing')).rejects.toEqual(
      expect.objectContaining({
        body: { error: 'rule not found' },
      }),
    )
  })

  it('listAlerts encodes since query', async () => {
    const fetchFn = vi.fn().mockResolvedValue(
      jsonResponse(
        {
          alerts: [
            {
              alert_id: 'a1',
              rule_id: 'r1',
              symbol: 'EUR/USD',
              triggered_at: '2026-12-12T15:00:00.480Z',
              detected_at: '2026-12-12T15:00:01.000Z',
              values: {},
            },
          ],
        },
        200,
      ),
    )
    const client = createApiClient({ fetchFn })
    await client.listAlerts(
      'u1',
      asRfc3339UtcTimestamp('2026-12-12T15:00:00.480Z'),
    )
    expect(fetchFn).toHaveBeenCalledWith(
      '/users/u1/alerts?since=2026-12-12T15%3A00%3A00.480Z',
    )
  })

  it('checkHealth throws ApiError on non-JSON 200', async () => {
    const fetchFn = vi.fn().mockResolvedValue(
      new Response('<html></html>', {
        status: 200,
        headers: { 'Content-Type': 'text/html' },
      }),
    )
    const client = createApiClient({ fetchFn })
    await expect(client.checkHealth()).rejects.toBeInstanceOf(ApiError)
  })

  it('runBacktest encodes days query', async () => {
    const fetchFn = vi
      .fn()
      .mockResolvedValue(
        jsonResponse(
          {
            alerts: [
              {
                symbol: 'EUR/USD',
                triggered_at: '2026-12-10',
                values: { price: 1.1 },
              },
            ],
          },
          200,
        ),
      )
    const client = createApiClient({ fetchFn })
    const res = await client.runBacktest('u1', 'r1', 14)
    expect(fetchFn).toHaveBeenCalledWith(
      '/users/u1/rules/r1/backtest?days=14',
    )
    expect(res.alerts[0]?.triggered_at).toBe('2026-12-10')
  })
})