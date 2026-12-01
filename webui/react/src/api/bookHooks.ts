import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'

import { useInfiniteShelf } from './infiniteShelf'

import {
  analyzeBook,
  deleteBookFile,
  deleteBookThumbnail,
  getBook,
  getDuplicateBooks,
  importBook,
  getBookPages,
  getBookReadLists,
  getBookThumbnails,
  getBooksList,
  getBooksOnDeck,
  getNextBook,
  getPreviousBook,
  markBookAsRead,
  markBookAsUnread,
  refreshBookMetadata,
  selectBookThumbnail,
  updateBookMetadata,
  updateBooksMetadataBatch,
  uploadBookThumbnail,
} from './books'
import { queryKeys } from './queryKeys'
import type { BookImportDto, BookMetadataBatchUpdateDto, BookMetadataUpdateDto, BookSearch, PageRequest } from './types'

export function useBooksList(search: BookSearch, pageRequest?: PageRequest, enabled = true) {
  return useQuery({
    queryKey: queryKeys.books.list(search, pageRequest),
    queryFn: () => getBooksList(search, pageRequest),
    placeholderData: (previous) => previous,
    enabled,
  })
}

export function useBooksOnDeck(libraryIds: string[] | undefined, pageRequest?: PageRequest, enabled = true) {
  return useQuery({
    queryKey: queryKeys.books.onDeck(libraryIds, pageRequest),
    queryFn: () => getBooksOnDeck(libraryIds, pageRequest),
    enabled,
  })
}

/**
 * Shelf variant: accumulates pages as the horizontal shelf scrolls near its end
 * (legacy PageLoader parity). The 'infinite' key suffix keeps the infinite
 * query's data shape distinct from the single-page variant sharing the same
 * search parameters.
 */
export function useInfiniteBooksList(search: BookSearch, sort: string[], enabled = true) {
  return useInfiniteShelf(
    [...queryKeys.books.list(search, { sort }), 'infinite'],
    (pageRequest) => getBooksList(search, { ...pageRequest, sort }),
    { enabled, sort },
  )
}

export function useInfiniteBooksOnDeck(libraryIds: string[] | undefined, enabled = true) {
  return useInfiniteShelf(
    [...queryKeys.books.onDeck(libraryIds), 'infinite'],
    (pageRequest) => getBooksOnDeck(libraryIds, pageRequest),
    { enabled },
  )
}

export function useBook(bookId: string | undefined) {
  return useQuery({
    queryKey: queryKeys.books.detail(bookId ?? ''),
    queryFn: () => getBook(bookId as string),
    enabled: Boolean(bookId),
  })
}

export function useNextBook(bookId: string | undefined, enabled = true) {
  return useQuery({
    queryKey: queryKeys.books.next(bookId ?? ''),
    queryFn: () => getNextBook(bookId as string),
    enabled: Boolean(bookId) && enabled,
    retry: false,
  })
}

export function usePreviousBook(bookId: string | undefined, enabled = true) {
  return useQuery({
    queryKey: queryKeys.books.previous(bookId ?? ''),
    queryFn: () => getPreviousBook(bookId as string),
    enabled: Boolean(bookId) && enabled,
    retry: false,
  })
}

export function useBookPages(bookId: string | undefined) {
  return useQuery({
    queryKey: queryKeys.books.pages(bookId ?? ''),
    queryFn: () => getBookPages(bookId as string),
    enabled: Boolean(bookId),
  })
}

export function useBookReadLists(bookId: string | undefined) {
  return useQuery({
    queryKey: queryKeys.books.readLists(bookId ?? ''),
    queryFn: () => getBookReadLists(bookId as string),
    enabled: Boolean(bookId),
  })
}

export function useDuplicateBooks(pageRequest?: PageRequest) {
  return useQuery({
    queryKey: queryKeys.books.duplicates(pageRequest),
    queryFn: () => getDuplicateBooks(pageRequest),
    placeholderData: (previous) => previous,
  })
}

function useBookInvalidation() {
  const queryClient = useQueryClient()
  return () => {
    void queryClient.invalidateQueries({ queryKey: ['books'] })
    void queryClient.invalidateQueries({ queryKey: ['series'] })
  }
}

export function useBookMutations(bookId?: string) {
  const invalidate = useBookInvalidation()
  const queryClient = useQueryClient()

  const update = useMutation({
    mutationFn: (metadata: BookMetadataUpdateDto) => updateBookMetadata(bookId as string, metadata),
    onSuccess: invalidate,
  })
  const markRead = useMutation({ mutationFn: () => markBookAsRead(bookId as string), onSuccess: invalidate })
  const markUnread = useMutation({ mutationFn: () => markBookAsUnread(bookId as string), onSuccess: invalidate })
  const analyze = useMutation({ mutationFn: () => analyzeBook(bookId as string), onSuccess: invalidate })
  const refreshMetadata = useMutation({
    mutationFn: () => refreshBookMetadata(bookId as string),
    onSuccess: invalidate,
  })
  const remove = useMutation({ mutationFn: () => deleteBookFile(bookId as string), onSuccess: invalidate })
  const uploadThumbnail = useMutation({
    mutationFn: ({ file, selected }: { file: File; selected: boolean }) =>
      uploadBookThumbnail(bookId as string, file, selected),
    onSuccess: () => {
      invalidate()
      void queryClient.invalidateQueries({ queryKey: ['thumbnails', 'book', bookId] })
    },
  })
  const deleteThumbnail = useMutation({
    mutationFn: (thumbnailId: string) => deleteBookThumbnail(bookId as string, thumbnailId),
    onSuccess: () => void queryClient.invalidateQueries({ queryKey: ['thumbnails', 'book', bookId] }),
  })
  const selectThumbnail = useMutation({
    mutationFn: (thumbnailId: string) => selectBookThumbnail(bookId as string, thumbnailId),
    onSuccess: () => void queryClient.invalidateQueries({ queryKey: ['thumbnails', 'book', bookId] }),
  })

  return { update, markRead, markUnread, analyze, refreshMetadata, remove, uploadThumbnail, deleteThumbnail, selectThumbnail }
}

export function useBookThumbnails(bookId: string | undefined, enabled = true) {
  return useQuery({
    queryKey: ['thumbnails', 'book', bookId] as const,
    queryFn: () => getBookThumbnails(bookId as string),
    enabled: Boolean(bookId) && enabled,
  })
}

export function useBatchBookUpdate() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (dto: BookMetadataBatchUpdateDto) => updateBooksMetadataBatch(dto),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['books'] })
      void queryClient.invalidateQueries({ queryKey: ['series'] })
    },
  })
}

export function useImportBook() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (dto: BookImportDto) => importBook(dto),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['books'] })
      void queryClient.invalidateQueries({ queryKey: ['series'] })
    },
  })
}

export function usePerBookMetadataUpdate() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (entries: { bookId: string; metadata: BookMetadataUpdateDto }[]) =>
      Promise.all(entries.map((entry) => updateBookMetadata(entry.bookId, entry.metadata))),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['books'] })
      void queryClient.invalidateQueries({ queryKey: ['series'] })
    },
  })
}

export function useBulkBookReadState() {
  const invalidate = useBookInvalidation()
  return useMutation({
    mutationFn: ({ bookIds, read }: { bookIds: string[]; read: boolean }) =>
      Promise.all(bookIds.map((bookId) => (read ? markBookAsRead(bookId) : markBookAsUnread(bookId)))),
    onSuccess: invalidate,
  })
}

export function useBulkBookFileDelete() {
  const invalidate = useBookInvalidation()
  return useMutation({
    mutationFn: (bookIds: string[]) => Promise.all(bookIds.map((bookId) => deleteBookFile(bookId))),
    onSuccess: invalidate,
  })
}
