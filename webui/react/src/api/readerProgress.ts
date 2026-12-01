import { http } from './client'
import { ApiError } from '@/lib/errors'
import { apiUrl, urls } from '@/lib/urls'
import ReaderProgressOutbox, {
  type ReaderProgressAck,
  type ReaderProgressOperation,
  type ReaderProgressStateDto,
} from '@/lib/readerProgress'

const API = '/api/v1/books'

export function getReaderProgressState(bookId: string): Promise<ReaderProgressStateDto> {
  return http.get<ReaderProgressStateDto>(`${API}/${encodeURIComponent(bookId)}/read-progress/state`, { timeoutMs: 5000 })
}

export function sendReaderProgress(bookId: string, kind: 'comic' | 'epub', body: string): Promise<ReaderProgressAck> {
  const path = `${API}/${encodeURIComponent(bookId)}/${kind === 'comic' ? 'read-progress' : 'progression'}`
  const payload = JSON.parse(body) as unknown
  return kind === 'comic'
    ? http.patch<ReaderProgressAck>(path, payload, { timeoutMs: 5000 })
    : http.put<ReaderProgressAck>(path, payload, { timeoutMs: 5000 })
}

async function keepaliveTransport(operation: ReaderProgressOperation): Promise<ReaderProgressAck> {
  const path = `${API}/${encodeURIComponent(operation.bookId)}/${operation.kind === 'comic' ? 'read-progress' : 'progression'}`
  const url = new URL(apiUrl(path), window.location.origin)
  if (url.origin !== window.location.origin) throw new Error('Cross-origin reader keepalive is unavailable')
  const response = await fetch(url, {
    method: operation.kind === 'comic' ? 'PATCH' : 'PUT',
    body: operation.body,
    headers: { 'Content-Type': 'application/json', 'X-Requested-With': 'XMLHttpRequest' },
    credentials: 'include',
    keepalive: true,
    redirect: 'error',
  })
  if (response.status !== 200 || response.redirected) {
    throw new ApiError('Reader keepalive rejected', response.status)
  }
  return (await response.json()) as ReaderProgressAck
}

let storage: Storage | undefined
try {
  storage = window.localStorage
} catch {
  // Memory-only delivery remains available when storage is blocked.
}

const apiBase = urls.apiOriginNoSlash || urls.pageOrigin || window.location.origin

export const readerProgressOutbox = new ReaderProgressOutbox({
  apiBase,
  storage,
  send: operation => sendReaderProgress(operation.bookId, operation.kind, operation.body),
  getState: getReaderProgressState,
  keepalive: keepaliveTransport,
})
