import { useEffect, useMemo, useRef, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Image, Info } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { useBookPages, useBooksList } from '@/api/bookHooks'
import { useSeries } from '@/api/seriesHooks'
import { analyzeTransientBook } from '@/api/transientBooks'
import type { BookCopyMode, BookImportDto, SeriesDto, TransientBookDto } from '@/api/types'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Spinner } from '@/components/ui/spinner'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'
import { ApiError } from '@/lib/errors'
import { bookPageUrl, transientBookPageUrl } from '@/lib/urls'

import { SeriesPickerDialog } from '@/features/series/SeriesPickerDialog'

import { FileNameChooserDialog } from './FileNameChooserDialog'
import { TransientBookDetailsDialog } from './TransientBookDetailsDialog'
import { TransientBookViewerDialog } from './TransientBookViewerDialog'

interface ImportBookRowProps {
  book: TransientBookDto
  forcedSeries?: SeriesDto
  copyMode: BookCopyMode
  onPayloadChange: (payload: BookImportDto | undefined) => void
  onRescanRequired: () => void
}

export function ImportBookRow({ book, forcedSeries, copyMode, onPayloadChange, onRescanRequired }: ImportBookRowProps) {
  const { t } = useTranslation()
  const [selectedSeries, setSelectedSeries] = useState<SeriesDto | undefined>(forcedSeries)
  const [bookNumber, setBookNumber] = useState('')
  const [destinationName, setDestinationName] = useState(book.name)
  const [pickerOpen, setPickerOpen] = useState(false)
  const [detailsOpen, setDetailsOpen] = useState(false)
  const [viewerOpen, setViewerOpen] = useState(false)
  const [nameOpen, setNameOpen] = useState(false)
  const payloadChangeRef = useRef(onPayloadChange)
  payloadChangeRef.current = onPayloadChange

  const analysis = useQuery({
    queryKey: ['transient-books', 'analyze', book.id],
    queryFn: () => analyzeTransientBook(book.id),
    retry: false,
    staleTime: Infinity,
  })
  const analyzed = analysis.data
  const resolvedSeries = useSeries(selectedSeries?.id ?? analyzed?.seriesId)
  const series = selectedSeries ?? resolvedSeries.data
  const seriesBooks = useBooksList(
    { condition: { seriesId: { operator: 'is', value: series?.id ?? '' } } },
    { unpaged: true },
    Boolean(series?.id),
  )
  const upgrade = useMemo(
    () => seriesBooks.data?.content.find((item) => item.metadata.numberSort === Number(bookNumber)),
    [bookNumber, seriesBooks.data?.content],
  )
  const upgradePages = useBookPages(upgrade?.id)

  useEffect(() => {
    if (forcedSeries) setSelectedSeries(forcedSeries)
  }, [forcedSeries])

  useEffect(() => {
    if (!analyzed) return
    setBookNumber(analyzed.number !== undefined ? String(analyzed.number) : '')
  }, [analyzed])

  useEffect(() => {
    if (!series || !seriesBooks.data) return
    if (series.oneshot && seriesBooks.data.content[0]) {
      setBookNumber(String(seriesBooks.data.content[0].metadata.numberSort))
    }
  }, [series, seriesBooks.data])

  useEffect(() => {
    if (analysis.error instanceof ApiError && (analysis.error.status === 404 || analysis.error.status === 409)) {
      onRescanRequired()
    }
  }, [analysis.error, onRescanRequired])

  const error = useMemo(() => {
    if (!analyzed) return analysis.isError ? t('book_import.row.error_analyze_first') : ''
    if (analyzed.status !== 'READY') return t('book_import.row.error_only_import_no_errors')
    if (!series) return t('book_import.row.error_choose_series')
    return ''
  }, [analyzed, analysis.isError, series, t])

  useEffect(() => {
    if (error || !series || !analyzed) {
      payloadChangeRef.current(undefined)
      return
    }
    payloadChangeRef.current({
      sourceFile: book.url,
      seriesId: series.id,
      upgradeBookId: upgrade?.id,
      destinationName,
      copyMode,
    })
  }, [analyzed, book.url, copyMode, destinationName, error, series, upgrade?.id])

  const leftPages = (analyzed?.pages ?? []).map((page) => ({ number: page.number, url: transientBookPageUrl(book.id, page.number) }))
  const rightPages = (upgradePages.data ?? []).map((page) => ({ number: page.number, url: bookPageUrl(upgrade?.id ?? '', page.number) }))

  return (
    <div className="rounded-lg border bg-card p-3">
      <div className="flex flex-col gap-3 lg:flex-row lg:items-center">
        <div className="min-w-0 flex-1 lg:min-w-[200px]">
          <p className="truncate text-sm" title={book.name}>
            {book.name}
          </p>
          <div className="mt-0.5 flex items-center gap-1.5">
            <span className="text-xs text-muted-foreground">{book.size}</span>
            {!analyzed && analysis.isFetching && <Spinner className="size-3" />}
            {analyzed && (
              <Badge variant={analyzed.status === 'READY' ? 'success' : 'destructive'}>{analyzed.status}</Badge>
            )}
          </div>
        </div>

        <Button size="sm" variant="outline" className="w-full lg:w-auto lg:min-w-[160px]" onClick={() => setPickerOpen(true)}>
          {series ? series.metadata.title : t('book_import.button_select_series')}
        </Button>

        <Input
          type="number"
          aria-label={t('dialog.edit_books.field_number')}
          placeholder={t('dialog.edit_books.field_number')}
          value={bookNumber}
          onChange={(event) => setBookNumber(event.target.value)}
          disabled={!series || series.oneshot}
          className="h-8 w-full lg:w-[110px]"
        />

        <Input
          aria-label={t('book_import.table.destination_name', { defaultValue: 'Destination name' })}
          placeholder={t('book_import.table.destination_name', { defaultValue: 'Destination name' })}
          value={destinationName}
          onChange={(event) => setDestinationName(event.target.value)}
          className="h-8 w-full flex-1 lg:min-w-[180px]"
        />

        <div className="flex items-center gap-1">
          <Tooltip>
            <TooltipTrigger asChild>
              <span>
                <Button
                  variant="ghost"
                  size="icon-sm"
                  aria-label={t('dialog.transient_book_details.title')}
                  disabled={!analyzed}
                  onClick={() => setDetailsOpen(true)}
                >
                  <Info className="size-4" />
                </Button>
              </span>
            </TooltipTrigger>
            <TooltipContent>{t('dialog.transient_book_details.title')}</TooltipContent>
          </Tooltip>
          <Tooltip>
            <TooltipTrigger asChild>
              <span>
                <Button
                  variant="ghost"
                  size="icon-sm"
                  aria-label={t('dialog.transient_book_viewer.title')}
                  disabled={analyzed?.status !== 'READY'}
                  onClick={() => setViewerOpen(true)}
                >
                  <Image className="size-4" />
                </Button>
              </span>
            </TooltipTrigger>
            <TooltipContent>{t('dialog.transient_book_viewer.title')}</TooltipContent>
          </Tooltip>
          <Button size="sm" variant="ghost" onClick={() => setNameOpen(true)} disabled={analyzed?.status !== 'READY'}>
            {t('dialog.filename_chooser.title')}
          </Button>
        </div>
      </div>

      {error && (
        <Alert variant="warning" className="mt-2">
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      )}
      {upgrade && (
        <Alert variant="info" className="mt-2">
          <AlertDescription>{t('book_import.row.warning_upgrade')}</AlertDescription>
        </Alert>
      )}

      {pickerOpen && (
        <SeriesPickerDialog
          open
          includeOneshots
          onSelect={(picked) => {
            setSelectedSeries(picked)
            setPickerOpen(false)
          }}
          onClose={() => setPickerOpen(false)}
        />
      )}
      {detailsOpen && analyzed && (
        <TransientBookDetailsDialog
          open
          leftBook={analyzed}
          rightBook={upgrade}
          rightPages={upgradePages.data}
          onClose={() => setDetailsOpen(false)}
        />
      )}
      {viewerOpen && analyzed && (
        <TransientBookViewerDialog open leftPages={leftPages} rightPages={upgrade ? rightPages : undefined} onClose={() => setViewerOpen(false)} />
      )}
      {nameOpen && analyzed && (
        <FileNameChooserDialog
          open
          name={destinationName}
          existing={book.name}
          books={seriesBooks.data?.content ?? []}
          onSelect={(value) => setDestinationName(value)}
          onClose={() => setNameOpen(false)}
        />
      )}
    </div>
  )
}
