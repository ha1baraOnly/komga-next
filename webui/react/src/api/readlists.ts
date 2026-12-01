import { http } from './client'
import { pageQuery } from './pageParams'
import type {
  BookDto,
  Page,
  PageRequest,
  ReadListCreationDto,
  ReadListDto,
  ReadListRequestMatchDto,
  ReadListThumbnailDto,
  ReadListUpdateDto,
} from './types'

const API = '/api/v1/readlists'

export function getReadLists(
  pageRequest?: PageRequest,
  options: { libraryIds?: string[]; search?: string } = {},
): Promise<Page<ReadListDto>> {
  return http.get<Page<ReadListDto>>(API, {
    query: { ...pageQuery(pageRequest), library_id: options.libraryIds, search: options.search },
  })
}

export function getReadList(readListId: string): Promise<ReadListDto> {
  return http.get<ReadListDto>(`${API}/${encodeURIComponent(readListId)}`)
}

export function getReadListBooks(readListId: string, pageRequest?: PageRequest): Promise<Page<BookDto>> {
  return http.get<Page<BookDto>>(`${API}/${encodeURIComponent(readListId)}/books`, {
    query: pageQuery(pageRequest),
  })
}

export function getReadListBookSiblingNext(readListId: string, bookId: string): Promise<BookDto> {
  return http.get<BookDto>(
    `${API}/${encodeURIComponent(readListId)}/books/${encodeURIComponent(bookId)}/next`,
  )
}

export function getReadListBookSiblingPrevious(readListId: string, bookId: string): Promise<BookDto> {
  return http.get<BookDto>(
    `${API}/${encodeURIComponent(readListId)}/books/${encodeURIComponent(bookId)}/previous`,
  )
}

export function createReadList(dto: ReadListCreationDto): Promise<ReadListDto> {
  return http.post<ReadListDto>(API, dto)
}

export function updateReadList(readListId: string, dto: ReadListUpdateDto): Promise<ReadListDto> {
  return http.patch<ReadListDto>(`${API}/${encodeURIComponent(readListId)}`, dto)
}

export function deleteReadList(readListId: string): Promise<void> {
  return http.delete<void>(`${API}/${encodeURIComponent(readListId)}`)
}

export function getReadListThumbnails(readListId: string): Promise<ReadListThumbnailDto[]> {
  return http.get<ReadListThumbnailDto[]>(`${API}/${encodeURIComponent(readListId)}/thumbnails`)
}

export function uploadReadListThumbnail(readListId: string, file: File, selected: boolean): Promise<void> {
  const body = new FormData()
  body.append('file', file)
  body.append('selected', String(selected))
  return http.post<void>(`${API}/${encodeURIComponent(readListId)}/thumbnails`, body)
}

export function deleteReadListThumbnail(readListId: string, thumbnailId: string): Promise<void> {
  return http.delete<void>(
    `${API}/${encodeURIComponent(readListId)}/thumbnails/${encodeURIComponent(thumbnailId)}`,
  )
}

export function selectReadListThumbnail(readListId: string, thumbnailId: string): Promise<void> {
  return http.put<void>(
    `${API}/${encodeURIComponent(readListId)}/thumbnails/${encodeURIComponent(thumbnailId)}/selected`,
  )
}

export function matchReadListComicRack(file: File): Promise<ReadListRequestMatchDto> {
  const body = new FormData()
  body.append('file', file)
  return http.post<ReadListRequestMatchDto>(`${API}/match/comicrack`, body)
}
