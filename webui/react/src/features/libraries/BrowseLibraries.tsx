import { useCallback, useMemo, useState } from 'react'
import { AlertCircle, CheckSquare, ListFilter } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Navigate, useParams } from 'react-router'

import { useMe } from '@/api/authHooks'
import { getBooksList } from '@/api/books'
import { useLibraries, useLibrary } from '@/api/libraryHooks'
import {
  useAgeRatings,
  useGenres,
  useLanguages,
  usePublishers,
  useSeriesReleaseDates,
  useSharingLabels,
  useTags,
} from '@/api/referentialHooks'
import { useBulkSeriesFileDelete, useBulkSeriesReadState, useSeriesList } from '@/api/seriesHooks'
import type { SeriesCondition, SeriesDto } from '@/api/types'
import { CollectionAddToDialog } from '@/components/CollectionAddToDialog'
import { DeleteConfirmationDialog } from '@/components/DeleteConfirmationDialog'
import { EmptyState } from '@/components/EmptyState'
import { FilterDrawer, type FilterGroup, type SortOption } from '@/components/FilterDrawer'
import { LibraryNav } from '@/components/LibraryNav'
import { ItemGrid, SeriesCard } from '@/components/MediaCard'
import { MultiSelectBar } from '@/components/MultiSelectBar'
import { PaginationBar } from '@/components/PaginationBar'
import { ReadListAddToDialog } from '@/components/ReadListAddToDialog'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Spinner } from '@/components/ui/spinner'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'
import { LazyEditOneshotDialog as EditOneshotDialog } from '@/features/series/LazyEditOneshotDialog'
import { LazyEditSeriesDialog as EditSeriesDialog } from '@/features/series/LazyEditSeriesDialog'
import { useBrowseState } from '@/hooks/useBrowseState'
import { useFilterDictionaryIntent } from '@/hooks/useFilterDictionaryIntent'
import { usePinnedLibraryIds } from '@/hooks/useLibraryPinning'
import { useSelectedEntities } from '@/hooks/useSelectedEntities'
import { AUTHOR_ROLES, seriesFilterFactories } from '@/lib/browseConditions'
import { buildFilterConditions } from '@/lib/browseFilters'
import { allOfSeries, anyOfBooks, seriesLibraryCondition } from '@/lib/searchConditions'
import { cn } from '@/lib/utils'
import { EMPTY_SELECTION_IDS, useSelectionStore } from '@/stores/selectionStore'
import { useUiStore } from '@/stores/uiStore'

import { LibraryActionsMenu } from './LibraryActionsMenu'

const FILTER_KEYS = [
  'readStatus',
  'status',
  'genre',
  'tag',
  'publisher',
  'language',
  'ageRating',
  'releaseDate',
  'sharingLabel',
  'complete',
  'oneshot',
  'deleted',
  ...AUTHOR_ROLES,
]

const DEFAULT_SORT = 'metadata.titleSort,asc'

const SORT_KEYS = [
  'metadata.titleSort,asc',
  'createdDate,desc',
  'lastModified,desc',
  'readDate,desc',
  'booksMetadata.releaseDate,desc',
  'name,asc',
  'booksCount,desc',
  'random',
]

const FACTORIES = seriesFilterFactories()

export function BrowseLibraries() {
  const { t } = useTranslation()
  const locale = useUiStore((state) => state.locale)
  const { libraryId = 'all' } = useParams()
  const rememberedTab = useUiStore((state) => state.libraryTabs[libraryId])
  const { data: user } = useMe()
  const libraries = useLibraries()
  const currentLibrary = useLibrary(libraryId !== 'all' ? libraryId : undefined)

  const browse = useBrowseState({
    filterKeys: FILTER_KEYS,
    defaultSort: DEFAULT_SORT,
    validSorts: SORT_KEYS,
    pageSizeKey: `library:${libraryId}`,
  })
  const [drawerOpen, setDrawerOpen] = useState(false)
  const { enabled: filterIntent, request: requestFilterData } = useFilterDictionaryIntent()
  const [editingSeries, setEditingSeries] = useState<SeriesDto | null>(null)
  const [editingOneshot, setEditingOneshot] = useState<SeriesDto | null>(null)
  const handleEditSeries = useCallback((series: SeriesDto) => {
    if (series.oneshot) setEditingOneshot(series)
    else setEditingSeries(series)
  }, [])
  const [multiEditing, setMultiEditing] = useState(false)
  const [addingToCollection, setAddingToCollection] = useState(false)
  const [addingToReadList, setAddingToReadList] = useState(false)
  const [readListBookIds, setReadListBookIds] = useState<string[]>([])
  const [confirmDelete, setConfirmDelete] = useState(false)
  const [error, setError] = useState<string | null>(null)

  const selectionKey = `browse-libraries-series:${libraryId}`
  const selecting = useSelectionStore((state) => state.selecting[selectionKey] ?? false)
  const selectedIds = useSelectionStore((state) => state.ids[selectionKey] ?? EMPTY_SELECTION_IDS)
  const setSelecting = useSelectionStore((state) => state.setSelecting)
  const setIds = useSelectionStore((state) => state.setIds)
  const clear = useSelectionStore((state) => state.clear)
  const bulkRead = useBulkSeriesReadState()
  const bulkDelete = useBulkSeriesFileDelete()

  const { ids: pinnedIds, ready: pinnedReady } = usePinnedLibraryIds()
  const libraryIds = useMemo(() => {
    if (libraryId !== 'all') return [libraryId]
    return pinnedReady ? pinnedIds : undefined
  }, [libraryId, pinnedIds, pinnedReady])
  const scopeReady = libraryIds !== undefined
  const scope = useMemo(() => (libraryIds ? { libraryIds } : undefined), [libraryIds])

  const genres = useGenres(scope, scopeReady && (drawerOpen || filterIntent))
  const tags = useTags(scope, scopeReady && (drawerOpen || filterIntent))
  const publishers = usePublishers(scope, scopeReady && (drawerOpen || filterIntent))
  const languages = useLanguages(scope, scopeReady && (drawerOpen || filterIntent))
  const ageRatings = useAgeRatings(scope, scopeReady && (drawerOpen || filterIntent))
  const releaseDates = useSeriesReleaseDates(scope, scopeReady && (drawerOpen || filterIntent))
  const sharingLabels = useSharingLabels(scope, scopeReady && (drawerOpen || filterIntent))

  const conditions = useMemo<SeriesCondition[]>(() => {
    return [
      ...(libraryIds ? [seriesLibraryCondition(libraryIds)] : []),
      ...buildFilterConditions(browse.filters, browse.modes, FACTORIES, anyOfSeriesEntries, allOfSeriesEntries),
    ]
  }, [libraryIds, browse.filters, browse.modes])

  const pageRequest = useMemo(
    () => ({ page: browse.page - 1, size: browse.pageSize, sort: [browse.sort] }),
    [browse.page, browse.pageSize, browse.sort],
  )
  const listSearch = useMemo(() => ({ condition: allOfSeries(conditions) }), [conditions])

  const noLibraries = libraryId === 'all' && libraries.data !== undefined && libraries.data.length === 0
  const list = useSeriesList(listSearch, pageRequest, scopeReady)

  const isAdmin = user?.roles.includes('ADMIN') ?? false

  const sortOptions: SortOption[] = [
    { value: 'metadata.titleSort,asc', label: t('sort.name') },
    { value: 'createdDate,desc', label: t('sort.date_added') },
    { value: 'lastModified,desc', label: t('sort.date_updated') },
    { value: 'readDate,desc', label: t('sort.date_read') },
    { value: 'booksMetadata.releaseDate,desc', label: t('sort.release_date') },
    { value: 'name,asc', label: t('sort.folder_name') },
    { value: 'booksCount,desc', label: t('sort.books_count') },
    { value: 'random', label: t('sort.random') },
  ]

  const filterGroups: FilterGroup[] = [
    {
      key: 'readStatus',
      label: t('filter.read_status'),
      options: [
        { value: 'UNREAD', label: t('filter.unread') },
        { value: 'IN_PROGRESS', label: t('filter.in_progress') },
        { value: 'READ', label: t('filter.read') },
      ],
    },
    {
      key: 'status',
      label: t('filter.status'),
      options: ['ENDED', 'ONGOING', 'ABANDONED', 'HIATUS'].map((value) => ({
        value,
        label: t(`enums.series_status.${value}`),
      })),
    },
    {
      key: 'genre',
      label: t('common.genre'),
      metaAnyNone: true,
      anyAll: true,
      options: (genres.data ?? []).map((value) => ({ value, label: value })),
    },
    {
      key: 'tag',
      label: t('common.tags'),
      metaAnyNone: true,
      anyAll: true,
      options: (tags.data ?? []).map((value) => ({ value, label: value })),
    },
    {
      key: 'publisher',
      label: t('common.publisher'),
      metaAnyNone: true,
      options: (publishers.data ?? []).map((value) => ({ value, label: value })),
    },
    {
      key: 'language',
      label: t('filter.language'),
      metaAnyNone: true,
      options: (languages.data ?? []).map((value) => ({ value, label: labelLanguage(value, locale) })),
    },
    {
      key: 'ageRating',
      label: t('filter.age_rating'),
      options: (ageRatings.data ?? []).map((value) => ({
        value,
        label: value === 'None' ? t('filter.age_rating_none') : `${value}+`,
      })),
    },
    {
      key: 'releaseDate',
      label: t('filter.release_date'),
      metaAnyNone: true,
      options: (releaseDates.data ?? []).map((value) => ({ value, label: value })),
    },
    {
      key: 'sharingLabel',
      label: t('filter.sharing_label'),
      metaAnyNone: true,
      options: (sharingLabels.data ?? []).map((value) => ({ value, label: value })),
    },
    ...AUTHOR_ROLES.map((role) => ({
      key: role,
      label: t(`author_roles.${role}`),
      authorRole: role as string,
      anyAll: true,
    })),
    { key: 'complete', label: t('filter.complete'), options: [{ value: 'true', label: t('filter.complete') }] },
    { key: 'oneshot', label: t('filter.oneshot'), options: [{ value: 'true', label: t('filter.oneshot') }] },
    { key: 'deleted', label: t('common.unavailable'), options: [{ value: 'true', label: t('common.unavailable') }] },
  ]

  const items = list.data?.content ?? []
  const selectedSeries = useSelectedEntities(selectionKey, items)
  const allSelected = items.length > 0 && items.every((series) => selectedIds.includes(series.id))

  const deleteSelected = () => {
    setError(null)
    bulkDelete.mutate(selectedIds, {
      onSuccess: () => {
        clear(selectionKey)
        setConfirmDelete(false)
      },
      onError: (cause) => {
        setError(cause instanceof Error ? cause.message : t('common.error'))
        setConfirmDelete(false)
      },
    })
  }

  const openAddToReadList = async () => {
    const books = await getBooksList(
      { condition: anyOfBooks(selectedIds.map((id) => ({ seriesId: { operator: 'is', value: id } }))) },
      { unpaged: true },
    )
    setReadListBookIds(books.content.map((book) => book.id))
    setAddingToReadList(true)
  }

  if (
    rememberedTab === 'books' ||
    rememberedTab === 'recommended' ||
    rememberedTab === 'collections' ||
    rememberedTab === 'readlists'
  ) {
    return <Navigate to={`/libraries/${libraryId}/${rememberedTab}`} replace />
  }

  return (
    <div className="flex flex-col gap-4">
      <LibraryNav
        libraryId={libraryId}
        tabsTrailing={
          list.data && !(selecting || selectedIds.length > 0) && <Badge variant="muted">{list.data.totalElements}</Badge>
        }
        actions={
          selecting || selectedIds.length > 0 ? undefined : (
            <div className="flex items-center gap-1">
              {isAdmin && items.length > 0 && (
                <Tooltip>
                  <TooltipTrigger asChild>
                    <Button
                      variant="ghost"
                      size="icon-sm"
                      aria-label={t('menu.select')}
                      onClick={() => setSelecting(selectionKey, true)}
                    >
                      <CheckSquare className="size-4" />
                    </Button>
                  </TooltipTrigger>
                  <TooltipContent>{t('menu.select')}</TooltipContent>
                </Tooltip>
              )}
              <Button
                variant="ghost"
                size="icon-sm"
                aria-label={t('a11y.filter_and_sort')}
                onPointerDown={requestFilterData}
                onMouseEnter={requestFilterData}
                onFocus={requestFilterData}
                onClick={() => {
                  requestFilterData()
                  setDrawerOpen(true)
                }}
                className={cn(browse.filtersActive && 'bg-secondary text-secondary-foreground')}
              >
                <ListFilter className="size-4" />
              </Button>
              {isAdmin && currentLibrary.data && <LibraryActionsMenu library={currentLibrary.data} />}
            </div>
          )
        }
      >
        {(selecting || selectedIds.length > 0) && (
          <MultiSelectBar
            embedded
            count={selectedIds.length}
            onClose={() => clear(selectionKey)}
            onSelectAll={() => setIds(selectionKey, allSelected ? [] : items.map((series) => series.id))}
            onMarkRead={() =>
              bulkRead.mutate({ seriesIds: selectedIds, read: true }, { onSuccess: () => clear(selectionKey) })
            }
            onMarkUnread={() =>
              bulkRead.mutate({ seriesIds: selectedIds, read: false }, { onSuccess: () => clear(selectionKey) })
            }
            onAddToCollection={() => setAddingToCollection(true)}
            onAddToReadList={() => void openAddToReadList()}
            onEdit={() => setMultiEditing(true)}
            onDelete={() => setConfirmDelete(true)}
          />
        )}
      </LibraryNav>

      {error && (
        <Alert variant="destructive">
          <AlertCircle />
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      )}

      {noLibraries ? (
        <EmptyState title={t('dashboard.empty')} subtitle={t('dashboard.empty_hint')} />
      ) : !scopeReady || list.isLoading ? (
        <div className="grid place-items-center py-20">
          <Spinner className="size-8" />
        </div>
      ) : list.data && list.data.totalElements === 0 ? (
        <EmptyState
          title={browse.filtersActive ? t('common.filter_no_matches') : t('common.nothing_to_show')}
          subtitle={browse.filtersActive ? t('common.use_filter_panel_to_change_filter') : undefined}
          action={
            browse.filtersActive ? (
              <Button variant="outline" onClick={browse.resetFilters}>
                {t('common.reset_filters')}
              </Button>
            ) : undefined
          }
        />
      ) : (
        <>
          <ItemGrid>
            {items.map((series) => (
              <SeriesCard
                key={series.id}
                series={series}
                selectionKey={selectionKey}
                onEdit={isAdmin ? handleEditSeries : undefined}
              />
            ))}
          </ItemGrid>
          {list.data && (
            <PaginationBar
              page={browse.page}
              totalPages={list.data.totalPages}
              pageSize={browse.pageSize}
              onPageChange={browse.setPage}
              onPageSizeChange={browse.setPageSize}
            />
          )}
        </>
      )}

      <FilterDrawer
        open={drawerOpen}
        onClose={() => setDrawerOpen(false)}
        groups={filterGroups}
        filters={browse.filters}
        modes={browse.modes}
        onChange={browse.setFilters}
        sortOptions={sortOptions}
        sort={browse.sort}
        onSortChange={browse.setSort}
        onReset={browse.resetFilters}
        authorScope={scope}
      />

      {editingSeries && <EditSeriesDialog open series={editingSeries} onClose={() => setEditingSeries(null)} />}
      {editingOneshot && <EditOneshotDialog open series={editingOneshot} onClose={() => setEditingOneshot(null)} />}
      {multiEditing && <EditSeriesDialog open seriesList={selectedSeries} onClose={() => setMultiEditing(false)} />}
      <CollectionAddToDialog
        open={addingToCollection}
        seriesIds={selectedIds}
        onClose={() => setAddingToCollection(false)}
      />
      <ReadListAddToDialog open={addingToReadList} bookIds={readListBookIds} onClose={() => setAddingToReadList(false)} />
      <DeleteConfirmationDialog
        open={confirmDelete}
        dialogKey="dialog.delete_series"
        count={selectedIds.length}
        name={selectedSeries.length === 1 ? selectedSeries[0]?.name : undefined}
        busy={bulkDelete.isPending}
        onClose={() => setConfirmDelete(false)}
        onConfirm={deleteSelected}
      />
    </div>
  )
}

function anyOfSeriesEntries(conditions: SeriesCondition[]): SeriesCondition {
  return { anyOf: conditions }
}

function allOfSeriesEntries(conditions: SeriesCondition[]): SeriesCondition {
  return { allOf: conditions }
}

function labelLanguage(code: string, locale: string): string {
  try {
    const name = new Intl.DisplayNames([locale], { type: 'language' }).of(code)
    return name ? `${name} (${code})` : code
  } catch {
    return code
  }
}
