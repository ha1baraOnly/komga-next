import { useQuery } from '@tanstack/react-query'

import {
  type ReferentialScope,
  getAgeRatings,
  getAuthors,
  getBookTags,
  getGenres,
  getLanguages,
  getPublishers,
  getSeriesReleaseDates,
  getSharingLabels,
  getTags,
} from './referential'
import { queryKeys } from './queryKeys'

export function useGenres(scope?: ReferentialScope, enabled = true) {
  return useQuery({
    queryKey: queryKeys.referential.genres(scope),
    queryFn: () => getGenres(scope),
    enabled,
    staleTime: 10 * 60 * 1000,
  })
}

export function useTags(scope?: ReferentialScope, enabled = true) {
  return useQuery({
    queryKey: queryKeys.referential.tags(scope),
    queryFn: () => getTags(scope),
    enabled,
    staleTime: 10 * 60 * 1000,
  })
}

export function useBookTags(scope?: ReferentialScope, enabled = true) {
  return useQuery({
    queryKey: queryKeys.referential.bookTags(scope),
    queryFn: () => getBookTags(scope),
    enabled,
    staleTime: 10 * 60 * 1000,
  })
}

export function usePublishers(scope?: ReferentialScope, enabled = true) {
  return useQuery({
    queryKey: queryKeys.referential.publishers(scope),
    queryFn: () => getPublishers(scope),
    enabled,
    staleTime: 10 * 60 * 1000,
  })
}

export function useLanguages(scope?: ReferentialScope, enabled = true) {
  return useQuery({
    queryKey: queryKeys.referential.languages(scope),
    queryFn: () => getLanguages(scope),
    enabled,
    staleTime: 10 * 60 * 1000,
  })
}

export function useAgeRatings(scope?: ReferentialScope, enabled = true) {
  return useQuery({
    queryKey: queryKeys.referential.ageRatings(scope),
    queryFn: () => getAgeRatings(scope),
    enabled,
    staleTime: 10 * 60 * 1000,
  })
}

export function useSharingLabels(scope?: ReferentialScope, enabled = true) {
  return useQuery({
    queryKey: queryKeys.referential.sharingLabels(scope),
    queryFn: () => getSharingLabels(scope),
    enabled,
    staleTime: 10 * 60 * 1000,
  })
}

export function useSeriesReleaseDates(scope?: ReferentialScope, enabled = true) {
  return useQuery({
    queryKey: queryKeys.referential.releaseDates(scope),
    queryFn: () => getSeriesReleaseDates(scope),
    enabled,
    staleTime: 10 * 60 * 1000,
  })
}

export function useAuthorNames(role: string, search: string | undefined, scope?: ReferentialScope, enabled = true) {
  return useQuery({
    queryKey: queryKeys.referential.authors(search, role, scope),
    queryFn: () => getAuthors(search, role, scope),
    enabled,
    staleTime: 5 * 60 * 1000,
  })
}
