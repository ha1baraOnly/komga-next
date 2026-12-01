import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'

import { useInfiniteShelf } from './infiniteShelf'
import {
  analyzeSeries,
  deleteSeriesFile,
  getNewSeries,
  getSeries,
  getSeriesCollections,
  getSeriesGroups,
  getSeriesList,
  getSeriesThumbnails,
  getUpdatedSeries,
  markSeriesAsRead,
  markSeriesAsUnread,
  refreshSeriesMetadata,
  scanSeries,
  selectSeriesThumbnail,
  updateSeriesMetadata,
  uploadSeriesThumbnail,
  deleteSeriesThumbnail,
} from './series'
import { queryKeys } from './queryKeys'
import type { PageRequest, SeriesMetadataUpdateDto, SeriesSearch } from './types'

export function useSeriesList(search: SeriesSearch, pageRequest?: PageRequest, enabled = true) {
  return useQuery({
    queryKey: queryKeys.series.list(search, pageRequest),
    queryFn: () => getSeriesList(search, pageRequest),
    placeholderData: (previous) => previous,
    enabled,
  })
}

export function useSeriesGroups(search: SeriesSearch, enabled = true) {
  return useQuery({
    queryKey: queryKeys.series.groups(search),
    queryFn: () => getSeriesGroups(search),
    enabled,
  })
}

export function useSeries(seriesId: string | undefined) {
  return useQuery({
    queryKey: queryKeys.series.detail(seriesId ?? ''),
    queryFn: () => getSeries(seriesId as string),
    enabled: Boolean(seriesId),
  })
}

export function useSeriesCollections(seriesId: string | undefined) {
  return useQuery({
    queryKey: queryKeys.series.collections(seriesId ?? ''),
    queryFn: () => getSeriesCollections(seriesId as string),
    enabled: Boolean(seriesId),
  })
}

export function useNewSeries(libraryIds: string[] | undefined, pageRequest?: PageRequest, enabled = true) {
  return useQuery({
    queryKey: queryKeys.series.new(libraryIds, pageRequest),
    queryFn: () => getNewSeries(libraryIds, pageRequest),
    enabled,
  })
}

export function useUpdatedSeries(libraryIds: string[] | undefined, pageRequest?: PageRequest, enabled = true) {
  return useQuery({
    queryKey: queryKeys.series.updated(libraryIds, pageRequest),
    queryFn: () => getUpdatedSeries(libraryIds, pageRequest),
    enabled,
  })
}

/** Shelf variants: see useInfiniteBooksList for the key-shape rationale. */
export function useInfiniteSeriesList(search: SeriesSearch, sort: string[] | undefined, enabled = true) {
  return useInfiniteShelf(
    [...queryKeys.series.list(search, { sort }), 'infinite'],
    (pageRequest) => getSeriesList(search, { ...pageRequest, sort }),
    { enabled, sort },
  )
}

export function useInfiniteNewSeries(libraryIds: string[] | undefined, enabled = true) {
  return useInfiniteShelf(
    [...queryKeys.series.new(libraryIds), 'infinite'],
    (pageRequest) => getNewSeries(libraryIds, pageRequest),
    { enabled },
  )
}

export function useInfiniteUpdatedSeries(libraryIds: string[] | undefined, enabled = true) {
  return useInfiniteShelf(
    [...queryKeys.series.updated(libraryIds), 'infinite'],
    (pageRequest) => getUpdatedSeries(libraryIds, pageRequest),
    { enabled },
  )
}

function useSeriesInvalidation() {
  const queryClient = useQueryClient()
  return () => {
    void queryClient.invalidateQueries({ queryKey: ['series'] })
    void queryClient.invalidateQueries({ queryKey: ['books'] })
  }
}

export function useSeriesMutations(seriesId?: string) {
  const invalidate = useSeriesInvalidation()
  const queryClient = useQueryClient()

  const update = useMutation({
    mutationFn: (metadata: SeriesMetadataUpdateDto) => updateSeriesMetadata(seriesId as string, metadata),
    onSuccess: invalidate,
  })
  const markRead = useMutation({ mutationFn: () => markSeriesAsRead(seriesId as string), onSuccess: invalidate })
  const markUnread = useMutation({ mutationFn: () => markSeriesAsUnread(seriesId as string), onSuccess: invalidate })
  const scan = useMutation({ mutationFn: () => scanSeries(seriesId as string), onSuccess: invalidate })
  const analyze = useMutation({ mutationFn: () => analyzeSeries(seriesId as string), onSuccess: invalidate })
  const refreshMetadata = useMutation({
    mutationFn: () => refreshSeriesMetadata(seriesId as string),
    onSuccess: invalidate,
  })
  const remove = useMutation({
    mutationFn: () => deleteSeriesFile(seriesId as string),
    onSuccess: invalidate,
  })
  const uploadThumbnail = useMutation({
    mutationFn: ({ file, selected }: { file: File; selected: boolean }) =>
      uploadSeriesThumbnail(seriesId as string, file, selected),
    onSuccess: () => {
      invalidate()
      void queryClient.invalidateQueries({ queryKey: ['thumbnails', 'series', seriesId] })
    },
  })
  const deleteThumbnail = useMutation({
    mutationFn: (thumbnailId: string) => deleteSeriesThumbnail(seriesId as string, thumbnailId),
    onSuccess: () => void queryClient.invalidateQueries({ queryKey: ['thumbnails', 'series', seriesId] }),
  })
  const selectThumbnail = useMutation({
    mutationFn: (thumbnailId: string) => selectSeriesThumbnail(seriesId as string, thumbnailId),
    onSuccess: () => void queryClient.invalidateQueries({ queryKey: ['thumbnails', 'series', seriesId] }),
  })

  return { update, markRead, markUnread, scan, analyze, refreshMetadata, remove, uploadThumbnail, deleteThumbnail, selectThumbnail }
}

export function useSeriesThumbnails(seriesId: string | undefined, enabled = true) {
  return useQuery({
    queryKey: ['thumbnails', 'series', seriesId] as const,
    queryFn: () => getSeriesThumbnails(seriesId as string),
    enabled: Boolean(seriesId) && enabled,
  })
}

export function useSeriesBatchUpdate() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ seriesIds, metadata }: { seriesIds: string[]; metadata: SeriesMetadataUpdateDto }) =>
      Promise.all(seriesIds.map((seriesId) => updateSeriesMetadata(seriesId, metadata))),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['series'] })
      void queryClient.invalidateQueries({ queryKey: ['books'] })
    },
  })
}

export function useBulkSeriesReadState() {
  const invalidate = useSeriesInvalidation()
  return useMutation({
    mutationFn: ({ seriesIds, read }: { seriesIds: string[]; read: boolean }) =>
      Promise.all(seriesIds.map((seriesId) => (read ? markSeriesAsRead(seriesId) : markSeriesAsUnread(seriesId)))),
    onSuccess: invalidate,
  })
}

export function useBulkSeriesFileDelete() {
  const invalidate = useSeriesInvalidation()
  return useMutation({
    mutationFn: (seriesIds: string[]) => Promise.all(seriesIds.map((seriesId) => deleteSeriesFile(seriesId))),
    onSuccess: invalidate,
  })
}
