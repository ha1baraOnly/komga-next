// Framework-agnostic Readium/EPUB location conversion helpers.
// Ported from webui/legacy/src/functions/readium.ts. Adaptations for the React app:
// - URLs resolve through `@/lib/urls` (dev proxy relative paths are absolutized with
//   the page origin because the reader engine resolves resources against absolute URLs).
// - `createR2Progression` emits `modified` as an ISO string: the React API/outbox layer
//   never converts JSON dates, while `r2ProgressionToReadingPosition` converts the ISO
//   string back into the `Date` object the reader engine types expect.
// - The reader device id lives in the `komga-react:*` storage namespace.
import type { Locator, ReadingPosition } from '@d-i-t-a/reader'

import type { ReaderProgression } from '@/lib/readerProgress'
import { absoluteApiUrl, urls } from '@/lib/urls'
import { readerOperationId } from '@/lib/readerProgress'

const API_BOOKS_PREFIX = '/api/v1/books/'
const RESOURCE_SEGMENT = '/resource/'
const DEVICE_STORAGE_KEY = 'komga-react:reader-device.v1'

export interface R2Location {
  fragment?: string[]
  progression?: number
  position?: number
  totalProgression?: number
}

export interface R2Locator {
  href: string
  type: string
  title?: string
  locations: R2Location
  text?: { before?: string; after?: string; highlight?: string }
}

interface EngineLocations {
  fragment?: string
  progression?: number
  position?: number
  totalProgression?: number
  remainingPositions?: number
  totalRemainingPositions?: number
}

let deviceId: string | undefined

function readerDeviceId(): string {
  if (deviceId) return deviceId
  try {
    const saved = window.localStorage.getItem(DEVICE_STORAGE_KEY)
    if (saved && /^[a-zA-Z0-9._-]{1,128}$/.test(saved)) deviceId = saved
    else {
      deviceId = readerOperationId()
      window.localStorage.setItem(DEVICE_STORAGE_KEY, deviceId)
    }
  } catch {
    deviceId = deviceId || readerOperationId()
  }
  return deviceId
}

export function createR2Progression(locator: Locator): ReaderProgression {
  return {
    modified: new Date().toISOString(),
    device: {
      name: 'Komga-webui',
      id: readerDeviceId(),
    },
    locator: locatorToR2Locator(locator),
  }
}

export function toReaderLocatorFromHref(rawHref: string): { href: string; fragment?: string } {
  const { path, fragment } = splitHrefAndFragment(rawHref)
  const normalizedHref = normalizePublicationHref(path)
  return {
    href: normalizedHref,
    fragment: decodeFragment(fragment),
  }
}

export function toReaderNavigationTarget(rawHref: string, bookId: string, baseHref?: string): { href: string; fragment?: string } {
  const { path, fragment } = splitHrefAndFragment(rawHref)
  return {
    href: resolveNavigationHref(path, bookId, baseHref),
    fragment: decodeFragment(fragment),
  }
}

export function locatorToR2Locator(locator: Locator): R2Locator {
  return {
    href: normalizePublicationHref(locator.href),
    type: locator.type || 'application/octet-stream',
    title: locator.title,
    locations: locationsToR2Location(locator.locations),
    text: locator.text ? { ...locator.text } : undefined,
  }
}

function locationsToR2Location(location: EngineLocations): R2Location {
  return {
    fragment: location.fragment ? [location.fragment] : undefined,
    progression: location.progression,
    position: location.position,
    totalProgression: location.totalProgression,
  }
}

export function r2ProgressionToReadingPosition(progression: ReaderProgression | undefined, bookId: string): ReadingPosition | undefined {
  try {
    if (!progression?.locator) {
      return undefined
    }
    const locator = progression.locator

    const href = buildAbsoluteResourceHref(locator.href || '', bookId)
    if (!href) {
      return undefined
    }

    const locations = locator.locations
    const created = new Date(progression.modified)

    return {
      created: Number.isNaN(created.getTime()) ? new Date(0) : created,
      href: href,
      type: locator.type,
      title: locator.title,
      locations: {
        fragment: firstFragment(locations?.fragment as unknown),
        position: locations?.position,
        progression: locations?.progression,
        totalProgression: locations?.totalProgression,
      },
      text: locator.text,
    }
  } catch {
    return undefined
  }
}

function normalizePublicationHref(rawHref: string): string {
  if (!rawHref) {
    return ''
  }

  let href = rawHref.trim()
  if (!href) {
    return ''
  }

  href = splitHrefAndFragment(href).path
  if (isHttpURL(href)) {
    try {
      const parsed = new URL(href)
      href = `${parsed.pathname}${parsed.search}`
    } catch {
      // keep original href
    }
  }

  if (urls.apiOriginNoSlash && href.startsWith(urls.apiOriginNoSlash)) {
    href = href.slice(urls.apiOriginNoSlash.length)
  }

  const matchTarget = href.startsWith('/') ? href : `/${href}`
  const booksIndex = matchTarget.indexOf(API_BOOKS_PREFIX)
  if (booksIndex >= 0) {
    const resourceIndex = matchTarget.indexOf(RESOURCE_SEGMENT, booksIndex)
    if (resourceIndex >= 0) {
      href = matchTarget.slice(resourceIndex + RESOURCE_SEGMENT.length)
    }
  }

  return normalizeRelativePublicationPath(href)
}

function buildAbsoluteResourceHref(rawHref: string, bookId: string): string {
  const href = rawHref.trim()
  if (!href) {
    return ''
  }

  if (isHttpURL(href)) {
    return href
  }

  if (/\/?api\/v1\/books\//.test(href)) {
    return resolveApiBoundHref(href)
  }

  const normalizedPath = normalizePublicationHref(href)
  if (!normalizedPath) {
    return ''
  }
  return absoluteApiUrl(`/api/v1/books/${bookId}/resource/${normalizedPath}`)
}

/**
 * Resolves hrefs that already carry the `/api/v1/books/` path with URL constructor
 * semantics: root-relative candidates replace the deployment base path, exactly
 * mirroring the legacy reader (`new URL(candidate, originNoSlash + '/')`).
 * Reader-engine URLs must be absolute because r2-shared-js resolves publication
 * resources against them.
 */
function resolveApiBoundHref(candidate: string): string {
  const rootRelative = candidate.startsWith('/') ? candidate : `/${candidate}`
  const originNoSlash = urls.apiOriginNoSlash || urls.pageOrigin
  try {
    return new URL(rootRelative, `${originNoSlash || 'http://localhost'}/`).toString()
  } catch {
    return absoluteApiUrl(rootRelative)
  }
}

function resolveNavigationHref(rawHref: string, bookId: string, baseHref?: string): string {
  const href = rawHref.trim()
  if (!href) {
    return ''
  }

  if (isHttpURL(href)) {
    return href
  }

  if (/\/?api\/v1\/books\//.test(href)) {
    return resolveApiBoundHref(href)
  }

  if (!href.startsWith('/')) {
    const resolvedWithBase = resolveNavigationHrefAgainstBase(href, bookId, baseHref)
    if (resolvedWithBase) {
      return resolvedWithBase
    }
  }

  return buildAbsoluteResourceHref(href, bookId)
}

function resolveNavigationHrefAgainstBase(rawHref: string, bookId: string, baseHref?: string): string {
  const base = baseHref?.trim()
  if (!base) {
    return ''
  }

  const basePath = splitHrefAndFragment(base).path
  if (!basePath) {
    return ''
  }

  const baseAbsolute = buildAbsoluteResourceHref(basePath, bookId)
  if (!baseAbsolute) {
    return ''
  }

  try {
    const resolved = new URL(rawHref, baseAbsolute)
    return buildAbsoluteResourceHref(`${resolved.pathname}${resolved.search}`, bookId)
  } catch {
    return ''
  }
}

function splitHrefAndFragment(href: string): { path: string; fragment?: string } {
  const index = href.indexOf('#')
  if (index < 0) {
    return { path: href }
  }
  return {
    path: href.slice(0, index),
    fragment: href.slice(index + 1),
  }
}

function decodeFragment(fragment?: string): string | undefined {
  if (!fragment) {
    return undefined
  }
  if (fragment.startsWith('#')) {
    fragment = fragment.slice(1)
  }
  try {
    return decodeURIComponent(fragment)
  } catch {
    return fragment
  }
}

function isHttpURL(value: string): boolean {
  return value.startsWith('http://') || value.startsWith('https://')
}

function normalizeRelativePublicationPath(rawPath: string): string {
  const normalized = rawPath
    .trim()
    .replace(/\\/g, '/')
    .replace(/^\/+/, '')

  if (!normalized) {
    return ''
  }

  const segments: string[] = []
  for (const part of normalized.split('/')) {
    if (!part || part === '.') {
      continue
    }
    if (part === '..') {
      if (segments.length > 0) {
        segments.pop()
      }
      continue
    }
    segments.push(part)
  }
  return segments.join('/')
}

function firstFragment(fragment: unknown): string | undefined {
  if (!fragment) {
    return undefined
  }
  if (typeof fragment === 'string') {
    return fragment
  }
  if (Array.isArray(fragment) && fragment.length > 0 && typeof fragment[0] === 'string') {
    return fragment[0]
  }
  return undefined
}
