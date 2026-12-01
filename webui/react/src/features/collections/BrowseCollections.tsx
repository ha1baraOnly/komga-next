import { useMemo, useState } from 'react'
import { AlertCircle, CheckSquare, Plus, Search } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { useParams } from 'react-router'

import { useMe } from '@/api/authHooks'
import { useCollectionMutations, useCollections } from '@/api/collectionHooks'
import type { CollectionDto, PageRequest } from '@/api/types'
import { CollectionAddToDialog } from '@/components/CollectionAddToDialog'
import { ConfirmationDialog } from '@/components/ConfirmationDialog'
import { EmptyState } from '@/components/EmptyState'
import { LibraryNav } from '@/components/LibraryNav'
import { CollectionCard, ItemGrid } from '@/components/MediaCard'
import { MultiSelectBar } from '@/components/MultiSelectBar'
import { PaginationBar } from '@/components/PaginationBar'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Spinner } from '@/components/ui/spinner'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'
import { useBrowseState } from '@/hooks/useBrowseState'
import { usePinnedLibraryIds } from '@/hooks/useLibraryPinning'
import { errorMessage } from '@/lib/errors'
import { EMPTY_SELECTION_IDS, useSelectionStore } from '@/stores/selectionStore'

import { CollectionEditDialog } from './CollectionEditDialog'

export function BrowseCollections() {
  const { t } = useTranslation()
  const { data: user } = useMe()
  const { libraryId = 'all' } = useParams()
  const browse = useBrowseState({
    filterKeys: [],
    defaultSort: 'name,asc',
    validSorts: ['name,asc'],
    pageSizeKey: `collections:${libraryId}`,
  })
  const { page, pageSize, search } = browse
  const [editing, setEditing] = useState<CollectionDto | null>(null)
  const [creating, setCreating] = useState(false)
  const [confirmDelete, setConfirmDelete] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)

  const SELECTION_KEY = `browse-collections:${libraryId}`
  const { ids: pinnedIds, ready: pinnedReady } = usePinnedLibraryIds()
  const scopeIds = useMemo(() => {
    if (libraryId !== 'all') return [libraryId]
    return pinnedReady ? pinnedIds : undefined
  }, [libraryId, pinnedIds, pinnedReady])

  const selecting = useSelectionStore((state) => state.selecting[SELECTION_KEY] ?? false)
  const selectedIds = useSelectionStore((state) => state.ids[SELECTION_KEY] ?? EMPTY_SELECTION_IDS)
  const setSelecting = useSelectionStore((state) => state.setSelecting)
  const setIds = useSelectionStore((state) => state.setIds)
  const clear = useSelectionStore((state) => state.clear)

  const pageRequest = useMemo<PageRequest>(() => ({ page: page - 1, size: pageSize, sort: ['name,asc'] }), [page, pageSize])
  const scopeEmpty = scopeIds !== undefined && scopeIds.length === 0
  const collections = useCollections(pageRequest, scopeIds, search || undefined, scopeIds !== undefined && !scopeEmpty)
  const mutations = useCollectionMutations()

  const isAdmin = user?.roles.includes('ADMIN') ?? false
  const items = collections.data?.content ?? []
  const allSelected = items.length > 0 && items.every((item) => selectedIds.includes(item.id))

  const deleteSelected = async () => {
    setBusy(true)
    setError(null)
    try {
      await Promise.all(selectedIds.map((id) => mutations.remove.mutateAsync(id)))
      clear(SELECTION_KEY)
      setConfirmDelete(false)
    } catch (cause) {
      setError(errorMessage(cause, t('common.error')))
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="flex flex-col gap-6">
      <LibraryNav libraryId={libraryId} />
      {selecting || selectedIds.length > 0 ? (
        <MultiSelectBar
          count={selectedIds.length}
          onClose={() => clear(SELECTION_KEY)}
          onSelectAll={() => setIds(SELECTION_KEY, allSelected ? [] : items.map((item) => item.id))}
          onDelete={() => setConfirmDelete(true)}
        />
      ) : (
        <div className="flex flex-wrap items-center gap-3">
          <div className="relative w-full sm:max-w-[280px]">
            <Search className="pointer-events-none absolute left-3 top-1/2 size-4 -translate-y-1/2 text-muted-foreground" />
            <Input
              placeholder={t('search.search')}
              value={search}
              onChange={(event) => browse.setSearch(event.target.value)}
              className="pl-9"
            />
          </div>
          <div className="flex-1" />
          {collections.data && <Badge variant="muted">{collections.data.totalElements}</Badge>}
          {isAdmin && (
            <Button size="sm" variant="outline" onClick={() => setCreating(true)}>
              <Plus className="size-4" />
              {t('dialog.add_to_collection.button_create')}
            </Button>
          )}
          {isAdmin && items.length > 0 && (
            <Tooltip>
              <TooltipTrigger asChild>
                <Button
                  variant="ghost"
                  size="icon-sm"
                  aria-label={t('menu.select')}
                  onClick={() => setSelecting(SELECTION_KEY, true)}
                >
                  <CheckSquare className="size-4" />
                </Button>
              </TooltipTrigger>
              <TooltipContent>{t('menu.select')}</TooltipContent>
            </Tooltip>
          )}
        </div>
      )}

      {error && (
        <Alert variant="destructive">
          <AlertCircle />
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      )}

      {scopeIds === undefined || collections.isLoading ? (
        <div className="grid place-items-center py-16">
          <Spinner className="size-8" />
        </div>
      ) : items.length === 0 ? (
        <EmptyState title={t('common.nothing_to_show')} />
      ) : (
        <>
          <ItemGrid>
            {items.map((collection) => (
              <CollectionCard
                key={collection.id}
                collection={collection}
                selectionKey={SELECTION_KEY}
                onEdit={isAdmin && !selecting ? () => setEditing(collection) : undefined}
              />
            ))}
          </ItemGrid>
          <PaginationBar
            page={page}
            totalPages={collections.data?.totalPages ?? 1}
            pageSize={pageSize}
            onPageChange={browse.setPage}
            onPageSizeChange={browse.setPageSize}
          />
        </>
      )}

      {editing && <CollectionEditDialog open collection={editing} onClose={() => setEditing(null)} />}
      <CollectionAddToDialog open={creating} seriesIds={[]} onClose={() => setCreating(false)} />
      <ConfirmationDialog
        open={confirmDelete}
        title={
          selectedIds.length > 1
            ? t('dialog.delete_collection.dialog_title_multiple')
            : t('dialog.delete_collection.dialog_title')
        }
        description={
          selectedIds.length > 1
            ? t('dialog.delete_collection.confirm_delete_multiple', { count: selectedIds.length })
            : t('dialog.delete_collection.confirm_delete', {
                name: items.find((item) => item.id === selectedIds[0])?.name ?? '',
              })
        }
        confirmLabel={t('dialog.delete_collection.button_confirm')}
        destructive
        busy={busy}
        onClose={() => setConfirmDelete(false)}
        onConfirm={() => void deleteSelected()}
      />
    </div>
  )
}
