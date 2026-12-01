import { useCallback, useMemo, useState } from 'react'
import { AlertCircle, CheckSquare, ListFilter } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { useParams } from 'react-router'

import { useMe } from '@/api/authHooks'
import { useBulkBookFileDelete, useBulkBookReadState, useBooksList } from '@/api/bookHooks'
import { useLibraries, useLibrary } from '@/api/libraryHooks'
import { useBookTags } from '@/api/referentialHooks'
import type { BookCondition, BookDto } from '@/api/types'
import { CollectionAddToDialog } from '@/components/CollectionAddToDialog'
import { DeleteConfirmationDialog } from '@/components/DeleteConfirmationDialog'
import { EmptyState } from '@/components/EmptyState'
import { FilterDrawer, type FilterGroup, type SortOption } from '@/components/FilterDrawer'
import { LibraryNav } from '@/components/LibraryNav'
import { BookCard, type BookCardContext, ItemGrid } from '@/components/MediaCard'
import { MultiSelectBar } from '@/components/MultiSelectBar'
import { PaginationBar } from '@/components/PaginationBar'
import { ReadListAddToDialog } from '@/components/ReadListAddToDialog'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Spinner } from '@/components/ui/spinner'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'
import { LazyBulkEditBooksDialog as BulkEditBooksDialog } from '@/features/books/LazyBulkEditBooksDialog'
import { LazyEditBooksDialog as EditBooksDialog } from '@/features/books/LazyEditBooksDialog'
import { useBrowseState } from '@/hooks/useBrowseState'
import { useFilterDictionaryIntent } from '@/hooks/useFilterDictionaryIntent'
import { usePinnedLibraryIds } from '@/hooks/useLibraryPinning'
import { useSelectedEntities } from '@/hooks/useSelectedEntities'
import { AUTHOR_ROLES, bookFilterFactories } from '@/lib/browseConditions'
import { buildFilterConditions } from '@/lib/browseFilters'
import { allOfBooks, bookLibraryCondition } from '@/lib/searchConditions'
import { cn } from '@/lib/utils'
import { EMPTY_SELECTION_IDS, useSelectionStore } from '@/stores/selectionStore'

import { LibraryActionsMenu } from './LibraryActionsMenu'

const FILTER_KEYS = ['readStatus', 'tag', 'mediaStatus', 'mediaProfile', 'oneshot', 'deleted', ...AUTHOR_ROLES]

const DEFAULT_SORT = 'series,metadata.numberSort,asc'

const SORT_KEYS = [
  'series,metadata.numberSort,asc',
  'metadata.titleSort,asc',
  'createdDate,desc',
  'lastModified,desc',
  'metadata.releaseDate,desc',
  'readProgress.readDate,desc',
  'fileSize,desc',
  'name,asc',
  'media.pagesCount,desc',
]

const CONTEXT_BY_SORT: Record<string, BookCardContext> = {
  'metadata.releaseDate,desc': 'releaseDate',
  'createdDate,desc': 'dateAdded',
  'lastModified,desc': 'dateUpdated',
  'readProgress.readDate,desc': 'readDate',
  'fileSize,desc': 'fileSize',
}

const FACTORIES = bookFilterFactories()

function anyOfBookEntries(conditions: BookCondition[]): BookCondition {
  return { anyOf: conditions }
}

function allOfBookEntries(conditions: BookCondition[]): BookCondition {
  return { allOf: conditions }
}

export function BrowseBooks() {
  const { t } = useTranslation()
  const { libraryId = 'all' } = useParams()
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
  const [editingBooks, setEditingBooks] = useState<BookDto[] | null>(null)
  const handleEditBook = useCallback((book: BookDto) => setEditingBooks([book]), [])
  const [bulkEditing, setBulkEditing] = useState(false)
  const [addingToCollection, setAddingToCollection] = useState(false)
  const [addingToReadList, setAddingToReadList] = useState(false)
  const [confirmDelete, setConfirmDelete] = useState(false)
  const [error, setError] = useState<string | null>(null)

  const selectionKey = `browse-books:${libraryId}`
  const selecting = useSelectionStore((state) => state.selecting[selectionKey] ?? false)
  const selectedIds = useSelectionStore((state) => state.ids[selectionKey] ?? EMPTY_SELECTION_IDS)
  const setSelecting = useSelectionStore((state) => state.setSelecting)
  const setIds = useSelectionStore((state) => state.setIds)
  const clear = useSelectionStore((state) => state.clear)
  const bulkRead = useBulkBookReadState()
  const bulkDelete = useBulkBookFileDelete()

  const { ids: pinnedIds, ready: pinnedReady } = usePinnedLibraryIds()
  const libraryIds = useMemo(() => {
    if (libraryId !== 'all') return [libraryId]
    return pinnedReady ? pinnedIds : undefined
  }, [libraryId, pinnedIds, pinnedReady])
  const scopeReady = libraryIds !== undefined
  const scope = useMemo(() => (libraryIds ? { libraryIds } : undefined), [libraryIds])
  const tags = useBookTags(scope, scopeReady && (drawerOpen || filterIntent))

  const conditions = useMemo<BookCondition[]>(() => {
    return [
      ...(libraryIds ? [bookLibraryCondition(libraryIds)] : []),
      ...buildFilterConditions(browse.filters, browse.modes, FACTORIES, anyOfBookEntries, allOfBookEntries),
    ]
  }, [libraryIds, browse.filters, browse.modes])

  const search = useMemo(() => ({ condition: allOfBooks(conditions) }), [conditions])
  const pageRequest = useMemo(
    () => ({ page: browse.page - 1, size: browse.pageSize, sort: [browse.sort] }),
    [browse.page, browse.pageSize, browse.sort],
  )
  const noLibraries = libraryId === 'all' && libraries.data !== undefined && libraries.data.length === 0
  const list = useBooksList(search, pageRequest, scopeReady)

  const isAdmin = user?.roles.includes('ADMIN') ?? false
  const items = list.data?.content ?? []
  const selectedBooks = useSelectedEntities(selectionKey, items)
  const allSelected = items.length > 0 && items.every((book) => selectedIds.includes(book.id))
  const collectionSeriesIds = Array.from(new Set(selectedBooks.map((book) => book.seriesId)))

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

  const sortOptions: SortOption[] = [
    { value: 'series,metadata.numberSort,asc', label: t('sort.series') },
    { value: 'metadata.titleSort,asc', label: t('sort.name') },
    { value: 'createdDate,desc', label: t('sort.date_added') },
    { value: 'lastModified,desc', label: t('sort.date_updated') },
    { value: 'metadata.releaseDate,desc', label: t('sort.release_date') },
    { value: 'readProgress.readDate,desc', label: t('sort.date_read') },
    { value: 'fileSize,desc', label: t('sort.file_size') },
    { value: 'name,asc', label: t('sort.file_name') },
    { value: 'media.pagesCount,desc', label: t('sort.page_count') },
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
      key: 'mediaStatus',
      label: t('filter.media_status'),
      options: ['READY', 'UNKNOWN', 'ERROR', 'UNSUPPORTED', 'OUTDATED'].map((value) => ({
        value,
        label: t(`enums.media_status.${value}`),
      })),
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
    { key: 'oneshot', label: t('filter.oneshot'), options: [{ value: 'true', label: t('filter.oneshot') }] },
    { key: 'deleted', label: t('common.unavailable'), options: [{ value: 'true', label: t('common.unavailable') }] },
  ]

  const context = CONTEXT_BY_SORT[browse.sort] ?? 'pages'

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
            {items.map((book) => (
              <BookCard
                key={book.id}
                book={book}
                context={context}
                selectionKey={selectionKey}
                onEdit={isAdmin ? handleEditBook : undefined}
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

      {editingBooks && <EditBooksDialog open books={editingBooks} onClose={() => setEditingBooks(null)} />}
      {bulkEditing && <BulkEditBooksDialog open books={selectedBooks} onClose={() => setBulkEditing(false)} />}
      <CollectionAddToDialog
        open={addingToCollection}
        seriesIds={collectionSeriesIds}
        onClose={() => setAddingToCollection(false)}
      />
      <ReadListAddToDialog open={addingToReadList} bookIds={selectedIds} onClose={() => setAddingToReadList(false)} />
      <DeleteConfirmationDialog
        open={confirmDelete}
        dialogKey="dialog.delete_book"
        count={selectedIds.length}
        name={selectedBooks.length === 1 ? selectedBooks[0]?.name : undefined}
        busy={bulkDelete.isPending}
        onClose={() => setConfirmDelete(false)}
        onConfirm={deleteSelected}
      />
    </div>
  )
}
