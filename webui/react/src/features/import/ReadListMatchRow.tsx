import { useState } from 'react'
import { AlertCircle } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { useBooksList } from '@/api/bookHooks'
import type {
  ReadListRequestBookDto,
  ReadListRequestBookMatchBookDto,
  ReadListRequestBookMatchSeriesDto,
} from '@/api/types'
import { Button } from '@/components/ui/button'
import { TableCell, TableRow } from '@/components/ui/table'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'
import { BookPickerDialog } from '@/features/books/BookPickerDialog'
import { SeriesPickerDialog } from '@/features/series/SeriesPickerDialog'

interface ReadListMatchRowProps {
  request: ReadListRequestBookDto
  series?: ReadListRequestBookMatchSeriesDto
  book?: ReadListRequestBookMatchBookDto
  duplicate: boolean
  hidden: boolean
  onSeriesChange: (series: ReadListRequestBookMatchSeriesDto | undefined) => void
  onBookChange: (book: ReadListRequestBookMatchBookDto | undefined) => void
}

export function ReadListMatchRow({
  request,
  series,
  book,
  duplicate,
  hidden,
  onSeriesChange,
  onBookChange,
}: ReadListMatchRowProps) {
  const { t } = useTranslation()
  const [seriesPicker, setSeriesPicker] = useState(false)
  const [bookPicker, setBookPicker] = useState(false)
  const seriesBooks = useBooksList(
    { condition: { seriesId: { operator: 'is', value: series?.seriesId ?? '' } } },
    { unpaged: true },
    Boolean(series?.seriesId),
  )

  if (hidden) return null

  const error = !series
    ? t('book_import.row.error_choose_series')
    : !book
      ? t('readlist_import.row.error_choose_book')
      : ''

  return (
    <TableRow>
      <TableCell>{request.series.join(', ')}</TableCell>
      <TableCell>{request.number}</TableCell>
      <TableCell>
        <Button size="sm" variant="ghost" onClick={() => setSeriesPicker(true)}>
          {series ? series.title : '—'}
        </Button>
      </TableCell>
      <TableCell>
        <Button size="sm" variant="ghost" disabled={!series} onClick={() => setBookPicker(true)}>
          {book ? `${book.number} - ${book.title}` : '—'}
        </Button>
      </TableCell>
      <TableCell>
        {error ? (
          <Tooltip>
            <TooltipTrigger asChild>
              <Button variant="ghost" size="icon-sm" className="text-destructive" aria-label={error}>
                <AlertCircle className="size-4" />
              </Button>
            </TooltipTrigger>
            <TooltipContent>{error}</TooltipContent>
          </Tooltip>
        ) : duplicate ? (
          <Tooltip>
            <TooltipTrigger asChild>
              <Button
                variant="ghost"
                size="icon-sm"
                className="text-warning"
                aria-label={t('readlist_import.row.duplicate_book')}
              >
                <AlertCircle className="size-4" />
              </Button>
            </TooltipTrigger>
            <TooltipContent>{t('readlist_import.row.duplicate_book')}</TooltipContent>
          </Tooltip>
        ) : (
          <span className="text-xs text-muted-foreground">OK</span>
        )}
      </TableCell>
      {seriesPicker && (
        <SeriesPickerDialog
          open
          onSelect={(picked) => {
            onSeriesChange({ seriesId: picked.id, title: picked.metadata.title, releaseDate: picked.booksMetadata.releaseDate })
            onBookChange(undefined)
            setSeriesPicker(false)
          }}
          onClose={() => setSeriesPicker(false)}
        />
      )}
      {bookPicker && (
        <BookPickerDialog
          open
          books={seriesBooks.data?.content ?? []}
          onSelect={(picked) => {
            onBookChange({ bookId: picked.id, number: picked.metadata.number, title: picked.metadata.title })
            setBookPicker(false)
          }}
          onClose={() => setBookPicker(false)}
        />
      )}
    </TableRow>
  )
}
