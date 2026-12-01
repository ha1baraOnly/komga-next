import { ApiError, toApiError } from '@/lib/errors'
import { apiUrl } from '@/lib/urls'

export type QueryScalar = string | number | boolean
export type QueryValue = QueryScalar | null | undefined | readonly QueryScalar[]

export interface BasicAuthCredentials {
  username: string
  password: string
}

export interface ApiRequestOptions {
  method?: 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE'
  body?: unknown
  headers?: HeadersInit
  query?: Record<string, QueryValue>
  auth?: BasicAuthCredentials
  signal?: AbortSignal
  timeoutMs?: number
  /** Login and claim calls keep their 401 in the form instead of bouncing to the login screen. */
  skipUnauthorizedHandling?: boolean
}

let unauthorizedHandler: (() => void) | undefined

export function setUnauthorizedHandler(handler: (() => void) | undefined): void {
  unauthorizedHandler = handler
}

export function encodeBasicAuth(credentials: BasicAuthCredentials): string {
  const bytes = new TextEncoder().encode(`${credentials.username}:${credentials.password}`)
  let binary = ''
  for (const byte of bytes) binary += String.fromCharCode(byte)
  return `Basic ${btoa(binary)}`
}

function buildQuery(query: Record<string, QueryValue> | undefined): string {
  if (!query) return ''
  const params = new URLSearchParams()
  for (const [key, value] of Object.entries(query)) {
    if (value === undefined || value === null) continue
    if (Array.isArray(value)) {
      for (const item of value) params.append(key, String(item))
    } else {
      params.set(key, String(value))
    }
  }
  const serialized = params.toString()
  return serialized === '' ? '' : `?${serialized}`
}

function buildHeaders(options: ApiRequestOptions, hasJsonBody: boolean): Headers {
  const headers = new Headers(options.headers)
  if (!headers.has('Accept')) headers.set('Accept', 'application/json')
  headers.set('X-Requested-With', 'XMLHttpRequest')
  if (hasJsonBody) headers.set('Content-Type', 'application/json')
  if (options.auth) headers.set('Authorization', encodeBasicAuth(options.auth))
  return headers
}

function withTimeout(signal: AbortSignal | undefined, timeoutMs: number | undefined): AbortSignal | undefined {
  if (timeoutMs === undefined) return signal
  const timeout = AbortSignal.timeout(timeoutMs)
  if (!signal) return timeout
  return AbortSignal.any([signal, timeout])
}

function requestUrl(pathOrUrl: string): string {
  return /^https?:\/\//i.test(pathOrUrl) ? pathOrUrl : apiUrl(pathOrUrl)
}

async function performRequest(pathOrUrl: string, options: ApiRequestOptions): Promise<Response> {
  const method = options.method ?? 'GET'
  const isFormData = typeof FormData !== 'undefined' && options.body instanceof FormData
  const hasJsonBody = options.body !== undefined && !isFormData
  const headers = buildHeaders(options, hasJsonBody)

  let response: Response
  try {
    response = await fetch(requestUrl(pathOrUrl) + buildQuery(options.query), {
      method,
      headers,
      body: hasJsonBody ? JSON.stringify(options.body) : (options.body as BodyInit | undefined),
      credentials: 'include',
      signal: withTimeout(options.signal, options.timeoutMs),
    })
  } catch (error) {
    if (error instanceof DOMException && error.name === 'TimeoutError') {
      throw new ApiError('The request timed out', 0, 'timeout')
    }
    throw error
  }

  if (!response.ok) {
    if (response.status === 401 && !options.skipUnauthorizedHandling) unauthorizedHandler?.()
    throw await toApiError(response)
  }

  return response
}

export async function apiRequest<T>(path: string, options: ApiRequestOptions = {}): Promise<T> {
  const response = await performRequest(path, options)

  if (response.status === 204) return undefined as T

  const contentType = response.headers.get('content-type') ?? ''
  if (contentType.includes('application/json')) return (await response.json()) as T
  return (await response.text()) as T
}

export async function apiBlobRequest(pathOrUrl: string, options: Omit<ApiRequestOptions, 'method' | 'body'> = {}): Promise<Blob> {
  const headers = new Headers(options.headers)
  if (!headers.has('Accept')) headers.set('Accept', '*/*')
  const response = await performRequest(pathOrUrl, {
    ...options,
    headers,
    method: 'GET',
  })
  return response.blob()
}

export const http = {
  get: <T>(path: string, options: Omit<ApiRequestOptions, 'method' | 'body'> = {}) =>
    apiRequest<T>(path, { ...options, method: 'GET' }),
  post: <T>(path: string, body?: unknown, options: Omit<ApiRequestOptions, 'method' | 'body'> = {}) =>
    apiRequest<T>(path, { ...options, method: 'POST', body }),
  patch: <T>(path: string, body?: unknown, options: Omit<ApiRequestOptions, 'method' | 'body'> = {}) =>
    apiRequest<T>(path, { ...options, method: 'PATCH', body }),
  put: <T>(path: string, body?: unknown, options: Omit<ApiRequestOptions, 'method' | 'body'> = {}) =>
    apiRequest<T>(path, { ...options, method: 'PUT', body }),
  delete: <T>(path: string, options: ApiRequestOptions = {}) =>
    apiRequest<T>(path, { ...options, method: 'DELETE' }),
}
