import type { BookCondition, BookSearch } from '@/api/types'

export type ReaderNextBookMode = 'series' | 'random' | 'library' | 'all' | 'all-random'

export interface ReaderNextBookSearch extends BookSearch {
  sort?: string[]
}

export const READER_NEXT_BOOK_MODES: ReaderNextBookMode[] = ['series', 'random', 'library', 'all', 'all-random']
export const READER_NEXT_BOOK_EMPTY_RETRY_COOLDOWN_MS = 1000
export const DEFAULT_READER_NEXT_BOOK_SORT = 'series,metadata.numberSort,asc'

export function isSearchNextBookMode(mode: ReaderNextBookMode): boolean {
  return mode !== 'series'
}

export function isRandomNextBookMode(mode: ReaderNextBookMode): boolean {
  return mode === 'random' || mode === 'all-random'
}

export function buildReaderNextBookRequestKey(bookId: string, mode: ReaderNextBookMode, search?: ReaderNextBookSearch): string {
  return `${bookId}:${mode}:${JSON.stringify(search || null)}`
}

/**
 * Builds the search body for library-wide next-book modes. The React app keeps
 * browse filters in page-local state, so reader next-book scope is derived from
 * library ids and the requested sort only.
 */
export function buildReaderNextBookSearch(libraryIds: string[], sort: string, random: boolean): ReaderNextBookSearch {
  const condition: BookCondition = libraryIds.length === 1
    ? { libraryId: { operator: 'is', value: libraryIds[0] } }
    : { anyOf: libraryIds.map(id => ({ libraryId: { operator: 'is', value: id } as const })) }
  return { condition, sort: [random ? 'random,asc' : sort || DEFAULT_READER_NEXT_BOOK_SORT] }
}

/**
 * Resolves the effective all-library scope. Legacy client settings omit pinned
 * libraries by default and only mark explicit `unpinned` entries, so malformed
 * or missing settings conservatively keep every visible library in scope.
 */
export function resolveReaderPinnedLibraryIds(libraryIds: string[], settingsJson: string | undefined): string[] {
  let settings: Record<string, { unpinned?: boolean }> = {}
  try {
    const parsed = settingsJson ? JSON.parse(settingsJson) as unknown : undefined
    if (parsed && typeof parsed === 'object' && !Array.isArray(parsed)) {
      settings = parsed as Record<string, { unpinned?: boolean }>
    }
  } catch {
    // Missing or malformed settings mean the default pinned state.
  }
  return libraryIds.filter(id => settings[id]?.unpinned !== true)
}

export class ReaderNextBookRequestGuard<T> {
  private currentKey?: string
  private inFlightKey?: string
  private inFlight?: Promise<T | undefined>
  private inFlightToken?: object
  private emptyRetryAt = 0

  async run(key: string, request: () => Promise<T>): Promise<T | undefined> {
    if (key !== this.currentKey) {
      this.currentKey = key
      this.emptyRetryAt = 0
    }

    if (this.inFlight && this.inFlightKey === key) return this.inFlight
    if (Date.now() < this.emptyRetryAt) return undefined

    const token = {}
    const guarded = request()
      .catch(() => undefined)
      .then(result => {
        if (this.currentKey === key && !result) this.emptyRetryAt = Date.now() + READER_NEXT_BOOK_EMPTY_RETRY_COOLDOWN_MS
        return result
      })
      .finally(() => {
        if (this.inFlightToken === token) {
          this.inFlight = undefined
          this.inFlightKey = undefined
          this.inFlightToken = undefined
        }
      })

    this.inFlightKey = key
    this.inFlight = guarded
    this.inFlightToken = token
    return guarded
  }

  isCurrent(key: string): boolean {
    return this.currentKey === key
  }
}
