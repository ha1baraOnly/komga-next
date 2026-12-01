import { useQuery } from '@tanstack/react-query'

import type { PageHashAction, PageHashUnknownDto } from './pageHashes'
import { getKnownHashes, getPageHashMatches, getUnknownHashes } from './pageHashes'
import { queryKeys } from './queryKeys'
import type { PageRequest } from './types'

export function useKnownPageHashes(actions: PageHashAction[] | undefined, pageRequest?: PageRequest) {
  return useQuery({
    queryKey: queryKeys.pageHashes.known(actions, pageRequest),
    queryFn: () => getKnownHashes(actions, pageRequest),
    placeholderData: (previous) => previous,
  })
}

export function useUnknownPageHashes(pageRequest?: PageRequest) {
  return useQuery({
    queryKey: queryKeys.pageHashes.unknown(pageRequest),
    queryFn: () => getUnknownHashes(pageRequest),
    placeholderData: (previous) => previous,
  })
}

export function usePageHashMatches(hash: string | undefined, pageRequest?: PageRequest) {
  return useQuery({
    queryKey: queryKeys.pageHashes.matches(hash ?? '', pageRequest),
    queryFn: () => getPageHashMatches(hash ?? '', pageRequest),
    enabled: !!hash,
    placeholderData: (previous) => previous,
  })
}

export type { PageHashUnknownDto }
