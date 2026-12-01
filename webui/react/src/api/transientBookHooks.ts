import { useMutation, useQuery } from '@tanstack/react-query'

import { queryKeys } from './queryKeys'
import { analyzeTransientBook, clearTransientBooks, getDirectoryListing, scanTransientBooks } from './transientBooks'

export function useDirectoryListing(path: string, showFiles: boolean, enabled = true) {
  return useQuery({
    queryKey: queryKeys.filesystem.listing(path, showFiles),
    queryFn: () => getDirectoryListing(path, showFiles),
    enabled,
    retry: false,
  })
}

export function useTransientBookMutations() {
  const scan = useMutation({ mutationFn: (path: string) => scanTransientBooks(path) })
  const analyze = useMutation({ mutationFn: (transientBookId: string) => analyzeTransientBook(transientBookId) })
  const clear = useMutation({ mutationFn: () => clearTransientBooks() })
  return { scan, analyze, clear }
}
