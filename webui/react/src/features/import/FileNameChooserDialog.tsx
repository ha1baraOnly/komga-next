import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'

import type { BookDto } from '@/api/types'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'

interface FileNameChooserDialogProps {
  open: boolean
  name: string
  existing?: string
  books: BookDto[]
  onSelect: (name: string) => void
  onClose: () => void
}

export function FileNameChooserDialog({ open, name, existing, books, onSelect, onClose }: FileNameChooserDialogProps) {
  const { t } = useTranslation()
  const [value, setValue] = useState(name || existing || '')

  useEffect(() => {
    if (open) setValue(name || existing || '')
  }, [existing, name, open])

  const choose = () => {
    if (!value.trim()) return
    onSelect(value.trim())
    onClose()
  }

  return (
    <Dialog open={open} onOpenChange={(next) => !next && onClose()}>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>{t('dialog.filename_chooser.title')}</DialogTitle>
        </DialogHeader>
        <div className="flex max-h-[65vh] flex-col gap-3 overflow-y-auto border-y py-3">
          <div>
            <p className="text-sm font-medium">{t('dialog.filename_chooser.label_source_filename')}</p>
            {existing ? (
              <button
                type="button"
                className="text-left text-sm text-muted-foreground hover:text-foreground hover:underline"
                onClick={() => setValue(existing)}
              >
                {existing}
              </button>
            ) : (
              <p className="text-sm text-muted-foreground">—</p>
            )}
          </div>
          <div className="flex items-end gap-2">
            <div className="flex flex-1 flex-col gap-1.5">
              <Label htmlFor="destination-filename">{t('dialog.filename_chooser.field_destination_filename')}</Label>
              <Input
                id="destination-filename"
                // eslint-disable-next-line jsx-a11y/no-autofocus -- The opened dialog has one file name field to edit.
                autoFocus
                value={value}
                onChange={(event) => setValue(event.target.value)}
                onKeyDown={(event) => {
                  if (event.key === 'Enter') choose()
                }}
              />
            </div>
            <Button onClick={choose} disabled={!value.trim()}>
              {t('dialog.filename_chooser.button_choose')}
            </Button>
          </div>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>{t('dialog.filename_chooser.table.order')}</TableHead>
                <TableHead>{t('dialog.filename_chooser.table.existing_file')}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {books.map((book) => (
                <TableRow key={book.id} className="cursor-pointer" onClick={() => setValue(book.name)}>
                  <TableCell>{book.metadata.numberSort}</TableCell>
                  <TableCell>{book.name}</TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </div>
        <DialogFooter>
          <Button variant="ghost" onClick={onClose}>
            {t('common.cancel')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
