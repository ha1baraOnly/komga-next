import { http } from './client'
import type { AuthorDto, Page } from './types'

/**
 * Scoping for referential queries. Backend honors `library_id` today;
 * collection/series/readlist scoping is additive — older backends ignore the
 * extra params and simply return the wider (still correct) value set.
 */
export interface ReferentialScope {
  libraryIds?: string[]
  collectionId?: string
  seriesId?: string
  readListId?: string
}

function scopeQuery(scope?: ReferentialScope) {
  if (!scope) return undefined
  return {
    library_id: scope.libraryIds && scope.libraryIds.length > 0 ? scope.libraryIds : undefined,
    collection_id: scope.collectionId,
    series_id: scope.seriesId,
    readlist_id: scope.readListId,
  }
}

export function getAuthors(search?: string, role?: string, scope?: ReferentialScope): Promise<Page<AuthorDto>> {
  return http.get<Page<AuthorDto>>('/api/v2/authors', {
    query: { search, role, ...scopeQuery(scope) },
  })
}

export function getGenres(scope?: ReferentialScope): Promise<string[]> {
  return http.get<string[]>('/api/v1/genres', { query: scopeQuery(scope) })
}

export function getTags(scope?: ReferentialScope): Promise<string[]> {
  return http.get<string[]>('/api/v1/tags', { query: scopeQuery(scope) })
}

export function getBookTags(scope?: ReferentialScope): Promise<string[]> {
  return http.get<string[]>('/api/v1/tags/book', { query: scopeQuery(scope) })
}

export function getSharingLabels(scope?: ReferentialScope): Promise<string[]> {
  return http.get<string[]>('/api/v1/sharing-labels', { query: scopeQuery(scope) })
}

export function getPublishers(scope?: ReferentialScope): Promise<string[]> {
  return http.get<string[]>('/api/v1/publishers', { query: scopeQuery(scope) })
}

export function getAgeRatings(scope?: ReferentialScope): Promise<string[]> {
  return http.get<string[]>('/api/v1/age-ratings', { query: scopeQuery(scope) })
}

export function getLanguages(scope?: ReferentialScope): Promise<string[]> {
  return http.get<string[]>('/api/v1/languages', { query: scopeQuery(scope) })
}

export function getSeriesReleaseDates(scope?: ReferentialScope): Promise<string[]> {
  return http.get<string[]>('/api/v1/series/release-dates', { query: scopeQuery(scope) })
}
