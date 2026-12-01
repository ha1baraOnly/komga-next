import { http } from './client'
import type { DirectoryListingDto, TransientBookDto } from './types'

const API = '/api/v1/transient-books'
const FILESYSTEM_API = '/api/v1/filesystem'

export function scanTransientBooks(path: string): Promise<TransientBookDto[]> {
  return http.post<TransientBookDto[]>(API, { path })
}

export function analyzeTransientBook(transientBookId: string): Promise<TransientBookDto> {
  return http.post<TransientBookDto>(`${API}/${encodeURIComponent(transientBookId)}/analyze`)
}

export function clearTransientBooks(): Promise<void> {
  return http.delete<void>(API)
}

export function getDirectoryListing(path: string, showFiles: boolean): Promise<DirectoryListingDto> {
  return http.post<DirectoryListingDto>(FILESYSTEM_API, { path, showFiles })
}
