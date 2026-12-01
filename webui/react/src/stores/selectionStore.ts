import { create } from 'zustand'

/**
 * Stable empty-array fallback for `ids` lookups.
 * zustand v5 feeds selector results straight into `useSyncExternalStore`; a fresh `[]` per call
 * makes every snapshot comparison fail and React re-renders until "Maximum update depth exceeded".
 */
export const EMPTY_SELECTION_IDS: string[] = []

interface SelectionState {
  selecting: Record<string, boolean>
  ids: Record<string, string[]>
  setSelecting: (key: string, selecting: boolean) => void
  setIds: (key: string, ids: string[]) => void
  toggle: (key: string, id: string) => void
  clear: (key: string) => void
}

/** Ephemeral list selection state. Server entities stay in TanStack Query. */
export const useSelectionStore = create<SelectionState>()((set) => ({
  selecting: {},
  ids: {},
  setSelecting: (key, selecting) =>
    set((state) => ({
      selecting: { ...state.selecting, [key]: selecting },
      ids: selecting ? state.ids : { ...state.ids, [key]: [] },
    })),
  setIds: (key, ids) => set((state) => ({ ids: { ...state.ids, [key]: ids } })),
  toggle: (key, id) =>
    set((state) => {
      const current = state.ids[key] ?? []
      return {
        ids: {
          ...state.ids,
          [key]: current.includes(id) ? current.filter((item) => item !== id) : [...current, id],
        },
      }
    }),
  clear: (key) => set((state) => ({ selecting: { ...state.selecting, [key]: false }, ids: { ...state.ids, [key]: [] } })),
}))
