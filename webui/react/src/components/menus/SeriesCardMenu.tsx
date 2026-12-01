import { useRef, useState, type RefObject } from 'react'
import { MoreVertical } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { getBooksList } from '@/api/books'
import { useSeriesMutations } from '@/api/seriesHooks'
import type { SeriesDto } from '@/api/types'
import { CollectionAddToDialog } from '@/components/CollectionAddToDialog'
import { DeleteConfirmationDialog } from '@/components/DeleteConfirmationDialog'
import { ReadListAddToDialog } from '@/components/ReadListAddToDialog'
import { useCardSharedData } from '@/components/cardSharedData'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { useMenuOverlayHandoff } from '@/components/ui/overlayFocus'
import { errorMessage } from '@/lib/errors'

interface SeriesCardMenuProps {
  series: SeriesDto
}

export function SeriesCardMenu({ series }: SeriesCardMenuProps) {
  const { t } = useTranslation()
  const { user } = useCardSharedData()
  const isAdmin = user?.roles.includes('ADMIN') ?? false
  const [open, setOpen] = useState(false)
  const [activated, setActivated] = useState(false)
  const triggerRef = useRef<HTMLButtonElement>(null)
  if (!isAdmin && series.booksCount === 0) return null

  return (
    <DropdownMenu
      open={open}
      onOpenChange={(next) => {
        if (next) setActivated(true)
        setOpen(next)
      }}
    >
      <DropdownMenuTrigger asChild>
        <button
          ref={triggerRef}
          type="button"
          aria-label={t('common.actions')}
          onClick={(event) => event.stopPropagation()}
          className="inline-flex size-7 cursor-pointer items-center justify-center rounded-full bg-(--komga-cover-scrim) text-white backdrop-blur-xs transition-colors hover:bg-(--komga-cover-scrim-hover) focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
        >
          <MoreVertical className="size-4" />
        </button>
      </DropdownMenuTrigger>
      {activated && <SeriesCardMenuContents key={series.id} series={series} isAdmin={isAdmin} triggerRef={triggerRef} />}
    </DropdownMenu>
  )
}

function SeriesCardMenuContents({ series, isAdmin, triggerRef }: SeriesCardMenuProps & {
  isAdmin: boolean
  triggerRef: RefObject<HTMLButtonElement | null>
}) {
  const { t } = useTranslation()
  const mutations = useSeriesMutations(series.id)
  const { openAfterMenuClose, onCloseAutoFocus } = useMenuOverlayHandoff(triggerRef)

  const [addingToCollection, setAddingToCollection] = useState(false)
  const [addingToReadList, setAddingToReadList] = useState(false)
  const [readListBookIds, setReadListBookIds] = useState<string[]>([])
  const [confirmDelete, setConfirmDelete] = useState(false)

  const isRead = series.booksCount > 0 && series.booksReadCount === series.booksCount
  const isUnread = series.booksCount > 0 && series.booksUnreadCount === series.booksCount

  const reportError = (cause: unknown) => toast.error(errorMessage(cause, t('common.error')))
  const run = async (action: () => Promise<unknown>) => {
    try {
      await action()
    } catch (cause) {
      reportError(cause)
    }
  }

  const openAddToReadList = async () => {
    try {
      const books = await getBooksList(
        { condition: { seriesId: { operator: 'is', value: series.id } } },
        { unpaged: true, sort: ['metadata.numberSort'] },
      )
      setReadListBookIds(books.content.map((book) => book.id))
      triggerRef.current?.focus()
      setAddingToReadList(true)
    } catch (cause) {
      reportError(cause)
    }
  }

  return (
    <>
      <DropdownMenuContent align="end" onCloseAutoFocus={onCloseAutoFocus}>
        {!isRead && series.booksCount > 0 && (
          <DropdownMenuItem onSelect={() => void run(() => mutations.markRead.mutateAsync())}>
            {t('menu.mark_read')}
          </DropdownMenuItem>
        )}
        {!isUnread && series.booksCount > 0 && (
          <DropdownMenuItem onSelect={() => void run(() => mutations.markUnread.mutateAsync())}>
            {t('menu.mark_unread')}
          </DropdownMenuItem>
        )}
        {isAdmin && <DropdownMenuSeparator />}
        {isAdmin && !series.oneshot && (
          <DropdownMenuItem onSelect={() => void run(() => mutations.scan.mutateAsync())}>
            {t('menu.scan_series_files')}
          </DropdownMenuItem>
        )}
        {isAdmin && (
          <DropdownMenuItem onSelect={() => void run(() => mutations.analyze.mutateAsync())}>
            {t('menu.analyze')}
          </DropdownMenuItem>
        )}
        {isAdmin && (
          <DropdownMenuItem onSelect={() => void run(() => mutations.refreshMetadata.mutateAsync())}>
            {t('menu.refresh_metadata')}
          </DropdownMenuItem>
        )}
        {isAdmin && <DropdownMenuSeparator />}
        {isAdmin && (
          <DropdownMenuItem onSelect={() => openAfterMenuClose(() => setAddingToCollection(true))}>
            {t('menu.add_to_collection')}
          </DropdownMenuItem>
        )}
        {isAdmin && (
          <DropdownMenuItem onSelect={() => openAfterMenuClose(() => void openAddToReadList())}>
            {t('menu.add_to_readlist')}
          </DropdownMenuItem>
        )}
        {isAdmin && <DropdownMenuSeparator />}
        {isAdmin && (
          <DropdownMenuItem variant="destructive" onSelect={() => openAfterMenuClose(() => setConfirmDelete(true))}>
            {t('menu.delete')}
          </DropdownMenuItem>
        )}
      </DropdownMenuContent>

      {addingToCollection && (
        <CollectionAddToDialog open seriesIds={[series.id]} onClose={() => setAddingToCollection(false)} />
      )}
      {addingToReadList && (
        <ReadListAddToDialog open bookIds={readListBookIds} onClose={() => setAddingToReadList(false)} />
      )}
      <DeleteConfirmationDialog
        open={confirmDelete}
        dialogKey="dialog.delete_series"
        count={1}
        name={series.name}
        busy={mutations.remove.isPending}
        onClose={() => setConfirmDelete(false)}
        onConfirm={() =>
          mutations.remove.mutate(undefined, {
            onSuccess: () => setConfirmDelete(false),
            onError: (cause) => {
              setConfirmDelete(false)
              reportError(cause)
            },
          })
        }
      />
    </>
  )
}
