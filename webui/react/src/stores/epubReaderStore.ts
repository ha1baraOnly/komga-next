import { create } from 'zustand'
import { persist } from 'zustand/middleware'

export type EpubAppearance = 'readium-default-on' | 'readium-sepia-on' | 'readium-night-on'
export type EpubColumnCount = 'auto' | '1' | '2'
export type EpubReadingDirection = 'auto' | 'ltr' | 'rtl'

export const EPUB_APPEARANCES: EpubAppearance[] = ['readium-default-on', 'readium-sepia-on', 'readium-night-on']
export const EPUB_COLUMN_COUNTS: EpubColumnCount[] = ['auto', '1', '2']
export const EPUB_READING_DIRECTIONS: EpubReadingDirection[] = ['auto', 'ltr', 'rtl']

interface EpubReaderSettings {
  appearance: EpubAppearance
  verticalScroll: boolean
  columnCount: EpubColumnCount
  direction: EpubReadingDirection
  fontSize: number
  lineHeight: number
  pageMargins: number
  fontFamily: string
  navigationClick: boolean
  navigationButtons: boolean
}

interface EpubReaderState extends EpubReaderSettings {
  update: (patch: Partial<EpubReaderSettings>) => void
}

const DEFAULTS: EpubReaderSettings = {
  appearance: 'readium-default-on',
  verticalScroll: false,
  columnCount: 'auto',
  direction: 'auto',
  fontSize: 100,
  lineHeight: 1,
  pageMargins: 1,
  fontFamily: 'Original',
  navigationClick: true,
  navigationButtons: true,
}

function clamp(value: unknown, min: number, max: number, fallback: number): number {
  return typeof value === 'number' && Number.isFinite(value) ? Math.min(Math.max(value, min), max) : fallback
}

function normalize(settings: Partial<EpubReaderSettings> | undefined): EpubReaderSettings {
  const saved = settings ?? {}
  return {
    appearance: EPUB_APPEARANCES.includes(saved.appearance as EpubAppearance) ? saved.appearance as EpubAppearance : DEFAULTS.appearance,
    verticalScroll: typeof saved.verticalScroll === 'boolean' ? saved.verticalScroll : DEFAULTS.verticalScroll,
    columnCount: EPUB_COLUMN_COUNTS.includes(saved.columnCount as EpubColumnCount) ? saved.columnCount as EpubColumnCount : DEFAULTS.columnCount,
    direction: EPUB_READING_DIRECTIONS.includes(saved.direction as EpubReadingDirection) ? saved.direction as EpubReadingDirection : DEFAULTS.direction,
    fontSize: clamp(saved.fontSize, 50, 300, DEFAULTS.fontSize),
    lineHeight: clamp(saved.lineHeight, 0.5, 3, DEFAULTS.lineHeight),
    pageMargins: clamp(saved.pageMargins, 0.5, 4, DEFAULTS.pageMargins),
    fontFamily: typeof saved.fontFamily === 'string' && saved.fontFamily !== '' ? saved.fontFamily : DEFAULTS.fontFamily,
    navigationClick: typeof saved.navigationClick === 'boolean' ? saved.navigationClick : DEFAULTS.navigationClick,
    navigationButtons: typeof saved.navigationButtons === 'boolean' ? saved.navigationButtons : DEFAULTS.navigationButtons,
  }
}

/**
 * EPUB reader display preferences, persisted per browser under the `komga-react:*`
 * namespace. Shared reader preferences (`alwaysFullscreen`, `nextBookMode`) stay in
 * the main reader store because the Divina reader uses the same values.
 */
export const useEpubReaderStore = create<EpubReaderState>()(
  persist(
    (set) => ({
      ...DEFAULTS,
      update: (patch) => set((state) => normalize({ ...state, ...patch })),
    }),
    {
      name: 'komga-react:epub-reader',
      version: 1,
      partialize: (state) => ({
        appearance: state.appearance,
        verticalScroll: state.verticalScroll,
        columnCount: state.columnCount,
        direction: state.direction,
        fontSize: state.fontSize,
        lineHeight: state.lineHeight,
        pageMargins: state.pageMargins,
        fontFamily: state.fontFamily,
        navigationClick: state.navigationClick,
        navigationButtons: state.navigationButtons,
      }),
      merge: (persisted, current) => ({
        ...current,
        ...normalize(persisted as Partial<EpubReaderSettings> | undefined),
      }),
    },
  ),
)
