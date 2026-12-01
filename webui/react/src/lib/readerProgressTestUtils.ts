import { vi } from 'vitest'

import { ApiError } from './errors'
import ReaderProgressOutbox, { nextRevision, type ReaderProgressAck, type ReaderProgressOperation, type ReaderProgressStateDto } from './readerProgress'

export class MemoryStorage implements Storage {
  private values = new Map<string, string>()
  get length() { return this.values.size }
  clear() { this.values.clear() }
  getItem(key: string) { return this.values.get(key) ?? null }
  key(index: number) { return Array.from(this.values.keys())[index] ?? null }
  removeItem(key: string) { this.values.delete(key) }
  setItem(key: string, value: string) { this.values.set(key, value) }
}

export function deferred<T>() {
  let resolve!: (value: T) => void
  let reject!: (reason: unknown) => void
  const promise = new Promise<T>((yes, no) => { resolve = yes; reject = no })
  return { promise, resolve, reject }
}

export function emptyState(revision = '0'): ReaderProgressStateDto {
  return { revision, deleted: false, progress: null, progression: null }
}

let fixtureId = 0
export function progressFixture(
  storage: Storage = new MemoryStorage(),
  transport?: (op: ReaderProgressOperation) => Promise<ReaderProgressAck>,
) {
  const instance = ++fixtureId
  let id = 0
  const send = vi.fn(transport || ((op: ReaderProgressOperation) => Promise.resolve({ revision: nextRevision(op.baseRevision)!, applied: true })))
  const getState = vi.fn((_book: string) => Promise.resolve(emptyState()))
  const keepalive = vi.fn((_op: ReaderProgressOperation) => new Promise<ReaderProgressAck>(() => undefined))
  const outbox = new ReaderProgressOutbox({
    storage,
    apiBase: 'https://reader.test/komga',
    send,
    getState,
    keepalive,
    id: () => `fixture-${instance}-${++id}`,
  })
  return { outbox, send, getState, keepalive, storage }
}

export function storedOperations(storage: Storage): ReaderProgressOperation[] {
  const operations: ReaderProgressOperation[] = []
  for (let index = 0; index < storage.length; index++) {
    const key = storage.key(index)!
    if (key.includes(':operation:')) operations.push(JSON.parse(storage.getItem(key)!))
  }
  return operations
}

export async function microtasks() {
  for (let index = 0; index < 12; index++) await Promise.resolve()
}

export function failure(status: number) { return new ApiError(`Request failed with status ${status}`, status) }
