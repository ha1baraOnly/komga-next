import { useCallback, useMemo } from 'react'
import { useSearchParams } from 'react-router'

import {
  type ActiveFilters,
  type FilterModes,
  clearFiltersParam,
  filtersEmpty,
  parseFiltersParam,
  parseModesParam,
  writeGroupParam,
} from '@/lib/browseFilters'
import { DEFAULT_PAGE_SIZE, useUiStore } from '@/stores/uiStore'

export interface UseBrowseStateOptions {
  /** Filter group keys this page understands; unknown URL keys are dropped. */
  filterKeys: string[]
  /** Sort applied when the URL has no valid sort. */
  defaultSort: string
  /** Accepted `sort` param values; invalid values fall back to defaultSort. */
  validSorts: string[]
  /** uiStore page-size preference key (per list context). */
  pageSizeKey: string
}

export interface BrowseState {
  page: number
  pageSize: number
  sort: string
  search: string
  filters: ActiveFilters
  modes: FilterModes
  filtersActive: boolean
  setPage: (page: number) => void
  setPageSize: (size: number) => void
  setSort: (sort: string) => void
  setSearch: (search: string) => void
  setGroup: (key: string, values: ActiveFilters[string], allOf: boolean) => void
  setFilters: (filters: ActiveFilters, modes: FilterModes) => void
  resetFilters: () => void
}

/**
 * URL-query driven browse state (legacy `$route.query` parity).
 * Every mutation rewrites the current search params with `replace`, so list
 * state is shareable and survives navigation without stuffing the history stack.
 * Default values are omitted to keep URLs clean.
 */
export function useBrowseState({ filterKeys, defaultSort, validSorts, pageSizeKey }: UseBrowseStateOptions): BrowseState {
  const [searchParams, setSearchParams] = useSearchParams()
  const storedPageSize = useUiStore((state) => state.pageSizes[pageSizeKey] ?? DEFAULT_PAGE_SIZE)
  const setStoredPageSize = useUiStore((state) => state.setPageSize)

  const page = useMemo(() => {
    const raw = Number.parseInt(searchParams.get('page') ?? '', 10)
    return Number.isFinite(raw) && raw > 1 ? raw : 1
  }, [searchParams])

  const pageSize = useMemo(() => {
    const raw = Number.parseInt(searchParams.get('pageSize') ?? '', 10)
    return Number.isFinite(raw) && raw > 0 ? raw : storedPageSize
  }, [searchParams, storedPageSize])

  const sort = useMemo(() => {
    const raw = searchParams.get('sort')
    return raw && validSorts.includes(raw) ? raw : defaultSort
  }, [searchParams, validSorts, defaultSort])

  const search = useMemo(() => searchParams.get('search') ?? '', [searchParams])

  const filters = useMemo(() => parseFiltersParam(searchParams, filterKeys), [searchParams, filterKeys])
  const modes = useMemo(() => parseModesParam(searchParams, filterKeys), [searchParams, filterKeys])

  const update = useCallback(
    (mutate: (params: URLSearchParams) => void) => {
      const next = new URLSearchParams(searchParams)
      mutate(next)
      setSearchParams(next, { replace: true })
    },
    [searchParams, setSearchParams],
  )

  const setPage = useCallback(
    (nextPage: number) => {
      update((params) => {
        if (nextPage > 1) params.set('page', String(nextPage))
        else params.delete('page')
      })
    },
    [update],
  )

  const resetPage = (params: URLSearchParams) => params.delete('page')

  const setPageSize = useCallback(
    (size: number) => {
      setStoredPageSize(pageSizeKey, size)
      update((params) => {
        if (size !== DEFAULT_PAGE_SIZE) params.set('pageSize', String(size))
        else params.delete('pageSize')
        resetPage(params)
      })
    },
    [pageSizeKey, setStoredPageSize, update],
  )

  const setSort = useCallback(
    (nextSort: string) => {
      update((params) => {
        if (nextSort !== defaultSort) params.set('sort', nextSort)
        else params.delete('sort')
        resetPage(params)
      })
    },
    [defaultSort, update],
  )

  const setSearch = useCallback(
    (nextSearch: string) => {
      update((params) => {
        if (nextSearch) params.set('search', nextSearch)
        else params.delete('search')
        resetPage(params)
      })
    },
    [update],
  )

  const setGroup = useCallback(
    (key: string, values: ActiveFilters[string], allOf: boolean) => {
      update((params) => {
        writeGroupParam(params, key, values, allOf)
        resetPage(params)
      })
    },
    [update],
  )

  const setFilters = useCallback(
    (nextFilters: ActiveFilters, nextModes: FilterModes) => {
      update((params) => {
        clearFiltersParam(params, filterKeys)
        for (const key of filterKeys) {
          const values = nextFilters[key] ?? []
          if (values.length > 0) writeGroupParam(params, key, values, nextModes[key] === true)
        }
        resetPage(params)
      })
    },
    [filterKeys, update],
  )

  const resetFilters = useCallback(() => {
    update((params) => {
      clearFiltersParam(params, filterKeys)
      params.delete('sort')
      resetPage(params)
    })
  }, [filterKeys, update])

  return {
    page,
    pageSize,
    sort,
    search,
    filters,
    modes,
    filtersActive: !filtersEmpty(filters),
    setPage,
    setPageSize,
    setSort,
    setSearch,
    setGroup,
    setFilters,
    resetFilters,
  }
}
