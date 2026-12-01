import { useEffect, useMemo, useState } from 'react'
import { AlertCircle } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { useSearchParams } from 'react-router'

import { useMe } from '@/api/authHooks'
import { getBooksList } from '@/api/books'
import { useBulkBookFileDelete, useBulkBookReadState, useInfiniteBooksList } from '@/api/bookHooks'
import { useCollectionMutations, useInfiniteCollections, useInfiniteReadLists } from '@/api/collectionHooks'
import { shelfFetchNext, shelfItems } from '@/api/infiniteShelf'
import { useReadListMutations } from '@/api/readlistHooks'
import { useBulkSeriesFileDelete, useBulkSeriesReadState, useInfiniteSeriesList } from '@/api/seriesHooks'
import type { BookDto, SeriesDto } from '@/api/types'
import { CollectionAddToDialog } from '@/components/CollectionAddToDialog'
import { DeleteConfirmationDialog } from '@/components/DeleteConfirmationDialog'
import { EmptyState } from '@/components/EmptyState'
import { BookCard, CollectionCard, HorizontalShelf, ReadListCard, SeriesCard } from '@/components/MediaCard'
import { MultiSelectBar } from '@/components/MultiSelectBar'
import { ReadListAddToDialog } from '@/components/ReadListAddToDialog'
import { SearchBox } from '@/components/SearchBox'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Spinner } from '@/components/ui/spinner'
import { LazyBulkEditBooksDialog as BulkEditBooksDialog } from '@/features/books/LazyBulkEditBooksDialog'
import { LazyEditBooksDialog as EditBooksDialog } from '@/features/books/LazyEditBooksDialog'
import { LazyEditSeriesDialog as EditSeriesDialog } from '@/features/series/LazyEditSeriesDialog'
import { useSearchLibraries } from '@/hooks/useSearchLibraries'
import { useSelectedEntities } from '@/hooks/useSelectedEntities'
import { errorMessage } from '@/lib/errors'
import { translatePlural } from '@/lib/plural'
import { allOfSeries, anyOfBooks, bookLibraryCondition, seriesLibraryCondition } from '@/lib/searchConditions'
import { EMPTY_SELECTION_IDS, useSelectionStore } from '@/stores/selectionStore'
import { useUiStore } from '@/stores/uiStore'

const KEYS = {
  series: 'search:series',
  books: 'search:books',
  collections: 'search:collections',
  readlists: 'search:readlists',
} as const

type ResultKind = keyof typeof KEYS

export function SearchView() {
  const { t } = useTranslation()
  const locale = useUiStore((state) => state.locale)
  const { data: user } = useMe()
  const [params] = useSearchParams()
  const query = params.get('q')?.trim() ?? ''
  const enabled = query.length > 0
  const { selectedIds: libraryIds, scoped } = useSearchLibraries()
  const isAdmin = user?.roles.includes('ADMIN') ?? false

  const series = useInfiniteSeriesList(
    {
      fullTextSearch: query,
      condition: scoped
        ? allOfSeries([{ oneshot: { operator: 'isFalse' } }, seriesLibraryCondition(libraryIds)])
        : { oneshot: { operator: 'isFalse' } },
    },
    undefined,
    enabled,
  )
  const books = useInfiniteBooksList(
    {
      fullTextSearch: query,
      ...(scoped ? { condition: bookLibraryCondition(libraryIds) } : {}),
    },
    [],
    enabled,
  )
  const collections = useInfiniteCollections(scoped ? libraryIds : undefined, query, enabled)
  const readLists = useInfiniteReadLists(scoped ? libraryIds : undefined, query, enabled)

  const seriesItems = shelfItems(series.data)
  const bookItems = shelfItems(books.data)
  const collectionItems = shelfItems(collections.data)
  const readListItems = shelfItems(readLists.data)

  const loading = series.isLoading || books.isLoading || collections.isLoading || readLists.isLoading
  const empty = useMemo(() => {
    if (!enabled || loading) return false
    return (
      (series.data?.pages[0]?.totalElements ?? 0) === 0 &&
      (books.data?.pages[0]?.totalElements ?? 0) === 0 &&
      (collections.data?.pages[0]?.totalElements ?? 0) === 0 &&
      (readLists.data?.pages[0]?.totalElements ?? 0) === 0
    )
  }, [books.data, collections.data, enabled, loading, readLists.data, series.data])

  const seriesSelIds = useSelectionStore((state) => state.ids[KEYS.series] ?? EMPTY_SELECTION_IDS)
  const bookSelIds = useSelectionStore((state) => state.ids[KEYS.books] ?? EMPTY_SELECTION_IDS)
  const collectionSelIds = useSelectionStore((state) => state.ids[KEYS.collections] ?? EMPTY_SELECTION_IDS)
  const readListSelIds = useSelectionStore((state) => state.ids[KEYS.readlists] ?? EMPTY_SELECTION_IDS)
  const setIds = useSelectionStore((state) => state.setIds)
  const clear = useSelectionStore((state) => state.clear)

  useEffect(() => {
    for (const key of Object.values(KEYS)) clear(key)
  }, [clear, query])

  const counts: Record<ResultKind, number> = {
    series: seriesSelIds.length,
    books: bookSelIds.length,
    collections: collectionSelIds.length,
    readlists: readListSelIds.length,
  }
  const activeKind: ResultKind | undefined = (['series', 'books', 'collections', 'readlists'] as const).find(
    (kind) => counts[kind] > 0,
  )
  const keyFor = (kind: ResultKind): string | undefined => {
    if ((kind === 'collections' || kind === 'readlists') && !isAdmin) return undefined
    if (activeKind && activeKind !== kind) return undefined
    return KEYS[kind]
  }

  const selectedSeries = useSelectedEntities(KEYS.series, seriesItems)
  const selectedBooks = useSelectedEntities(KEYS.books, bookItems)
  const selectedCollections = useSelectedEntities(KEYS.collections, collectionItems)
  const selectedReadLists = useSelectedEntities(KEYS.readlists, readListItems)

  const bulkSeriesRead = useBulkSeriesReadState()
  const bulkSeriesDelete = useBulkSeriesFileDelete()
  const bulkBookRead = useBulkBookReadState()
  const bulkBookDelete = useBulkBookFileDelete()
  const collectionMutations = useCollectionMutations()
  const readListMutations = useReadListMutations()

  const [error, setError] = useState<string | null>(null)
  const [editingSeries, setEditingSeries] = useState<SeriesDto[] | null>(null)
  const [editingBooks, setEditingBooks] = useState<BookDto[] | null>(null)
  const [bulkEditing, setBulkEditing] = useState(false)
  const [addingToCollection, setAddingToCollection] = useState(false)
  const [collectionSeriesIds, setCollectionSeriesIds] = useState<string[]>([])
  const [addingToReadList, setAddingToReadList] = useState(false)
  const [readListBookIds, setReadListBookIds] = useState<string[]>([])
  const [confirmDelete, setConfirmDelete] = useState(false)
  const [deleting, setDeleting] = useState(false)

  const openSeriesAddToReadList = async () => {
    try {
      const page = await getBooksList(
        { condition: anyOfBooks(seriesSelIds.map((id) => ({ seriesId: { operator: 'is', value: id } }))) },
        { unpaged: true },
      )
      setReadListBookIds(page.content.map((book) => book.id))
      setAddingToReadList(true)
    } catch (cause) {
      setError(errorMessage(cause, t('common.error')))
    }
  }

  const deleteSelected = async () => {
    setError(null)
    setDeleting(true)
    try {
      if (activeKind === 'series') {
        await bulkSeriesDelete.mutateAsync(seriesSelIds)
      } else if (activeKind === 'books') {
        await bulkBookDelete.mutateAsync(bookSelIds)
      } else if (activeKind === 'collections') {
        await Promise.all(collectionSelIds.map((id) => collectionMutations.remove.mutateAsync(id)))
      } else if (activeKind === 'readlists') {
        await Promise.all(readListSelIds.map((id) => readListMutations.remove.mutateAsync(id)))
      }
      if (activeKind) clear(KEYS[activeKind])
      setConfirmDelete(false)
    } catch (cause) {
      setError(errorMessage(cause, t('common.error')))
      setConfirmDelete(false)
    } finally {
      setDeleting(false)
    }
  }

  const deleteDialogKey =
    activeKind === 'series'
      ? 'dialog.delete_series'
      : activeKind === 'books'
        ? 'dialog.delete_book'
        : activeKind === 'collections'
          ? 'dialog.delete_collection'
          : 'dialog.delete_readlist'
  const deleteCount = activeKind ? counts[activeKind] : 0
  const deleteName = (() => {
    if (deleteCount !== 1) return undefined
    if (activeKind === 'series') return selectedSeries[0]?.name
    if (activeKind === 'books') return selectedBooks[0]?.name
    if (activeKind === 'collections') return selectedCollections[0]?.name
    if (activeKind === 'readlists') return selectedReadLists[0]?.name
    return undefined
  })()

  return (
    <div className="flex flex-col gap-6">
      <div className="flex flex-col gap-3">
        <div className="sm:hidden">
          <SearchBox />
        </div>
        {query && (
          <h1 className="text-xl font-semibold tracking-tight text-foreground sm:text-2xl">
            {t('search.search_results_for', { name: query })}
          </h1>
        )}
      </div>

      {activeKind === 'series' && (
        <MultiSelectBar
          count={seriesSelIds.length}
          onClose={() => clear(KEYS.series)}
          onSelectAll={() =>
            setIds(
              KEYS.series,
              seriesItems.every((item) => seriesSelIds.includes(item.id)) ? [] : seriesItems.map((item) => item.id),
            )
          }
          onMarkRead={() =>
            bulkSeriesRead.mutate({ seriesIds: seriesSelIds, read: true }, { onSuccess: () => clear(KEYS.series) })
          }
          onMarkUnread={() =>
            bulkSeriesRead.mutate({ seriesIds: seriesSelIds, read: false }, { onSuccess: () => clear(KEYS.series) })
          }
          onAddToCollection={
            isAdmin
              ? () => {
                  setCollectionSeriesIds(seriesSelIds)
                  setAddingToCollection(true)
                }
              : undefined
          }
          onAddToReadList={isAdmin ? () => void openSeriesAddToReadList() : undefined}
          onEdit={isAdmin ? () => setEditingSeries(selectedSeries) : undefined}
          onDelete={isAdmin ? () => setConfirmDelete(true) : undefined}
        />
      )}
      {activeKind === 'books' && (
        <MultiSelectBar
          count={bookSelIds.length}
          onClose={() => clear(KEYS.books)}
          onSelectAll={() =>
            setIds(
              KEYS.books,
              bookItems.every((item) => bookSelIds.includes(item.id)) ? [] : bookItems.map((item) => item.id),
            )
          }
          onMarkRead={() =>
            bulkBookRead.mutate({ bookIds: bookSelIds, read: true }, { onSuccess: () => clear(KEYS.books) })
          }
          onMarkUnread={() =>
            bulkBookRead.mutate({ bookIds: bookSelIds, read: false }, { onSuccess: () => clear(KEYS.books) })
          }
          onAddToCollection={
            isAdmin
              ? () => {
                  setCollectionSeriesIds(Array.from(new Set(selectedBooks.map((book) => book.seriesId))))
                  setAddingToCollection(true)
                }
              : undefined
          }
          onAddToReadList={
            isAdmin
              ? () => {
                  setReadListBookIds(bookSelIds)
                  setAddingToReadList(true)
                }
              : undefined
          }
          onEdit={isAdmin ? () => setEditingBooks(selectedBooks) : undefined}
          onBulkEdit={isAdmin ? () => setBulkEditing(true) : undefined}
          onDelete={isAdmin ? () => setConfirmDelete(true) : undefined}
        />
      )}
      {activeKind === 'collections' && (
        <MultiSelectBar
          count={collectionSelIds.length}
          onClose={() => clear(KEYS.collections)}
          onSelectAll={() =>
            setIds(
              KEYS.collections,
              collectionItems.every((item) => collectionSelIds.includes(item.id))
                ? []
                : collectionItems.map((item) => item.id),
            )
          }
          onDelete={() => setConfirmDelete(true)}
        />
      )}
      {activeKind === 'readlists' && (
        <MultiSelectBar
          count={readListSelIds.length}
          onClose={() => clear(KEYS.readlists)}
          onSelectAll={() =>
            setIds(
              KEYS.readlists,
              readListItems.every((item) => readListSelIds.includes(item.id))
                ? []
                : readListItems.map((item) => item.id),
            )
          }
          onDelete={() => setConfirmDelete(true)}
        />
      )}

      {error && (
        <Alert variant="destructive">
          <AlertCircle />
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      )}

      {loading ? (
        <div className="grid place-items-center py-20">
          <Spinner className="size-8" />
        </div>
      ) : !enabled ? (
        <EmptyState title={t('search.search')} subtitle={t('search.search_for_something_else')} />
      ) : empty ? (
        <EmptyState title={t('search.no_results')} subtitle={t('search.search_for_something_else')} />
      ) : (
        <>
          {seriesItems.length > 0 && (
            <section>
              <h2 className="mb-3 text-[1.1rem] font-semibold tracking-tight text-foreground">
                {translatePlural(t, locale, 'common.series', 1)}
              </h2>
              <HorizontalShelf onNearEnd={shelfFetchNext(series)}>
                {seriesItems.map((item) => (
                  <SeriesCard key={item.id} series={item} selectionKey={keyFor('series')} />
                ))}
              </HorizontalShelf>
            </section>
          )}
          {bookItems.length > 0 && (
            <section>
              <h2 className="mb-3 text-[1.1rem] font-semibold tracking-tight text-foreground">{t('common.books')}</h2>
              <HorizontalShelf onNearEnd={shelfFetchNext(books)}>
                {bookItems.map((item) => (
                  <BookCard key={item.id} book={item} selectionKey={keyFor('books')} />
                ))}
              </HorizontalShelf>
            </section>
          )}
          {collectionItems.length > 0 && (
            <section>
              <h2 className="mb-3 text-[1.1rem] font-semibold tracking-tight text-foreground">
                {t('common.collections')}
              </h2>
              <HorizontalShelf onNearEnd={shelfFetchNext(collections)}>
                {collectionItems.map((item) => (
                  <CollectionCard key={item.id} collection={item} selectionKey={keyFor('collections')} />
                ))}
              </HorizontalShelf>
            </section>
          )}
          {readListItems.length > 0 && (
            <section>
              <h2 className="mb-3 text-[1.1rem] font-semibold tracking-tight text-foreground">
                {t('common.readlists')}
              </h2>
              <HorizontalShelf onNearEnd={shelfFetchNext(readLists)}>
                {readListItems.map((item) => (
                  <ReadListCard key={item.id} readList={item} selectionKey={keyFor('readlists')} />
                ))}
              </HorizontalShelf>
            </section>
          )}
        </>
      )}

      {editingSeries && <EditSeriesDialog open seriesList={editingSeries} onClose={() => setEditingSeries(null)} />}
      {editingBooks && <EditBooksDialog open books={editingBooks} onClose={() => setEditingBooks(null)} />}
      {bulkEditing && <BulkEditBooksDialog open books={selectedBooks} onClose={() => setBulkEditing(false)} />}
      <CollectionAddToDialog
        open={addingToCollection}
        seriesIds={collectionSeriesIds}
        onClose={() => setAddingToCollection(false)}
      />
      <ReadListAddToDialog open={addingToReadList} bookIds={readListBookIds} onClose={() => setAddingToReadList(false)} />
      <DeleteConfirmationDialog
        open={confirmDelete}
        dialogKey={deleteDialogKey}
        count={deleteCount}
        name={deleteName}
        busy={deleting || bulkSeriesDelete.isPending || bulkBookDelete.isPending}
        onClose={() => setConfirmDelete(false)}
        onConfirm={() => void deleteSelected()}
      />
    </div>
  )
}
