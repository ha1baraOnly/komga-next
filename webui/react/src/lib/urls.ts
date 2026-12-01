export interface UrlResolutionInput {
  /** Deployment base injected by the Go static handler, for example `/` or `/komga/`. */
  resourceBaseUrl?: string
  /** Absolute API origin override (`VITE_KOMGA_API_URL`). */
  apiUrl?: string
  /** Current page origin, used only when no API override is configured. */
  origin?: string
  /** In development the Vite proxy keeps API calls same-origin, so no prefix is needed. */
  dev?: boolean
}

export interface ResolvedUrls {
  /** Deployment base, always with leading and trailing slashes. */
  base: string
  /** Deployment base without the trailing slash, for router basenames. */
  baseNoSlash: string
  /** Absolute API origin without a trailing slash, or an empty string for same-origin calls. */
  apiOriginNoSlash: string
  /** Absolute API origin with a trailing slash, or `/` for same-origin calls. */
  apiOrigin: string
  /** Origin of the current page. */
  pageOrigin: string
}

export function normalizeBase(value: string | undefined): string {
  const trimmed = (value ?? '').trim()
  if (trimmed === '') return '/'
  const withLeading = trimmed.startsWith('/') ? trimmed : `/${trimmed}`
  return withLeading.endsWith('/') ? withLeading : `${withLeading}/`
}

export function stripTrailingSlash(value: string): string {
  return value.endsWith('/') ? value.slice(0, -1) : value
}

export function joinUrlPath(origin: string, path: string): string {
  const suffix = path.startsWith('/') ? path : `/${path}`
  if (origin === '') return suffix
  return `${stripTrailingSlash(origin)}${suffix}`
}

export function resolveUrls(input: UrlResolutionInput = {}): ResolvedUrls {
  const base = normalizeBase(input.resourceBaseUrl)
  const pageOrigin = stripTrailingSlash((input.origin ?? '').trim())
  const configuredApi = (input.apiUrl ?? '').trim()

  let apiOriginNoSlash = ''
  if (configuredApi !== '') {
    apiOriginNoSlash = stripTrailingSlash(configuredApi)
  } else if (!input.dev && pageOrigin !== '') {
    apiOriginNoSlash = stripTrailingSlash(`${pageOrigin}${base}`)
  }

  return {
    base,
    baseNoSlash: base === '/' ? '/' : stripTrailingSlash(base),
    apiOriginNoSlash,
    apiOrigin: apiOriginNoSlash === '' ? '/' : `${apiOriginNoSlash}/`,
    pageOrigin,
  }
}

export const urls: ResolvedUrls = resolveUrls({
  resourceBaseUrl: typeof window === 'undefined' ? '/' : window.resourceBaseUrl,
  apiUrl: import.meta.env.VITE_KOMGA_API_URL,
  origin: typeof window === 'undefined' ? '' : window.location.origin,
  dev: import.meta.env.DEV,
})

/** Builds an API URL. Relative results (`/api/...`) intentionally use the dev proxy. */
export function apiUrl(path: string): string {
  return joinUrlPath(urls.apiOriginNoSlash, path)
}

/**
 * Builds an absolute API URL. The EPUB reader engine resolves publication resources
 * against the manifest URL, so it cannot work with the relative paths `apiUrl`
 * returns in development; production same-origin URLs are already absolute.
 */
export function absoluteApiUrl(path: string): string {
  const resolved = apiUrl(path)
  if (/^https?:\/\//.test(resolved)) return resolved
  const origin = urls.pageOrigin || (typeof window === 'undefined' ? '' : window.location.origin)
  if (origin === '') return resolved
  return `${origin}${resolved.startsWith('/') ? resolved : `/${resolved}`}`
}

// The EPUB reader engine and its iframe-injected stylesheets require absolute URLs:
// publication resources resolve against the manifest URL, and root-relative injected
// links would lose the deployment base path inside the iframe.
export function bookManifestUrl(bookId: string): string {
  return absoluteApiUrl(`/api/v1/books/${bookId}/manifest`)
}

export function bookPositionsUrl(bookId: string): string {
  return absoluteApiUrl(`/api/v1/books/${bookId}/positions`)
}

export function fontResourceCssUrl(fontFamily: string): string {
  return absoluteApiUrl(`/api/v1/fonts/resource/${encodeURIComponent(fontFamily)}/css`)
}

/** Builds a URL for a file shipped in the frontend `public/` directory. */
export function publicUrl(path: string): string {
  return `${urls.base}${path.replace(/^\/+/, '')}`
}

export function bookThumbnailUrl(bookId: string): string {
  return apiUrl(`/api/v1/books/${bookId}/thumbnail`)
}

export function seriesThumbnailUrl(seriesId: string): string {
  return apiUrl(`/api/v1/series/${seriesId}/thumbnail`)
}

export function collectionThumbnailUrl(collectionId: string): string {
  return apiUrl(`/api/v1/collections/${collectionId}/thumbnail`)
}

export function readListThumbnailUrl(readListId: string): string {
  return apiUrl(`/api/v1/readlists/${readListId}/thumbnail`)
}

export function seriesFileUrl(seriesId: string): string {
  return apiUrl(`/api/v1/series/${seriesId}/file`)
}

export function readListFileUrl(readListId: string): string {
  return apiUrl(`/api/v1/readlists/${readListId}/file`)
}

export function transientBookPageUrl(transientBookId: string, page: number): string {
  return apiUrl(`/api/v1/transient-books/${transientBookId}/pages/${page}`)
}

export function bookFileUrl(bookId: string): string {
  return apiUrl(`/api/v1/books/${bookId}/file`)
}

export function bookPageUrl(bookId: string, page: number, convertTo?: string): string {
  const path = `/api/v1/books/${bookId}/pages/${page}`
  return apiUrl(convertTo ? `${path}?convert=${encodeURIComponent(convertTo)}` : path)
}

export function bookPageThumbnailUrl(bookId: string, page: number): string {
  return apiUrl(`/api/v1/books/${bookId}/pages/${page}/thumbnail`)
}

export function pageHashThumbnailUrl(hash: string): string {
  return apiUrl(`/api/v1/page-hashes/${encodeURIComponent(hash)}/thumbnail`)
}
