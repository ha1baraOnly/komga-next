import { http } from './client'
import { pageQuery } from './pageParams'
import type {
  CollectionCreationDto,
  CollectionDto,
  CollectionThumbnailDto,
  CollectionUpdateDto,
  Page,
  PageRequest,
  SeriesDto,
} from './types'

const API = '/api/v1/collections'

export function getCollections(
  pageRequest?: PageRequest,
  options: { libraryIds?: string[]; search?: string } = {},
): Promise<Page<CollectionDto>> {
  return http.get<Page<CollectionDto>>(API, {
    query: { ...pageQuery(pageRequest), library_id: options.libraryIds, search: options.search },
  })
}

export function getCollection(collectionId: string): Promise<CollectionDto> {
  return http.get<CollectionDto>(`${API}/${encodeURIComponent(collectionId)}`)
}

export function getCollectionSeries(collectionId: string, pageRequest?: PageRequest): Promise<Page<SeriesDto>> {
  return http.get<Page<SeriesDto>>(`${API}/${encodeURIComponent(collectionId)}/series`, {
    query: pageQuery(pageRequest),
  })
}

export function createCollection(dto: CollectionCreationDto): Promise<CollectionDto> {
  return http.post<CollectionDto>(API, dto)
}

export function updateCollection(collectionId: string, dto: CollectionUpdateDto): Promise<CollectionDto> {
  return http.patch<CollectionDto>(`${API}/${encodeURIComponent(collectionId)}`, dto)
}

export function deleteCollection(collectionId: string): Promise<void> {
  return http.delete<void>(`${API}/${encodeURIComponent(collectionId)}`)
}

export function getCollectionThumbnails(collectionId: string): Promise<CollectionThumbnailDto[]> {
  return http.get<CollectionThumbnailDto[]>(`${API}/${encodeURIComponent(collectionId)}/thumbnails`)
}

export function uploadCollectionThumbnail(collectionId: string, file: File, selected: boolean): Promise<void> {
  const body = new FormData()
  body.append('file', file)
  body.append('selected', String(selected))
  return http.post<void>(`${API}/${encodeURIComponent(collectionId)}/thumbnails`, body)
}

export function deleteCollectionThumbnail(collectionId: string, thumbnailId: string): Promise<void> {
  return http.delete<void>(
    `${API}/${encodeURIComponent(collectionId)}/thumbnails/${encodeURIComponent(thumbnailId)}`,
  )
}

export function selectCollectionThumbnail(collectionId: string, thumbnailId: string): Promise<void> {
  return http.put<void>(
    `${API}/${encodeURIComponent(collectionId)}/thumbnails/${encodeURIComponent(thumbnailId)}/selected`,
  )
}
