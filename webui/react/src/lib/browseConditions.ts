// Condition factories mapping browse filter (key, value, exclude) triples onto
// series/book search conditions. Pure logic shared by every browse page.

import type { BookCondition, MediaProfile, MediaStatus, ReadStatus, SeriesCondition, SeriesStatus } from '@/api/types'

import { FILTER_ANY_VALUE } from './browseFilters'
import { allOfSeries, anyOfSeries } from './searchConditions'

export const AUTHOR_ROLES = ['writer', 'penciller', 'inker', 'colorist', 'letterer', 'cover', 'editor', 'translator'] as const

export type ConditionFactory<T> = (value: string, exclude: boolean) => T | undefined

/** Release-date include: within the calendar year; exclude: outside it or unknown (legacy parity). */
function releaseDateSeries(value: string, exclude: boolean): SeriesCondition | undefined {
  const year = Number.parseInt(value, 10)
  if (!Number.isFinite(year)) return undefined
  const pad = String(year).padStart(4, '0')
  if (exclude) {
    return anyOfSeries([
      { releaseDate: { operator: 'after', dateTime: `${pad}-12-31T12:00:00Z` } },
      { releaseDate: { operator: 'before', dateTime: `${pad}-01-01T12:00:00Z` } },
      { releaseDate: { operator: 'isNull' } },
    ])
  }
  return allOfSeries([
    { releaseDate: { operator: 'after', dateTime: `${String(year - 1).padStart(4, '0')}-12-31T12:00:00Z` } },
    { releaseDate: { operator: 'before', dateTime: `${String(year + 1).padStart(4, '0')}-01-01T12:00:00Z` } },
  ])
}

function authorSeries(role: string): ConditionFactory<SeriesCondition> {
  return (value, exclude) => {
    if (value === FILTER_ANY_VALUE) {
      return { author: { operator: exclude ? 'isNot' : 'is', value: { role } } }
    }
    return { author: { operator: exclude ? 'isNot' : 'is', value: { name: value, role } } }
  }
}

function authorBook(role: string): ConditionFactory<BookCondition> {
  return (value, exclude) => {
    if (value === FILTER_ANY_VALUE) {
      return { author: { operator: exclude ? 'isNot' : 'is', value: { role } } }
    }
    return { author: { operator: exclude ? 'isNot' : 'is', value: { name: value, role } } }
  }
}

/** Series filter factories shared by BrowseLibraries and BrowseCollection. */
export function seriesFilterFactories(): Record<string, ConditionFactory<SeriesCondition>> {
  const factories: Record<string, ConditionFactory<SeriesCondition>> = {
    readStatus: (value, exclude) => ({ readStatus: { operator: exclude ? 'isNot' : 'is', value: value as ReadStatus } }),
    status: (value, exclude) => ({ seriesStatus: { operator: exclude ? 'isNot' : 'is', value: value as SeriesStatus } }),
    genre: (value, exclude) => {
      if (value === FILTER_ANY_VALUE) return { genre: { operator: exclude ? 'isNull' : 'isNotNull' } }
      return { genre: { operator: exclude ? 'isNot' : 'is', value } }
    },
    tag: (value, exclude) => {
      if (value === FILTER_ANY_VALUE) return { tag: { operator: exclude ? 'isNull' : 'isNotNull' } }
      return { tag: { operator: exclude ? 'isNot' : 'is', value } }
    },
    publisher: (value, exclude) => {
      if (value === FILTER_ANY_VALUE) return { publisher: { operator: exclude ? 'is' : 'isNot', value: '' } }
      return { publisher: { operator: exclude ? 'isNot' : 'is', value } }
    },
    language: (value, exclude) => {
      if (value === FILTER_ANY_VALUE) return { language: { operator: exclude ? 'is' : 'isNot', value: '' } }
      return { language: { operator: exclude ? 'isNot' : 'is', value } }
    },
    ageRating: (value, exclude) => {
      if (value === 'None') return { ageRating: { operator: exclude ? 'isNotNull' : 'isNull' } }
      const numeric = Number.parseInt(value, 10)
      if (!Number.isFinite(numeric)) return undefined
      return { ageRating: { operator: exclude ? 'isNot' : 'is', value: numeric } }
    },
    releaseDate: (value, exclude) => {
      if (value === FILTER_ANY_VALUE) return { releaseDate: { operator: exclude ? 'isNull' : 'isNotNull' } }
      return releaseDateSeries(value, exclude)
    },
    sharingLabel: (value, exclude) => {
      if (value === FILTER_ANY_VALUE) return { sharingLabel: { operator: exclude ? 'isNull' : 'isNotNull' } }
      return { sharingLabel: { operator: exclude ? 'isNot' : 'is', value } }
    },
    library: (value, exclude) => ({ libraryId: { operator: exclude ? 'isNot' : 'is', value } }),
    complete: (_value, exclude) => ({ complete: { operator: exclude ? 'isFalse' : 'isTrue' } }),
    oneshot: (_value, exclude) => ({ oneshot: { operator: exclude ? 'isFalse' : 'isTrue' } }),
    deleted: (_value, exclude) => ({ deleted: { operator: exclude ? 'isFalse' : 'isTrue' } }),
  }
  for (const role of AUTHOR_ROLES) factories[role] = authorSeries(role)
  return factories
}

/** Book filter factories shared by BrowseBooks, BrowseSeries and BrowseReadList. */
export function bookFilterFactories(): Record<string, ConditionFactory<BookCondition>> {
  const factories: Record<string, ConditionFactory<BookCondition>> = {
    readStatus: (value, exclude) => ({ readStatus: { operator: exclude ? 'isNot' : 'is', value: value as ReadStatus } }),
    tag: (value, exclude) => {
      if (value === FILTER_ANY_VALUE) return { tag: { operator: exclude ? 'isNull' : 'isNotNull' } }
      return { tag: { operator: exclude ? 'isNot' : 'is', value } }
    },
    mediaStatus: (value, exclude) => ({ mediaStatus: { operator: exclude ? 'isNot' : 'is', value: value as MediaStatus } }),
    mediaProfile: (value, exclude) => ({ mediaProfile: { operator: exclude ? 'isNot' : 'is', value: value as MediaProfile } }),
    library: (value, exclude) => ({ libraryId: { operator: exclude ? 'isNot' : 'is', value } }),
    oneshot: (_value, exclude) => ({ oneshot: { operator: exclude ? 'isFalse' : 'isTrue' } }),
    deleted: (_value, exclude) => ({ deleted: { operator: exclude ? 'isFalse' : 'isTrue' } }),
  }
  for (const role of AUTHOR_ROLES) factories[role] = authorBook(role)
  return factories
}
