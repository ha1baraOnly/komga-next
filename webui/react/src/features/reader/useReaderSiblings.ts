import { useMemo, useRef } from 'react'
import { useQuery } from '@tanstack/react-query'

import { getNextBook, getPreviousBook } from '@/api/books'
import { useLibraries } from '@/api/libraryHooks'
import { queryKeys } from '@/api/queryKeys'
import { getReadListBookSiblingNext, getReadListBookSiblingPrevious } from '@/api/readlists'
import { useUserClientSettings } from '@/api/settingsHooks'
import type { BookDto } from '@/api/types'
import {
  buildReaderNextBookRequestKey,
  buildReaderNextBookSearch,
  DEFAULT_READER_NEXT_BOOK_SORT,
  isRandomNextBookMode,
  isSearchNextBookMode,
  ReaderNextBookRequestGuard,
  resolveReaderPinnedLibraryIds,
  type ReaderNextBookMode,
  type ReaderNextBookSearch,
} from '@/lib/readerNextBook'

interface UseReaderSiblingsOptions {
  book?: BookDto
  readListId?: string
  nextBookMode: ReaderNextBookMode
}

/**
 * Keeps sibling lookup in TanStack Query while preserving the legacy reader's
 * request identity, in-flight deduplication, and empty-random retry cooldown.
 */
export function useReaderSiblings({ book, readListId, nextBookMode }: UseReaderSiblingsOptions) {
  const libraries = useLibraries()
  const clientSettings = useUserClientSettings()
  const guardRef = useRef<ReaderNextBookRequestGuard<BookDto> | null>(null)
  if (!guardRef.current) guardRef.current = new ReaderNextBookRequestGuard<BookDto>()

  const visibleLibraryIds = useMemo(
    () => libraries.data?.map(library => library.id) ?? [],
    [libraries.data],
  )
  const pinnedLibraryIds = useMemo(
    () => resolveReaderPinnedLibraryIds(visibleLibraryIds, clientSettings.data?.['webui.libraries']?.value),
    [visibleLibraryIds, clientSettings.data],
  )

  const nextSearch = useMemo<ReaderNextBookSearch | undefined>(() => {
    if (!book || readListId || !isSearchNextBookMode(nextBookMode)) return undefined
    const libraryScoped = nextBookMode === 'library' || nextBookMode === 'random'
    const libraryIds = libraryScoped ? [book.libraryId] : pinnedLibraryIds
    if (libraryScoped && libraryIds.length === 0) return undefined
    return buildReaderNextBookSearch(
      libraryIds,
      DEFAULT_READER_NEXT_BOOK_SORT,
      isRandomNextBookMode(nextBookMode),
    )
  }, [book, readListId, nextBookMode, pinnedLibraryIds])

  const searchScopeReady = useMemo(() => {
    if (!book) return false
    if (readListId || !isSearchNextBookMode(nextBookMode)) return true
    if (nextBookMode === 'library' || nextBookMode === 'random') return Boolean(book.libraryId)
    return libraries.isSuccess && (clientSettings.isSuccess || clientSettings.isError)
  }, [book, readListId, nextBookMode, libraries.isSuccess, clientSettings.isSuccess, clientSettings.isError])

  const next = useQuery({
    queryKey: queryKeys.books.readerNext(book?.id ?? '', nextBookMode, readListId, nextSearch),
    enabled: Boolean(book?.id) && searchScopeReady,
    retry: false,
    staleTime: isRandomNextBookMode(nextBookMode) ? 0 : 30_000,
    queryFn: async (): Promise<BookDto | null> => {
      if (!book) return null
      if (readListId) {
        try {
          return await getReadListBookSiblingNext(readListId, book.id)
        } catch {
          return null
        }
      }

      const key = buildReaderNextBookRequestKey(book.id, nextBookMode, nextSearch)
      const result = await guardRef.current?.run(
        key,
        () => getNextBook(book.id, nextBookMode, nextSearch),
      )
      return guardRef.current?.isCurrent(key) ? result ?? null : null
    },
  })

  const previous = useQuery({
    queryKey: queryKeys.books.readerPrevious(book?.id ?? '', readListId),
    enabled: Boolean(book?.id),
    retry: false,
    staleTime: 30_000,
    queryFn: async (): Promise<BookDto | null> => {
      if (!book) return null
      try {
        return readListId
          ? await getReadListBookSiblingPrevious(readListId, book.id)
          : await getPreviousBook(book.id)
      } catch {
        return null
      }
    },
  })

  return { next, previous }
}
