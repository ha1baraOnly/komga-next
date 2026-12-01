import type { BookCondition, SeriesCondition } from '@/api/types'

// An empty scope means no library is in scope at all, so nothing may match. The
// backend drops empty anyOf groups (which would match everything), hence the
// explicit impossible comparison — pinned-empty `all` scopes depend on this.
const EMPTY_SERIES_SCOPE: SeriesCondition = { libraryId: { operator: 'is', value: '' } }
const EMPTY_BOOK_SCOPE: BookCondition = { libraryId: { operator: 'is', value: '' } }

export function seriesLibraryCondition(libraryIds: string[]): SeriesCondition {
  if (libraryIds.length === 0) return EMPTY_SERIES_SCOPE
  if (libraryIds.length === 1) return { libraryId: { operator: 'is', value: libraryIds[0] } }
  return { anyOf: libraryIds.map((id) => ({ libraryId: { operator: 'is', value: id } as const })) }
}

export function bookLibraryCondition(libraryIds: string[]): BookCondition {
  if (libraryIds.length === 0) return EMPTY_BOOK_SCOPE
  if (libraryIds.length === 1) return { libraryId: { operator: 'is', value: libraryIds[0] } }
  return { anyOf: libraryIds.map((id) => ({ libraryId: { operator: 'is', value: id } as const })) }
}

export function anyOfSeries(conditions: SeriesCondition[]): SeriesCondition {
  return { anyOf: conditions }
}

export function allOfSeries(conditions: SeriesCondition[]): SeriesCondition {
  return { allOf: conditions }
}

export function anyOfBooks(conditions: BookCondition[]): BookCondition {
  return { anyOf: conditions }
}

export function allOfBooks(conditions: BookCondition[]): BookCondition {
  return { allOf: conditions }
}
