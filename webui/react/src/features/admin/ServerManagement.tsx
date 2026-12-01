import { useState } from 'react'
import { MoreVertical, Pencil, Plus, RefreshCw, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { useClearTaskQueue, useTaskQueue } from '@/api/adminHooks'
import { emptyLibraryTrash, scanLibrary } from '@/api/libraries'
import { useLibraries, useLibraryMutations } from '@/api/libraryHooks'
import type { LibraryDto } from '@/api/types'
import { ConfirmationDialog } from '@/components/ConfirmationDialog'
import { EmptyState } from '@/components/EmptyState'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { Spinner } from '@/components/ui/spinner'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'
import { errorMessage } from '@/lib/errors'
import { escapeHtml } from '@/lib/html'
import { translatePlural } from '@/lib/plural'
import { useUiStore } from '@/stores/uiStore'

import { LibraryEditDialog } from './LibraryEditDialog'

export function ServerManagement() {
  const { t } = useTranslation()
  const locale = useUiStore((state) => state.locale)
  const tasks = useTaskQueue()
  const clearTasks = useClearTaskQueue()
  const libraries = useLibraries()
  const mutations = useLibraryMutations()

  const [editingLibrary, setEditingLibrary] = useState<LibraryDto | undefined>()
  const [addOpen, setAddOpen] = useState(false)
  const [deleteTarget, setDeleteTarget] = useState<LibraryDto | undefined>()
  const [confirmCleanAll, setConfirmCleanAll] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)

  const runBulk = async (action: (library: LibraryDto) => Promise<unknown>, message: string) => {
    setBusy(true)
    setError(null)
    try {
      await Promise.all((libraries.data ?? []).map(action))
      toast(message)
    } catch (cause) {
      setError(errorMessage(cause, t('common.error')))
    } finally {
      setBusy(false)
    }
  }

  const taskCount = tasks.data?.count ?? 0

  return (
    <div className="flex flex-col gap-6">
      {error && (
        <Alert variant="destructive">
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      )}

      <div className="rounded-lg border bg-card p-4">
        <div className="flex flex-col gap-4">
          <div className="flex items-center gap-2">
            <h3 className="flex-1 text-base font-semibold">{t('admin.task_queue')}</h3>
            <Tooltip>
              <TooltipTrigger asChild>
                <Button variant="ghost" size="icon-sm" aria-label={t('common.retry')} onClick={() => void tasks.refetch()}>
                  <RefreshCw className="size-4" />
                </Button>
              </TooltipTrigger>
              <TooltipContent>{t('common.retry')}</TooltipContent>
            </Tooltip>
          </div>
          {tasks.isLoading ? (
            <Spinner className="size-6" />
          ) : (
            <>
              <p className="text-sm text-muted-foreground">
                {translatePlural(t, locale, 'common.pending_tasks', taskCount, { count: taskCount })}
              </p>
              <div className="flex flex-wrap gap-2">
                {Object.entries(tasks.data?.countByType ?? {}).map(([type, count]) => (
                  <Badge key={type} variant="outline">{`${type}: ${count}`}</Badge>
                ))}
              </div>
              <div>
                <Button
                  variant="outline"
                  className="border-warning text-warning hover:bg-warning/10"
                  disabled={clearTasks.isPending || taskCount === 0}
                  onClick={() =>
                    clearTasks.mutate(undefined, {
                      onSuccess: (count) =>
                        toast(
                          translatePlural(t, locale, 'server.server_management.notification_tasks_cancelled', count, {
                            count,
                          }),
                        ),
                      onError: (cause) => setError(errorMessage(cause, t('common.error'))),
                    })
                  }
                >
                  {t('server.server_management.button_cancel_all_tasks')}
                </Button>
              </div>
            </>
          )}
        </div>
      </div>

      <div className="flex flex-wrap items-center gap-2">
        <h3 className="min-w-[200px] flex-1 text-base font-semibold">{t('admin.library_management')}</h3>
        <Button onClick={() => setAddOpen(true)}>
          <Plus className="size-4" />
          {t('welcome.add_library')}
        </Button>
      </div>

      <div className="flex flex-wrap gap-2">
        <Button
          size="sm"
          variant="outline"
          disabled={busy}
          onClick={() => void runBulk((library) => scanLibrary(library.id), t('admin.scan_started'))}
        >
          {t('server.server_management.button_scan_libraries')}
        </Button>
        <Button
          size="sm"
          variant="outline"
          disabled={busy}
          onClick={() => void runBulk((library) => scanLibrary(library.id, true), t('admin.scan_started'))}
        >
          {t('server.server_management.button_scan_libraries_deep')}
        </Button>
        <Button
          size="sm"
          variant="outline"
          disabled={busy}
          onClick={() => void runBulk((library) => mutations.analyze.mutateAsync(library.id), t('admin.action_started'))}
        >
          {t('menu.analyze')}
        </Button>
        <Button
          size="sm"
          variant="outline"
          disabled={busy}
          onClick={() => void runBulk((library) => emptyLibraryTrash(library.id), t('admin.action_started'))}
        >
          {t('server.server_management.button_empty_trash')}
        </Button>
        <Button
          size="sm"
          variant="outline"
          className="border-warning text-warning hover:bg-warning/10"
          disabled={busy}
          onClick={() => setConfirmCleanAll(true)}
        >
          {t('admin.clean_single_page_books')}
        </Button>
      </div>

      {libraries.isLoading ? (
        <div className="grid place-items-center py-16">
          <Spinner className="size-8" />
        </div>
      ) : (libraries.data ?? []).length === 0 ? (
        <EmptyState title={t('dashboard.empty')} subtitle={t('dashboard.empty_hint')} />
      ) : (
        <div className="overflow-hidden rounded-lg border bg-card">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>{t('common.library')}</TableHead>
                <TableHead>{t('dialog.edit_library.field_root_folder')}</TableHead>
                <TableHead>{t('common.unavailable')}</TableHead>
                <TableHead className="text-right" />
              </TableRow>
            </TableHeader>
            <TableBody>
              {(libraries.data ?? []).map((library) => (
                <LibraryRow
                  key={library.id}
                  library={library}
                  onEdit={() => setEditingLibrary(library)}
                  onDelete={() => setDeleteTarget(library)}
                  onError={setError}
                  onNotice={(message) => toast(message)}
                />
              ))}
            </TableBody>
          </Table>
        </div>
      )}

      <LibraryEditDialog open={addOpen} onClose={() => setAddOpen(false)} />
      <LibraryEditDialog open={Boolean(editingLibrary)} library={editingLibrary} onClose={() => setEditingLibrary(undefined)} />
      <ConfirmationDialog
        open={Boolean(deleteTarget)}
        title={t('dialog.delete_library.title')}
        description={
          <span
            dangerouslySetInnerHTML={{
              __html: t('dialog.delete_library.warning_html', { name: escapeHtml(deleteTarget?.name ?? '') }),
            }}
          />
        }
        confirmLabel={t('dialog.delete_library.button_confirm')}
        destructive
        busy={mutations.remove.isPending}
        onConfirm={() => {
          if (!deleteTarget) return
          mutations.remove.mutate(deleteTarget.id, {
            onSuccess: () => setDeleteTarget(undefined),
            onError: (cause) => setError(errorMessage(cause, t('common.error'))),
          })
        }}
        onClose={() => setDeleteTarget(undefined)}
      />
      <ConfirmationDialog
        open={confirmCleanAll}
        title={t('admin.clean_single_page_books')}
        description={t('admin.clean_single_page_books_confirm')}
        confirmLabel={t('admin.clean_single_page_books')}
        destructive
        busy={mutations.cleanAllSinglePage.isPending}
        onConfirm={() =>
          mutations.cleanAllSinglePage.mutate(undefined, {
            onSuccess: () => {
              setConfirmCleanAll(false)
              toast(t('admin.action_started'))
            },
            onError: (cause) => setError(errorMessage(cause, t('common.error'))),
          })
        }
        onClose={() => setConfirmCleanAll(false)}
      />
    </div>
  )
}

interface LibraryRowProps {
  library: LibraryDto
  onEdit: () => void
  onDelete: () => void
  onError: (message: string) => void
  onNotice: (message: string) => void
}

function LibraryRow({ library, onEdit, onDelete, onError, onNotice }: LibraryRowProps) {
  const { t } = useTranslation()
  const mutations = useLibraryMutations()
  const fail = (cause: unknown) => onError(errorMessage(cause, t('common.error')))

  return (
    <TableRow>
      <TableCell>{library.name}</TableCell>
      <TableCell className="max-w-[420px] truncate" title={library.root}>
        {library.root}
      </TableCell>
      <TableCell>
        {library.unavailable ? <Badge variant="destructive">{t('common.unavailable')}</Badge> : null}
      </TableCell>
      <TableCell className="text-right">
        <div className="inline-flex items-center gap-0.5">
          <Tooltip>
            <TooltipTrigger asChild>
              <Button variant="ghost" size="icon-sm" aria-label={t('menu.edit')} onClick={onEdit}>
                <Pencil className="size-4" />
              </Button>
            </TooltipTrigger>
            <TooltipContent>{t('menu.edit')}</TooltipContent>
          </Tooltip>
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button variant="ghost" size="icon-sm" aria-label={t('common.actions')}>
                <MoreVertical className="size-4" />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end">
              <DropdownMenuItem
                onSelect={() =>
                  mutations.scan.mutate(
                    { libraryId: library.id },
                    { onSuccess: () => onNotice(t('admin.scan_started')), onError: fail },
                  )
                }
              >
                {t('menu.scan_library_files')}
              </DropdownMenuItem>
              <DropdownMenuItem
                onSelect={() =>
                  mutations.scan.mutate(
                    { libraryId: library.id, deep: true },
                    { onSuccess: () => onNotice(t('admin.scan_started')), onError: fail },
                  )
                }
              >
                {t('menu.scan_library_files_deep')}
              </DropdownMenuItem>
              <DropdownMenuItem
                onSelect={() =>
                  mutations.analyze.mutate(library.id, {
                    onSuccess: () => onNotice(t('admin.action_started')),
                    onError: fail,
                  })
                }
              >
                {t('menu.analyze')}
              </DropdownMenuItem>
              <DropdownMenuItem
                onSelect={() =>
                  mutations.refreshMetadata.mutate(library.id, {
                    onSuccess: () => onNotice(t('admin.action_started')),
                    onError: fail,
                  })
                }
              >
                {t('menu.refresh_metadata')}
              </DropdownMenuItem>
              <DropdownMenuItem
                onSelect={() =>
                  mutations.emptyTrash.mutate(library.id, {
                    onSuccess: () => onNotice(t('admin.action_started')),
                    onError: fail,
                  })
                }
              >
                {t('menu.empty_trash')}
              </DropdownMenuItem>
              <DropdownMenuItem
                onSelect={() =>
                  mutations.cleanSinglePage.mutate(library.id, {
                    onSuccess: () => onNotice(t('admin.action_started')),
                    onError: fail,
                  })
                }
              >
                {t('admin.clean_single_page_books')}
              </DropdownMenuItem>
              <DropdownMenuSeparator />
              <DropdownMenuItem variant="destructive" onSelect={onDelete}>
                <Trash2 className="size-4" />
                {t('menu.delete')}
              </DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        </div>
      </TableCell>
    </TableRow>
  )
}
