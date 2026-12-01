import { useState } from 'react'
import { Info, RefreshCw } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'

import { useHistoricalEvents } from '@/api/adminHooks'
import type { HistoricalEventDto } from '@/api/types'
import { EmptyState } from '@/components/EmptyState'
import { PaginationBar } from '@/components/PaginationBar'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Spinner } from '@/components/ui/spinner'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'
import { formatDateTime } from '@/lib/format'
import { pageHashThumbnailUrl } from '@/lib/urls'
import { usePageSize, useUiStore } from '@/stores/uiStore'

export function HistoryView() {
  const { t } = useTranslation()
  const locale = useUiStore((state) => state.locale)
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = usePageSize('history')
  const [details, setDetails] = useState<HistoricalEventDto | undefined>()
  const events = useHistoricalEvents({ page: page - 1, size: pageSize, sort: ['timestamp,desc'] })

  return (
    <div className="flex flex-col gap-6">
      <div className="flex items-center gap-2">
        <div className="flex-1" />
        {events.data && <Badge variant="secondary">{events.data.totalElements}</Badge>}
        <Tooltip>
          <TooltipTrigger asChild>
            <Button variant="ghost" size="icon-sm" aria-label={t('common.retry')} onClick={() => void events.refetch()}>
              <RefreshCw className="size-4" />
            </Button>
          </TooltipTrigger>
          <TooltipContent>{t('common.retry')}</TooltipContent>
        </Tooltip>
      </div>

      {events.isLoading ? (
        <div className="grid place-items-center py-16">
          <Spinner className="size-8" />
        </div>
      ) : !events.data || events.data.totalElements === 0 ? (
        <EmptyState title={t('common.nothing_to_show')} />
      ) : (
        <>
          <div className="overflow-hidden rounded-lg border bg-card">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>{t('history.header.type')}</TableHead>
                  <TableHead>{t('history.header.series')}</TableHead>
                  <TableHead>{t('history.header.book')}</TableHead>
                  <TableHead>{t('history.header.date')}</TableHead>
                  <TableHead className="text-right">{t('history.header.details')}</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {events.data.content.map((event) => (
                  <TableRow key={event.id}>
                    <TableCell>
                      <Badge variant="outline">{t(`enums.historical_event_type.${event.type}`, event.type)}</Badge>
                    </TableCell>
                    <TableCell>
                      <SeriesCell seriesId={event.seriesId} title={event.seriesTitle} />
                    </TableCell>
                    <TableCell>
                      <BookCell bookId={event.bookId} title={event.bookTitle} />
                    </TableCell>
                    <TableCell>{formatDateTime(event.timestamp, locale)}</TableCell>
                    <TableCell className="text-right">
                      <Button
                        variant="ghost"
                        size="icon-sm"
                        aria-label={t('history.header.details')}
                        onClick={() => setDetails(event)}
                      >
                        <Info className="size-4" />
                      </Button>
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </div>
          <PaginationBar
            page={page}
            totalPages={events.data.totalPages}
            pageSize={pageSize}
            onPageChange={setPage}
            onPageSizeChange={(size) => {
              setPageSize(size)
              setPage(1)
            }}
          />
        </>
      )}

      <Dialog open={Boolean(details)} onOpenChange={(next) => !next && setDetails(undefined)}>
        <DialogContent className="sm:max-w-lg">
          <DialogHeader>
            <DialogTitle>{details ? t(`enums.historical_event_type.${details.type}`, details.type) : ''}</DialogTitle>
          </DialogHeader>
          <div className="max-h-[65vh] overflow-y-auto border-y py-3">
            {details && (
              <div className="flex flex-col gap-3">
                <Table>
                  <TableBody>
                    {Object.entries(details.properties).map(([key, value]) => (
                      <TableRow key={key}>
                        <TableCell className="font-semibold capitalize">{key}</TableCell>
                        <TableCell>{value}</TableCell>
                      </TableRow>
                    ))}
                  </TableBody>
                </Table>
                {details.type === 'DuplicatePageDeleted' && details.properties['page file hash'] && (
                  <img
                    src={pageHashThumbnailUrl(details.properties['page file hash'])}
                    alt={t('history.header.details')}
                    className="w-[200px] max-w-full rounded-md border"
                  />
                )}
              </div>
            )}
          </div>
          <DialogFooter>
            <Button variant="ghost" onClick={() => setDetails(undefined)}>
              {t('common.close')}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  )
}

function SeriesCell({ seriesId, title }: { seriesId?: string; title?: string }) {
  if (!seriesId) return <span className="text-sm text-muted-foreground">—</span>
  if (title == null) return <span className="text-sm text-muted-foreground">{seriesId}</span>
  return (
    <Link to={`/series/${seriesId}`} className="text-inherit hover:underline">
      {title || seriesId}
    </Link>
  )
}

function BookCell({ bookId, title }: { bookId?: string; title?: string }) {
  if (!bookId) return <span className="text-sm text-muted-foreground">—</span>
  if (title == null) return <span className="text-sm text-muted-foreground">{bookId}</span>
  return (
    <Link to={`/books/${bookId}`} className="text-inherit hover:underline">
      {title || bookId}
    </Link>
  )
}
