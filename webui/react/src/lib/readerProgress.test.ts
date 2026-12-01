import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest'

import ReaderProgressOutbox, { canonicalRevision, nextRevision, type ReaderProgressAck, type ReaderEpubPayload } from './readerProgress'
import {
  MemoryStorage,
  deferred,
  emptyState,
  failure,
  microtasks,
  progressFixture as createFixture,
  storedOperations,
} from './readerProgressTestUtils'

describe('persistent conditional reader delivery', () => {
  const eventTime = new Date('2026-01-02T00:00:00Z')
  const outboxes: ReaderProgressOutbox[] = []
  function fixture(storage?: Storage, transport?: Parameters<typeof createFixture>[1]) {
    const result = storage ? createFixture(storage, transport) : createFixture()
    outboxes.push(result.outbox)
    return result
  }

  beforeEach(() => { vi.useFakeTimers(); vi.setSystemTime(eventTime) })
  afterEach(() => { outboxes.splice(0).forEach(outbox => outbox.destroy()); vi.clearAllTimers(); vi.useRealTimers(); vi.restoreAllMocks() })

  test('validates decimal revisions without floating point loss or overflow', () => {
    expect(canonicalRevision('0003')).toBe('3')
    expect(nextRevision('9007199254740993')).toBe('9007199254740994')
    expect(nextRevision('9223372036854775807')).toBeUndefined()
    expect(canonicalRevision('9223372036854775808')).toBeUndefined()
    expect(canonicalRevision(0)).toBeUndefined()
    expect(canonicalRevision('-1')).toBeUndefined()
  })

  test('saves immediately and sends replaceable tail only after exact predecessor ack with its original base', async () => {
    const a = deferred<ReaderProgressAck>()
    const b = deferred<ReaderProgressAck>()
    const f = fixture()
    f.send.mockReturnValueOnce(a.promise).mockReturnValueOnce(b.promise)
    f.outbox.confirm('user-a')
    const { session } = await f.outbox.prepare('book')
    const first = f.outbox.capture(session, 'comic', { page: 20, modified: eventTime.toISOString() })!
    expect(storedOperations(f.storage)).toHaveLength(1)
    expect(f.send).not.toHaveBeenCalled()
    const drain = f.outbox.flush('book')
    f.outbox.capture(session, 'comic', { page: 8, modified: new Date(eventTime.getTime() + 1).toISOString() })
    const last = f.outbox.capture(session, 'comic', { page: 5, modified: new Date(eventTime.getTime() + 2).toISOString() })!
    expect(storedOperations(f.storage).map(op => JSON.parse(op.body).page)).toEqual([20, 5])
    const tail = storedOperations(f.storage).find(op => op.operationId === last)!
    expect(tail).toMatchObject({ baseRevision: '1', predecessor: first })
    expect(f.send).toHaveBeenCalledTimes(1)
    a.resolve({ revision: '1', applied: true })
    await microtasks()
    expect(storedOperations(f.storage).map(op => op.operationId)).toEqual([last])
    expect(f.send.mock.calls[1][0]).toMatchObject({ body: tail.body })
    b.resolve({ revision: '2', applied: true })
    await drain
    expect(storedOperations(f.storage)).toHaveLength(0)
  })

  test('freezes EPUB nested locator and modified before debounce or mutation', async () => {
    const f = fixture()
    f.outbox.confirm('user-a')
    const { session } = await f.outbox.prepare('book')
    const progression: ReaderEpubPayload = { modified: eventTime.toISOString(), device: { name: 'reader', id: 'device' }, locator: {
      href: 'Text/chapter.xhtml', type: 'application/xhtml+xml', locations: { position: 5, totalProgression: 0 }, text: { highlight: 'original' },
    } }
    f.outbox.capture(session, 'epub', progression)
    const body = storedOperations(f.storage)[0].body
    progression.locator.locations.position = 99
    progression.locator.text!.highlight = 'changed'
    await f.outbox.flush('book')
    expect((f.send.mock.calls[0][0] as { body: string }).body).toBe(body)
    expect(JSON.parse(body)).toMatchObject({ modified: eventTime.toISOString(), locator: { locations: { position: 5 }, text: { highlight: 'original' } } })
  })

  test('restart replays a lost ack with identical id/body only after same-user verification, outside a reader', async () => {
    const storage = new MemoryStorage()
    const a = deferred<ReaderProgressAck>()
    const old = fixture(storage, () => a.promise)
    old.outbox.confirm('user-a')
    const { session } = await old.outbox.prepare('book')
    old.outbox.capture(session, 'comic', { page: 20, modified: eventTime.toISOString() })
    void old.outbox.flush('book')
    const original = storedOperations(storage)[0]
    old.outbox.destroy()
    const restarted = fixture(storage)
    await restarted.outbox.flush()
    expect(restarted.send).not.toHaveBeenCalled()
    restarted.outbox.confirm('user-b')
    await microtasks()
    expect(restarted.send).not.toHaveBeenCalled()
    restarted.outbox.suspend()
    restarted.send.mockResolvedValue({ revision: '1', applied: false })
    restarted.outbox.confirm('user-a')
    await restarted.outbox.flush()
    expect(restarted.send.mock.calls[0][0]).toEqual(original)
    expect(storedOperations(storage)).toHaveLength(0)
    a.resolve({ revision: '1', applied: true })
    await microtasks()
  })

  test('a persisted predecessor receipt unlocks its untouched successor after reload', async () => {
    const f = fixture()
    const b = deferred<ReaderProgressAck>()
    f.send.mockResolvedValueOnce({ revision: '1', applied: true }).mockReturnValueOnce(b.promise)
    f.outbox.confirm('user-a')
    const { session } = await f.outbox.prepare('book')
    f.outbox.capture(session, 'comic', { page: 10, modified: eventTime.toISOString() })
    f.outbox.capture(session, 'comic', { page: 4, modified: eventTime.toISOString() })
    void f.outbox.flush('book')
    await microtasks()
    const tail = storedOperations(f.storage)[0]
    expect(tail.predecessor).toBeDefined()
    f.outbox.destroy()
    const restarted = fixture(f.storage)
    restarted.send.mockResolvedValue({ revision: '2', applied: false })
    restarted.outbox.confirm('user-a')
    await restarted.outbox.flush()
    expect(restarted.send.mock.calls[0][0]).toEqual(tail)
    b.resolve({ revision: '2', applied: true })
  })

  test.each([409, 403, 404, 400])('terminates rejected chain (%s) without rebasing; requires state restore before new intent', async status => {
    const f = fixture()
    f.outbox.confirm('user-a')
    const { session } = await f.outbox.prepare('book')
    f.outbox.capture(session, 'comic', { page: 20, modified: eventTime.toISOString() })
    f.outbox.capture(session, 'comic', { page: 5, modified: eventTime.toISOString() })
    f.send.mockRejectedValueOnce(failure(status))
    const issue = vi.fn()
    f.outbox.subscribe('book', issue)
    await f.outbox.flush('book')
    expect(storedOperations(f.storage)).toHaveLength(0)
    expect(f.send).toHaveBeenCalledTimes(1)
    expect(issue).toHaveBeenCalledWith(status === 409 ? 'conflict' : 'denied')
    expect(f.outbox.capture(session, 'comic', { page: 5, modified: eventTime.toISOString() })).toBeUndefined()
    f.getState.mockResolvedValue({ ...emptyState('9'), deleted: true })
    const restored = await f.outbox.prepare('book')
    expect(restored.state.deleted).toBe(true)
    expect(f.send).toHaveBeenCalledTimes(1)
    f.outbox.capture(restored.session, 'comic', { page: 2, modified: new Date(eventTime.getTime() + 100).toISOString() })
    expect(storedOperations(f.storage)[0].baseRevision).toBe('9')
  })

  test('mismatched ack revision cannot unlock a dependent tail', async () => {
    const f = fixture()
    f.outbox.confirm('user-a')
    const { session } = await f.outbox.prepare('book')
    f.outbox.capture(session, 'comic', { page: 20, modified: eventTime.toISOString() })
    f.outbox.capture(session, 'comic', { page: 5, modified: eventTime.toISOString() })
    f.send.mockResolvedValue({ revision: '8', applied: true })
    await f.outbox.flush('book')
    expect(f.send).toHaveBeenCalledTimes(1)
    expect(f.outbox.lastIssue).toBe('conflict')
  })

  test.each([undefined, 500, 503, 429])('retains exact head on transient failure (%s) and retries', async status => {
    const f = fixture()
    f.outbox.confirm('user-a')
    const { session } = await f.outbox.prepare('book')
    f.outbox.capture(session, 'comic', { page: 20, modified: eventTime.toISOString() })
    const operation = storedOperations(f.storage)[0]
    f.send.mockRejectedValueOnce(status ? failure(status) : new Error('Network Error'))
    await f.outbox.flush('book')
    expect(storedOperations(f.storage)[0]).toEqual(operation)
    vi.advanceTimersByTime(1000)
    await microtasks()
    expect(f.send.mock.calls[1][0]).toEqual(operation)
    expect(storedOperations(f.storage)).toHaveLength(0)
  })

  test('401 suspends until verified authentication and preserves the queue', async () => {
    const f = fixture()
    f.outbox.confirm('user-a')
    const { session } = await f.outbox.prepare('book')
    f.outbox.capture(session, 'comic', { page: 20, modified: eventTime.toISOString() })
    f.send.mockRejectedValueOnce(failure(401))
    await f.outbox.flush('book')
    vi.advanceTimersByTime(60000)
    await f.outbox.flush('book')
    expect(f.send).toHaveBeenCalledTimes(1)
    expect(storedOperations(f.storage)).toHaveLength(1)
    f.outbox.confirm('user-a')
    await f.outbox.flush()
    expect(f.send).toHaveBeenCalledTimes(2)
  })

  test('logout fences late ack, user B cannot send A work, same-user reauth resumes it', async () => {
    const response = deferred<ReaderProgressAck>()
    const f = fixture()
    f.send.mockReturnValueOnce(response.promise)
    f.outbox.confirm('user-a')
    const { session } = await f.outbox.prepare('book')
    f.outbox.capture(session, 'comic', { page: 20, modified: eventTime.toISOString() })
    const flush = f.outbox.flush()
    f.outbox.suspend(true)
    f.outbox.confirm('user-b')
    expect(f.outbox.capture(session, 'comic', { page: 5, modified: eventTime.toISOString() })).toBeUndefined()
    response.resolve({ revision: '1', applied: true })
    await flush
    expect(storedOperations(f.storage)).toHaveLength(1)
    await f.outbox.flush()
    expect(f.send).toHaveBeenCalledTimes(1)
    f.outbox.suspend()
    f.outbox.confirm('user-a')
    await f.outbox.flush()
    expect(storedOperations(f.storage)).toHaveLength(0)
  })

  test('two tabs cannot overwrite each other; auth signal fences stale tab before storage-event delivery', async () => {
    const storage = new MemoryStorage()
    const a = fixture(storage)
    const b = fixture(storage)
    a.outbox.confirm('user-a')
    b.outbox.confirm('user-a')
    const sa = (await a.outbox.prepare('book')).session
    const sb = (await b.outbox.prepare('book')).session
    a.outbox.capture(sa, 'comic', { page: 20, modified: eventTime.toISOString() })
    b.outbox.capture(sb, 'comic', { page: 5, modified: eventTime.toISOString() })
    expect(storedOperations(storage)).toHaveLength(2)
    expect(new Set(storedOperations(storage).map(op => op.branchId)).size).toBe(2)
    a.outbox.suspend(true)
    await b.outbox.flush()
    expect(b.send).not.toHaveBeenCalled()
    expect(b.outbox.capture(sb, 'comic', { page: 8, modified: eventTime.toISOString() })).toBeUndefined()
    expect(storedOperations(storage)).toHaveLength(2)
  })

  test('API namespaces never replay other origins', async () => {
    const f = fixture()
    f.outbox.confirm('user-a')
    const { session } = await f.outbox.prepare('book')
    f.outbox.capture(session, 'comic', { page: 20, modified: eventTime.toISOString() })
    const send = vi.fn()
    const other = new ReaderProgressOutbox({ apiBase: 'https://other.test/komga', storage: f.storage, send, getState: async () => emptyState() })
    outboxes.push(other)
    other.confirm('user-a')
    await other.flush()
    expect(send).not.toHaveBeenCalled()
    expect(storedOperations(f.storage)).toHaveLength(1)
  })

  test('keepalive duplicates exact head, deduplicates notifications, retains until ack and ignores late 409', async () => {
    const xhr = deferred<ReaderProgressAck>()
    const keepalive = deferred<ReaderProgressAck>()
    const successor = deferred<ReaderProgressAck>()
    const f = fixture()
    f.send.mockReturnValueOnce(xhr.promise).mockReturnValueOnce(successor.promise)
    f.keepalive.mockReturnValue(keepalive.promise)
    f.outbox.confirm('user-a')
    const { session } = await f.outbox.prepare('book')
    f.outbox.capture(session, 'comic', { page: 20, modified: eventTime.toISOString() })
    const flush = f.outbox.flush()
    f.outbox.capture(session, 'comic', { page: 5, modified: eventTime.toISOString() })
    f.outbox.flushKeepalive()
    f.outbox.flushKeepalive()
    expect(f.keepalive).toHaveBeenCalledTimes(1)
    expect(f.keepalive.mock.calls[0][0]).toEqual(f.send.mock.calls[0][0])
    expect(storedOperations(f.storage)).toHaveLength(2)
    xhr.resolve({ revision: '1', applied: true })
    await microtasks()
    keepalive.reject(failure(409))
    await microtasks()
    expect(storedOperations(f.storage)).toHaveLength(1)
    expect(JSON.parse(storedOperations(f.storage)[0].body).page).toBe(5)
    successor.resolve({ revision: '2', applied: true })
    await flush
  })

  test('keepalive budgets encoded bytes, leaving oversized EPUB for ordinary transport', async () => {
    const f = fixture()
    f.outbox.confirm('user-a')
    const { session } = await f.outbox.prepare('book')
    f.outbox.capture(session, 'epub', { modified: eventTime.toISOString(), device: { id: 'id', name: 'name' }, locator: {
      href: 'chapter.xhtml', type: 'application/xhtml+xml', locations: {}, text: { highlight: '\u754c'.repeat(22000) },
    } })
    f.outbox.flushKeepalive()
    expect(f.keepalive).not.toHaveBeenCalled()
    expect(storedOperations(f.storage)).toHaveLength(1)
    await f.outbox.flush()
    expect(f.send).toHaveBeenCalledTimes(1)
  })

  test.each([false, true])('keepalive-first ack wakes the successor and route waits for it (late XHR fails: %s)', async fails => {
    const xhr = deferred<ReaderProgressAck>()
    const keepalive = deferred<ReaderProgressAck>()
    const successor = deferred<ReaderProgressAck>()
    const f = fixture()
    f.send.mockReturnValueOnce(xhr.promise).mockReturnValueOnce(successor.promise)
    f.keepalive.mockReturnValueOnce(keepalive.promise)
    f.outbox.confirm('user-a')
    const { session } = await f.outbox.prepare('book')
    f.outbox.capture(session, 'comic', { page: 20, modified: eventTime.toISOString() })
    const settled = vi.fn()
    const flush = f.outbox.flush().then(settled)
    f.outbox.capture(session, 'comic', { page: 5, modified: eventTime.toISOString() })
    const tail = storedOperations(f.storage)[1]
    f.outbox.flushKeepalive()
    keepalive.resolve({ revision: '1', applied: true })
    await microtasks()
    expect(f.send).toHaveBeenCalledTimes(2)
    expect(f.send.mock.calls[1][0]).toEqual(tail)
    expect(settled).not.toHaveBeenCalled()
    if (fails) xhr.reject(new Error('XHR aborted'))
    else xhr.resolve({ revision: '1', applied: false })
    await microtasks()
    expect(storedOperations(f.storage).map(op => op.operationId)).toEqual([tail.operationId])
    expect(settled).not.toHaveBeenCalled()
    successor.resolve({ revision: '2', applied: true })
    await flush
    expect(storedOperations(f.storage)).toHaveLength(0)
    expect(settled).toHaveBeenCalledTimes(1)
  })

  test('restoration preserves the recovered pending tail and rejects an initial callback until replay settles', async () => {
    const old = fixture()
    old.outbox.confirm('user-a')
    const { session } = await old.outbox.prepare('book')
    old.outbox.capture(session, 'comic', { page: 20, modified: eventTime.toISOString() })
    old.outbox.capture(session, 'comic', { page: 5, modified: eventTime.toISOString() })
    const original = storedOperations(old.storage)
    old.outbox.destroy()
    const restarted = fixture(old.storage, async () => { throw new Error('Offline') })
    restarted.outbox.confirm('user-a')
    const restored = await restarted.outbox.prepare('book')
    expect(restored.state.progress!.page).toBe(5)
    expect(restored.session.recovering).toBe(true)
    expect(restarted.outbox.capture(restored.session, 'comic', { page: 20, modified: eventTime.toISOString() })).toBeUndefined()
    expect(storedOperations(old.storage)).toEqual(original)
  })

  test('hung ordinary delivery settles its route wait while retaining progress', async () => {
    const f = fixture(undefined, () => new Promise<ReaderProgressAck>(() => undefined))
    f.outbox.confirm('user-a')
    const { session } = await f.outbox.prepare('book')
    f.outbox.capture(session, 'comic', { page: 20, modified: eventTime.toISOString() })
    const settled = vi.fn()
    const flush = f.outbox.flush().then(settled)
    vi.advanceTimersByTime(5000)
    await flush
    expect(settled).toHaveBeenCalledTimes(1)
    expect(storedOperations(f.storage)).toHaveLength(1)
  })

  test('quota errors do not escape capture and memory-only work still sends', async () => {
    const f = fixture()
    f.outbox.confirm('user-a')
    const { session } = await f.outbox.prepare('book')
    vi.spyOn(f.storage, 'setItem').mockImplementation(() => { throw new Error('Quota exceeded') })
    expect(() => f.outbox.capture(session, 'comic', { page: 20, modified: eventTime.toISOString() })).not.toThrow()
    await microtasks()
    expect(f.outbox.lastIssue).toBe('storage')
    expect(f.send).toHaveBeenCalledTimes(1)
  })

  test('malformed stored records and invalid response do not acknowledge or erase unrelated settings', async () => {
    const f = fixture()
    f.storage.setItem(`${f.outbox.namespace}operation:bad`, '{bad json')
    f.storage.setItem(`${f.outbox.namespace}operation:other`, JSON.stringify({ version: 99 }))
    f.storage.setItem('settings', 'preserved')
    f.outbox.confirm('user-a')
    const { session } = await f.outbox.prepare('book')
    f.outbox.capture(session, 'comic', { page: 20, modified: eventTime.toISOString() })
    const keys = Array.from({ length: f.storage.length }, (_, index) => f.storage.key(index)!).filter(key => key.includes(':operation:'))
    const original = keys.find(key => key !== `${f.outbox.namespace}operation:bad` && key !== `${f.outbox.namespace}operation:other`)!
    f.send.mockResolvedValueOnce({ revision: '1' } as ReaderProgressAck)
    await f.outbox.flush()
    expect(f.storage.getItem(original)).not.toBeNull()
    expect(f.storage.getItem('settings')).toBe('preserved')
  })
})
