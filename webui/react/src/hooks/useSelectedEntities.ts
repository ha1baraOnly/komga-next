import { useEffect, useRef } from 'react'

import { EMPTY_SELECTION_IDS, useSelectionStore } from '@/stores/selectionStore'

/**
 * Resolves the ids kept in the selection store back to their entities.
 *
 * The store only keeps ids so a selection can span pagination; we therefore remember every
 * entity rendered while the selection lives in this page, otherwise bulk edit and “add to”
 * dialogs would silently act on the current page only.
 */
export function useSelectedEntities<T extends { id: string }>(key: string, visible: readonly T[]): T[] {
  const ids = useSelectionStore((state) => state.ids[key] ?? EMPTY_SELECTION_IDS)
  const clear = useSelectionStore((state) => state.clear)
  const snapshots = useRef(new Map<string, T>())

  // Populate synchronously: an effect-based version wiped the cache on mount whenever
  // ids was empty, so cached query data never re-populated it and single-entity lookups
  // (for example the delete dialog's file name) silently failed. Remembering deselected
  // entities is intentional because the selection may span pagination, and the map dies
  // with the page anyway.
  for (const entity of visible) snapshots.current.set(entity.id, entity)

  // The remembered copies die with the page, so a selection restored without them must go too.
  useEffect(() => () => clear(key), [clear, key])

  return ids.flatMap((id) => {
    const entity = snapshots.current.get(id)
    return entity ? [entity] : []
  })
}
