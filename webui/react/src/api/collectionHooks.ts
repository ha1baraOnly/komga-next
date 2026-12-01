import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'

import { useInfiniteShelf } from './infiniteShelf'
import {
  createCollection,
  deleteCollection,
  deleteCollectionThumbnail,
  getCollection,
  getCollectionSeries,
  getCollectionThumbnails,
  getCollections,
  selectCollectionThumbnail,
  updateCollection,
  uploadCollectionThumbnail,
} from './collections'
import { queryKeys } from './queryKeys'
import { getReadList, getReadListBooks, getReadLists, getReadListThumbnails } from './readlists'
import type { CollectionCreationDto, CollectionUpdateDto, PageRequest } from './types'

export function useCollections(pageRequest?: PageRequest, libraryIds?: string[], search?: string, enabled = true) {
  return useQuery({
    queryKey: queryKeys.collections.list(pageRequest, libraryIds, search),
    queryFn: () => getCollections(pageRequest, { libraryIds, search }),
    enabled,
  })
}

export function useCollection(collectionId: string | undefined) {
  return useQuery({
    queryKey: queryKeys.collections.detail(collectionId ?? ''),
    queryFn: () => getCollection(collectionId as string),
    enabled: Boolean(collectionId),
  })
}

export function useReadLists(pageRequest?: PageRequest, libraryIds?: string[], search?: string, enabled = true) {
  return useQuery({
    queryKey: queryKeys.readLists.list(pageRequest, libraryIds, search),
    queryFn: () => getReadLists(pageRequest, { libraryIds, search }),
    enabled,
  })
}

/**
 * Navigation-tab counts. These intentionally keep the previous scope's total as
 * placeholder data while the next scope loads: legacy never zeroed its counters
 * during library switches, and dropping the tabs for one loading frame reads as
 * header flicker. A one-item page is enough because only totalElements is used.
 */
export function useCollectionCount(libraryIds: string[] | undefined, enabled = true) {
  return useQuery({
    queryKey: queryKeys.collections.count(libraryIds),
    queryFn: () => getCollections({ page: 0, size: 1 }, { libraryIds }),
    enabled,
    placeholderData: (previous) => previous,
  })
}

export function useReadListCount(libraryIds: string[] | undefined, enabled = true) {
  return useQuery({
    queryKey: queryKeys.readLists.count(libraryIds),
    queryFn: () => getReadLists({ page: 0, size: 1 }, { libraryIds }),
    enabled,
    placeholderData: (previous) => previous,
  })
}

/** Shelf variants: see useInfiniteBooksList for the key-shape rationale. */
export function useInfiniteCollections(libraryIds: string[] | undefined, search: string | undefined, enabled = true) {
  return useInfiniteShelf(
    [...queryKeys.collections.list(undefined, libraryIds, search), 'infinite'],
    (pageRequest) => getCollections(pageRequest, { libraryIds, search }),
    { enabled },
  )
}

export function useInfiniteReadLists(libraryIds: string[] | undefined, search: string | undefined, enabled = true) {
  return useInfiniteShelf(
    [...queryKeys.readLists.list(undefined, libraryIds, search), 'infinite'],
    (pageRequest) => getReadLists(pageRequest, { libraryIds, search }),
    { enabled },
  )
}

export function useReadList(readListId: string | undefined) {
  return useQuery({
    queryKey: queryKeys.readLists.detail(readListId ?? ''),
    queryFn: () => getReadList(readListId as string),
    enabled: Boolean(readListId),
  })
}

export function useCollectionSeries(collectionId: string | undefined, pageRequest?: PageRequest, enabled = true) {
  return useQuery({
    queryKey: queryKeys.collections.series(collectionId ?? '', pageRequest),
    queryFn: () => getCollectionSeries(collectionId as string, pageRequest),
    enabled: Boolean(collectionId) && enabled,
    placeholderData: (previous) => previous,
  })
}

export function useReadListBooks(readListId: string | undefined, pageRequest?: PageRequest, enabled = true) {
  return useQuery({
    queryKey: queryKeys.readLists.books(readListId ?? '', pageRequest),
    queryFn: () => getReadListBooks(readListId as string, pageRequest),
    enabled: Boolean(readListId) && enabled,
    placeholderData: (previous) => previous,
  })
}

function useOrganizationInvalidation() {
  const queryClient = useQueryClient()
  return () => {
    void queryClient.invalidateQueries({ queryKey: ['collections'] })
    void queryClient.invalidateQueries({ queryKey: ['readlists'] })
    void queryClient.invalidateQueries({ queryKey: ['series'] })
    void queryClient.invalidateQueries({ queryKey: ['books'] })
  }
}

export function useCollectionMutations(collectionId?: string) {
  const invalidate = useOrganizationInvalidation()
  const queryClient = useQueryClient()

  const create = useMutation({ mutationFn: (dto: CollectionCreationDto) => createCollection(dto), onSuccess: invalidate })
  const update = useMutation({
    mutationFn: (dto: CollectionUpdateDto) => updateCollection(collectionId as string, dto),
    onSuccess: invalidate,
  })
  const remove = useMutation({
    mutationFn: (id?: string) => deleteCollection(id ?? (collectionId as string)),
    onSuccess: invalidate,
  })
  const uploadThumbnail = useMutation({
    mutationFn: ({ file, selected }: { file: File; selected: boolean }) =>
      uploadCollectionThumbnail(collectionId as string, file, selected),
    onSuccess: () => void queryClient.invalidateQueries({ queryKey: queryKeys.collections.thumbnails(collectionId ?? '') }),
  })
  const deleteThumbnail = useMutation({
    mutationFn: (thumbnailId: string) => deleteCollectionThumbnail(collectionId as string, thumbnailId),
    onSuccess: () => void queryClient.invalidateQueries({ queryKey: queryKeys.collections.thumbnails(collectionId ?? '') }),
  })
  const selectThumbnail = useMutation({
    mutationFn: (thumbnailId: string) => selectCollectionThumbnail(collectionId as string, thumbnailId),
    onSuccess: () => void queryClient.invalidateQueries({ queryKey: queryKeys.collections.thumbnails(collectionId ?? '') }),
  })

  return { create, update, remove, uploadThumbnail, deleteThumbnail, selectThumbnail }
}

export function useCollectionThumbnails(collectionId: string | undefined, enabled = true) {
  return useQuery({
    queryKey: queryKeys.collections.thumbnails(collectionId ?? ''),
    queryFn: () => getCollectionThumbnails(collectionId as string),
    enabled: Boolean(collectionId) && enabled,
  })
}

export function useReadListThumbnails(readListId: string | undefined, enabled = true) {
  return useQuery({
    queryKey: queryKeys.readLists.thumbnails(readListId ?? ''),
    queryFn: () => getReadListThumbnails(readListId as string),
    enabled: Boolean(readListId) && enabled,
  })
}

export function useAddSeriesToCollection() {
  const invalidate = useOrganizationInvalidation()
  return useMutation({
    mutationFn: ({ collectionId, seriesIds }: { collectionId: string; seriesIds: string[] }) =>
      updateCollection(collectionId, { seriesIds }),
    onSuccess: invalidate,
  })
}
