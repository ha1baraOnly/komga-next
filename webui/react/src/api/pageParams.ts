import type { QueryValue } from './client'
import type { PageRequest } from './types'

/** Convert a Spring pageable request into query parameters understood by the Go API. */
export function pageQuery(pageRequest: PageRequest | undefined): Record<string, QueryValue> {
  if (!pageRequest) return {}
  return {
    page: pageRequest.page,
    size: pageRequest.size,
    sort: pageRequest.sort,
    unpaged: pageRequest.unpaged,
  }
}
