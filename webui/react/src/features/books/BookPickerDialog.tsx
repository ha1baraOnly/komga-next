import { useEffect, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import type { BookDto } from '@/api/types'
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { apiUrl } from '@/lib/urls'

interface BookPickerDialogProps {
  open: boolean
  books: BookDto[]
  onSelect: (book: BookDto) => void
  onClose: () => void
}

export function BookPickerDialog({ open, books, onSelect, onClose }: BookPickerDialogProps) {
  const { t } = useTranslation()
  const [filter, setFilter] = useState('')

  useEffect(() => {
    if (open) setFilter('')
  }, [open])

  const filtered = useMemo(() => {
    const query = filter.trim().toLowerCase()
    if (!query) return books
    return books.filter(
      (book) =>
        book.metadata.number.toLowerCase().includes(query) ||
        book.metadata.title.toLowerCase().includes(query) ||
        (book.metadata.releaseDate ?? '').includes(query),
    )
  }, [books, filter])

  return (
    <Dialog open={open} onOpenChange={(next) => !next && onClose()}>
      <DialogContent className="max-w-lg">
        <DialogHeader>
          <DialogTitle>{t('dialog.book_picker.title')}</DialogTitle>
        </DialogHeader>
        <Input
          // eslint-disable-next-line jsx-a11y/no-autofocus -- The opened book picker starts with searching for a book.
          autoFocus
          aria-label={t('dialog.book_picker.filter')}
          placeholder={t('dialog.book_picker.filter')}
          value={filter}
          onChange={(event) => setFilter(event.target.value)}
        />
        <div className="max-h-[55vh] space-y-0.5 overflow-y-auto">
          {filtered.map((book) => (
            <button
              key={book.id}
              type="button"
              onClick={() => onSelect(book)}
              className="flex w-full cursor-pointer items-center gap-3 rounded-xl px-2.5 py-2 text-left transition-colors hover:bg-accent/60 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
            >
              <img
                src={apiUrl(`/api/v1/books/${book.id}/thumbnail`)}
                alt=""
                className="h-12 w-8 shrink-0 rounded object-cover"
              />
              <div className="min-w-0 flex-1">
                <div className="truncate text-sm font-medium text-foreground">
                  {book.metadata.number} - {book.metadata.title}
                </div>
                {book.metadata.releaseDate && (
                  <div className="text-xs text-muted-foreground">{book.metadata.releaseDate.slice(0, 10)}</div>
                )}
              </div>
            </button>
          ))}
        </div>
      </DialogContent>
    </Dialog>
  )
}
