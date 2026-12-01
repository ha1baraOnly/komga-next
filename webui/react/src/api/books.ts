import { http } from './client'
import { pageQuery } from './pageParams'
import type {
  BookDto,
  BookImportDto,
  BookMetadataBatchUpdateDto,
  BookMetadataUpdateDto,
  BookSearch,
  BookThumbnailDto,
  Page,
  PageDto,
  PageRequest,
  ReadListDto,
} from './types'

const API = '/api/v1/books'

export type NextBookMode = 'series' | 'random' | 'library' | 'all' | 'all-random'

export interface NextBookSearch extends BookSearch {
  sort?: string[]
}

export function getBooksList(search: BookSearch, pageRequest?: PageRequest): Promise<Page<BookDto>> {
  return http.post<Page<BookDto>>(`${API}/list`, search, { query: pageQuery(pageRequest) })
}

export function getBooksOnDeck(libraryIds: string[] | undefined, pageRequest?: PageRequest): Promise<Page<BookDto>> {
  return http.get<Page<BookDto>>(`${API}/ondeck`, {
    query: { ...pageQuery(pageRequest), library_id: libraryIds },
  })
}

export function getBook(bookId: string): Promise<BookDto> {
  return http.get<BookDto>(`${API}/${encodeURIComponent(bookId)}`)
}

export function getNextBook(bookId: string, mode?: NextBookMode, search?: NextBookSearch): Promise<BookDto> {
  if (search) {
    return http.post<BookDto>(`${API}/${encodeURIComponent(bookId)}/next`, search, {
      query: mode ? { mode } : undefined,
    })
  }
  return http.get<BookDto>(`${API}/${encodeURIComponent(bookId)}/next`, { query: mode ? { mode } : undefined })
}

export function getPreviousBook(bookId: string): Promise<BookDto> {
  return http.get<BookDto>(`${API}/${encodeURIComponent(bookId)}/previous`)
}

export function getBookPages(bookId: string): Promise<PageDto[]> {
  return http.get<PageDto[]>(`${API}/${encodeURIComponent(bookId)}/pages`)
}

export function getBookReadLists(bookId: string): Promise<ReadListDto[]> {
  return http.get<ReadListDto[]>(`${API}/${encodeURIComponent(bookId)}/readlists`)
}

export function getDuplicateBooks(pageRequest?: PageRequest): Promise<Page<BookDto>> {
  return http.get<Page<BookDto>>(`${API}/duplicates`, { query: pageQuery(pageRequest) })
}

export function analyzeBook(bookId: string): Promise<void> {
  return http.post<void>(`${API}/${encodeURIComponent(bookId)}/analyze`)
}

export function refreshBookMetadata(bookId: string): Promise<void> {
  return http.post<void>(`${API}/${encodeURIComponent(bookId)}/metadata/refresh`)
}

export function updateBookMetadata(bookId: string, metadata: BookMetadataUpdateDto): Promise<void> {
  return http.patch<void>(`${API}/${encodeURIComponent(bookId)}/metadata`, metadata)
}

export function markBookAsRead(bookId: string): Promise<void> {
  return http.patch<void>(`${API}/${encodeURIComponent(bookId)}/read-progress`, { completed: true })
}

export function markBookAsUnread(bookId: string): Promise<void> {
  return http.delete<void>(`${API}/${encodeURIComponent(bookId)}/read-progress`)
}

export function deleteBookFile(bookId: string): Promise<void> {
  return http.delete<void>(`${API}/${encodeURIComponent(bookId)}/file`)
}

export function getBookThumbnails(bookId: string): Promise<BookThumbnailDto[]> {
  return http.get<BookThumbnailDto[]>(`${API}/${encodeURIComponent(bookId)}/thumbnails`)
}

export function uploadBookThumbnail(bookId: string, file: File, selected: boolean): Promise<void> {
  const body = new FormData()
  body.append('file', file)
  body.append('selected', String(selected))
  return http.post<void>(`${API}/${encodeURIComponent(bookId)}/thumbnails`, body)
}

export function deleteBookThumbnail(bookId: string, thumbnailId: string): Promise<void> {
  return http.delete<void>(`${API}/${encodeURIComponent(bookId)}/thumbnails/${encodeURIComponent(thumbnailId)}`)
}

export function selectBookThumbnail(bookId: string, thumbnailId: string): Promise<void> {
  return http.put<void>(`${API}/${encodeURIComponent(bookId)}/thumbnails/${encodeURIComponent(thumbnailId)}/selected`)
}

export function importBook(dto: BookImportDto): Promise<BookDto> {
  return http.post<BookDto>(`${API}/import`, dto)
}

export function updateBooksMetadataBatch(dto: BookMetadataBatchUpdateDto): Promise<void> {
  return http.patch<void>(`${API}/metadata`, dto)
}
