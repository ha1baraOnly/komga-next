import { useEffect, useState } from 'react'
import { ArrowUp, FileText, Folder } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { useDirectoryListing } from '@/api/transientBookHooks'
import type { DirectoryPathDto } from '@/api/types'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { errorMessage } from '@/lib/errors'
import { cn } from '@/lib/utils'

interface FileBrowserDialogProps {
  open: boolean
  path?: string
  showFiles?: boolean
  dialogTitle?: string
  confirmText?: string
  onSelect: (path: string) => void
  onClose: () => void
}

export function FileBrowserDialog({
  open,
  path,
  showFiles = false,
  dialogTitle,
  confirmText,
  onSelect,
  onClose,
}: FileBrowserDialogProps) {
  const { t } = useTranslation()
  const [currentPath, setCurrentPath] = useState(path ?? '')
  const [selectedPath, setSelectedPath] = useState(path ?? '')
  const listing = useDirectoryListing(currentPath, showFiles, open)

  useEffect(() => {
    if (!open) return
    setCurrentPath(path ?? '')
    setSelectedPath(path ?? '')
  }, [open, path])

  const enter = (item: DirectoryPathDto) => {
    setSelectedPath(item.path)
    if (item.type === 'directory') setCurrentPath(item.path)
  }

  return (
    <Dialog open={open} onOpenChange={(next) => !next && onClose()}>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>{dialogTitle ?? t('dialog.file_browser.dialog_title_default')}</DialogTitle>
        </DialogHeader>
        <div className="flex flex-col gap-3 border-y py-3">
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="file-browser-path">{t('book_import.field_import_path')}</Label>
            <Input
              id="file-browser-path"
              value={currentPath}
              onChange={(event) => setCurrentPath(event.target.value)}
              onKeyDown={(event) => {
                if (event.key === 'Enter') setSelectedPath(currentPath)
              }}
            />
          </div>
          {listing.isError && (
            <Alert variant="destructive">
              <AlertDescription>{errorMessage(listing.error, t('common.error'))}</AlertDescription>
            </Alert>
          )}
          <div className="flex max-h-[55vh] flex-col gap-0.5 overflow-y-auto">
            {listing.data?.parent !== undefined && (
              <button
                type="button"
                className="flex items-center gap-3 rounded-md px-2.5 py-1.5 text-left text-sm hover:bg-accent"
                onClick={() => setCurrentPath(listing.data?.parent ?? '')}
              >
                <ArrowUp className="size-4 shrink-0 text-muted-foreground" />
                <span>..</span>
              </button>
            )}
            {(listing.data?.directories ?? []).map((item) => (
              <button
                key={item.path}
                type="button"
                className={cn(
                  'flex items-center gap-3 rounded-md px-2.5 py-1.5 text-left text-sm hover:bg-accent',
                  selectedPath === item.path && 'bg-accent font-medium text-accent-foreground',
                )}
                onClick={() => enter(item)}
              >
                <Folder className="size-4 shrink-0 text-muted-foreground" />
                <span className="truncate">{item.name}</span>
              </button>
            ))}
            {showFiles &&
              (listing.data?.files ?? []).map((item) => (
                <button
                  key={item.path}
                  type="button"
                  className={cn(
                    'flex items-center gap-3 rounded-md px-2.5 py-1.5 text-left text-sm hover:bg-accent',
                    selectedPath === item.path && 'bg-accent font-medium text-accent-foreground',
                  )}
                  onClick={() => setSelectedPath(item.path)}
                >
                  <FileText className="size-4 shrink-0 text-muted-foreground" />
                  <span className="truncate">{item.name}</span>
                </button>
              ))}
          </div>
          {!listing.isLoading && !listing.isError && (listing.data?.directories.length ?? 0) === 0 && (
            <p className="text-sm text-muted-foreground">{t('common.nothing_to_show')}</p>
          )}
        </div>
        <DialogFooter>
          <Button variant="ghost" onClick={onClose}>
            {t('common.cancel')}
          </Button>
          <Button
            disabled={!selectedPath}
            onClick={() => {
              onSelect(selectedPath)
              onClose()
            }}
          >
            {confirmText ?? t('dialog.file_browser.button_confirm_default')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
