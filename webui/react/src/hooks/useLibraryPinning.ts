import { useCallback, useMemo } from 'react'
import { useQueryClient } from '@tanstack/react-query'

import { useLibraries } from '@/api/libraryHooks'
import { queryKeys } from '@/api/queryKeys'
import { useUserClientSettingMutations, useUserClientSettings } from '@/api/settingsHooks'
import type { ClientSettings } from '@/api/types'
import {
  mergePinSettings,
  parseLibraryPinSettings,
  pinnedLibraryIds,
  settingsAfterPatch,
  settingsAfterReorder,
  WEBUI_LIBRARIES_SETTING_KEY,
  type LibraryPinSetting,
} from '@/lib/libraryPinning'

/**
 * Per-user library pin/order state (legacy `webui.libraries` client setting).
 * Pinning is a personal preference stored server-side per user — not an admin
 * operation — so every authenticated user can reorder and unpin, and the same
 * settings drive the reader's all-library scope.
 */
export function useLibraryPinning() {
  const libraries = useLibraries()
  const settings = useUserClientSettings()
  const mutations = useUserClientSettingMutations()
  const queryClient = useQueryClient()

  const pinSettings = useMemo(
    () => parseLibraryPinSettings(settings.data?.[WEBUI_LIBRARIES_SETTING_KEY]?.value),
    [settings.data],
  )

  const ordered = useMemo(() => mergePinSettings(libraries.data ?? [], pinSettings), [libraries.data, pinSettings])
  const pinned = useMemo(() => ordered.filter((entry) => !entry.unpinned).map((entry) => entry.library), [ordered])
  const unpinned = useMemo(() => ordered.filter((entry) => entry.unpinned).map((entry) => entry.library), [ordered])

  // Both sources must settle before consumers derive scopes, otherwise the list
  // flashes the default everything-pinned state while settings are still loading.
  const ready = Boolean(libraries.data) && Boolean(settings.data)

  const persist = useCallback(
    (next: Record<string, LibraryPinSetting>) => {
      const value = JSON.stringify(next)
      // Apply the client-side preference immediately. Besides making pin toggles feel
      // instant, this makes every rapid follow-up action diff from the user's latest
      // intent rather than from the last server snapshot; mutation scoping then
      // serializes the whole-document writes in that same order.
      // Discard any in-flight refetch first: it carries server state that predates this
      // action, and letting it land would regress the optimistic value below (visible as
      // a flicker when the user acts again while the previous write's sync is still in flight).
      // The final serialized write's invalidation refetches server truth afterwards.
      void queryClient.cancelQueries({ queryKey: queryKeys.clientSettings.user, exact: true })
      queryClient.setQueryData<ClientSettings>(queryKeys.clientSettings.user, (current) => ({
        ...(current ?? {}),
        [WEBUI_LIBRARIES_SETTING_KEY]: { ...current?.[WEBUI_LIBRARIES_SETTING_KEY], value },
      }))
      mutations.update.mutate({ [WEBUI_LIBRARIES_SETTING_KEY]: { value } })
    },
    [mutations.update, queryClient],
  )

  const patchLibrary = useCallback(
    (libraryId: string, patch: LibraryPinSetting) => {
      persist(settingsAfterPatch(pinSettings, libraryId, patch))
    },
    [persist, pinSettings],
  )

  /** Legacy reorder semantics: the whole list receives positional order values. */
  const reorder = useCallback(
    (orderedIds: string[]) => {
      persist(settingsAfterReorder(pinSettings, orderedIds))
    },
    [persist, pinSettings],
  )

  return {
    pinned,
    unpinned,
    ordered,
    pinSettings,
    ready,
    patchLibrary,
    reorder,
    saving: mutations.update.isPending,
  }
}

/**
 * The effective `all`-scope library ids: pinned set semantics shared by the browse
 * pages, dashboard and scoped collection/readlist counts. Returns undefined while
 * loading so callers can hold their queries instead of flashing unscoped content.
 */
export function usePinnedLibraryIds(): { ids: string[]; ready: boolean } {
  const { pinned, ready } = useLibraryPinning()
  const ids = useMemo(() => pinned.map((library) => library.id), [pinned])
  return { ids, ready }
}

export { pinnedLibraryIds }
