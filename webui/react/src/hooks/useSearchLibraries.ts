import { useMemo } from 'react'

import { useLibraries } from '@/api/libraryHooks'
import { useUiStore } from '@/stores/uiStore'

/**
 * Library scope shared by the app-bar search box and the `/search` page.
 * Ids of deleted or inaccessible libraries are pruned at read time so a stale
 * persisted selection never silently narrows the search to nothing.
 */
export function useSearchLibraries() {
  const libraries = useLibraries()
  const selectedIds = useUiStore((state) => state.searchLibraryIds)
  const toggleLibrary = useUiStore((state) => state.toggleSearchLibrary)
  const clearLibraries = useUiStore((state) => state.clearSearchLibraries)

  const activeIds = useMemo(() => {
    if (!libraries.data) return []
    return selectedIds.filter((id) => libraries.data.some((library) => library.id === id))
  }, [libraries.data, selectedIds])

  return {
    libraries: libraries.data ?? [],
    selectedIds: activeIds,
    scoped: activeIds.length > 0,
    toggleLibrary,
    clearLibraries,
  }
}
