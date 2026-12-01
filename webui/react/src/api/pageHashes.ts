import { http } from './client'
import { pageQuery } from './pageParams'
import type { Page, PageRequest } from './types'

const API = '/api/v1/page-hashes'

export type PageHashAction = 'DELETE_AUTO' | 'DELETE_MANUAL' | 'IGNORE'

export interface PageHashKnownDto {
  hash: string
  size?: number
  action: PageHashAction
  deleteCount: number
  matchCount: number
  created: string
  lastModified: string
}

export interface PageHashUnknownDto {
  hash: string
  size?: number
  matchCount: number
}

export interface PageHashMatchDto {
  bookId: string
  url: string
  pageNumber: number
  fileName: string
  fileSize: number
  mediaType: string
}

export interface PageHashCreation {
  hash: string
  size?: number
  action: PageHashAction
}

export function getKnownHashes(actions: PageHashAction[] | undefined, pageRequest?: PageRequest): Promise<Page<PageHashKnownDto>> {
  return http.get<Page<PageHashKnownDto>>(API, {
    query: { ...pageQuery(pageRequest), action: actions && actions.length > 0 ? actions : undefined },
  })
}

export function getUnknownHashes(pageRequest?: PageRequest): Promise<Page<PageHashUnknownDto>> {
  return http.get<Page<PageHashUnknownDto>>(`${API}/unknown`, { query: pageQuery(pageRequest) })
}

export function getPageHashMatches(hash: string, pageRequest?: PageRequest): Promise<Page<PageHashMatchDto>> {
  return http.get<Page<PageHashMatchDto>>(`${API}/${encodeURIComponent(hash)}`, { query: pageQuery(pageRequest) })
}

export function createOrUpdatePageHash(creation: PageHashCreation): Promise<void> {
  return http.put<void>(API, creation)
}

export function deleteAllMatches(hash: string): Promise<void> {
  return http.post<void>(`${API}/${encodeURIComponent(hash)}/delete-all`)
}

export function deleteSingleMatch(hash: string, match: PageHashMatchDto): Promise<void> {
  return http.post<void>(`${API}/${encodeURIComponent(hash)}/delete-match`, match)
}

export function pageHashKnownThumbnailUrl(hash: string): string {
  return `${API}/${encodeURIComponent(hash)}/thumbnail`
}

export function pageHashUnknownThumbnailUrl(hash: string, resize?: number): string {
  const base = `${API}/unknown/${encodeURIComponent(hash)}/thumbnail`
  return resize ? `${base}?resize=${resize}` : base
}

export function bookPageThumbnailUrl(bookId: string, pageNumber: number): string {
  return `/api/v1/books/${encodeURIComponent(bookId)}/pages/${pageNumber}/thumbnail`
}
