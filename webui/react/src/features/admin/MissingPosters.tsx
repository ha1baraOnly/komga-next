import { useMemo, useState } from 'react'
import { RefreshCw } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'

import { useBooksList } from '@/api/bookHooks'
import { EmptyState } from '@/components/EmptyState'
import { PaginationBar } from '@/components/PaginationBar'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Spinner } from '@/components/ui/spinner'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'
import { allOfBooks } from '@/lib/searchConditions'
import { usePageSize } from '@/stores/uiStore'

export function MissingPosters() {
  const { t } = useTranslation()
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = usePageSize('missing-posters')
  const search = useMemo(
    () => ({
      condition: allOfBooks([
        { mediaStatus: { operator: 'is' as const, value: 'READY' as const } },
        { poster: { operator: 'isNot' as const, value: { selected: true } } },
      ]),
    }),
    [],
  )
  const books = useBooksList(search, { page: page - 1, size: pageSize })

  return (
    <div className="flex flex-col gap-6">
      <div className="flex items-center gap-2">
        <div className="flex-1" />
        {books.data && <Badge variant="secondary">{books.data.totalElements}</Badge>}
        <Tooltip>
          <TooltipTrigger asChild>
            <Button variant="ghost" size="icon-sm" aria-label={t('common.retry')} onClick={() => void books.refetch()}>
              <RefreshCw className="size-4" />
            </Button>
          </TooltipTrigger>
          <TooltipContent>{t('common.retry')}</TooltipContent>
        </Tooltip>
      </div>

      {books.isLoading ? (
        <div className="grid place-items-center py-16">
          <Spinner className="size-8" />
        </div>
      ) : !books.data || books.data.totalElements === 0 ? (
        <EmptyState title={t('common.nothing_to_show')} />
      ) : (
        <>
          <div className="overflow-hidden rounded-lg border bg-card">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>{t('history.header.series')}</TableHead>
                  <TableHead>{t('common.book')}</TableHead>
                  <TableHead>{t('media_analysis.media_type')}</TableHead>
                  <TableHead>{t('media_analysis.url')}</TableHead>
                  <TableHead>{t('common.unavailable')}</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {books.data.content.map((book) => (
                  <TableRow key={book.id}>
                    <TableCell>
                      <Link to={`/series/${book.seriesId}`} className="text-inherit hover:underline">
                        {book.seriesTitle}
                      </Link>
                    </TableCell>
                    <TableCell>
                      <Link
                        to={book.oneshot ? `/oneshots/${book.seriesId}` : `/books/${book.id}`}
                        className="text-inherit hover:underline"
                      >
                        {book.metadata.title}
                      </Link>
                    </TableCell>
                    <TableCell>{book.media.mediaType}</TableCell>
                    <TableCell className="max-w-[360px] truncate" title={book.url}>
                      {book.url}
                    </TableCell>
                    <TableCell>
                      {book.deleted ? <Badge variant="destructive">{t('common.unavailable')}</Badge> : null}
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </div>
          <PaginationBar
            page={page}
            totalPages={books.data.totalPages}
            pageSize={pageSize}
            onPageChange={setPage}
            onPageSizeChange={(size) => {
              setPageSize(size)
              setPage(1)
            }}
          />
        </>
      )}
    </div>
  )
}
