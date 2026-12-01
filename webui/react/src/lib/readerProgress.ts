// Framework-agnostic comic/EPUB reading-progress outbox.
// Ported from webui/legacy/src/functions/reader-progress.ts. The wire body is
// identical; dates stay ISO strings because the React API layer never parses them.
export type ReaderProgressKind = 'comic' | 'epub'
export type ReaderProgressIssue = 'storage' | 'capacity' | 'conflict' | 'denied' | 'authentication'

export interface ReaderProgressSession {
  bookId: string
  userId: string
  generation: number
  recovering: boolean
}

export interface ReaderAuthenticationState {
  userId?: string
  generation: number
}

export interface ReaderProgressOperation {
  version: 1
  api: string
  userId: string
  bookId: string
  branchId: string
  operationId: string
  baseRevision: string
  predecessor?: string
  kind: ReaderProgressKind
  body: string
  sequence: number
}

export interface ReaderComicProgress {
  page: number
  completed: boolean
  readDate: string
  created: string
  lastModified: string
}

export interface ReaderProgression {
  modified: string
  device: { id: string; name: string }
  locator: {
    href: string
    type: string
    title?: string
    locations: { fragment?: string[]; progression?: number; position?: number; totalProgression?: number }
    text?: { before?: string; after?: string; highlight?: string }
  }
}

export interface ReaderProgressStateDto {
  revision: string
  deleted: boolean
  progress: ReaderComicProgress | null
  progression: ReaderProgression | null
}

export interface ReaderProgressAck {
  revision: string
  applied: boolean
}

export interface ReaderComicPayload {
  page: number
  completed?: boolean
  modified: string
}

export type ReaderEpubPayload = ReaderProgression

interface Receipt {
  version: 1
  api: string
  userId: string
  bookId: string
  operationId: string
  revision: string
}

export interface ReaderProgressOptions {
  apiBase: string
  storage?: Storage
  send: (operation: ReaderProgressOperation) => Promise<ReaderProgressAck>
  getState: (bookId: string) => Promise<ReaderProgressStateDto>
  keepalive?: (operation: ReaderProgressOperation) => Promise<ReaderProgressAck>
  id?: () => string
}

const MAX_REVISION = '9223372036854775807'
const MAX_BODY_BYTES = 128 * 1024
const MAX_RECORDS = 128
const MAX_STORAGE_BYTES = 4 * 1024 * 1024
const KEEPALIVE_BYTES = 60 * 1024
const REQUEST_WAIT = 5000
export const READER_ROUTE_WAIT = 6000

export function canonicalRevision(value: unknown): string | undefined {
  if (typeof value !== 'string' || !/^\d{1,19}$/.test(value)) return undefined
  const revision = value.replace(/^0+(?=\d)/, '')
  if (revision.length > MAX_REVISION.length || (revision.length === MAX_REVISION.length && revision > MAX_REVISION)) return undefined
  return revision
}

export function nextRevision(value: string): string | undefined {
  const revision = canonicalRevision(value)
  if (revision === undefined || revision === MAX_REVISION) return undefined
  return (BigInt(revision) + BigInt(1)).toString()
}

export function readerOperationId(): string {
  const bytes = new Uint32Array(4)
  if (globalThis.crypto?.getRandomValues) globalThis.crypto.getRandomValues(bytes)
  else bytes.forEach((_value, index) => { bytes[index] = Math.floor(Math.random() * 0x100000000) })
  return Array.from(bytes, value => value.toString(16).padStart(8, '0')).join('')
}

function byteLength(value: string): number {
  return new TextEncoder().encode(value).length
}

function boundedString(value: unknown, max = 512): value is string {
  return typeof value === 'string' && value.length > 0 && value.length <= max
}

function identifier(value: unknown): value is string {
  return typeof value === 'string' && /^[a-zA-Z0-9._-]{1,128}$/.test(value)
}

function fields(value: unknown, allowed: string[]): value is Record<string, unknown> {
  return value !== null && typeof value === 'object' && !Array.isArray(value)
    && Object.keys(value).every(key => allowed.includes(key))
}

function eventDate(value: unknown): value is string {
  return typeof value === 'string' && /^\d{4}-\d{2}-\d{2}T[\d:.]+Z$/.test(value) && Number.isFinite(Date.parse(value))
}

function validBody(operation: ReaderProgressOperation): boolean {
  if (typeof operation.body !== 'string' || byteLength(operation.body) > MAX_BODY_BYTES) return false
  const body = JSON.parse(operation.body)
  const protocol = ['baseRevision', 'operationId', 'readerUserId']
  if (!fields(body, [...protocol, ...(operation.kind === 'comic' ? ['page', 'completed', 'modified'] : ['locator', 'device', 'modified'])])) return false
  if (body.baseRevision !== operation.baseRevision || body.operationId !== operation.operationId || body.readerUserId !== operation.userId || !eventDate(body.modified)) return false
  if (operation.kind === 'comic') {
    return Number.isSafeInteger(body.page) && (body.page as number) > 0
      && (body.completed === undefined || typeof body.completed === 'boolean')
  }
  if (!fields(body.device, ['id', 'name']) || !boundedString(body.device.id) || !boundedString(body.device.name)) return false
  const locator = body.locator
  if (!fields(locator, ['href', 'type', 'title', 'locations', 'text']) || !boundedString(locator.href, 8192) || !boundedString(locator.type)) return false
  if (locator.title !== undefined && typeof locator.title !== 'string') return false
  const locations = locator.locations
  if (!fields(locations, ['fragment', 'progression', 'position', 'totalProgression'])) return false
  if (locations.fragment !== undefined && (!Array.isArray(locations.fragment) || !locations.fragment.every((x: unknown) => typeof x === 'string'))) return false
  if (['progression', 'position', 'totalProgression'].some(key => locations[key] !== undefined && (typeof locations[key] !== 'number' || !Number.isFinite(locations[key])))) return false
  return locator.text === undefined || (fields(locator.text, ['before', 'after', 'highlight']) && Object.values(locator.text).every(value => typeof value === 'string'))
}

function laterRevision(a: string, b: string): string {
  return a.length > b.length || (a.length === b.length && a > b) ? a : b
}

function bounded<T>(promise: Promise<T>, wait: number): Promise<T> {
  return new Promise((resolve, reject) => {
    const timer = setTimeout(() => reject(new Error('Reader progress request timeout')), wait)
    promise.then(value => { clearTimeout(timer); resolve(value) }, error => { clearTimeout(timer); reject(error) })
  })
}

function failureStatus(error: unknown): number | undefined {
  if (error === null || typeof error !== 'object') return undefined
  const status = (error as { status?: unknown }).status
  if (typeof status === 'number') return status
  const responseStatus = (error as { response?: { status?: unknown } }).response?.status
  return typeof responseStatus === 'number' ? responseStatus : undefined
}

// Each operation owns its key. A receipt is saved before deleting its predecessor,
// so reload cannot orphan a successor, and another tab cannot overwrite a queue.
export default class ReaderProgressOutbox {
  readonly namespace: string
  readonly authKey: string
  lastIssue?: ReaderProgressIssue
  private readonly branchId: string
  private readonly operations = new Map<string, ReaderProgressOperation>()
  private readonly receipts = new Map<string, Receipt>()
  private readonly memoryOnly = new Set<string>()
  private readonly baselines = new Map<string, string>()
  private readonly draining = new Map<string, Promise<void>>()
  private readonly normalAttempts = new Map<string, Promise<boolean>>()
  private readonly acknowledgements = new Map<string, { promise: Promise<boolean>; resolve: (applied: boolean) => void }>()
  private readonly keepaliveAttempts = new Set<string>()
  private readonly listeners = new Map<string, Set<(issue: ReaderProgressIssue) => void>>()
  private readonly authenticationListeners = new Set<(state: ReaderAuthenticationState) => void>()
  private readonly cleanups: Array<() => void> = []
  private owner?: string
  private generation = 0
  private authSignal: string | null = null
  private retryTimer?: ReturnType<typeof setTimeout>
  private retryDelay = 1000
  private keepaliveBytes = 0
  private destroyed = false
  private sequence = 0

  constructor(private readonly options: ReaderProgressOptions) {
    this.namespace = `komga-react:reader-progress.v1:${encodeURIComponent(options.apiBase)}:`
    this.authKey = `${this.namespace}authentication`
    this.branchId = this.id()
    this.reload()
  }

  private id(): string { return (this.options.id || readerOperationId)() }
  private operationKey(id: string): string { return `${this.namespace}operation:${id}` }
  private receiptKey(id: string): string { return `${this.namespace}receipt:${id}` }

  private save(key: string, value: unknown): boolean {
    try {
      if (!this.options.storage) throw new Error('Storage unavailable')
      this.options.storage.setItem(key, JSON.stringify(value))
      return true
    } catch {
      this.lastIssue = 'storage'
      return false
    }
  }

  private remove(key: string): boolean {
    try {
      this.options.storage?.removeItem(key)
      return true
    } catch {
      this.lastIssue = 'storage'
      return false
    }
  }

  private signal(): string | null {
    try { return this.options.storage?.getItem(this.authKey) || null } catch { return this.authSignal }
  }

  suspend(broadcast = false) {
    const wasVerified = !!this.owner
    this.owner = undefined
    this.generation++
    this.baselines.clear()
    this.draining.clear()
    this.normalAttempts.clear()
    this.acknowledgements.forEach(waiter => waiter.resolve(false))
    this.acknowledgements.clear()
    if (this.retryTimer) clearTimeout(this.retryTimer)
    this.retryTimer = undefined
    if (broadcast) this.save(this.authKey, { id: this.id(), phase: 'changing' })
    if (wasVerified) this.authenticationListeners.forEach(listener => listener({ generation: this.generation }))
  }

  authenticationSettled() {
    this.save(this.authKey, { id: this.id(), phase: 'settled' })
    this.authSignal = this.signal()
  }

  confirm(userId: string) {
    if (!boundedString(userId) || this.destroyed) return
    this.owner = userId
    this.authSignal = this.signal()
    this.reload()
    void this.flush()
    this.authenticationListeners.forEach(listener => listener({ userId, generation: this.generation }))
  }

  subscribeAuthentication(listener: (state: ReaderAuthenticationState) => void): () => void {
    this.authenticationListeners.add(listener)
    return () => { this.authenticationListeners.delete(listener) }
  }

  private authenticated(session?: ReaderProgressSession): boolean {
    if (this.owner && this.signal() !== this.authSignal) this.suspend()
    return !!this.owner && !this.destroyed && (!session || (session.userId === this.owner && session.generation === this.generation))
  }

  private reload() {
    const storage = this.options.storage
    if (!storage) return
    try {
      const found = new Set<string>()
      for (let index = 0; index < storage.length; index++) {
        const key = storage.key(index)
        if (!key || !key.startsWith(this.namespace)) continue
        try {
          const record = JSON.parse(storage.getItem(key) || '')
          if (key.startsWith(`${this.namespace}operation:`) && (this.operations.size < MAX_RECORDS || this.operations.has(record.operationId))) {
            const op = record as ReaderProgressOperation
            if (op.version !== 1 || op.api !== this.options.apiBase || !boundedString(op.userId) || !boundedString(op.bookId)
              || !identifier(op.operationId) || !identifier(op.branchId) || key !== this.operationKey(op.operationId) || !Number.isSafeInteger(op.sequence) || op.sequence < 1
              || (op.predecessor !== undefined && !identifier(op.predecessor))
              || canonicalRevision(op.baseRevision) !== op.baseRevision || !['comic', 'epub'].includes(op.kind) || !validBody(op)) continue
            this.operations.set(op.operationId, Object.freeze(op))
            found.add(op.operationId)
          } else if (key.startsWith(`${this.namespace}receipt:`)) {
            const receipt = record as Receipt
            if (receipt.version !== 1 || receipt.api !== this.options.apiBase || !boundedString(receipt.userId) || !boundedString(receipt.bookId)
              || !identifier(receipt.operationId) || key !== this.receiptKey(receipt.operationId) || canonicalRevision(receipt.revision) !== receipt.revision) continue
            this.receipts.set(receipt.operationId, receipt)
          }
        } catch { /* Ignore unknown or malformed records without touching other storage. */ }
      }
      this.operations.forEach((_op, id) => {
        if (!found.has(id) && !this.memoryOnly.has(id)) this.operations.delete(id)
      })
      this.operations.forEach(op => {
        const receipt = this.receipts.get(op.operationId)
        if (receipt && receipt.userId === op.userId && receipt.bookId === op.bookId && receipt.revision === nextRevision(op.baseRevision)) this.forget(op)
      })
      this.operations.forEach(op => {
        if (op.predecessor && this.operations.has(op.predecessor)
          && Array.from(this.operations.values()).some(other => other.branchId === op.branchId && other.predecessor === op.predecessor && other.sequence > op.sequence)) this.forget(op)
      })
      this.operations.forEach(op => {
        if (op.predecessor && !this.operations.has(op.predecessor) && !this.eligible(op)) this.invalidate(op, 'conflict')
      })
      this.receipts.forEach(receipt => {
        if (receipt.userId === this.owner && this.baselines.has(receipt.bookId)) this.baselines.set(receipt.bookId, laterRevision(this.baselines.get(receipt.bookId)!, receipt.revision))
      })
      if (this.receipts.size > MAX_RECORDS * 2) {
        for (const [id] of this.receipts) {
          if (this.receipts.size <= MAX_RECORDS * 2) break
          if (!Array.from(this.operations.values()).some(op => op.predecessor === id)) { this.receipts.delete(id); this.remove(this.receiptKey(id)) }
        }
      }
    } catch { this.lastIssue = 'storage' }
  }

  private pending(bookId?: string): ReaderProgressOperation[] {
    return Array.from(this.operations.values()).filter(op => op.userId === this.owner && (!bookId || op.bookId === bookId))
  }

  private eligible(op: ReaderProgressOperation): boolean {
    if (!op.predecessor) return true
    const receipt = this.receipts.get(op.predecessor)
    return !this.operations.has(op.predecessor) && !!receipt && receipt.userId === op.userId && receipt.bookId === op.bookId && receipt.revision === op.baseRevision
  }

  async prepare(bookId: string): Promise<{ session: ReaderProgressSession; state: ReaderProgressStateDto }> {
    if (!this.authenticated()) throw new Error('Reader identity is not verified')
    const session = { bookId, userId: this.owner!, generation: this.generation, recovering: false }
    await this.flush(bookId)
    const state = await bounded(this.options.getState(bookId), REQUEST_WAIT)
    const revision = canonicalRevision(state.revision)
    if (!this.authenticated(session) || revision === undefined) throw new Error('Reader state is unavailable')
    this.baselines.set(bookId, laterRevision(this.baselines.get(bookId) || '0', revision))
    // An unacknowledged local snapshot stays visible while delivery retries. It
    // keeps its original base; it is never restamped against this state request.
    const pending = this.pending(bookId)
    session.recovering = pending.some(op => op.branchId !== this.branchId)
    const branch = pending.find(op => op.branchId === this.branchId)?.branchId || pending[0]?.branchId
    const chain = pending.filter(op => op.branchId === branch)
    const snapshot = chain.find(op => chain.some(parent => op.predecessor === parent.operationId)) || chain[0]
    if (!snapshot) return { session, state: { ...state, revision } }
    const body = JSON.parse(snapshot.body)
    return {
      session,
      state: snapshot.kind === 'comic'
        ? {
          ...state,
          revision,
          deleted: false,
          progress: {
            page: body.page,
            completed: body.completed || false,
            readDate: body.modified,
            created: body.modified,
            lastModified: body.modified,
          },
        }
        : { ...state, revision, deleted: false, progression: { ...body, modified: body.modified } },
    }
  }

  capture(session: ReaderProgressSession | undefined, kind: 'comic', payload: ReaderComicPayload): string | undefined
  capture(session: ReaderProgressSession | undefined, kind: 'epub', payload: ReaderEpubPayload): string | undefined
  capture(session: ReaderProgressSession | undefined, kind: ReaderProgressKind, payload: ReaderComicPayload | ReaderEpubPayload): string | undefined {
    if (!session || !this.authenticated(session) || !this.baselines.has(session.bookId)) return undefined
    this.reload()
    // A recovered branch must settle before a new tab can create its own chain.
    if (session.recovering && this.pending(session.bookId).some(op => op.branchId !== this.branchId)) return undefined
    try {
      const own = this.pending(session.bookId).filter(op => op.branchId === this.branchId)
      const head = own.find(op => this.eligible(op)) || own[0]
      const tail = own.find(op => op.operationId !== head?.operationId)
      const baseRevision = head ? nextRevision(head.baseRevision) : this.baselines.get(session.bookId)
      if (baseRevision === undefined) return undefined
      const operationId = this.id()
      const protocol = { baseRevision, operationId, readerUserId: session.userId }
      const body = JSON.stringify({ ...payload, ...protocol })
      const operation: ReaderProgressOperation = Object.freeze({
        version: 1,
        api: this.options.apiBase,
        userId: session.userId,
        bookId: session.bookId,
        branchId: this.branchId,
        operationId,
        baseRevision,
        predecessor: head?.operationId,
        kind,
        body,
        sequence: ++this.sequence,
      })
      if (!validBody(operation)) { this.lastIssue = 'capacity'; return undefined }
      const storageBytes = Array.from(this.operations.values()).reduce((total, op) => total + byteLength(op.body), 0)
      if ((!tail && this.operations.size >= MAX_RECORDS) || storageBytes + byteLength(body) - (tail ? byteLength(tail.body) : 0) > MAX_STORAGE_BYTES) {
        this.lastIssue = 'capacity'
        return undefined
      }
      // Save the replacement first. Losing power between these writes retains
      // both snapshots rather than silently losing the only unsent successor.
      this.operations.set(operationId, operation)
      if (!this.save(this.operationKey(operationId), operation)) {
        this.memoryOnly.add(operationId)
        void Promise.resolve().then(() => this.flush(session.bookId))
      }
      if (tail) this.forget(tail)
      return operationId
    } catch {
      this.lastIssue = 'storage'
      return undefined
    }
  }

  private forget(op: ReaderProgressOperation) {
    this.operations.delete(op.operationId)
    this.memoryOnly.delete(op.operationId)
    this.remove(this.operationKey(op.operationId))
  }

  private notify(bookId: string, issue: ReaderProgressIssue) {
    this.lastIssue = issue
    this.listeners.get(bookId)?.forEach(listener => listener(issue))
  }

  subscribe(bookId: string, listener: (issue: ReaderProgressIssue) => void): () => void {
    const listeners = this.listeners.get(bookId) || new Set()
    listeners.add(listener)
    this.listeners.set(bookId, listeners)
    return () => { listeners.delete(listener) }
  }

  private invalidate(op: ReaderProgressOperation, issue: ReaderProgressIssue) {
    const discarded = new Set([op.operationId])
    let changed = true
    while (changed) {
      changed = false
      this.operations.forEach(candidate => {
        if (candidate.userId === op.userId && candidate.bookId === op.bookId && candidate.predecessor && discarded.has(candidate.predecessor) && !discarded.has(candidate.operationId)) {
          discarded.add(candidate.operationId)
          changed = true
        }
      })
    }
    discarded.forEach(id => { const candidate = this.operations.get(id); if (candidate) this.forget(candidate) })
    this.baselines.delete(op.bookId)
    this.notify(op.bookId, issue)
  }

  private acknowledge(op: ReaderProgressOperation, ack: ReaderProgressAck, generation: number): boolean {
    if (generation !== this.generation || !this.authenticated() || this.owner !== op.userId) return false
    this.reload()
    if (!this.operations.has(op.operationId)) return false
    const revision = canonicalRevision(ack?.revision)
    if (!ack || typeof ack.applied !== 'boolean' || revision === undefined) throw new Error('Invalid reader progress acknowledgement')
    if (revision !== nextRevision(op.baseRevision)) { this.invalidate(op, 'conflict'); return false }
    const receipt: Receipt = { version: 1, api: op.api, userId: op.userId, bookId: op.bookId, operationId: op.operationId, revision }
    this.receipts.set(op.operationId, receipt)
    // Without a durable checkpoint retain the persisted head for exact replay.
    const durable = this.save(this.receiptKey(op.operationId), receipt)
    const hasTail = this.pending(op.bookId).some(candidate => candidate.predecessor === op.operationId)
    if (!durable && hasTail && !this.memoryOnly.has(op.operationId)) { this.receipts.delete(op.operationId); this.retry(); return false }
    this.forget(op)
    this.baselines.set(op.bookId, laterRevision(this.baselines.get(op.bookId) || '0', revision))
    if (op.predecessor && !this.pending(op.bookId).some(candidate => candidate.predecessor === op.predecessor)) { this.receipts.delete(op.predecessor); this.remove(this.receiptKey(op.predecessor)) }
    this.retryDelay = 1000
    this.acknowledgements.get(op.operationId)?.resolve(true)
    return true
  }

  private retry() {
    if (this.retryTimer || !this.authenticated()) return
    this.retryTimer = setTimeout(() => { this.retryTimer = undefined; void this.flush() }, this.retryDelay)
    this.retryDelay = Math.min(this.retryDelay * 2, 30000)
  }

  private async attempt(op: ReaderProgressOperation, keepalive = false): Promise<boolean> {
    const generation = this.generation
    try {
      const ack = await (keepalive ? this.options.keepalive!(op) : bounded(this.options.send(op), REQUEST_WAIT))
      const accepted = this.acknowledge(op, ack, generation)
      if (accepted && keepalive) void this.flush(op.bookId)
      return accepted
    } catch (error) {
      if (generation !== this.generation || !this.authenticated()) return false
      this.reload()
      if (!this.operations.has(op.operationId)) return false
      const status = failureStatus(error)
      if (status === 401) { this.notify(op.bookId, 'authentication'); this.suspend() }
      else if (status === 409) this.invalidate(op, 'conflict')
      else if (status !== undefined && status >= 400 && status < 500 && status !== 408 && status !== 429) this.invalidate(op, 'denied')
      else this.retry()
      return false
    }
  }

  private drain(bookId: string): Promise<void> {
    const existing = this.draining.get(bookId)
    if (existing) return existing
    const generation = this.generation
    const drain: Promise<void> = (async () => {
      while (generation === this.generation && this.authenticated()) {
        const op = this.pending(bookId).find(candidate => this.eligible(candidate))
        if (!op) break
        let resolve!: (applied: boolean) => void
        const acknowledgement = { promise: new Promise<boolean>(done => { resolve = done }), resolve: (applied: boolean) => resolve(applied) }
        this.acknowledgements.set(op.operationId, acknowledgement)
        let attempt = this.normalAttempts.get(op.operationId)
        if (!attempt) {
          attempt = this.attempt(op)
          this.normalAttempts.set(op.operationId, attempt)
          const currentAttempt = attempt
          void attempt.finally(() => { if (this.normalAttempts.get(op.operationId) === currentAttempt) this.normalAttempts.delete(op.operationId) })
        }
        const success = await Promise.race([attempt, acknowledgement.promise])
        if (this.acknowledgements.get(op.operationId) === acknowledgement) this.acknowledgements.delete(op.operationId)
        if (!success && this.operations.has(op.operationId)) break
      }
    })().finally(() => { if (this.draining.get(bookId) === drain) this.draining.delete(bookId) })
    this.draining.set(bookId, drain)
    return drain
  }

  async flush(bookId?: string): Promise<void> {
    if (!this.authenticated()) return
    this.reload()
    const books = bookId ? [bookId] : Array.from(new Set(this.pending().map(op => op.bookId)))
    try { await bounded(Promise.all(books.map(book => this.drain(book))), READER_ROUTE_WAIT) } catch { this.retry() }
  }

  flushKeepalive() {
    if (!this.authenticated() || !this.options.keepalive) return
    const books = new Set<string>()
    this.pending().forEach(op => {
      if (books.has(op.bookId) || !this.eligible(op) || this.keepaliveAttempts.has(op.operationId)) return
      const size = byteLength(op.body)
      if (this.keepaliveBytes + size > KEEPALIVE_BYTES) return
      books.add(op.bookId)
      this.keepaliveBytes += size
      this.keepaliveAttempts.add(op.operationId)
      void this.attempt(op, true).finally(() => { this.keepaliveAttempts.delete(op.operationId); this.keepaliveBytes -= size })
    })
  }

  addCleanup(cleanup: () => void) { this.cleanups.push(cleanup) }

  destroy() {
    this.destroyed = true
    this.suspend()
    this.cleanups.splice(0).forEach(cleanup => cleanup())
    this.listeners.clear()
    this.authenticationListeners.clear()
  }
}
