import { useRef, useState } from 'react'
import { MoreVertical } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { useMe } from '@/api/authHooks'
import { emptyLibraryTrash, scanLibrary } from '@/api/libraries'
import type { LibraryDto } from '@/api/types'
import { ConfirmationDialog } from '@/components/ConfirmationDialog'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { useMenuOverlayHandoff } from '@/components/ui/overlayFocus'
import { errorMessage } from '@/lib/errors'

interface LibrariesActionsMenuProps {
  libraries: LibraryDto[]
  /** Opens the reorder panel. Pinning is a per-user preference, so the entry is not admin-gated. */
  onReorder?: () => void
}

export function LibrariesActionsMenu({ libraries, onReorder }: LibrariesActionsMenuProps) {
  const { t } = useTranslation()
  const { data: user } = useMe()
  const triggerRef = useRef<HTMLButtonElement>(null)
  const { openAfterMenuClose, onCloseAutoFocus } = useMenuOverlayHandoff(triggerRef)

  const [confirmEmptyTrash, setConfirmEmptyTrash] = useState(false)

  const isAdmin = user?.roles.includes('ADMIN') ?? false
  if (!isAdmin && !onReorder) return null

  const runForAll = async (action: (library: LibraryDto) => Promise<unknown>) => {
    try {
      await Promise.all(libraries.map(action))
    } catch (cause) {
      toast.error(errorMessage(cause, t('common.error')))
    }
  }

  return (
    <>
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <Button
            ref={triggerRef}
            variant="ghost"
            size="icon-xs"
            aria-label={t('common.actions')}
            onClick={(event) => event.stopPropagation()}
          >
            <MoreVertical className="size-4" />
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end" onCloseAutoFocus={onCloseAutoFocus}>
          {onReorder && <DropdownMenuItem onSelect={onReorder}>{t('common.reorder')}</DropdownMenuItem>}
          {isAdmin && (
            <DropdownMenuItem onSelect={() => void runForAll((library) => scanLibrary(library.id))}>
              {t('server.server_management.button_scan_libraries')}
            </DropdownMenuItem>
          )}
          {isAdmin && (
            <DropdownMenuItem onSelect={() => void runForAll((library) => scanLibrary(library.id, true))}>
              {t('server.server_management.button_scan_libraries_deep')}
            </DropdownMenuItem>
          )}
          {isAdmin && (
            <DropdownMenuItem onSelect={() => openAfterMenuClose(() => setConfirmEmptyTrash(true))}>
              {t('server.server_management.button_empty_trash')}
            </DropdownMenuItem>
          )}
        </DropdownMenuContent>
      </DropdownMenu>

      <ConfirmationDialog
        open={confirmEmptyTrash}
        title={t('dialog.empty_trash.title')}
        description={t('dialog.empty_trash.body')}
        confirmLabel={t('dialog.empty_trash.button_confirm')}
        onClose={() => setConfirmEmptyTrash(false)}
        onConfirm={() => {
          setConfirmEmptyTrash(false)
          void runForAll((library) => emptyLibraryTrash(library.id))
        }}
      />
    </>
  )
}
