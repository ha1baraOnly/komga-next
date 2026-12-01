import type { LibraryDto } from '@/api/types'

/** Shape of the `webui.libraries` user client setting (legacy parity). */
export interface LibraryPinSetting {
  unpinned?: boolean
  order?: number
}

export type LibraryPinSettings = Record<string, LibraryPinSetting>

export const WEBUI_LIBRARIES_SETTING_KEY = 'webui.libraries'

/**
 * Parses the `webui.libraries` setting JSON. Legacy tolerates malformed or missing
 * values by treating every library as pinned and unordered, so the same forgiving
 * semantics apply here.
 */
export function parseLibraryPinSettings(json: string | undefined): LibraryPinSettings {
  if (!json) return {}
  try {
    const parsed = JSON.parse(json) as unknown
    if (parsed && typeof parsed === 'object' && !Array.isArray(parsed)) {
      return parsed as LibraryPinSettings
    }
  } catch {
    // fall through to the default
  }
  return {}
}

export interface PinnedLibrary<T extends Pick<LibraryDto, 'id'>> {
  library: T
  unpinned: boolean
  order: number | undefined
}

/**
 * Merges pin settings into the library list and sorts by the stored order.
 * Legacy sorts with `a.order - b.order` where missing values produce NaN and keep
 * their relative position through the stable sort; the same visual outcome is
 * guaranteed here deterministically: ordered entries first by order value, then
 * unordered entries in their original sequence. A newly added library therefore
 * lands at the end until the user reorders, which matches what legacy users
 * perceive once any reorder has happened.
 */
export function mergePinSettings<T extends Pick<LibraryDto, 'id'>>(
  libraries: T[],
  settings: LibraryPinSettings,
): PinnedLibrary<T>[] {
  const merged = libraries.map((library, index) => ({
    library,
    unpinned: settings[library.id]?.unpinned === true,
    order: typeof settings[library.id]?.order === 'number' ? settings[library.id]?.order : undefined,
    originalIndex: index,
  }))
  merged.sort((a, b) => {
    if (a.order !== undefined && b.order !== undefined) return a.order - b.order
    if (a.order !== undefined) return -1
    if (b.order !== undefined) return 1
    return a.originalIndex - b.originalIndex
  })
  return merged.map(({ library, unpinned, order }) => ({ library, unpinned, order }))
}

export function splitPinned<T extends Pick<LibraryDto, 'id'>>(
  libraries: T[],
  settings: LibraryPinSettings,
): { pinned: T[]; unpinned: T[]; ordered: PinnedLibrary<T>[] } {
  const ordered = mergePinSettings(libraries, settings)
  return {
    ordered,
    pinned: ordered.filter((entry) => !entry.unpinned).map((entry) => entry.library),
    unpinned: ordered.filter((entry) => entry.unpinned).map((entry) => entry.library),
  }
}

/**
 * Legacy reorder semantics: every library receives its positional order, so a single
 * reorder pass rewrites the order field of the whole list while unpinned flags survive.
 */
export function settingsAfterReorder(settings: LibraryPinSettings, orderedIds: string[]): LibraryPinSettings {
  const next: LibraryPinSettings = { ...settings }
  orderedIds.forEach((id, index) => {
    next[id] = { ...next[id], order: index }
  })
  return next
}

/** Single-library patch merge, mirroring the legacy `updateLibrarySetting` action. */
export function settingsAfterPatch(
  settings: LibraryPinSettings,
  libraryId: string,
  patch: LibraryPinSetting,
): LibraryPinSettings {
  return { ...settings, [libraryId]: { ...settings[libraryId], ...patch } }
}

/**
 * Effective pinned ids for the `all` scope, matching the reader-side
 * resolveReaderPinnedLibraryIds rule: explicit unpinned entries drop out,
 * everything else stays in scope.
 */
export function pinnedLibraryIds(libraryIds: string[], settings: LibraryPinSettings): string[] {
  return libraryIds.filter((id) => settings[id]?.unpinned !== true)
}
