import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'

import {
  analyzeLibrary,
  cleanAllLibrariesSinglePageBooks,
  cleanLibrarySinglePageBooks,
  createLibrary,
  deleteLibrary,
  emptyLibraryTrash,
  getLibrary,
  refreshLibraryMetadata,
  scanLibrary,
  updateLibrary,
} from './libraries'
import { queryKeys } from './queryKeys'
import { librariesQueryOptions } from './sessionQueries'
import type { LibraryUpsertDto } from './types'

export function useLibraries() {
  return useQuery(librariesQueryOptions)
}

export function useLibrary(libraryId: string | undefined) {
  return useQuery({
    queryKey: queryKeys.libraries.detail(libraryId ?? ''),
    queryFn: () => getLibrary(libraryId as string),
    enabled: Boolean(libraryId),
    // Keep the previous library visible while the next one loads: switching libraries
    // otherwise collapses nav affordances (actions menu, counts) for a loading frame.
    placeholderData: (previous) => previous,
  })
}

export function useLibraryMutations() {
  const queryClient = useQueryClient()
  const invalidate = () => void queryClient.invalidateQueries({ queryKey: queryKeys.libraries.all })

  const create = useMutation({ mutationFn: (library: LibraryUpsertDto) => createLibrary(library), onSuccess: invalidate })
  const update = useMutation({
    mutationFn: ({ libraryId, library }: { libraryId: string; library: LibraryUpsertDto }) =>
      updateLibrary(libraryId, library),
    onSuccess: invalidate,
  })
  const remove = useMutation({ mutationFn: (libraryId: string) => deleteLibrary(libraryId), onSuccess: invalidate })
  const scan = useMutation({ mutationFn: ({ libraryId, deep }: { libraryId: string; deep?: boolean }) => scanLibrary(libraryId, deep) })
  const analyze = useMutation({ mutationFn: (libraryId: string) => analyzeLibrary(libraryId) })
  const refreshMetadata = useMutation({ mutationFn: (libraryId: string) => refreshLibraryMetadata(libraryId) })
  const emptyTrash = useMutation({ mutationFn: (libraryId: string) => emptyLibraryTrash(libraryId) })
  const cleanSinglePage = useMutation({ mutationFn: (libraryId: string) => cleanLibrarySinglePageBooks(libraryId) })
  const cleanAllSinglePage = useMutation({ mutationFn: () => cleanAllLibrariesSinglePageBooks() })

  return { create, update, remove, scan, analyze, refreshMetadata, emptyTrash, cleanSinglePage, cleanAllSinglePage }
}
