import { useRef, useState } from 'react'
import { MoreVertical } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { useMe } from '@/api/authHooks'
import { useLibraryMutations } from '@/api/libraryHooks'
import type { LibraryDto } from '@/api/types'
import { ConfirmationDialog } from '@/components/ConfirmationDialog'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { useMenuOverlayHandoff } from '@/components/ui/overlayFocus'
import { LazyLibraryEditDialog } from '@/features/admin/LazyLibraryEditDialog'
import { errorMessage } from '@/lib/errors'
import { escapeHtml } from '@/lib/html'

interface LibraryActionsMenuProps {
  library: LibraryDto
}

type PendingConfirm = 'analyze' | 'refreshMetadata' | 'emptyTrash' | 'delete' | null

export function LibraryActionsMenu({ library }: LibraryActionsMenuProps) {
  const { t } = useTranslation()
  const { data: user } = useMe()
  const mutations = useLibraryMutations()
  const triggerRef = useRef<HTMLButtonElement>(null)
  const { openAfterMenuClose, onCloseAutoFocus } = useMenuOverlayHandoff(triggerRef)

  const [editing, setEditing] = useState(false)
  const [pendingConfirm, setPendingConfirm] = useState<PendingConfirm>(null)

  const isAdmin = user?.roles.includes('ADMIN') ?? false
  if (!isAdmin) return null

  const reportError = (cause: unknown) => toast.error(errorMessage(cause, t('common.error')))
  const run = async (action: () => Promise<unknown>) => {
    try {
      await action()
    } catch (cause) {
      reportError(cause)
    }
  }

  const confirmDialogProps: Record<
    Exclude<PendingConfirm, null>,
    { title: string; body: string; confirmLabel: string; destructive?: boolean; action: () => Promise<unknown> }
  > = {
    analyze: {
      title: t('dialog.analyze_library.title'),
      body: t('dialog.analyze_library.body'),
      confirmLabel: t('dialog.analyze_library.button_confirm'),
      action: () => mutations.analyze.mutateAsync(library.id),
    },
    refreshMetadata: {
      title: t('dialog.refresh_library_metadata.title'),
      body: t('dialog.refresh_library_metadata.body'),
      confirmLabel: t('dialog.refresh_library_metadata.button_confirm'),
      action: () => mutations.refreshMetadata.mutateAsync(library.id),
    },
    emptyTrash: {
      title: t('dialog.empty_trash.title'),
      body: t('dialog.empty_trash.body'),
      confirmLabel: t('dialog.empty_trash.button_confirm'),
      action: () => mutations.emptyTrash.mutateAsync(library.id),
    },
    delete: {
      title: t('dialog.delete_library.title'),
      body: t('dialog.delete_library.warning_html', { name: escapeHtml(library.name) }),
      confirmLabel: t('dialog.delete_library.button_confirm'),
      destructive: true,
      action: () => mutations.remove.mutateAsync(library.id),
    },
  }

  const active = pendingConfirm ? confirmDialogProps[pendingConfirm] : null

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
          <DropdownMenuItem onSelect={() => void run(() => mutations.scan.mutateAsync({ libraryId: library.id }))}>
            {t('menu.scan_library_files')}
          </DropdownMenuItem>
          <DropdownMenuItem
            onSelect={() => void run(() => mutations.scan.mutateAsync({ libraryId: library.id, deep: true }))}
          >
            {t('menu.scan_library_files_deep')}
          </DropdownMenuItem>
          <DropdownMenuSeparator />
          <DropdownMenuItem onSelect={() => openAfterMenuClose(() => setPendingConfirm('analyze'))}>
            {t('menu.analyze')}
          </DropdownMenuItem>
          <DropdownMenuItem onSelect={() => openAfterMenuClose(() => setPendingConfirm('refreshMetadata'))}>
            {t('menu.refresh_metadata')}
          </DropdownMenuItem>
          <DropdownMenuItem onSelect={() => openAfterMenuClose(() => setPendingConfirm('emptyTrash'))}>
            {t('menu.empty_trash')}
          </DropdownMenuItem>
          <DropdownMenuSeparator />
          <DropdownMenuItem onSelect={() => openAfterMenuClose(() => setEditing(true))}>
            {t('menu.edit')}
          </DropdownMenuItem>
          <DropdownMenuItem variant="destructive" onSelect={() => openAfterMenuClose(() => setPendingConfirm('delete'))}>
            {t('menu.delete')}
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>

      {editing && <LazyLibraryEditDialog open library={library} onClose={() => setEditing(false)} />}
      {active && (
        <ConfirmationDialog
          open
          title={active.title}
          description={
            pendingConfirm === 'delete' ? <span dangerouslySetInnerHTML={{ __html: active.body }} /> : active.body
          }
          confirmLabel={active.confirmLabel}
          destructive={active.destructive}
          onClose={() => setPendingConfirm(null)}
          onConfirm={() => {
            const action = active.action
            setPendingConfirm(null)
            void (async () => {
              try {
                await action()
              } catch (cause) {
                reportError(cause)
              }
            })()
          }}
        />
      )}
    </>
  )
}
