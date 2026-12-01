import { useEffect, useRef, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { useLocation, useNavigate } from 'react-router'

import { useCollectionCount, useReadListCount } from '@/api/collectionHooks'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { usePinnedLibraryIds } from '@/hooks/useLibraryPinning'
import { useUiStore, type LibraryTab } from '@/stores/uiStore'

interface LibraryNavProps {
  libraryId: string
  // Small metadata rendered right after the tabs (e.g. the active list's total count).
  tabsTrailing?: ReactNode
  // Right-side controls merged into the tab row (filter button, overflow menu, ...).
  actions?: ReactNode
  // Extra rows rendered inside the same sticky header (e.g. the selection toolbar).
  children?: ReactNode
}

export function LibraryNav({ libraryId, tabsTrailing, actions, children }: LibraryNavProps) {
  const { t } = useTranslation()
  const location = useLocation()
  const navigate = useNavigate()
  const setLibraryTab = useUiStore((state) => state.setLibraryTab)

  const { ids: pinnedIds, ready: pinnedReady } = usePinnedLibraryIds()
  const scopeIds = libraryId !== 'all' ? [libraryId] : pinnedReady ? pinnedIds : undefined
  const scopeEmpty = scopeIds !== undefined && scopeIds.length === 0
  const countsEnabled = scopeIds !== undefined && !scopeEmpty
  const collectionsCount = useCollectionCount(scopeIds, countsEnabled)
  const readListsCount = useReadListCount(scopeIds, countsEnabled)

  const routeKey: LibraryTab = (() => {
    if (location.pathname === `/libraries/${libraryId}/collections`) return 'collections'
    if (location.pathname === `/libraries/${libraryId}/readlists`) return 'readlists'
    if (location.pathname === `/libraries/${libraryId}/books`) return 'books'
    if (libraryId !== 'all' && location.pathname === `/libraries/${libraryId}/recommended`) return 'recommended'
    return 'series'
  })()

  const showCollections = (collectionsCount.data?.totalElements ?? 0) > 0 || routeKey === 'collections'
  const showReadLists = (readListsCount.data?.totalElements ?? 0) > 0 || routeKey === 'readlists'

  const tabs: { label: string; to: string; key: LibraryTab }[] = [
    ...(libraryId !== 'all'
      ? [{ label: t('library_navigation.recommended'), to: `/libraries/${libraryId}/recommended`, key: 'recommended' as const }]
      : []),
    { label: t('library_navigation.browse_series'), to: `/libraries/${libraryId}`, key: 'series' as const },
    { label: t('library_navigation.browse_books'), to: `/libraries/${libraryId}/books`, key: 'books' as const },
    ...(showCollections
      ? [{ label: t('library_navigation.collections'), to: `/libraries/${libraryId}/collections`, key: 'collections' as const }]
      : []),
    ...(showReadLists
      ? [{ label: t('library_navigation.readlists'), to: `/libraries/${libraryId}/readlists`, key: 'readlists' as const }]
      : []),
  ]

  const current = tabs.reduce((best, tab, index) => {
    const matches = location.pathname === tab.to || location.pathname.startsWith(`${tab.to}/`)
    if (!matches) return best
    return best === -1 || tabs[best].to.length < tab.to.length ? index : best
  }, -1)
  const activeKey = tabs[current >= 0 ? current : 0]?.key ?? 'series'

  const tabRefs = useRef<Partial<Record<LibraryTab, HTMLButtonElement | null>>>({})

  useEffect(() => {
    setLibraryTab(libraryId, routeKey)
  }, [routeKey, libraryId, setLibraryTab])

  useEffect(() => {
    tabRefs.current[activeKey]?.scrollIntoView({ block: 'nearest', inline: 'nearest' })
  }, [activeKey, tabs.length])

  return (
    <div className="komga-library-nav sticky top-0 z-5">
      <div className="-mx-4 border-b border-border bg-background px-4 pt-1 md:-mx-6 md:px-6">
        <div className="flex items-center gap-2">
          <Tabs
            activationMode="manual"
            value={activeKey}
            onValueChange={(value) => {
              if (value === activeKey) return
              const target = tabs.find((tab) => tab.key === value)
              if (!target || target.to === location.pathname) return
              setLibraryTab(libraryId, target.key)
              navigate(target.to)
            }}
            className="min-w-0 shrink gap-0"
          >
            <TabsList className="border-b-0">
              {tabs.map((tab) => (
                <TabsTrigger
                  key={tab.to}
                  ref={(node) => {
                    tabRefs.current[tab.key] = node
                  }}
                  value={tab.key}
                  aria-controls={undefined}
                  className="min-h-11 px-2.5 sm:px-4"
                >
                  {tab.label}
                </TabsTrigger>
              ))}
            </TabsList>
          </Tabs>
          {tabsTrailing && <div className="shrink-0">{tabsTrailing}</div>}
          <div className="flex-1" />
          {actions && <div className="shrink-0">{actions}</div>}
        </div>
        {children}
      </div>
    </div>
  )
}
