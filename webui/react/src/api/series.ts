import { http } from './client'
import { pageQuery } from './pageParams'
import type {
  CollectionDto,
  GroupCountDto,
  Page,
  PageRequest,
  SeriesDto,
  SeriesMetadataUpdateDto,
  SeriesSearch,
  SeriesThumbnailDto,
} from './types'

const API = '/api/v1/series'

export function getSeriesList(search: SeriesSearch, pageRequest?: PageRequest): Promise<Page<SeriesDto>> {
  return http.post<Page<SeriesDto>>(`${API}/list`, search, { query: pageQuery(pageRequest) })
}

export function getSeriesGroups(search: SeriesSearch): Promise<GroupCountDto[]> {
  return http.post<GroupCountDto[]>(`${API}/list/alphabetical-groups`, search)
}

export function getNewSeries(libraryIds: string[] | undefined, pageRequest?: PageRequest): Promise<Page<SeriesDto>> {
  return http.get<Page<SeriesDto>>(`${API}/new`, {
    query: { ...pageQuery(pageRequest), library_id: libraryIds },
  })
}

export function getUpdatedSeries(libraryIds: string[] | undefined, pageRequest?: PageRequest): Promise<Page<SeriesDto>> {
  return http.get<Page<SeriesDto>>(`${API}/updated`, {
    query: { ...pageQuery(pageRequest), library_id: libraryIds },
  })
}

export function getSeries(seriesId: string): Promise<SeriesDto> {
  return http.get<SeriesDto>(`${API}/${encodeURIComponent(seriesId)}`)
}

export function getSeriesCollections(seriesId: string): Promise<CollectionDto[]> {
  return http.get<CollectionDto[]>(`${API}/${encodeURIComponent(seriesId)}/collections`)
}

export function scanSeries(seriesId: string): Promise<void> {
  return http.post<void>(`${API}/${encodeURIComponent(seriesId)}/scan`)
}

export function analyzeSeries(seriesId: string): Promise<void> {
  return http.post<void>(`${API}/${encodeURIComponent(seriesId)}/analyze`)
}

export function refreshSeriesMetadata(seriesId: string): Promise<void> {
  return http.post<void>(`${API}/${encodeURIComponent(seriesId)}/metadata/refresh`)
}

export function updateSeriesMetadata(seriesId: string, metadata: SeriesMetadataUpdateDto): Promise<void> {
  return http.patch<void>(`${API}/${encodeURIComponent(seriesId)}/metadata`, metadata)
}

export function markSeriesAsRead(seriesId: string): Promise<void> {
  return http.post<void>(`${API}/${encodeURIComponent(seriesId)}/read-progress`)
}

export function markSeriesAsUnread(seriesId: string): Promise<void> {
  return http.delete<void>(`${API}/${encodeURIComponent(seriesId)}/read-progress`)
}

export function deleteSeriesFile(seriesId: string): Promise<void> {
  return http.delete<void>(`${API}/${encodeURIComponent(seriesId)}/file`)
}

export function getSeriesThumbnails(seriesId: string): Promise<SeriesThumbnailDto[]> {
  return http.get<SeriesThumbnailDto[]>(`${API}/${encodeURIComponent(seriesId)}/thumbnails`)
}

export function uploadSeriesThumbnail(seriesId: string, file: File, selected: boolean): Promise<void> {
  const body = new FormData()
  body.append('file', file)
  body.append('selected', String(selected))
  return http.post<void>(`${API}/${encodeURIComponent(seriesId)}/thumbnails`, body)
}

export function deleteSeriesThumbnail(seriesId: string, thumbnailId: string): Promise<void> {
  return http.delete<void>(`${API}/${encodeURIComponent(seriesId)}/thumbnails/${encodeURIComponent(thumbnailId)}`)
}

export function selectSeriesThumbnail(seriesId: string, thumbnailId: string): Promise<void> {
  return http.put<void>(`${API}/${encodeURIComponent(seriesId)}/thumbnails/${encodeURIComponent(thumbnailId)}/selected`)
}
