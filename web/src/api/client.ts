import { ApiError, parseErrorResponse } from './errors.ts'
import { asCalendarDate, asRfc3339UtcTimestamp } from './dates.ts'
import { normalizeConditionForApi } from '../domain/normalize.ts'
import { findInvalidIndicator } from '../domain/rules.ts'
import { serializeCondition } from './serialize.ts'
import type {
  BacktestResponse,
  CreateRuleRequest,
  CreateRuleResponse,
  HealthResponse,
  ListAlertsResponse,
  ListRulesResponse,
  Rfc3339UtcTimestamp,
} from './types.ts'

export type ApiClientOptions = {
  baseUrl?: string
  fetchFn?: typeof fetch
}

function resolveBaseUrl(baseUrl?: string): string {
  return baseUrl ?? ''
}

async function handleResponse<T>(response: Response): Promise<T> {
  if (!response.ok) {
    throw await parseErrorResponse(response)
  }
  const contentType = response.headers.get('Content-Type') ?? ''
  if (!contentType.includes('application/json')) {
    throw new ApiError(response.status, {
      error: `expected JSON response, got ${contentType || 'unknown content type'}`,
    })
  }
  try {
    return (await response.json()) as T
  } catch {
    throw new ApiError(response.status, {
      error: 'response was not valid JSON',
    })
  }
}

export function createApiClient(options: ApiClientOptions = {}) {
  const base = resolveBaseUrl(options.baseUrl)
  const fetchFn = options.fetchFn ?? fetch

  return {
    async checkHealth(): Promise<HealthResponse> {
      const res = await fetchFn(`${base}/healthz`)
      return handleResponse<HealthResponse>(res)
    },

    async listRules(userId: string): Promise<ListRulesResponse> {
      const res = await fetchFn(
        `${base}/users/${encodeURIComponent(userId)}/rules`,
      )
      return handleResponse<ListRulesResponse>(res)
    },

    async createRule(
      userId: string,
      body: CreateRuleRequest,
    ): Promise<CreateRuleResponse> {
      const indicatorErr = findInvalidIndicator(body.condition)
      if (indicatorErr) {
        throw new ApiError(400, { error: indicatorErr })
      }
      const payload = {
        name: body.name,
        symbols: body.symbols,
        condition: serializeCondition(
          normalizeConditionForApi(body.condition),
        ),
      }
      const res = await fetchFn(
        `${base}/users/${encodeURIComponent(userId)}/rules`,
        {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(payload),
        },
      )
      if (res.status === 201) {
        return (await res.json()) as CreateRuleResponse
      }
      throw await parseErrorResponse(res)
    },

    async deleteRule(userId: string, ruleId: string): Promise<void> {
      const res = await fetchFn(
        `${base}/users/${encodeURIComponent(userId)}/rules/${encodeURIComponent(ruleId)}`,
        { method: 'DELETE' },
      )
      if (res.status === 204) {
        return
      }
      throw await parseErrorResponse(res)
    },

    async listAlerts(
      userId: string,
      since: Rfc3339UtcTimestamp,
    ): Promise<ListAlertsResponse> {
      const path = `${base}/users/${encodeURIComponent(userId)}/alerts?since=${encodeURIComponent(since)}`
      const res = await fetchFn(path)
      const data = await handleResponse<{ alerts: ListAlertsResponse['alerts'] }>(
        res,
      )
      return {
        alerts: data.alerts.map((a) => ({
          ...a,
          triggered_at: asRfc3339UtcTimestamp(a.triggered_at),
          detected_at: asRfc3339UtcTimestamp(a.detected_at),
        })),
      }
    },

    async runBacktest(
      userId: string,
      ruleId: string,
      days?: number,
    ): Promise<BacktestResponse> {
      let path = `${base}/users/${encodeURIComponent(userId)}/rules/${encodeURIComponent(ruleId)}/backtest`
      if (days !== undefined) {
        path += `?days=${encodeURIComponent(String(days))}`
      }
      const res = await fetchFn(path)
      const data = await handleResponse<BacktestResponse>(res)
      return {
        alerts: data.alerts.map((a) => ({
          ...a,
          triggered_at: asCalendarDate(a.triggered_at),
        })),
      }
    },
  }
}

export type ApiClient = ReturnType<typeof createApiClient>

export const api = createApiClient()

export const {
  checkHealth,
  listRules,
  createRule,
  deleteRule,
  listAlerts,
  runBacktest,
} = api

export { ApiError }