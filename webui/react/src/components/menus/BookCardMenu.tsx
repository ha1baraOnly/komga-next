import { useRef, useState, type RefObject } from 'react'
import { MoreVertical } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { useBookMutations } from '@/api/bookHooks'
import type { BookDto } from '@/api/types'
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
import { getBookReadStatus } from '@/lib/bookProgress'
import { errorMessage } from '@/lib/errors'

interface BookCardMenuProps {
  book: BookDto
}

export function BookCardMenu({ book }: BookCardMenuProps) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  const [activated, setActivated] = useState(false)
  const triggerRef = useRef<HTMLButtonElement>(null)

  // Keep the trigger stable for menu focus restoration. Once opened, retain the
  // controller so closing the menu cannot discard a dialog or mutation error.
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
      {activated && <BookCardMenuContents key={book.id} book={book} triggerRef={triggerRef} />}
    </DropdownMenu>
  )
}

function BookCardMenuContents({ book, triggerRef }: BookCardMenuProps & { triggerRef: RefObject<HTMLButtonElement | null> }) {
  const { t } = useTranslation()
  const { user } = useCardSharedData()
  const mutations = useBookMutations(book.id)
  const { openAfterMenuClose, onCloseAutoFocus } = useMenuOverlayHandoff(triggerRef)

  const [addingToCollection, setAddingToCollection] = useState(false)
  const [addingToReadList, setAddingToReadList] = useState(false)
  const [confirmDelete, setConfirmDelete] = useState(false)

  const isAdmin = user?.roles.includes('ADMIN') ?? false
  const status = getBookReadStatus(book)

  const reportError = (cause: unknown) => toast.error(errorMessage(cause, t('common.error')))
  const run = async (action: () => Promise<unknown>) => {
    try {
      await action()
    } catch (cause) {
      reportError(cause)
    }
  }

  return (
    <>
      <DropdownMenuContent align="end" onCloseAutoFocus={onCloseAutoFocus}>
        {status !== 'READ' && (
          <DropdownMenuItem onSelect={() => void run(() => mutations.markRead.mutateAsync())}>
            {t('menu.mark_read')}
          </DropdownMenuItem>
        )}
        {status !== 'UNREAD' && (
          <DropdownMenuItem onSelect={() => void run(() => mutations.markUnread.mutateAsync())}>
            {t('menu.mark_unread')}
          </DropdownMenuItem>
        )}
        {isAdmin && <DropdownMenuSeparator />}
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
        {isAdmin && book.oneshot && (
          <DropdownMenuItem onSelect={() => openAfterMenuClose(() => setAddingToCollection(true))}>
            {t('menu.add_to_collection')}
          </DropdownMenuItem>
        )}
        {isAdmin && (
          <DropdownMenuItem onSelect={() => openAfterMenuClose(() => setAddingToReadList(true))}>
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
        <CollectionAddToDialog open seriesIds={[book.seriesId]} onClose={() => setAddingToCollection(false)} />
      )}
      {addingToReadList && (
        <ReadListAddToDialog open bookIds={[book.id]} onClose={() => setAddingToReadList(false)} />
      )}
      <DeleteConfirmationDialog
        open={confirmDelete}
        dialogKey="dialog.delete_book"
        count={1}
        name={book.name}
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
