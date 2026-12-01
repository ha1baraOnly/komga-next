import { useMemo, useState } from 'react'
import {
  AlertCircle,
  ArrowDown,
  ArrowLeft,
  ArrowUp,
  Check,
  CheckSquare,
  ListChecks,
  ListFilter,
  Pencil,
  Trash2,
  X,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { useNavigate, useParams } from 'react-router'

import { useMe } from '@/api/authHooks'
import { getBooksList } from '@/api/books'
import { useCollection, useCollectionMutations, useCollectionSeries } from '@/api/collectionHooks'
import { useLibraries } from '@/api/libraryHooks'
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
import { ConfirmationDialog } from '@/components/ConfirmationDialog'
import { DeleteConfirmationDialog } from '@/components/DeleteConfirmationDialog'
import { EmptyState } from '@/components/EmptyState'
import { FilterDrawer, type FilterGroup, type SortOption } from '@/components/FilterDrawer'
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
import { useSelectedEntities } from '@/hooks/useSelectedEntities'
import { AUTHOR_ROLES, seriesFilterFactories } from '@/lib/browseConditions'
import { buildFilterConditions } from '@/lib/browseFilters'
import { allOfSeries, anyOfBooks } from '@/lib/searchConditions'
import { apiUrl } from '@/lib/urls'
import { cn } from '@/lib/utils'
import { EMPTY_SELECTION_IDS, useSelectionStore } from '@/stores/selectionStore'
import { useUiStore } from '@/stores/uiStore'

import { CollectionEditDialog } from './CollectionEditDialog'

const FILTER_KEYS = [
  'readStatus',
  'status',
  'library',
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

const MANUAL_SORT = 'collection.number,asc'
const TITLE_SORT = 'metadata.titleSort,asc'

const SORT_KEYS = [
  MANUAL_SORT,
  TITLE_SORT,
  'createdDate,desc',
  'lastModified,desc',
  'readDate,desc',
  'booksMetadata.releaseDate,desc',
  'name,asc',
  'booksCount,desc',
  'random',
]

const FACTORIES = seriesFilterFactories()

function anyOfSeriesEntries(conditions: SeriesCondition[]): SeriesCondition {
  return { anyOf: conditions }
}

function allOfSeriesEntries(conditions: SeriesCondition[]): SeriesCondition {
  return { allOf: conditions }
}

export function BrowseCollection() {
  const { t } = useTranslation()
  const locale = useUiStore((state) => state.locale)
  const { collectionId } = useParams()
  const navigate = useNavigate()
  const { data: user } = useMe()
  const collection = useCollection(collectionId)
  const libraries = useLibraries()

  const ordered = collection.data?.ordered ?? false
  const defaultSort = ordered ? MANUAL_SORT : TITLE_SORT

  const browse = useBrowseState({
    filterKeys: FILTER_KEYS,
    defaultSort,
    validSorts: SORT_KEYS,
    pageSizeKey: `collection:${collectionId ?? ''}`,
  })
  const [drawerOpen, setDrawerOpen] = useState(false)
  const [editingCollection, setEditingCollection] = useState(false)
  const [editElements, setEditElements] = useState(false)
  const [editQueue, setEditQueue] = useState<SeriesDto[]>([])
  const [editingSeries, setEditingSeries] = useState<SeriesDto | null>(null)
  const [editingOneshot, setEditingOneshot] = useState<SeriesDto | null>(null)
  const [multiEditing, setMultiEditing] = useState(false)
  const [addingToCollection, setAddingToCollection] = useState(false)
  const [addingToReadList, setAddingToReadList] = useState(false)
  const [readListBookIds, setReadListBookIds] = useState<string[]>([])
  const [confirmDeleteCollection, setConfirmDeleteCollection] = useState(false)
  const [confirmDeleteSeries, setConfirmDeleteSeries] = useState(false)
  const [error, setError] = useState<string | null>(null)

  const selectionKey = `collection-series:${collectionId ?? ''}`
  const selecting = useSelectionStore((state) => state.selecting[selectionKey] ?? false)
  const selectedIds = useSelectionStore((state) => state.ids[selectionKey] ?? EMPTY_SELECTION_IDS)
  const setSelecting = useSelectionStore((state) => state.setSelecting)
  const setIds = useSelectionStore((state) => state.setIds)
  const clear = useSelectionStore((state) => state.clear)

  const scope = useMemo(() => (collectionId ? { collectionId } : undefined), [collectionId])
  const genres = useGenres(scope, Boolean(collectionId))
  const tags = useTags(scope, Boolean(collectionId))
  const publishers = usePublishers(scope, Boolean(collectionId))
  const languages = useLanguages(scope, Boolean(collectionId))
  const ageRatings = useAgeRatings(scope, Boolean(collectionId))
  const releaseDates = useSeriesReleaseDates(scope, Boolean(collectionId))
  const sharingLabels = useSharingLabels(scope, Boolean(collectionId))

  const conditions = useMemo<SeriesCondition[]>(() => {
    if (!collectionId) return []
    return [
      { collectionId: { operator: 'is', value: collectionId } },
      ...buildFilterConditions(browse.filters, browse.modes, FACTORIES, anyOfSeriesEntries, allOfSeriesEntries),
    ]
  }, [collectionId, browse.filters, browse.modes])

  const pageRequest = useMemo(
    () => ({ page: browse.page - 1, size: browse.pageSize, sort: [browse.sort] }),
    [browse.page, browse.pageSize, browse.sort],
  )
  const listSearch = useMemo(() => ({ condition: allOfSeries(conditions) }), [conditions])
  const series = useSeriesList(listSearch, pageRequest, Boolean(collectionId) && !editElements && Boolean(collection.data))
  const editSeries = useCollectionSeries(collectionId, { page: 0, size: 1000 }, editElements)
  const mutations = useCollectionMutations(collectionId)
  const bulkRead = useBulkSeriesReadState()
  const bulkDelete = useBulkSeriesFileDelete()

  const isAdmin = user?.roles.includes('ADMIN') ?? false
  const items = series.data?.content ?? []
  const editItems = editSeries.data?.content ?? []
  const selectedSeries = useSelectedEntities(selectionKey, items)

  const beginEditElements = () => {
    clear(selectionKey)
    setEditQueue([])
    setEditElements(true)
  }

  const cancelEditElements = () => {
    setEditElements(false)
    setEditQueue([])
  }

  const saveEditElements = async () => {
    const orderedIds = editQueue.length > 0 ? editQueue.map((item) => item.id) : editItems.map((item) => item.id)
    await mutations.update.mutateAsync({ seriesIds: orderedIds })
    setEditElements(false)
    setEditQueue([])
  }

  const move = (index: number, direction: -1 | 1) => {
    const next = [...(editQueue.length > 0 ? editQueue : editItems)]
    const target = index + direction
    if (target < 0 || target >= next.length) return
    const [item] = next.splice(index, 1)
    next.splice(target, 0, item)
    setEditQueue(next)
  }

  const removeFromQueue = (index: number) => {
    const next = [...(editQueue.length > 0 ? editQueue : editItems)]
    next.splice(index, 1)
    setEditQueue(next)
  }

  const deleteSelectedSeries = () => {
    setError(null)
    bulkDelete.mutate(selectedIds, {
      onSuccess: () => {
        clear(selectionKey)
        setConfirmDeleteSeries(false)
      },
      onError: (cause) => {
        setError(cause instanceof Error ? cause.message : t('common.error'))
        setConfirmDeleteSeries(false)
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

  const sortOptions: SortOption[] = [
    ...(ordered ? [{ value: MANUAL_SORT, label: t('browse_collection.manual_ordering') }] : []),
    { value: TITLE_SORT, label: t('sort.name') },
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
      key: 'library',
      label: t('filter.library'),
      options: (libraries.data ?? []).map((library) => ({ value: library.id, label: library.name })),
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

  if (collection.isLoading) {
    return (
      <div className="grid place-items-center py-20">
        <Spinner className="size-8" />
      </div>
    )
  }
  if (!collection.data) return <EmptyState title={t('common.error')} />

  const allSelected = items.length > 0 && items.every((item) => selectedIds.includes(item.id))
  const displayQueue = editQueue.length > 0 ? editQueue : editItems

  return (
    <div className="flex flex-col gap-6">
      {selecting || selectedIds.length > 0 ? (
        <MultiSelectBar
          count={selectedIds.length}
          onClose={() => clear(selectionKey)}
          onSelectAll={() => setIds(selectionKey, allSelected ? [] : items.map((item) => item.id))}
          onMarkRead={() =>
            bulkRead.mutate({ seriesIds: selectedIds, read: true }, { onSuccess: () => clear(selectionKey) })
          }
          onMarkUnread={() =>
            bulkRead.mutate({ seriesIds: selectedIds, read: false }, { onSuccess: () => clear(selectionKey) })
          }
          onAddToCollection={() => setAddingToCollection(true)}
          onAddToReadList={() => void openAddToReadList()}
          onEdit={() => setMultiEditing(true)}
          onDelete={() => setConfirmDeleteSeries(true)}
        />
      ) : (
        <div className="flex flex-wrap items-center gap-2">
          <Button variant="ghost" size="icon-sm" aria-label={t('common.back')} onClick={() => navigate('/collections')}>
            <ArrowLeft className="size-4" />
          </Button>
          <h1 className="min-w-0 truncate text-lg font-semibold tracking-tight text-foreground sm:text-2xl">
            {collection.data.name}
          </h1>
          <Badge variant="muted">{series.data?.totalElements ?? collection.data.seriesIds.length}</Badge>
          {collection.data.ordered && (
            <span className="text-xs text-muted-foreground">{t('browse_collection.manual_ordering')}</span>
          )}
          <div className="flex-1" />
          {isAdmin && !editElements && (
            <>
              <Tooltip>
                <TooltipTrigger asChild>
                  <Button
                    variant="ghost"
                    size="icon-sm"
                    aria-label={t('browse_collection.edit_collection')}
                    onClick={() => setEditingCollection(true)}
                  >
                    <Pencil className="size-4" />
                  </Button>
                </TooltipTrigger>
                <TooltipContent>{t('browse_collection.edit_collection')}</TooltipContent>
              </Tooltip>
              <Tooltip>
                <TooltipTrigger asChild>
                  <Button
                    variant="ghost"
                    size="icon-sm"
                    aria-label={t('browse_collection.edit_elements')}
                    onClick={beginEditElements}
                  >
                    <ListChecks className="size-4" />
                  </Button>
                </TooltipTrigger>
                <TooltipContent>{t('browse_collection.edit_elements')}</TooltipContent>
              </Tooltip>
              <Tooltip>
                <TooltipTrigger asChild>
                  <Button
                    variant="ghost"
                    size="icon-sm"
                    aria-label={t('menu.select')}
                    onClick={() => setSelecting(selectionKey, true)}
                    disabled={items.length === 0}
                  >
                    <CheckSquare className="size-4" />
                  </Button>
                </TooltipTrigger>
                <TooltipContent>{t('menu.select')}</TooltipContent>
              </Tooltip>
              <Tooltip>
                <TooltipTrigger asChild>
                  <Button
                    variant="ghost"
                    size="icon-sm"
                    aria-label={t('menu.delete')}
                    onClick={() => setConfirmDeleteCollection(true)}
                  >
                    <Trash2 className="size-4" />
                  </Button>
                </TooltipTrigger>
                <TooltipContent>{t('menu.delete')}</TooltipContent>
              </Tooltip>
            </>
          )}
          {!editElements && (
            <Button
              variant="ghost"
              size="icon-sm"
              aria-label={t('a11y.filter_and_sort')}
              onClick={() => setDrawerOpen(true)}
              className={cn(browse.filtersActive && 'bg-secondary text-secondary-foreground')}
            >
              <ListFilter className="size-4" />
            </Button>
          )}
          {editElements && (
            <>
              <Button variant="ghost" size="icon-sm" aria-label={t('common.cancel')} onClick={cancelEditElements}>
                <X className="size-4" />
              </Button>
              <Button
                variant="ghost"
                size="icon-sm"
                aria-label={t('common.save')}
                className="text-primary"
                onClick={() => void saveEditElements()}
                disabled={mutations.update.isPending}
              >
                <Check className="size-4" />
              </Button>
            </>
          )}
        </div>
      )}

      {(error || mutations.update.isError) && (
        <Alert variant="destructive">
          <AlertCircle />
          <AlertDescription>{error ?? t('common.error')}</AlertDescription>
        </Alert>
      )}

      {editElements ? (
        editSeries.isLoading ? (
          <div className="grid place-items-center py-16">
            <Spinner className="size-8" />
          </div>
        ) : (
          <div className="overflow-hidden rounded-2xl border border-border bg-background divide-y divide-border">
            {displayQueue.map((item, index) => (
              <div key={item.id} className="flex items-center gap-2 p-2">
                <img
                  src={apiUrl(`/api/v1/series/${item.id}/thumbnail`)}
                  alt={item.metadata.title}
                  className="h-12 w-8 shrink-0 rounded object-cover"
                />
                <span className="min-w-0 flex-1 truncate text-sm text-foreground">{item.metadata.title}</span>
                {collection.data.ordered && (
                  <>
                    <Button
                      variant="ghost"
                      size="icon-xs"
                      aria-label={t('common.reorder')}
                      disabled={index === 0}
                      onClick={() => move(index, -1)}
                    >
                      <ArrowUp className="size-4" />
                    </Button>
                    <Button
                      variant="ghost"
                      size="icon-xs"
                      aria-label={t('common.reorder')}
                      disabled={index === displayQueue.length - 1}
                      onClick={() => move(index, 1)}
                    >
                      <ArrowDown className="size-4" />
                    </Button>
                  </>
                )}
                <Button
                  variant="ghost"
                  size="icon-xs"
                  aria-label={t('menu.delete')}
                  onClick={() => removeFromQueue(index)}
                >
                  <Trash2 className="size-4" />
                </Button>
              </div>
            ))}
          </div>
        )
      ) : series.isLoading ? (
        <div className="grid place-items-center py-16">
          <Spinner className="size-8" />
        </div>
      ) : items.length === 0 ? (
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
            {items.map((item) => (
              <SeriesCard
                key={item.id}
                series={item}
                selectionKey={selectionKey}
                onEdit={
                  isAdmin && !selecting
                    ? () => (item.oneshot ? setEditingOneshot(item) : setEditingSeries(item))
                    : undefined
                }
              />
            ))}
          </ItemGrid>
          <PaginationBar
            page={browse.page}
            totalPages={series.data?.totalPages ?? 1}
            pageSize={browse.pageSize}
            onPageChange={browse.setPage}
            onPageSizeChange={browse.setPageSize}
          />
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

      {editingCollection && (
        <CollectionEditDialog open collection={collection.data} onClose={() => setEditingCollection(false)} />
      )}
      {editingSeries && <EditSeriesDialog open series={editingSeries} onClose={() => setEditingSeries(null)} />}
      {editingOneshot && <EditOneshotDialog open series={editingOneshot} onClose={() => setEditingOneshot(null)} />}
      {multiEditing && <EditSeriesDialog open seriesList={selectedSeries} onClose={() => setMultiEditing(false)} />}
      <CollectionAddToDialog
        open={addingToCollection}
        seriesIds={selectedIds}
        onClose={() => setAddingToCollection(false)}
      />
      <ReadListAddToDialog open={addingToReadList} bookIds={readListBookIds} onClose={() => setAddingToReadList(false)} />

      <ConfirmationDialog
        open={confirmDeleteCollection}
        title={t('dialog.delete_collection.dialog_title')}
        description={t('dialog.delete_collection.confirm_delete', { name: collection.data.name })}
        confirmLabel={t('dialog.delete_collection.button_confirm')}
        destructive
        busy={mutations.remove.isPending}
        onClose={() => setConfirmDeleteCollection(false)}
        onConfirm={() => {
          mutations.remove.mutate(undefined, { onSuccess: () => navigate('/collections') })
        }}
      />
      <DeleteConfirmationDialog
        open={confirmDeleteSeries}
        dialogKey="dialog.delete_series"
        count={selectedIds.length}
        name={selectedSeries.length === 1 ? selectedSeries[0]?.name : undefined}
        busy={bulkDelete.isPending}
        onClose={() => setConfirmDeleteSeries(false)}
        onConfirm={deleteSelectedSeries}
      />
    </div>
  )
}

function labelLanguage(code: string, locale: string): string {
  try {
    const name = new Intl.DisplayNames([locale], { type: 'language' }).of(code)
    return name ? `${name} (${code})` : code
  } catch {
    return code
  }
}
