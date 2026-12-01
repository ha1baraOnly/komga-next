import { create } from 'zustand'
import { persist } from 'zustand/middleware'

export type ThemeMode = 'system' | 'light' | 'dark'
export type AppLocale = 'en' | 'zh-Hans'
export type LibraryTab = 'series' | 'books' | 'recommended' | 'collections' | 'readlists'

interface UiState {
  themeMode: ThemeMode
  locale: AppLocale
  sidebarCollapsed: boolean
  sidebarSectionsCollapsed: Record<string, boolean>
  searchLibraryIds: string[]
  libraryTabs: Record<string, LibraryTab>
  // Items-per-page choices persisted per list context (e.g. `library:<id>`, `collections`),
  // so each library keeps its own density while the mechanism stays shared.
  pageSizes: Record<string, number>
  importPath: string
  setImportPath: (path: string) => void
  setThemeMode: (mode: ThemeMode) => void
  setLocale: (locale: AppLocale) => void
  toggleSidebar: () => void
  toggleSidebarSection: (section: string) => void
  toggleSearchLibrary: (libraryId: string) => void
  clearSearchLibraries: () => void
  setLibraryTab: (libraryId: string, tab: LibraryTab) => void
  setPageSize: (key: string, size: number) => void
}

export const DEFAULT_PAGE_SIZE = 20

function detectLocale(): AppLocale {
  if (typeof navigator === 'undefined') return 'en'
  return navigator.language.toLowerCase().startsWith('zh') ? 'zh-Hans' : 'en'
}

export const useUiStore = create<UiState>()(
  persist(
    (set) => ({
      themeMode: 'system',
      locale: detectLocale(),
      sidebarCollapsed: false,
      sidebarSectionsCollapsed: {},
      searchLibraryIds: [],
      libraryTabs: {},
      pageSizes: {},
      importPath: '',
      setImportPath: (importPath) => set({ importPath }),
      setThemeMode: (themeMode) => set({ themeMode }),
      setLocale: (locale) => set({ locale }),
      toggleSidebar: () => set((state) => ({ sidebarCollapsed: !state.sidebarCollapsed })),
      toggleSidebarSection: (section) =>
        set((state) => ({
          sidebarSectionsCollapsed: {
            ...state.sidebarSectionsCollapsed,
            [section]: !state.sidebarSectionsCollapsed[section],
          },
        })),
      toggleSearchLibrary: (libraryId) =>
        set((state) => ({
          searchLibraryIds: state.searchLibraryIds.includes(libraryId)
            ? state.searchLibraryIds.filter((id) => id !== libraryId)
            : [...state.searchLibraryIds, libraryId],
        })),
      clearSearchLibraries: () => set({ searchLibraryIds: [] }),
      setLibraryTab: (libraryId, tab) =>
        set((state) => ({ libraryTabs: { ...state.libraryTabs, [libraryId]: tab } })),
      setPageSize: (key, size) => set((state) => ({ pageSizes: { ...state.pageSizes, [key]: size } })),
    }),
    {
      name: 'komga-react:ui',
      version: 1,
    },
  ),
)

/** Per-context items-per-page preference, persisted in localStorage. Drop-in replacement
    for the former `useState(20)` pattern at pagination call sites. */
export function usePageSize(key: string): [number, (size: number) => void] {
  const pageSize = useUiStore((state) => state.pageSizes[key] ?? DEFAULT_PAGE_SIZE)
  const setPageSize = useUiStore((state) => state.setPageSize)
  return [pageSize, (size: number) => setPageSize(key, size)]
}
