import { useCallback, useRef } from 'react'
import { useInfiniteQuery, type InfiniteData } from '@tanstack/react-query'

import type { Page, PageRequest } from './types'

/**
 * Horizontal shelves load incrementally like legacy's PageLoader: scrolling
 * near the end fetches the next page and appends it. Page size matches the
 * fixed shelf page the rewrite used before (and legacy's default).
 */
export const SHELF_PAGE_SIZE = 20

interface UseInfiniteShelfOptions {
  enabled?: boolean
  sort?: string[]
}

/**
 * useInfiniteQuery specialized for shelf paging. `queryKey` must already
 * contain everything that identifies the dataset (search, library scope,
 * sort) except the page number; the shared domain prefix (e.g. ['books'])
 * keeps SSE invalidation working. Invalidation refetches every loaded page of
 * an infinite query, so SSE domain invalidations trim the cache to the first
 * page beforehand and let scrolling reload the rest (lib/sseInvalidation).
 *
 * The returned fetchNextPage is ref-locked: scroll events fire several times
 * per approach (scroll handler + resize observer + children-change effect)
 * within a single render cycle, and the reactive isFetchingNextPage snapshot
 * cannot observe a fetch started in the same cycle. The lock is the only
 * dedupe that is live across renders; react-query itself does not dedupe
 * concurrent fetchNextPage calls.
 */
export function useInfiniteShelf<T>(
  queryKey: readonly unknown[],
  fetchPage: (pageRequest: PageRequest) => Promise<Page<T>>,
  options?: UseInfiniteShelfOptions,
) {
  const query = useInfiniteQuery({
    queryKey,
    queryFn: ({ pageParam }) => fetchPage({ page: pageParam, size: SHELF_PAGE_SIZE, sort: options?.sort }),
    initialPageParam: 0,
    getNextPageParam: (lastPage) => (lastPage.last ? undefined : lastPage.number + 1),
    enabled: options?.enabled ?? true,
    placeholderData: (previous) => previous,
  })

  const lockRef = useRef(false)
  const rawFetchNextPage = query.fetchNextPage
  const fetchNextPage = useCallback(async () => {
    if (lockRef.current) return
    lockRef.current = true
    try {
      await rawFetchNextPage()
    } finally {
      lockRef.current = false
    }
  }, [rawFetchNextPage])

  return { ...query, fetchNextPage }
}

/** Flatten the accumulated pages into the shelf's item list. */
export function shelfItems<T>(data: InfiniteData<Page<T>> | undefined): T[] {
  return data?.pages.flatMap((page) => page.content) ?? []
}

/**
 * Guarded fetchNextPage trigger for HorizontalShelf's onNearEnd callback:
 * stops at the last page; concurrency is already handled inside
 * useInfiniteShelf's ref lock, this check only avoids pointless invocations.
 */
export function shelfFetchNext(query: {
  hasNextPage: boolean
  isFetchingNextPage: boolean
  fetchNextPage: () => unknown
}): () => void {
  return () => {
    if (query.hasNextPage && !query.isFetchingNextPage) void query.fetchNextPage()
  }
}
