import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'

import { userClientSettingsQueryOptions } from './sessionQueries'
import {
  deleteUserClientSettings,
  getGlobalClientSettings,
  getSettings,
  updateGlobalClientSettings,
  updateSettings,
  updateUserClientSettings,
} from './settings'
import { queryKeys } from './queryKeys'
import type { SettingsUpdateDto } from './types'

export function useUserClientSettings() {
  return useQuery(userClientSettingsQueryOptions)
}

const USER_SETTINGS_MUTATION_SCOPE = 'user-client-settings'

export function useUserClientSettingMutations() {
  const queryClient = useQueryClient()
  const invalidate = () => void queryClient.invalidateQueries({ queryKey: queryKeys.clientSettings.user })

  const update = useMutation({
    mutationFn: (settings: Record<string, { value: string }>) => updateUserClientSettings(settings),
    // Client-setting documents are whole-value replacements (not deep patches), so
    // concurrent writes must not complete out of order; same-scope mutations run serially.
    scope: { id: USER_SETTINGS_MUTATION_SCOPE },
    onSuccess: () => {
      // When a newer write is already queued behind this one, its completion performs the
      // authoritative sync. Syncing intermediate state now would refetch server data that
      // predates the queued writes and regress newer optimistic values (notably rapid
      // pin/reorder keystrokes), visible as a flicker back and forth.
      // Defer the check past the mutation's own success dispatch: onSuccess runs while the
      // mutation itself still counts as pending, so an immediate count can never reach zero.
      setTimeout(() => {
        const newerWritePending =
          queryClient.isMutating({
            predicate: (mutation) => mutation.options.scope?.id === USER_SETTINGS_MUTATION_SCOPE,
          }) > 0
        if (!newerWritePending) invalidate()
      }, 0)
    },
    // Optimistic consumers (notably library pinning) resynchronize with server truth
    // even when a write cannot be persisted.
    onError: invalidate,
  })
  const remove = useMutation({
    mutationFn: (keys: string[]) => deleteUserClientSettings(keys),
    onSuccess: invalidate,
  })

  return { update, remove }
}

export function usePosterPreferences(): { stretch: boolean; blurUnread: boolean } {
  const settings = useUserClientSettings()
  return {
    stretch: settings.data?.['webui.poster.stretch']?.value === 'true',
    blurUnread: settings.data?.['webui.poster.blur_unread']?.value === 'true',
  }
}

export function useServerSettings() {
  return useQuery({
    queryKey: queryKeys.settings.server,
    queryFn: getSettings,
  })
}

export function useServerSettingsMutation() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (settings: SettingsUpdateDto) => updateSettings(settings),
    onSuccess: () => void queryClient.invalidateQueries({ queryKey: queryKeys.settings.server }),
  })
}

export function useGlobalClientSettings() {
  return useQuery({
    queryKey: queryKeys.clientSettings.globalAdmin,
    queryFn: getGlobalClientSettings,
  })
}

export function useGlobalClientSettingMutation() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (settings: Record<string, { value: string; allowUnauthorized: boolean }>) =>
      updateGlobalClientSettings(settings),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: queryKeys.clientSettings.globalAdmin })
      void queryClient.invalidateQueries({ queryKey: queryKeys.clientSettings.global })
      void queryClient.invalidateQueries({ queryKey: queryKeys.clientSettings.user })
    },
  })
}
