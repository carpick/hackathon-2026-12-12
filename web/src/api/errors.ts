import type { ErrorBody } from './types.ts'

export class ApiError extends Error {
  readonly status: number
  readonly body: ErrorBody

  constructor(status: number, body: ErrorBody) {
    super(body.error)
    this.name = 'ApiError'
    this.status = status
    this.body = body
  }
}

export async function parseErrorResponse(
  response: Response,
): Promise<ApiError> {
  let body: ErrorBody
  try {
    const json: unknown = await response.json()
    if (
      typeof json === 'object' &&
      json !== null &&
      'error' in json &&
      typeof (json as ErrorBody).error === 'string'
    ) {
      body = { error: (json as ErrorBody).error }
    } else {
      body = { error: response.statusText || 'request failed' }
    }
  } catch {
    body = { error: response.statusText || 'request failed' }
  }
  return new ApiError(response.status, body)
}