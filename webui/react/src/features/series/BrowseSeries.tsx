import { useCallback, useMemo, useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import {
  AlertCircle,
  ArrowLeft,
  BookOpen,
  CheckSquare,
  Download,
  FolderPlus,
  ListFilter,
  MoreVertical,
  Pencil,
  Trash2,
  XCircle,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Link as RouterLink, useNavigate, useParams } from 'react-router'

import { useMe } from '@/api/authHooks'
import { useBulkBookFileDelete, useBulkBookReadState, useBooksList } from '@/api/bookHooks'
import { deleteCollection, updateCollection } from '@/api/collections'
import { useLibrary } from '@/api/libraryHooks'
import { useBookTags } from '@/api/referentialHooks'
import { useSeries, useSeriesCollections, useSeriesMutations } from '@/api/seriesHooks'
import type { BookCondition, BookDto } from '@/api/types'
import { CollectionAddToDialog } from '@/components/CollectionAddToDialog'
import { DeleteConfirmationDialog } from '@/components/DeleteConfirmationDialog'
import {
  DetailAlternateSubtitle,
  DetailAuthorsRows,
  DetailChipList,
  DetailFactRow,
  DetailLinkChips,
  DetailPoster,
  DetailRow,
  DetailSectionCard,
} from '@/components/DetailLayout'
import { EmptyState } from '@/components/EmptyState'
import { FilterDrawer, type FilterGroup, type SortOption } from '@/components/FilterDrawer'
import { BookCard, ItemGrid } from '@/components/MediaCard'
import { MultiSelectBar } from '@/components/MultiSelectBar'
import { PaginationBar } from '@/components/PaginationBar'
import { ReadListAddToDialog } from '@/components/ReadListAddToDialog'
import { ReadMore } from '@/components/ReadMore'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { Separator } from '@/components/ui/separator'
import { Spinner } from '@/components/ui/spinner'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'
import { LazyBulkEditBooksDialog as BulkEditBooksDialog } from '@/features/books/LazyBulkEditBooksDialog'
import { LazyEditBooksDialog as EditBooksDialog } from '@/features/books/LazyEditBooksDialog'
import { useBrowseState } from '@/hooks/useBrowseState'
import { useFilterDictionaryIntent } from '@/hooks/useFilterDictionaryIntent'
import { useSelectedEntities } from '@/hooks/useSelectedEntities'
import { readRouteForBookMedia } from '@/lib/bookFormat'
import { getBookReadStatus, getSeriesProgressRatio } from '@/lib/bookProgress'
import { AUTHOR_ROLES, bookFilterFactories } from '@/lib/browseConditions'
import { buildFilterConditions } from '@/lib/browseFilters'
import { formatLanguageName, groupAndSortAuthors, seriesStatusBadgeVariant } from '@/lib/detailMetadata'
import { libraryFilterLink } from '@/lib/filterLinks'
import { formatYear } from '@/lib/format'
import { translatePlural } from '@/lib/plural'
import { allOfBooks } from '@/lib/searchConditions'
import { seriesFileUrl, seriesThumbnailUrl } from '@/lib/urls'
import { cn } from '@/lib/utils'
import { EMPTY_SELECTION_IDS, useSelectionStore } from '@/stores/selectionStore'
import { useUiStore } from '@/stores/uiStore'

import { LazyEditSeriesDialog as EditSeriesDialog } from './LazyEditSeriesDialog'

const FILTER_KEYS = ['readStatus', 'tag', 'mediaProfile', 'deleted', ...AUTHOR_ROLES]

const DEFAULT_SORT = 'metadata.numberSort,asc'

const SORT_KEYS = [
  'metadata.numberSort,asc',
  'metadata.titleSort,asc',
  'createdDate,desc',
  'lastModified,desc',
  'metadata.releaseDate,desc',
  'readProgress.readDate,desc',
  'fileSize,desc',
  'name,asc',
]

const FACTORIES = bookFilterFactories()

function anyOfBookEntries(conditions: BookCondition[]): BookCondition {
  return { anyOf: conditions }
}

function allOfBookEntries(conditions: BookCondition[]): BookCondition {
  return { allOf: conditions }
}

export function BrowseSeries() {
  const { t } = useTranslation()
  const locale = useUiStore((state) => state.locale)
  const { seriesId } = useParams()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const { data: user } = useMe()
  const series = useSeries(seriesId)
  const library = useLibrary(series.data?.libraryId)
  const collections = useSeriesCollections(seriesId)
  const seriesScope = useMemo(
    () => (series.data ? { seriesId: series.data.id, libraryIds: [series.data.libraryId] } : undefined),
    [series.data],
  )
  const mutations = useSeriesMutations(seriesId)

  const browse = useBrowseState({
    filterKeys: FILTER_KEYS,
    defaultSort: DEFAULT_SORT,
    validSorts: SORT_KEYS,
    pageSizeKey: 'series',
  })
  const [drawerOpen, setDrawerOpen] = useState(false)
  const { enabled: filterIntent, request: requestFilterData } = useFilterDictionaryIntent()
  const tags = useBookTags(seriesScope, Boolean(series.data) && (drawerOpen || filterIntent))
  const [editSeries, setEditSeries] = useState(false)
  const [editingBooks, setEditingBooks] = useState<BookDto[] | null>(null)
  const handleEditBook = useCallback((book: BookDto) => setEditingBooks([book]), [])
  const [bulkEditing, setBulkEditing] = useState(false)
  const [addingToCollection, setAddingToCollection] = useState(false)
  const [addingSeriesToCollection, setAddingSeriesToCollection] = useState(false)
  const [addingToReadList, setAddingToReadList] = useState(false)
  const [confirmDelete, setConfirmDelete] = useState(false)
  const [confirmDeleteBooks, setConfirmDeleteBooks] = useState(false)
  const [error, setError] = useState<string | null>(null)

  const selectionKey = `browse-series-books:${seriesId ?? ''}`
  const selecting = useSelectionStore((state) => state.selecting[selectionKey] ?? false)
  const selectedIds = useSelectionStore((state) => state.ids[selectionKey] ?? EMPTY_SELECTION_IDS)
  const setSelecting = useSelectionStore((state) => state.setSelecting)
  const setIds = useSelectionStore((state) => state.setIds)
  const clear = useSelectionStore((state) => state.clear)
  const bulkRead = useBulkBookReadState()
  const bulkDelete = useBulkBookFileDelete()
  const removeFromCollection = useMutation({
    mutationFn: async ({ collectionId, remaining }: { collectionId: string; remaining: string[] }) => {
      if (remaining.length === 0) await deleteCollection(collectionId)
      else await updateCollection(collectionId, { seriesIds: remaining })
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['series', 'collections'] })
      void queryClient.invalidateQueries({ queryKey: ['collections'] })
    },
  })

  const conditions = useMemo<BookCondition[]>(() => {
    if (!seriesId) return []
    return [
      { seriesId: { operator: 'is', value: seriesId } },
      ...buildFilterConditions(browse.filters, browse.modes, FACTORIES, anyOfBookEntries, allOfBookEntries),
    ]
  }, [seriesId, browse.filters, browse.modes])

  const pageRequest = useMemo(
    () => ({ page: browse.page - 1, size: browse.pageSize, sort: [browse.sort] }),
    [browse.page, browse.pageSize, browse.sort],
  )
  const books = useBooksList({ condition: allOfBooks(conditions) }, pageRequest, Boolean(seriesId))

  const isAdmin = user?.roles.includes('ADMIN') ?? false
  const canDownload = isAdmin || (user?.roles.includes('FILE_DOWNLOAD') ?? false)
  const items = useMemo(() => books.data?.content ?? [], [books.data?.content])
  const selectedBooks = useSelectedEntities(selectionKey, items)
  const allSelected = items.length > 0 && items.every((book) => selectedIds.includes(book.id))
  const collectionSeriesIds = Array.from(new Set(selectedBooks.map((book) => book.seriesId)))

  const primaryBook = useMemo(() => {
    const readable = items.filter((book) => book.media.status === 'READY' && !book.deleted)
    if (readable.length === 0) return undefined
    return (
      readable.find((book) => getBookReadStatus(book) === 'IN_PROGRESS') ??
      readable.find((book) => getBookReadStatus(book) === 'UNREAD') ??
      readable[0]
    )
  }, [items])

  const groupedAuthors = useMemo(
    () => groupAndSortAuthors(series.data?.booksMetadata.authors ?? []),
    [series.data?.booksMetadata.authors],
  )

  const deleteSelectedBooks = () => {
    setError(null)
    bulkDelete.mutate(selectedIds, {
      onSuccess: () => {
        clear(selectionKey)
        setConfirmDeleteBooks(false)
      },
      onError: (cause) => {
        setError(cause instanceof Error ? cause.message : t('common.error'))
        setConfirmDeleteBooks(false)
      },
    })
  }

  const sortOptions: SortOption[] = [
    { value: 'metadata.numberSort,asc', label: t('sort.number') },
    { value: 'metadata.titleSort,asc', label: t('sort.name') },
    { value: 'createdDate,desc', label: t('sort.date_added') },
    { value: 'lastModified,desc', label: t('sort.date_updated') },
    { value: 'metadata.releaseDate,desc', label: t('sort.release_date') },
    { value: 'readProgress.readDate,desc', label: t('sort.date_read') },
    { value: 'fileSize,desc', label: t('sort.file_size') },
    { value: 'name,asc', label: t('sort.file_name') },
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
      key: 'tag',
      label: t('common.tags'),
      metaAnyNone: true,
      anyAll: true,
      options: (tags.data ?? []).map((value) => ({ value, label: value })),
    },
    {
      key: 'mediaProfile',
      label: t('filter.media_profile'),
      options: ['DIVINA', 'PDF', 'EPUB'].map((value) => ({ value, label: t(`enums.media_profile.${value}`) })),
    },
    ...AUTHOR_ROLES.map((role) => ({
      key: role,
      label: t(`author_roles.${role}`),
      authorRole: role as string,
      anyAll: true,
    })),
    { key: 'deleted', label: t('common.unavailable'), options: [{ value: 'true', label: t('common.unavailable') }] },
  ]

  if (series.isLoading) {
    return (
      <div className="grid place-items-center py-20">
        <Spinner className="size-8" />
      </div>
    )
  }
  if (series.isError || !series.data) {
    return <EmptyState title={t('common.error')} subtitle={t('search.no_results')} />
  }

  const item = series.data
  const metadata = item.metadata
  const ownSummary = metadata.summary.trim()
  const fallbackSummary = !ownSummary ? item.booksMetadata.summary.trim() : ''
  const seriesProgress = getSeriesProgressRatio(item)
  const hasStartedReading = item.booksInProgressCount > 0 || (item.booksReadCount > 0 && item.booksReadCount < item.booksCount)
  const isCompleted = item.booksCount > 0 && item.booksReadCount === item.booksCount

  const sortedGenres = [...metadata.genres].sort((a, b) => a.localeCompare(b))
  const sortedSeriesTags = [...metadata.tags].sort((a, b) => a.localeCompare(b))
  const seriesTagSet = new Set(metadata.tags)
  const sortedBookTags = [...item.booksMetadata.tags]
    .filter((tag) => !seriesTagSet.has(tag))
    .sort((a, b) => a.localeCompare(b))
  const combinedTagChips = [
    ...sortedSeriesTags.map((tag) => ({
      key: `series-${tag}`,
      label: tag,
      to: libraryFilterLink(item.libraryId, 'tag', tag),
    })),
    ...sortedBookTags.map((tag) => ({
      key: `book-${tag}`,
      label: tag,
      to: libraryFilterLink(item.libraryId, 'tag', tag),
      muted: true,
    })),
  ]

  const seriesCollections = collections.data ?? []
  const hasCatalog = Boolean(
    metadata.publisher ||
      combinedTagChips.length > 0 ||
      metadata.links.length > 0 ||
      seriesCollections.length > 0,
  )
  const hasCredits = groupedAuthors.length > 0

  return (
    <div className="flex flex-col gap-5">
      {selecting || selectedIds.length > 0 ? (
        <MultiSelectBar
          count={selectedIds.length}
          onClose={() => clear(selectionKey)}
          onSelectAll={() => setIds(selectionKey, allSelected ? [] : items.map((book) => book.id))}
          onMarkRead={() =>
            bulkRead.mutate({ bookIds: selectedIds, read: true }, { onSuccess: () => clear(selectionKey) })
          }
          onMarkUnread={() =>
            bulkRead.mutate({ bookIds: selectedIds, read: false }, { onSuccess: () => clear(selectionKey) })
          }
          onAddToCollection={() => setAddingToCollection(true)}
          onAddToReadList={() => setAddingToReadList(true)}
          onBulkEdit={() => setBulkEditing(true)}
          onEdit={() => setEditingBooks(selectedBooks)}
          onDelete={() => setConfirmDeleteBooks(true)}
        />
      ) : (
        <div className="flex items-center gap-2">
          <Button variant="ghost" size="sm" asChild className="-ml-2 gap-1.5 text-muted-foreground hover:text-foreground">
            <RouterLink to={`/libraries/${item.libraryId}`}>
              <ArrowLeft className="size-4" />
              <span className="truncate">{library.data?.name ?? t('common.back')}</span>
            </RouterLink>
          </Button>
          <div className="flex-1" />
          {isAdmin && (
            <Tooltip>
              <TooltipTrigger asChild>
                <Button variant="ghost" size="icon-sm" aria-label={t('menu.edit_metadata')} onClick={() => setEditSeries(true)}>
                  <Pencil className="size-4" />
                </Button>
              </TooltipTrigger>
              <TooltipContent>{t('menu.edit_metadata')}</TooltipContent>
            </Tooltip>
          )}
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
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button variant="ghost" size="icon-sm" aria-label={t('common.actions')}>
                <MoreVertical className="size-4" />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end">
              <DropdownMenuLabel className="max-w-56 truncate">{metadata.title}</DropdownMenuLabel>
              <DropdownMenuSeparator />
              <DropdownMenuItem onSelect={() => mutations.markRead.mutate()}>{t('menu.mark_read')}</DropdownMenuItem>
              <DropdownMenuItem onSelect={() => mutations.markUnread.mutate()}>{t('menu.mark_unread')}</DropdownMenuItem>
              {canDownload && !item.deleted && (
                <DropdownMenuItem asChild>
                  <a href={seriesFileUrl(item.id)}>
                    <Download className="size-4" />
                    {t('menu.download_series')}
                  </a>
                </DropdownMenuItem>
              )}
              {isAdmin && <DropdownMenuSeparator />}
              {isAdmin && (
                <DropdownMenuItem onSelect={() => setAddingSeriesToCollection(true)}>
                  <FolderPlus className="size-4" />
                  {t('menu.add_to_collection')}
                </DropdownMenuItem>
              )}
              {isAdmin && (
                <DropdownMenuItem onSelect={() => mutations.scan.mutate()}>{t('menu.scan_series_files')}</DropdownMenuItem>
              )}
              {isAdmin && (
                <DropdownMenuItem onSelect={() => mutations.analyze.mutate()}>{t('menu.analyze')}</DropdownMenuItem>
              )}
              {isAdmin && (
                <DropdownMenuItem onSelect={() => mutations.refreshMetadata.mutate()}>
                  {t('menu.refresh_metadata')}
                </DropdownMenuItem>
              )}
              {isAdmin && <DropdownMenuSeparator />}
              {isAdmin && (
                <DropdownMenuItem variant="destructive" onSelect={() => setConfirmDelete(true)}>
                  <Trash2 className="size-4" />
                  {t('menu.delete')}
                </DropdownMenuItem>
              )}
            </DropdownMenuContent>
          </DropdownMenu>
        </div>
      )}

      {/* Editorial hero */}
      <section className="flex flex-col gap-5 sm:flex-row sm:items-start sm:gap-6">
        <DetailPoster
          src={seriesThumbnailUrl(item.id)}
          alt={metadata.title}
          unreadCount={item.booksUnreadCount}
          progress={seriesProgress}
          unavailable={item.deleted}
        />

        <div className="flex min-w-0 max-w-4xl flex-1 flex-col gap-3">
          <div className="flex flex-col gap-1.5">
            <h1 className="text-2xl font-bold leading-tight tracking-tight text-foreground sm:text-3xl">
              {metadata.title}
            </h1>
            <DetailAlternateSubtitle titles={metadata.alternateTitles} />

            <DetailFactRow
              className="pt-0.5"
              items={[
                <Badge
                  key="status"
                  variant={seriesStatusBadgeVariant(metadata.status)}
                  asChild
                  className="hover:opacity-85"
                >
                  <RouterLink to={libraryFilterLink(item.libraryId, 'status', metadata.status)}>
                    {t(`enums.series_status.${metadata.status}`)}
                  </RouterLink>
                </Badge>,
                item.deleted && (
                  <Badge key="deleted" variant="destructive">
                    {t('common.unavailable')}
                  </Badge>
                ),
                <span key="count" className="font-medium text-foreground/85 tabular-nums">
                  {metadata.totalBookCount != null
                    ? t('common.books_total', { count: item.booksCount, total: metadata.totalBookCount })
                    : translatePlural(t, locale, 'common.books_n', item.booksCount)}
                </span>,
                isCompleted ? (
                  <span key="progress" className="font-medium text-success">
                    {t('detail.all_read')}
                  </span>
                ) : item.booksReadCount > 0 ? (
                  <span key="progress" className="tabular-nums">
                    {t('detail.read_progress', { read: item.booksReadCount, total: item.booksCount })}
                  </span>
                ) : null,
                item.booksMetadata.releaseDate && (
                  <Tooltip key="year">
                    <TooltipTrigger asChild>
                      <span className="cursor-default tabular-nums">{formatYear(item.booksMetadata.releaseDate)}</span>
                    </TooltipTrigger>
                    <TooltipContent>{t('browse_series.earliest_year_from_release_dates')}</TooltipContent>
                  </Tooltip>
                ),
                metadata.language && (
                  <RouterLink
                    key="language"
                    to={libraryFilterLink(item.libraryId, 'language', metadata.language)}
                    className="transition-colors hover:text-foreground hover:underline"
                  >
                    {formatLanguageName(metadata.language, locale)}
                  </RouterLink>
                ),
                metadata.ageRating != null && (
                  <RouterLink
                    key="age"
                    to={libraryFilterLink(item.libraryId, 'ageRating', String(metadata.ageRating))}
                    className="transition-colors hover:text-foreground hover:underline"
                  >
                    {metadata.ageRating}+
                  </RouterLink>
                ),
                metadata.readingDirection && (
                  <span key="direction">{t(`enums.reading_direction.${metadata.readingDirection}`)}</span>
                ),
              ]}
            />
          </div>

          <div className="flex flex-wrap items-center gap-2">
            {primaryBook && !item.deleted && (
              <Button onClick={() => navigate(readRouteForBookMedia(primaryBook.id, primaryBook.media))}>
                <BookOpen className="size-4" />
                <span>{hasStartedReading ? t('detail.continue_reading') : t('detail.start_reading')}</span>
                {hasStartedReading && primaryBook.metadata.number && (
                  <span className="rounded-full border border-primary-foreground/35 px-1.5 py-px text-[11px] font-semibold tabular-nums">
                    #{primaryBook.metadata.number}
                  </span>
                )}
              </Button>
            )}
            {canDownload && !item.deleted && (
              <Button variant="outline" asChild>
                <a href={seriesFileUrl(item.id)}>
                  <Download className="size-4" />
                  {t('common.download')}
                </a>
              </Button>
            )}
            {isAdmin && (
              <Button variant="outline" onClick={() => setAddingSeriesToCollection(true)}>
                <FolderPlus className="size-4" />
                {t('menu.add_to_collection')}
              </Button>
            )}
          </div>

          {ownSummary && <ReadMore text={ownSummary} collapsedLength={280} className="max-w-[68ch]" />}

          {fallbackSummary && (
            <div className="flex max-w-[68ch] flex-col gap-1">
              <Tooltip>
                <TooltipTrigger asChild>
                  <span className="w-fit cursor-default text-xs text-muted-foreground">
                    {t('browse_series.summary_from_book', { number: item.booksMetadata.summaryNumber })}
                  </span>
                </TooltipTrigger>
                <TooltipContent>{t('browse_series.series_no_summary')}</TooltipContent>
              </Tooltip>
              <ReadMore text={fallbackSummary} collapsedLength={280} />
            </div>
          )}

          {sortedGenres.length > 0 && (
            <div className="pt-0.5">
              <DetailChipList
                items={sortedGenres.map((genre) => ({
                  key: genre,
                  label: genre,
                  to: libraryFilterLink(item.libraryId, 'genre', genre),
                }))}
              />
            </div>
          )}
        </div>
      </section>

      {/* Structured metadata grid — rendered only when metadata exists */}
      {(hasCatalog || hasCredits) && (
        <div className={cn('grid grid-cols-1 gap-3.5', hasCatalog && hasCredits && 'lg:grid-cols-2')}>
          {hasCatalog && (
            <DetailSectionCard title={t('detail.catalog')}>
              {metadata.publisher && (
                <DetailRow label={t('common.publisher')}>
                  <DetailChipList
                    items={[
                      {
                        key: metadata.publisher,
                        label: metadata.publisher,
                        to: libraryFilterLink(item.libraryId, 'publisher', metadata.publisher),
                      },
                    ]}
                  />
                </DetailRow>
              )}

              {combinedTagChips.length > 0 && (
                <DetailRow label={t('common.tags')}>
                  <DetailChipList items={combinedTagChips} />
                </DetailRow>
              )}

              {metadata.links.length > 0 && (
                <DetailRow label={t('browse_book.links')}>
                  <DetailLinkChips links={metadata.links} />
                </DetailRow>
              )}

              {seriesCollections.length > 0 && (
                <DetailRow label={t('common.collections')}>
                  <div className="flex flex-wrap gap-1.5">
                    {seriesCollections.map((collection) => (
                      <Badge key={collection.id} variant="muted" className={cn('gap-1.5', isAdmin && 'pr-1')}>
                        <RouterLink to={`/collections/${collection.id}`} className="hover:underline">
                          {collection.name}
                        </RouterLink>
                        {isAdmin && (
                          <Tooltip>
                            <TooltipTrigger asChild>
                              <button
                                type="button"
                                disabled={removeFromCollection.isPending}
                                aria-label={t('browse_series.remove_from_collection')}
                                onClick={() =>
                                  removeFromCollection.mutate({
                                    collectionId: collection.id,
                                    remaining: collection.seriesIds.filter((id) => id !== item.id),
                                  })
                                }
                                className="inline-flex cursor-pointer text-muted-foreground hover:text-destructive disabled:opacity-50"
                              >
                                <XCircle className="size-3.5" />
                              </button>
                            </TooltipTrigger>
                            <TooltipContent>{t('browse_series.remove_from_collection')}</TooltipContent>
                          </Tooltip>
                        )}
                      </Badge>
                    ))}
                  </div>
                </DetailRow>
              )}
            </DetailSectionCard>
          )}

          {hasCredits && (
            <DetailSectionCard title={t('detail.credits')}>
              <DetailAuthorsRows
                groupedAuthors={groupedAuthors}
                linkFor={(role, name) => libraryFilterLink(item.libraryId, role, name)}
              />
            </DetailSectionCard>
          )}
        </div>
      )}

      {error && (
        <Alert variant="destructive">
          <AlertCircle />
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      )}

      <Separator />

      <div className="flex items-center gap-3">
        <h2 className="text-lg font-semibold text-foreground">{t('common.books')}</h2>
        {books.data && <Badge variant="muted">{books.data.totalElements}</Badge>}
        <div className="flex-1" />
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
      </div>

      {books.isLoading ? (
        <div className="grid place-items-center py-12">
          <Spinner className="size-8" />
        </div>
      ) : books.data && books.data.totalElements === 0 ? (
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
            {items.map((book) => (
              <BookCard
                key={book.id}
                book={book}
                context="pages"
                selectionKey={selectionKey}
                onEdit={isAdmin ? handleEditBook : undefined}
              />
            ))}
          </ItemGrid>
          {books.data && (
            <PaginationBar
              page={browse.page}
              totalPages={books.data.totalPages}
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
        authorScope={seriesScope}
      />

      <EditSeriesDialog open={editSeries} series={item} onClose={() => setEditSeries(false)} />
      {editingBooks && <EditBooksDialog open books={editingBooks} onClose={() => setEditingBooks(null)} />}
      {bulkEditing && <BulkEditBooksDialog open books={selectedBooks} onClose={() => setBulkEditing(false)} />}
      <CollectionAddToDialog
        open={addingToCollection}
        seriesIds={collectionSeriesIds}
        onClose={() => setAddingToCollection(false)}
      />
      <CollectionAddToDialog
        open={addingSeriesToCollection}
        seriesIds={[item.id]}
        onClose={() => setAddingSeriesToCollection(false)}
      />
      <ReadListAddToDialog open={addingToReadList} bookIds={selectedIds} onClose={() => setAddingToReadList(false)} />
      <DeleteConfirmationDialog
        open={confirmDeleteBooks}
        dialogKey="dialog.delete_book"
        count={selectedIds.length}
        name={selectedBooks.length === 1 ? selectedBooks[0]?.name : undefined}
        busy={bulkDelete.isPending}
        onClose={() => setConfirmDeleteBooks(false)}
        onConfirm={deleteSelectedBooks}
      />

      <DeleteConfirmationDialog
        open={confirmDelete}
        dialogKey="dialog.delete_series"
        count={1}
        name={item.name}
        busy={mutations.remove.isPending}
        onClose={() => setConfirmDelete(false)}
        onConfirm={() => {
          mutations.remove.mutate(undefined, {
            onSuccess: () => {
              setConfirmDelete(false)
              navigate(`/libraries/${item.libraryId}`)
            },
          })
        }}
      />
      {mutations.remove.isError && (
        <Alert variant="destructive">
          <AlertCircle />
          <AlertDescription>{t('common.error')}</AlertDescription>
        </Alert>
      )}
    </div>
  )
}
