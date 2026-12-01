import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'

import { getClaimStatus, getGlobalClientSettings, getMeWithAuth, getOAuth2Providers, logout } from './auth'
import { queryKeys } from './queryKeys'
import { meQueryOptions } from './sessionQueries'
import type { UserDto } from './types'

export function useMe() {
  return useQuery(meQueryOptions)
}

export function useClaimStatus() {
  return useQuery({
    queryKey: queryKeys.claim,
    queryFn: getClaimStatus,
    retry: false,
    staleTime: 30 * 1000,
  })
}

export function useOAuth2Providers() {
  return useQuery({
    queryKey: queryKeys.oauth2.providers,
    queryFn: getOAuth2Providers,
    retry: false,
    staleTime: 5 * 60 * 1000,
  })
}

export function useGlobalClientSettings() {
  return useQuery({
    queryKey: queryKeys.clientSettings.global,
    queryFn: getGlobalClientSettings,
    retry: false,
    staleTime: 5 * 60 * 1000,
  })
}

export function useLoginMutation() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ email, password, rememberMe }: { email: string; password: string; rememberMe: boolean }) =>
      getMeWithAuth(email, password, rememberMe),
    onSuccess: (user: UserDto) => {
      // Never let data from a previous session leak into a different account.
      queryClient.clear()
      queryClient.setQueryData(queryKeys.users.me, user)
      void queryClient.invalidateQueries({ queryKey: queryKeys.clientSettings.global })
    },
  })
}

export function useLogoutMutation() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: logout,
    onSettled: async () => {
      // Abort early session/scope requests before they can affect a later login.
      await queryClient.cancelQueries()
      // Mark the session as signed out without removing the active query, which would refetch and 401.
      queryClient.setQueryData(queryKeys.users.me, null)
      queryClient.removeQueries({ predicate: (query) =>
        query.queryKey.length !== 2 || query.queryKey[0] !== 'users' || query.queryKey[1] !== 'me',
      })
    },
  })
}
