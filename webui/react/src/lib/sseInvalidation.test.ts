import { afterEach, describe, expect, it, vi } from 'vitest'
import { InfiniteQueryObserver, QueryClient } from '@tanstack/react-query'

import {
  applyInvalidationPlan,
  createFlushScheduler,
  createInvalidationCoalescer,
  isInfiniteShelfKey,
  pageContentContainsId,
  parseSsePayload,
  preciseEntityPredicate,
  resolveSeriesIdsForBooks,
  trimInfiniteShelfData,
} from './sseInvalidation'

describe('createInvalidationCoalescer', () => {
  it('merges repeated domain events into one prefix', () => {
    const c = createInvalidationCoalescer()
    for (let i = 0; i < 50; i++) c.push('BookAdded', { bookId: `b${i}` })
    const plan = c.drain()
    expect([...plan.domainPrefixes]).toEqual(['books'])
    expect(plan.bookIds.size).toBe(0)
  })

  it('accumulates distinct prefixes across event types', () => {
    const c = createInvalidationCoalescer()
    c.push('SeriesAdded', undefined)
    c.push('ReadListChanged', undefined)
    c.push('ThumbnailBookAdded', undefined)
    const plan = c.drain()
    expect(plan.domainPrefixes).toEqual(new Set(['series', 'readlists', 'books']))
  })

  it('collects book progress ids precisely', () => {
    const c = createInvalidationCoalescer()
    c.push('ReadProgressChanged', { bookId: 'b1' })
    c.push('ReadProgressChanged', { bookId: 'b1' })
    c.push('ReadProgressDeleted', { bookId: 'b2' })
    const plan = c.drain()
    expect(plan.bookIds).toEqual(new Set(['b1', 'b2']))
    expect(plan.domainPrefixes.size).toBe(0)
  })

  it('collects series progress ids precisely', () => {
    const c = createInvalidationCoalescer()
    c.push('ReadProgressSeriesChanged', { seriesId: 's1' })
    const plan = c.drain()
    expect(plan.seriesIds).toEqual(new Set(['s1']))
    expect(plan.domainPrefixes.size).toBe(0)
  })

  it('degrades progress events without ids to domain invalidation', () => {
    const c = createInvalidationCoalescer()
    c.push('ReadProgressChanged', undefined)
    c.push('ReadProgressSeriesChanged', { seriesId: 42 })
    const plan = c.drain()
    expect(plan.domainPrefixes).toEqual(new Set(['books', 'series']))
    expect(plan.bookIds.size).toBe(0)
    expect(plan.seriesIds.size).toBe(0)
  })

  it('drain resets pending state', () => {
    const c = createInvalidationCoalescer()
    c.push('BookAdded', undefined)
    expect(c.pending).toBe(true)
    c.drain()
    expect(c.pending).toBe(false)
    const empty = c.drain()
    expect(empty.domainPrefixes.size).toBe(0)
    expect(empty.bookIds.size).toBe(0)
  })
})

describe('parseSsePayload', () => {
  it('parses object payloads', () => {
    expect(parseSsePayload('{"bookId":"b1","userId":"u1"}')).toEqual({ bookId: 'b1', userId: 'u1' })
  })
  it('returns undefined for missing or malformed payloads', () => {
    expect(parseSsePayload(undefined)).toBeUndefined()
    expect(parseSsePayload('')).toBeUndefined()
    expect(parseSsePayload('not json')).toBeUndefined()
    expect(parseSsePayload('[1,2]')).toBeUndefined()
  })
})

describe('pageContentContainsId', () => {
  it('matches page-shaped data by item id', () => {
    const data = { content: [{ id: 'a' }, { id: 'b' }], totalElements: 2 }
    expect(pageContentContainsId(data, new Set(['b']))).toBe(true)
    expect(pageContentContainsId(data, new Set(['z']))).toBe(false)
  })
  it('matches entities on later infinite pages without matching page metadata', () => {
    const data = { pages: [{ content: [{ id: 'a' }] }, null, { content: [{ id: 'b' }] }], pageParams: [0, 1, 2] }
    expect(pageContentContainsId(data, new Set(['b']))).toBe(true)
    expect(pageContentContainsId(data, new Set(['z']))).toBe(false)
    expect(pageContentContainsId({ pages: [{ number: 1 }] }, new Set(['b']))).toBe(false)
  })
  it('rejects non-page shapes', () => {
    expect(pageContentContainsId({ id: 'a' }, new Set(['a']))).toBe(false)
    expect(pageContentContainsId(['a'], new Set(['a']))).toBe(false)
    expect(pageContentContainsId(undefined, new Set(['a']))).toBe(false)
  })
})

describe('resolveSeriesIdsForBooks', () => {
  const entries: [readonly unknown[], unknown][] = [
    [['books', 'list'], { content: [{ id: 'b1', seriesId: 's1' }, { id: 'b2', seriesId: 's2' }] }],
    [['books', 'detail', 'b3'], { id: 'b3', seriesId: 's3' }],
    [['series', 'list'], { content: [{ id: 's9' }] }],
  ]
  it('resolves series ids from list and detail caches', () => {
    const r = resolveSeriesIdsForBooks(entries, new Set(['b1', 'b3']))
    expect(r.seriesIds).toEqual(new Set(['s1', 's3']))
    expect(r.unresolvedBookIds.size).toBe(0)
  })
  it('resolves a book cached only on a later infinite shelf page', () => {
    const result = resolveSeriesIdsForBooks([
      [['books', 'list', 'infinite'], { pages: [{ content: [] }, { content: [{ id: 'b4', seriesId: 's4' }] }], pageParams: [0, 1] }],
    ], new Set(['b4', 'missing']))
    expect(result.seriesIds).toEqual(new Set(['s4']))
    expect(result.unresolvedBookIds).toEqual(new Set(['missing']))
  })
  it('reports unresolved books absent from all caches', () => {
    const r = resolveSeriesIdsForBooks(entries, new Set(['b1', 'bzzz']))
    expect(r.seriesIds).toEqual(new Set(['s1']))
    expect(r.unresolvedBookIds).toEqual(new Set(['bzzz']))
  })
})

describe('preciseEntityPredicate', () => {
  it('matches detail keys exactly', () => {
    const pred = preciseEntityPredicate('books', new Set(['b1']))
    expect(pred(['books', 'detail', 'b1'], undefined)).toBe(true)
    expect(pred(['books', 'detail', 'b2'], undefined)).toBe(false)
  })
  it('matches list queries whose content contains the id', () => {
    const pred = preciseEntityPredicate('books', new Set(['b1']))
    expect(pred(['books', 'list'], { content: [{ id: 'b1' }] })).toBe(true)
    expect(pred(['books', 'list'], { content: [{ id: 'b9' }] })).toBe(false)
    expect(pred(['books', 'list'], undefined)).toBe(false)
  })
  it('matches shelf queries sharing the page envelope', () => {
    const pred = preciseEntityPredicate('series', new Set(['s1']))
    expect(pred(['series', 'updated'], { content: [{ id: 's1' }] })).toBe(true)
    expect(pred(['series', 'new'], { content: [{ id: 's2' }] })).toBe(false)
  })
  it('never crosses domains', () => {
    const pred = preciseEntityPredicate('books', new Set(['x']))
    expect(pred(['series', 'detail', 'x'], undefined)).toBe(false)
    expect(pred(['series', 'list'], { content: [{ id: 'x' }] })).toBe(false)
  })
})

describe('trimInfiniteShelfData', () => {
  it('keeps the first page and its page param', () => {
    const data = {
      pages: [{ content: ['a'] }, { content: ['b'] }, { content: ['c'] }],
      pageParams: [0, 1, 2],
    }
    expect(trimInfiniteShelfData(data)).toEqual({ pages: [{ content: ['a'] }], pageParams: [0] })
  })

  it('ignores single-page shelves and non-shelf data', () => {
    expect(trimInfiniteShelfData({ pages: [{ content: [] }], pageParams: [0] })).toBeUndefined()
    expect(trimInfiniteShelfData({ content: [] })).toBeUndefined()
    expect(trimInfiniteShelfData(undefined)).toBeUndefined()
  })

  it('only matches infinite shelf keys', () => {
    expect(isInfiniteShelfKey(['books', 'list', {}, 'infinite'])).toBe(true)
    expect(isInfiniteShelfKey(['books', 'list', {}])).toBe(false)
  })
})

describe('trimInfiniteShelfData with a real QueryClient', () => {
  it('refetches only the first page and keeps paging usable', async () => {
    const client = new QueryClient()
    const fetched: unknown[] = []
    const observer = new InfiniteQueryObserver(client, {
      queryKey: ['books', 'list', {}, 'infinite'],
      queryFn: async ({ pageParam }) => {
        fetched.push(pageParam)
        return { content: [{ id: `b${String(pageParam)}` }], number: pageParam, last: pageParam >= 2 }
      },
      initialPageParam: 0,
      getNextPageParam: (last) => (last.last ? undefined : last.number + 1),
    })
    const unsubscribe = observer.subscribe(() => {})
    // Let the mount fetch settle before paging, otherwise fetchNextPage
    // supersedes the initial request instead of appending the next page.
    await new Promise((resolve) => setTimeout(resolve, 0))
    await observer.fetchNextPage()
    await observer.fetchNextPage()
    expect(fetched).toEqual([0, 1, 2])

    const query = client.getQueryCache().find({ queryKey: ['books', 'list', {}, 'infinite'] })
    if (!query) throw new Error('shelf query not cached')
    const trimmed = trimInfiniteShelfData(query.state.data)
    expect(trimmed).not.toBeUndefined()
    query.setData(trimmed)

    fetched.length = 0
    await client.invalidateQueries({ queryKey: ['books'] })
    expect(fetched).toEqual([0])
    const result = observer.getCurrentResult()
    expect(result.data?.pages).toHaveLength(1)
    expect(result.data?.pageParams).toEqual([0])
    expect(result.hasNextPage).toBe(true)

    await observer.fetchNextPage()
    expect(fetched).toEqual([0, 1])
    expect(observer.getCurrentResult().data?.pages).toHaveLength(2)
    unsubscribe()
  })
})

describe('createFlushScheduler', () => {
  afterEach(() => vi.useRealTimers())

  it('flushes an isolated event immediately (leading edge)', () => {
    vi.useFakeTimers()
    let flushes = 0
    const scheduler = createFlushScheduler(() => {
      flushes += 1
    }, 1000)
    scheduler.schedule()
    expect(flushes).toBe(1)
    vi.advanceTimersByTime(5000)
    expect(flushes).toBe(1)
  })

  it('flushes at most once per window during a continuous stream', () => {
    vi.useFakeTimers()
    let flushes = 0
    const scheduler = createFlushScheduler(() => {
      flushes += 1
    }, 1000)
    // 50 events/s for 10s: one flush per second, not one per event.
    for (let i = 0; i < 500; i++) {
      scheduler.schedule()
      vi.advanceTimersByTime(20)
    }
    expect(flushes).toBe(11)
  })

  it('cancel drops a pending trailing flush', () => {
    vi.useFakeTimers()
    let flushes = 0
    const scheduler = createFlushScheduler(() => {
      flushes += 1
    }, 1000)
    scheduler.schedule()
    scheduler.schedule()
    scheduler.cancel()
    vi.advanceTimersByTime(5000)
    expect(flushes).toBe(1)
  })
})

describe('applyInvalidationPlan with infinite shelves', () => {
  it('captures later-page membership before reset and refetches matched shelves only once', async () => {
    const client = new QueryClient({ defaultOptions: { queries: { retry: false, gcTime: Infinity } } })
    const fetched: Record<string, number[]> = {}
    const shelf = (name: string, domain: string, pages: { id: string; seriesId?: string }[][]) => {
      fetched[name] = []
      return new InfiniteQueryObserver(client, {
        queryKey: [domain, name, 'infinite'],
        queryFn: async ({ pageParam }) => {
          fetched[name].push(pageParam)
          return { content: pages[pageParam], number: pageParam, last: pageParam >= pages.length - 1 }
        },
        initialPageParam: 0,
        getNextPageParam: (last) => last.last ? undefined : last.number + 1,
      })
    }
    const books = shelf('target-books', 'books', [[{ id: 'b0', seriesId: 's0' }], [{ id: 'b1', seriesId: 's1' }]])
    const otherBooks = shelf('other-books', 'books', [[{ id: 'b9', seriesId: 's9' }]])
    const series = shelf('target-series', 'series', [[{ id: 's0' }], [{ id: 's1' }]])
    const otherSeries = shelf('other-series', 'series', [[{ id: 's9' }]])
    const observers = [books, otherBooks, series, otherSeries]
    const unsubscribe = observers.map((observer) => observer.subscribe(() => {}))
    try {
      await Promise.all(observers.map((observer) => observer.refetch()))
      await books.fetchNextPage()
      await series.fetchNextPage()
      client.setQueryData(['books', 'pages', 'b1'], { pages: [{ number: 1 }] })
      for (const key of Object.keys(fetched)) fetched[key].length = 0

      const progress = { domainPrefixes: new Set<string>(), bookIds: new Set(['b1']), seriesIds: new Set<string>() }
      await applyInvalidationPlan(client, progress)
      expect(fetched).toEqual({ 'target-books': [0], 'other-books': [], 'target-series': [0], 'other-series': [] })
      expect(books.getCurrentResult().data?.pageParams).toEqual([0])
      expect(series.getCurrentResult().data?.pageParams).toEqual([0])
      expect(client.getQueryState(['books', 'pages', 'b1'])?.isInvalidated).toBe(false)

      await books.fetchNextPage()
      await series.fetchNextPage()
      expect(fetched['target-books']).toEqual([0, 1])
      for (const key of Object.keys(fetched)) fetched[key].length = 0
      // A coalesced domain + progress flush still resolves series before trimming
      // the book page, and does not request the same shelf twice.
      await applyInvalidationPlan(client, { ...progress, domainPrefixes: new Set(['books']) })
      expect(fetched).toEqual({ 'target-books': [0], 'other-books': [0], 'target-series': [0], 'other-series': [] })
    } finally {
      for (const stop of unsubscribe) stop()
      client.clear()
    }
  })
})
