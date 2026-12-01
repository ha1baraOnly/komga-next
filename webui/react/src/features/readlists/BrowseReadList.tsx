import { useMemo, useState } from 'react'
import {
  AlertCircle,
  ArrowLeft,
  Check,
  CheckSquare,
  Download,
  GripVertical,
  ListChecks,
  ListFilter,
  Pencil,
  Trash2,
  X,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { useNavigate, useParams } from 'react-router'

import { useMe } from '@/api/authHooks'
import { useBooksList, useBulkBookFileDelete, useBulkBookReadState } from '@/api/bookHooks'
import { useReadList, useReadListBooks } from '@/api/collectionHooks'
import { useLibraries } from '@/api/libraryHooks'
import { useReadListMutations } from '@/api/readlistHooks'
import { useBookTags } from '@/api/referentialHooks'
import type { BookCondition, BookDto } from '@/api/types'
import { CollectionAddToDialog } from '@/components/CollectionAddToDialog'
import { ConfirmationDialog } from '@/components/ConfirmationDialog'
import { DeleteConfirmationDialog } from '@/components/DeleteConfirmationDialog'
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
import { Spinner } from '@/components/ui/spinner'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'
import { LazyBulkEditBooksDialog as BulkEditBooksDialog } from '@/features/books/LazyBulkEditBooksDialog'
import { LazyEditBooksDialog as EditBooksDialog } from '@/features/books/LazyEditBooksDialog'
import { useBrowseState } from '@/hooks/useBrowseState'
import { useDragSort } from '@/hooks/useDragSort'
import { useSelectedEntities } from '@/hooks/useSelectedEntities'
import { AUTHOR_ROLES, bookFilterFactories } from '@/lib/browseConditions'
import { buildFilterConditions } from '@/lib/browseFilters'
import { allOfBooks } from '@/lib/searchConditions'
import { apiUrl, readListFileUrl } from '@/lib/urls'
import { cn } from '@/lib/utils'
import { EMPTY_SELECTION_IDS, useSelectionStore } from '@/stores/selectionStore'

import { ReadListEditDialog } from './ReadListEditDialog'

const FILTER_KEYS = ['readStatus', 'tag', 'library', 'mediaProfile', 'deleted', ...AUTHOR_ROLES]

const MANUAL_SORT = 'readlist.number,asc'
const NUMBER_SORT = 'metadata.numberSort,asc'

const SORT_KEYS = [
  MANUAL_SORT,
  NUMBER_SORT,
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

export function BrowseReadList() {
  const { t } = useTranslation()
  const { readListId } = useParams()
  const navigate = useNavigate()
  const { data: user } = useMe()
  const readList = useReadList(readListId)
  const libraries = useLibraries()

  const ordered = readList.data?.ordered ?? false
  const defaultSort = ordered ? MANUAL_SORT : NUMBER_SORT

  const browse = useBrowseState({
    filterKeys: FILTER_KEYS,
    defaultSort,
    validSorts: SORT_KEYS,
    pageSizeKey: `readlist:${readListId ?? ''}`,
  })
  const [drawerOpen, setDrawerOpen] = useState(false)
  const [editingReadList, setEditingReadList] = useState(false)
  const [editingBooks, setEditingBooks] = useState<BookDto[] | null>(null)
  const [bulkEditing, setBulkEditing] = useState(false)
  const [editElements, setEditElements] = useState(false)
  const [editQueue, setEditQueue] = useState<BookDto[]>([])
  const [addingToCollection, setAddingToCollection] = useState(false)
  const [addingToReadList, setAddingToReadList] = useState(false)
  const [confirmDeleteReadList, setConfirmDeleteReadList] = useState(false)
  const [confirmDeleteBooks, setConfirmDeleteBooks] = useState(false)
  const [error, setError] = useState<string | null>(null)

  const selectionKey = `readlist-books:${readListId ?? ''}`
  const selecting = useSelectionStore((state) => state.selecting[selectionKey] ?? false)
  const selectedIds = useSelectionStore((state) => state.ids[selectionKey] ?? EMPTY_SELECTION_IDS)
  const setSelecting = useSelectionStore((state) => state.setSelecting)
  const setIds = useSelectionStore((state) => state.setIds)
  const clear = useSelectionStore((state) => state.clear)

  const scope = useMemo(() => (readListId ? { readListId } : undefined), [readListId])
  const tags = useBookTags(scope, Boolean(readListId))

  const conditions = useMemo<BookCondition[]>(() => {
    if (!readListId) return []
    return [
      { readListId: { operator: 'is', value: readListId } },
      ...buildFilterConditions(browse.filters, browse.modes, FACTORIES, anyOfBookEntries, allOfBookEntries),
    ]
  }, [readListId, browse.filters, browse.modes])

  const pageRequest = useMemo(
    () => ({ page: browse.page - 1, size: browse.pageSize, sort: [browse.sort] }),
    [browse.page, browse.pageSize, browse.sort],
  )
  const listSearch = useMemo(() => ({ condition: allOfBooks(conditions) }), [conditions])
  const books = useBooksList(listSearch, pageRequest, Boolean(readListId) && !editElements && Boolean(readList.data))
  const editBooks = useReadListBooks(readListId, { unpaged: true }, editElements)
  const mutations = useReadListMutations(readListId)
  const bulkRead = useBulkBookReadState()
  const bulkDelete = useBulkBookFileDelete()
  const bookContextQuery = useMemo(() => {
    if (!readListId) return ''
    const params = new URLSearchParams({ context: 'READLIST', contextId: readListId })
    return `?${params.toString()}`
  }, [readListId])

  const isAdmin = user?.roles.includes('ADMIN') ?? false
  const canDownload = isAdmin || (user?.roles.includes('FILE_DOWNLOAD') ?? false)
  const items = books.data?.content ?? []
  const editItems = editBooks.data?.content ?? []
  const selectedBooks = useSelectedEntities(selectionKey, items)
  const allSelected = items.length > 0 && items.every((item) => selectedIds.includes(item.id))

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
    await mutations.update.mutateAsync({ bookIds: orderedIds })
    setEditElements(false)
    setEditQueue([])
  }

  const displayEditItems = editQueue.length > 0 ? editQueue : editItems
  const { drag, handleProps, rowStyle } = useDragSort({ items: displayEditItems, onReorder: setEditQueue })

  const removeFromQueue = (index: number) => {
    const next = [...(editQueue.length > 0 ? editQueue : editItems)]
    next.splice(index, 1)
    setEditQueue(next)
  }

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
    ...(ordered ? [{ value: MANUAL_SORT, label: t('browse_readlist.manual_ordering') }] : []),
    { value: NUMBER_SORT, label: t('sort.number') },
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
      key: 'library',
      label: t('filter.library'),
      options: (libraries.data ?? []).map((library) => ({ value: library.id, label: library.name })),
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

  if (readList.isLoading) {
    return (
      <div className="grid place-items-center py-20">
        <Spinner className="size-8" />
      </div>
    )
  }
  if (!readList.data) return <EmptyState title={t('common.error')} />

  const collectionSeriesIds = Array.from(new Set(selectedBooks.map((book) => book.seriesId)))

  return (
    <div className="flex flex-col gap-6">
      {selecting || selectedIds.length > 0 ? (
        <MultiSelectBar
          count={selectedIds.length}
          onClose={() => clear(selectionKey)}
          onSelectAll={() => setIds(selectionKey, allSelected ? [] : items.map((item) => item.id))}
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
        <div className="flex flex-wrap items-center gap-2">
          <Button variant="ghost" size="icon-sm" aria-label={t('common.back')} onClick={() => navigate('/readlists')}>
            <ArrowLeft className="size-4" />
          </Button>
          <h1 className="min-w-0 truncate text-lg font-semibold tracking-tight text-foreground sm:text-2xl">
            {readList.data.name}
          </h1>
          <Badge variant="muted">{books.data?.totalElements ?? readList.data.bookIds.length}</Badge>
          {readList.data.ordered && (
            <span className="text-xs text-muted-foreground">{t('browse_readlist.manual_ordering')}</span>
          )}
          <div className="flex-1" />
          {canDownload && (
            <Tooltip>
              <TooltipTrigger asChild>
                <Button variant="ghost" size="icon-sm" asChild>
                  <a href={readListFileUrl(readList.data.id)} aria-label={t('menu.download_readlist')}>
                    <Download className="size-4" />
                  </a>
                </Button>
              </TooltipTrigger>
              <TooltipContent>{t('menu.download_readlist')}</TooltipContent>
            </Tooltip>
          )}
          {isAdmin && !editElements && (
            <>
              <Tooltip>
                <TooltipTrigger asChild>
                  <Button
                    variant="ghost"
                    size="icon-sm"
                    aria-label={t('browse_readlist.edit_readlist')}
                    onClick={() => setEditingReadList(true)}
                  >
                    <Pencil className="size-4" />
                  </Button>
                </TooltipTrigger>
                <TooltipContent>{t('browse_readlist.edit_readlist')}</TooltipContent>
              </Tooltip>
              <Tooltip>
                <TooltipTrigger asChild>
                  <Button
                    variant="ghost"
                    size="icon-sm"
                    aria-label={t('browse_readlist.edit_elements')}
                    onClick={beginEditElements}
                  >
                    <ListChecks className="size-4" />
                  </Button>
                </TooltipTrigger>
                <TooltipContent>{t('browse_readlist.edit_elements')}</TooltipContent>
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
                    onClick={() => setConfirmDeleteReadList(true)}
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

      {readList.data.summary && !editElements && <ReadMore text={readList.data.summary} />}
      {(error || mutations.update.isError) && (
        <Alert variant="destructive">
          <AlertCircle />
          <AlertDescription>{error ?? t('common.error')}</AlertDescription>
        </Alert>
      )}

      {editElements ? (
        editBooks.isLoading ? (
          <div className="grid place-items-center py-16">
            <Spinner className="size-8" />
          </div>
        ) : (
          <div className="overflow-hidden rounded-2xl border border-border bg-background divide-y divide-border">
            {displayEditItems.map((item, index) => (
              <div
                key={item.id}
                data-drag-row
                style={rowStyle(index)}
                className={cn('flex items-center gap-2 bg-background p-2', drag && 'touch-none select-none')}
              >
                <Button
                  variant="ghost"
                  size="icon-xs"
                  aria-label={t('common.reorder')}
                  className="cursor-grab touch-none text-muted-foreground active:cursor-grabbing"
                  {...handleProps(index)}
                >
                  <GripVertical className="size-4" />
                </Button>
                <img
                  src={apiUrl(`/api/v1/books/${item.id}/thumbnail`)}
                  alt={item.metadata.title}
                  className="h-12 w-8 shrink-0 rounded object-cover"
                />
                <span className="min-w-0 flex-1 truncate text-sm text-foreground">
                  {item.metadata.number} - {item.metadata.title}
                </span>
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
      ) : books.isLoading ? (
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
            {items.map((book) => (
              <BookCard
                key={book.id}
                book={book}
                to={`${book.oneshot ? `/oneshots/${book.seriesId}` : `/books/${book.id}`}${bookContextQuery}`}
                selectionKey={selectionKey}
                onEdit={isAdmin && !selecting ? () => setEditingBooks([book]) : undefined}
              />
            ))}
          </ItemGrid>
          <PaginationBar
            page={browse.page}
            totalPages={books.data?.totalPages ?? 1}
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

      {editingReadList && <ReadListEditDialog open readList={readList.data} onClose={() => setEditingReadList(false)} />}
      {editingBooks && <EditBooksDialog open books={editingBooks} onClose={() => setEditingBooks(null)} />}
      {bulkEditing && <BulkEditBooksDialog open books={selectedBooks} onClose={() => setBulkEditing(false)} />}
      <CollectionAddToDialog
        open={addingToCollection}
        seriesIds={collectionSeriesIds}
        onClose={() => setAddingToCollection(false)}
      />
      <ReadListAddToDialog open={addingToReadList} bookIds={selectedIds} onClose={() => setAddingToReadList(false)} />

      <ConfirmationDialog
        open={confirmDeleteReadList}
        title={t('dialog.delete_readlist.dialog_title')}
        description={t('dialog.delete_readlist.confirm_delete', { name: readList.data.name })}
        confirmLabel={t('dialog.delete_readlist.button_confirm')}
        destructive
        busy={mutations.remove.isPending}
        onClose={() => setConfirmDeleteReadList(false)}
        onConfirm={() => {
          mutations.remove.mutate(undefined, { onSuccess: () => navigate('/readlists') })
        }}
      />
      <DeleteConfirmationDialog
        open={confirmDeleteBooks}
        dialogKey="dialog.delete_book"
        count={selectedIds.length}
        name={selectedBooks.length === 1 ? selectedBooks[0]?.name : undefined}
        busy={bulkDelete.isPending}
        onClose={() => setConfirmDeleteBooks(false)}
        onConfirm={deleteSelectedBooks}
      />
    </div>
  )
}
