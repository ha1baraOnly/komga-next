import type { QueryClient } from '@tanstack/react-query'

/**
 * SSE invalidation pure logic: event classification, coalescing, and precise
 * membership-based query matching.
 *
 * Two event families with different invalidation economics:
 * - domain events (entity added/changed/deleted/thumbnails): invalidate the
 *   whole domain prefix, coalesced by the hook so scan storms collapse into
 *   one invalidation per window.
 * - read-progress events: high frequency during reading, so invalidate only
 *   the detail queries of the affected entities and the cached list/shelf
 *   queries whose content actually contains them (legacy `series.some(...)`
 *   parity). Book progress payloads carry no seriesId; the affected series
 *   is resolved from cached book data, falling back to a domain-wide series
 *   invalidation when the book is not in any cache.
 */

export type ProgressKind = 'book' | 'series'

export interface InvalidationPlan {
  /** Domain prefixes invalidated wholesale, e.g. 'books', 'series'. */
  domainPrefixes: ReadonlySet<string>
  /** Book ids with precise progress invalidation. */
  bookIds: ReadonlySet<string>
  /** Series ids with precise progress invalidation. */
  seriesIds: ReadonlySet<string>
}

export interface MutableInvalidationPlan {
  domainPrefixes: Set<string>
  bookIds: Set<string>
  seriesIds: Set<string>
}

const DOMAIN_PREFIX_BY_EVENT: Record<string, string[]> = {
  LibraryAdded: ['libraries'],
  LibraryChanged: ['libraries'],
  LibraryDeleted: ['libraries'],
  SeriesAdded: ['series'],
  SeriesChanged: ['series'],
  SeriesDeleted: ['series'],
  BookAdded: ['books'],
  BookChanged: ['books'],
  BookDeleted: ['books'],
  BookImported: ['books'],
  CollectionAdded: ['collections'],
  CollectionChanged: ['collections'],
  CollectionDeleted: ['collections'],
  ReadListAdded: ['readlists'],
  ReadListChanged: ['readlists'],
  ReadListDeleted: ['readlists'],
  ThumbnailBookAdded: ['books'],
  ThumbnailBookDeleted: ['books'],
  ThumbnailSeriesAdded: ['series'],
  ThumbnailSeriesDeleted: ['series'],
  ThumbnailReadListAdded: ['readlists'],
  ThumbnailReadListDeleted: ['readlists'],
  ThumbnailSeriesCollectionAdded: ['collections'],
  ThumbnailSeriesCollectionDeleted: ['collections'],
}

const BOOK_PROGRESS_EVENTS = new Set(['ReadProgressChanged', 'ReadProgressDeleted'])
const SERIES_PROGRESS_EVENTS = new Set(['ReadProgressSeriesChanged', 'ReadProgressSeriesDeleted'])

/** All SSE event types the hook subscribes to (domain + progress). */
export const SSE_EVENT_TYPES: string[] = [...Object.keys(DOMAIN_PREFIX_BY_EVENT), ...BOOK_PROGRESS_EVENTS, ...SERIES_PROGRESS_EVENTS]

export interface SsePayload {
  bookId?: unknown
  seriesId?: unknown
}

export function parseSsePayload(raw: string | undefined): SsePayload | undefined {
  if (!raw) return undefined
  try {
    const parsed: unknown = JSON.parse(raw)
    if (parsed && typeof parsed === 'object' && !Array.isArray(parsed)) return parsed as SsePayload
  } catch {
    // malformed payloads degrade to domain-wide invalidation by yielding no ids
  }
  return undefined
}

function asId(value: unknown): string | undefined {
  return typeof value === 'string' && value !== '' ? value : undefined
}

/** Accumulates events between flushes, merging them into one invalidation plan. */
export interface InvalidationCoalescer {
  push: (type: string, payload: SsePayload | undefined) => void
  /** Drains the accumulated events; empty plans are cheap to apply. */
  drain: () => InvalidationPlan
  readonly pending: boolean
}

export function createInvalidationCoalescer(): InvalidationCoalescer {
  const domainPrefixes = new Set<string>()
  const bookIds = new Set<string>()
  const seriesIds = new Set<string>()
  let pending = false

  return {
    push(type, payload) {
      const prefixes = DOMAIN_PREFIX_BY_EVENT[type]
      if (prefixes) {
        for (const prefix of prefixes) domainPrefixes.add(prefix)
        pending = true
        return
      }
      if (BOOK_PROGRESS_EVENTS.has(type)) {
        const bookId = asId(payload?.bookId)
        if (bookId) {
          bookIds.add(bookId)
        } else {
          // without an id there is nothing to match precisely; keep parity with
          // the previous domain-wide behavior for books
          domainPrefixes.add('books')
        }
        pending = true
        return
      }
      if (SERIES_PROGRESS_EVENTS.has(type)) {
        const seriesId = asId(payload?.seriesId)
        if (seriesId) {
          seriesIds.add(seriesId)
        } else {
          domainPrefixes.add('series')
        }
        pending = true
      }
    },
    drain() {
      const plan: InvalidationPlan = {
        domainPrefixes: new Set(domainPrefixes),
        bookIds: new Set(bookIds),
        seriesIds: new Set(seriesIds),
      }
      domainPrefixes.clear()
      bookIds.clear()
      seriesIds.clear()
      pending = false
      return plan
    },
    get pending() {
      return pending
    },
  }
}

/**
 * True when a cached Page or an InfiniteData envelope contains a matching
 * entity. Infinite shelves wrap their Page objects in `pages`; inspect every
 * loaded page before any reset truncates that envelope.
 */
export function pageContentContainsId(data: unknown, ids: ReadonlySet<string>): boolean {
  if (!data || typeof data !== 'object') return false
  const { content, pages } = data as { content?: unknown; pages?: unknown }
  if (Array.isArray(pages)) return pages.some((page) => pageContentContainsId(page, ids))
  if (!Array.isArray(content)) return false
  return content.some((item) => {
    if (!item || typeof item !== 'object') return false
    const id = (item as { id?: unknown }).id
    return typeof id === 'string' && ids.has(id)
  })
}

export interface BookSeriesResolution {
  seriesIds: Set<string>
  /** Book ids not found in any cached query (no series resolution possible). */
  unresolvedBookIds: Set<string>
}

/** Extracts series ids for a set of book ids from everything currently cached. */
export function resolveSeriesIdsForBooks(cacheEntries: Iterable<readonly [readonly unknown[], unknown]>, bookIds: ReadonlySet<string>): BookSeriesResolution {
  const seriesIds = new Set<string>()
  const found = new Set<string>()
  if (bookIds.size > 0) {
    const scan = (data: unknown) => {
      if (!data || typeof data !== 'object') return
      const { content, pages } = data as { content?: unknown; pages?: unknown }
      if (Array.isArray(pages)) {
        for (const page of pages) scan(page)
        return
      }
      const items = Array.isArray(content) ? content : [data]
      for (const item of items) {
        if (!item || typeof item !== 'object') continue
        const candidate = item as { id?: unknown; seriesId?: unknown }
        if (typeof candidate.id === 'string' && bookIds.has(candidate.id)) {
          found.add(candidate.id)
          if (typeof candidate.seriesId === 'string') seriesIds.add(candidate.seriesId)
        }
      }
    }
    for (const [, data] of cacheEntries) scan(data)
  }
  const unresolvedBookIds = new Set<string>()
  for (const id of bookIds) if (!found.has(id)) unresolvedBookIds.add(id)
  return { seriesIds, unresolvedBookIds }
}

/**
 * Predicate matching queries that precisely track a set of entity ids:
 * detail queries of the entity itself plus list/shelf queries whose cached
 * content page contains one of the ids. Domain prefix ([0]) is matched so a
 * book id never invalidates series queries and vice versa.
 */
export function preciseEntityPredicate(domain: 'books' | 'series', ids: ReadonlySet<string>): (queryKey: readonly unknown[], data: unknown) => boolean {
  return (queryKey, data) => {
    if (ids.size === 0) return false
    if (queryKey[0] !== domain) return false
    if (queryKey[1] === 'detail') return typeof queryKey[2] === 'string' && ids.has(queryKey[2])
    return pageContentContainsId(data, ids)
  }
}

/**
 * Every query loaded by `useInfiniteShelf` carries an `'infinite'` key suffix.
 * TanStack refetches every cached page of such a query on invalidation; at the
 * shelf page size each page is a fixed-size chunk of a list ordered by the
 * user's sort, so pages after the first only hold data that follows it.
 * Dropping those pages before invalidation limits the refetch to the first
 * page — the rest loads back on scroll — instead of pulling the same list the
 * first page already covers.
 */
export interface InfiniteShelfData {
  pages: unknown[]
  pageParams: unknown[]
}

export function isInfiniteShelfKey(queryKey: readonly unknown[]): boolean {
  return queryKey[queryKey.length - 1] === 'infinite'
}

/**
 * Returns the first-page-only envelope of a multi-page infinite shelf, or
 * undefined when the entry is not a shelf or already has one page. `pages` and
 * `pageParams` are truncated together: TanStack derives the refetch length from
 * `pages.length`, and the arrays must stay aligned for fetchNextPage
 * bookkeeping.
 *
 * Write the result back as a plain value (`query.setData(data)`); a `Query`
 * does not apply updater functions, only `QueryClient#setQueryData` does.
 */
export function trimInfiniteShelfData(data: unknown): InfiniteShelfData | undefined {
  if (!data || typeof data !== 'object') return undefined
  const { pages, pageParams } = data as { pages?: unknown; pageParams?: unknown }
  if (!Array.isArray(pages) || pages.length <= 1 || !Array.isArray(pageParams)) return undefined
  return { pages: pages.slice(0, 1), pageParams: pageParams.slice(0, 1) }
}

/**
 * Resolve membership against the original cache, then reset only matched
 * infinite shelves and invalidate that captured set once. Matching again
 * after a reset would lose entities that were on a later page; invalidating
 * without a reset would refetch every loaded page for each progress event.
 */
export function applyInvalidationPlan(queryClient: QueryClient, plan: InvalidationPlan): Promise<void> {
  const cache = queryClient.getQueryCache().getAll()
  const resolution = resolveSeriesIdsForBooks(cache.map((query) => [query.queryKey, query.state.data] as const), plan.bookIds)
  const seriesIds = new Set([...plan.seriesIds, ...resolution.seriesIds])
  const matchBook = preciseEntityPredicate('books', plan.bookIds)
  const matchSeries = preciseEntityPredicate('series', seriesIds)
  const matched = new Set(cache.filter((query) => {
    const domain = String(query.queryKey[0])
    return plan.domainPrefixes.has(domain) ||
      (domain === 'series' && resolution.unresolvedBookIds.size > 0) ||
      matchBook(query.queryKey, query.state.data) || matchSeries(query.queryKey, query.state.data)
  }))
  for (const query of matched) {
    if (!isInfiniteShelfKey(query.queryKey)) continue
    const trimmed = trimInfiniteShelfData(query.state.data)
    if (trimmed) query.setData(trimmed)
  }
  return queryClient.invalidateQueries({ predicate: (query) => matched.has(query) })
}

/**
 * Leading + trailing throttle with a fixed cadence (legacy `throttle(1000)`
 * parity). An isolated event flushes immediately; a continuous stream flushes
 * at most once per window. The deadline is anchored on the last flush and
 * later events never move it, so a burst can neither starve the trailing
 * flush (the earlier defect claim) nor flush once per event (the regression
 * the previous attempt introduced).
 */
export interface FlushScheduler {
  schedule: () => void
  cancel: () => void
}

export function createFlushScheduler(flush: () => void, windowMs: number): FlushScheduler {
  let timer: ReturnType<typeof setTimeout> | null = null
  let lastFlush = 0
  const run = () => {
    if (timer) {
      clearTimeout(timer)
      timer = null
    }
    lastFlush = Date.now()
    flush()
  }
  return {
    schedule() {
      const elapsed = Date.now() - lastFlush
      if (elapsed >= windowMs) {
        run()
        return
      }
      if (!timer) timer = setTimeout(run, windowMs - elapsed)
    },
    cancel() {
      if (timer) {
        clearTimeout(timer)
        timer = null
      }
    },
  }
}
