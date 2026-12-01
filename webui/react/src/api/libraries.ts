import { http } from './client'
import type { LibraryDto, LibraryUpsertDto } from './types'

const API = '/api/v1/libraries'

export function getLibraries(signal?: AbortSignal): Promise<LibraryDto[]> {
  return http.get<LibraryDto[]>(API, { signal })
}

export function getLibrary(libraryId: string): Promise<LibraryDto> {
  return http.get<LibraryDto>(`${API}/${encodeURIComponent(libraryId)}`)
}

export function createLibrary(library: LibraryUpsertDto): Promise<LibraryDto> {
  return http.post<LibraryDto>(API, library)
}

export function updateLibrary(libraryId: string, library: LibraryUpsertDto): Promise<LibraryDto> {
  return http.patch<LibraryDto>(`${API}/${encodeURIComponent(libraryId)}`, library)
}

export function deleteLibrary(libraryId: string): Promise<void> {
  return http.delete<void>(`${API}/${encodeURIComponent(libraryId)}`)
}

export function scanLibrary(libraryId: string, deep = false): Promise<void> {
  return http.post<void>(`${API}/${encodeURIComponent(libraryId)}/scan`, undefined, { query: { deep } })
}

export function analyzeLibrary(libraryId: string, force = false): Promise<void> {
  return http.post<void>(`${API}/${encodeURIComponent(libraryId)}/analyze`, undefined, { query: { force } })
}

export function refreshLibraryMetadata(libraryId: string): Promise<void> {
  return http.post<void>(`${API}/${encodeURIComponent(libraryId)}/metadata/refresh`)
}

export function emptyLibraryTrash(libraryId: string): Promise<void> {
  return http.post<void>(`${API}/${encodeURIComponent(libraryId)}/empty-trash`)
}

export function cleanLibrarySinglePageBooks(libraryId: string): Promise<void> {
  return http.post<void>(`${API}/${encodeURIComponent(libraryId)}/clean-single-page-books`)
}

export function cleanAllLibrariesSinglePageBooks(): Promise<void> {
  return http.post<void>(`${API}/clean-single-page-books`)
}
