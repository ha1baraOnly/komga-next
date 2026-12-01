import { queryOptions } from '@tanstack/react-query'

import { getMe, getUserClientSettings } from './auth'
import { getLibraries } from './libraries'
import { queryKeys } from './queryKeys'

// Route preparation and mounted consumers share keys, cancellation and freshness.
export const meQueryOptions = queryOptions({
  queryKey: queryKeys.users.me,
  queryFn: ({ signal }) => getMe(signal),
  retry: false,
  retryOnMount: false,
  staleTime: 5 * 60 * 1000,
})

export const librariesQueryOptions = queryOptions({
  queryKey: queryKeys.libraries.all,
  queryFn: ({ signal }) => getLibraries(signal),
  staleTime: 5 * 60 * 1000,
})

export const userClientSettingsQueryOptions = queryOptions({
  queryKey: queryKeys.clientSettings.user,
  queryFn: ({ signal }) => getUserClientSettings(signal),
  staleTime: 5 * 60 * 1000,
})
