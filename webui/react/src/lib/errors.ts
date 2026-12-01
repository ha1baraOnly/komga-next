export class ApiError extends Error {
  readonly status: number
  readonly code?: string

  constructor(message: string, status: number, code?: string) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.code = code
  }
}

interface ErrorPayload {
  message?: unknown
  error?: unknown
  code?: unknown
}

export async function toApiError(response: Response): Promise<ApiError> {
  let message = response.statusText || `Request failed with status ${response.status}`
  let code: string | undefined

  const contentType = response.headers.get('content-type') ?? ''
  if (contentType.includes('json')) {
    try {
      const payload = (await response.json()) as ErrorPayload
      if (typeof payload.message === 'string' && payload.message !== '') message = payload.message
      else if (typeof payload.error === 'string' && payload.error !== '') message = payload.error
      if (typeof payload.code === 'string' && payload.code !== '') code = payload.code
    } catch {
      // Keep the status text when the error body is not valid JSON.
    }
  }

  return new ApiError(message, response.status, code)
}

export function isUnauthorized(error: unknown): boolean {
  return error instanceof ApiError && error.status === 401
}

export function errorMessage(error: unknown, fallback: string): string {
  if (error instanceof Error && error.message !== '') return error.message
  return fallback
}
