import { useTranslation } from 'react-i18next'

import type { BookDto, PageDto, TransientBookDto } from '@/api/types'
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { cn } from '@/lib/utils'

interface TransientBookDetailsDialogProps {
  open: boolean
  leftBook: TransientBookDto
  rightBook?: BookDto
  rightPages?: PageDto[]
  onClose: () => void
}

function DetailRow({ label, left, right }: { label: string; left: string; right?: string }) {
  return (
    <TableRow>
      <TableHead scope="row" className="w-[30%] font-semibold">
        {label}
      </TableHead>
      <TableCell className={cn(right && right !== left && 'text-warning')}>{left}</TableCell>
      {right !== undefined && <TableCell>{right}</TableCell>}
    </TableRow>
  )
}

export function TransientBookDetailsDialog({ open, leftBook, rightBook, rightPages, onClose }: TransientBookDetailsDialogProps) {
  const { t } = useTranslation()
  return (
    <Dialog open={open} onOpenChange={(next) => !next && onClose()}>
      <DialogContent className="sm:max-w-3xl">
        <DialogHeader>
          <DialogTitle>
            {rightBook ? t('dialog.transient_book_details.title_comparison') : t('dialog.transient_book_details.title')}
          </DialogTitle>
        </DialogHeader>
        <div className="max-h-[70vh] overflow-y-auto border-t pt-3">
          <Table>
            {rightBook && (
              <TableHeader>
                <TableRow>
                  <TableHead />
                  <TableHead>{t('dialog.transient_book_details.label_candidate')}</TableHead>
                  <TableHead>{t('dialog.transient_book_details.label_existing')}</TableHead>
                </TableRow>
              </TableHeader>
            )}
            <TableBody>
              <DetailRow label={t('dialog.transient_book_details.label_name')} left={leftBook.name} right={rightBook?.metadata.title} />
              <DetailRow label={t('dialog.transient_book_details.label_size')} left={leftBook.size} right={rightBook?.size} />
              <DetailRow label={t('dialog.transient_book_details.label_format')} left={leftBook.mediaType} right={rightBook?.media.mediaType} />
              <DetailRow
                label={t('dialog.transient_book_details.label_pages')}
                left={String(leftBook.pages.length)}
                right={rightBook ? String(rightBook.media.pagesCount) : undefined}
              />
            </TableBody>
          </Table>
          <p className="mt-4 mb-1 text-sm font-medium">{t('dialog.transient_book_details.pages_table.filename')}</p>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>{t('dialog.transient_book_details.pages_table.index')}</TableHead>
                <TableHead>{t('dialog.transient_book_details.pages_table.filename')}</TableHead>
                {rightBook && <TableHead>{t('dialog.transient_book_details.pages_table.filename')}</TableHead>}
              </TableRow>
            </TableHeader>
            <TableBody>
              {leftBook.pages.map((page, index) => {
                const other = rightPages?.[index]
                return (
                  <TableRow key={page.number}>
                    <TableCell>{index + 1}</TableCell>
                    <TableCell>{page.fileName}</TableCell>
                    {rightBook && <TableCell>{other?.fileName ?? '—'}</TableCell>}
                  </TableRow>
                )
              })}
            </TableBody>
          </Table>
        </div>
      </DialogContent>
    </Dialog>
  )
}
