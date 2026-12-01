import { useMemo, useState } from 'react'
import { ChevronDown, RefreshCw } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'

import { useBooksList } from '@/api/bookHooks'
import { useLibraries } from '@/api/libraryHooks'
import type { BookCondition, BookDto, MediaStatus } from '@/api/types'
import { EmptyState } from '@/components/EmptyState'
import { PaginationBar } from '@/components/PaginationBar'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import { Spinner } from '@/components/ui/spinner'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'
import { allOfBooks, anyOfBooks } from '@/lib/searchConditions'
import { usePageSize } from '@/stores/uiStore'

const STATUS_FILTERS: MediaStatus[] = ['ERROR', 'UNSUPPORTED']

export function MediaAnalysis() {
  const { t } = useTranslation()
  const libraries = useLibraries()
  const [statuses, setStatuses] = useState<MediaStatus[]>(['ERROR', 'UNSUPPORTED'])
  const [libraryIds, setLibraryIds] = useState<string[]>([])
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = usePageSize('media-analysis')

  const search = useMemo(() => {
    const conditions: BookCondition[] = [
      anyOfBooks(statuses.map((status) => ({ mediaStatus: { operator: 'is', value: status } }))),
    ]
    if (libraryIds.length > 0) {
      conditions.push(anyOfBooks(libraryIds.map((libraryId) => ({ libraryId: { operator: 'is', value: libraryId } }))))
    }
    return { condition: allOfBooks(conditions) }
  }, [statuses, libraryIds])

  const books = useBooksList(search, { page: page - 1, size: pageSize, sort: ['media.status,asc'] }, statuses.length > 0)
  const libraryNames = new Map((libraries.data ?? []).map((library) => [library.id, library.name]))

  const toggleStatus = (status: MediaStatus) => {
    setPage(1)
    setStatuses((current) =>
      current.includes(status) ? current.filter((value) => value !== status) : [...current, status],
    )
  }

  const toggleLibrary = (libraryId: string) => {
    setPage(1)
    setLibraryIds((current) =>
      current.includes(libraryId) ? current.filter((value) => value !== libraryId) : [...current, libraryId],
    )
  }

  return (
    <div className="flex flex-col gap-6">
      <div className="flex flex-col gap-3 md:flex-row md:items-center">
        <div className="flex items-center gap-2">
          {STATUS_FILTERS.map((status) => (
            <Button
              key={status}
              size="sm"
              variant={statuses.includes(status) ? 'default' : 'outline'}
              className="rounded-full"
              onClick={() => toggleStatus(status)}
            >
              {t(`enums.media_status.${status}`)}
            </Button>
          ))}
        </div>

        <Popover>
          <PopoverTrigger asChild>
            <Button
              variant="outline"
              size="sm"
              className="w-full justify-between font-normal md:min-w-[240px] md:max-w-[360px] md:flex-1"
            >
              <span className="truncate">
                {libraryIds.length > 0
                  ? libraryIds.map((id) => libraryNames.get(id) ?? id).join(', ')
                  : t('navigation.libraries')}
              </span>
              <ChevronDown className="size-4 shrink-0 opacity-60" />
            </Button>
          </PopoverTrigger>
          <PopoverContent align="start" className="w-64 p-2">
            <div className="flex max-h-60 flex-col gap-1 overflow-y-auto">
              {(libraries.data ?? []).map((library) => (
                <label
                  key={library.id}
                  className="flex cursor-pointer items-center gap-2 rounded-sm px-2 py-1.5 text-sm hover:bg-accent"
                >
                  <Checkbox checked={libraryIds.includes(library.id)} onCheckedChange={() => toggleLibrary(library.id)} />
                  <span className="truncate">{library.name}</span>
                </label>
              ))}
            </div>
          </PopoverContent>
        </Popover>

        <div className="hidden flex-1 md:block" />
        <div className="flex items-center gap-2">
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
      </div>

      {statuses.length === 0 ? (
        <EmptyState title={t('common.nothing_to_show')} subtitle={t('common.filter_no_matches')} />
      ) : books.isLoading ? (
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
                  <TableHead>{t('common.library')}</TableHead>
                  <TableHead>{t('media_analysis.name')}</TableHead>
                  <TableHead>{t('media_analysis.status')}</TableHead>
                  <TableHead>{t('media_analysis.comment')}</TableHead>
                  <TableHead>{t('media_analysis.media_type')}</TableHead>
                  <TableHead>{t('media_analysis.url')}</TableHead>
                  <TableHead>{t('media_analysis.size')}</TableHead>
                  <TableHead>{t('common.unavailable')}</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {books.data.content.map((book) => (
                  <BookRow key={book.id} book={book} libraryName={libraryNames.get(book.libraryId) ?? book.libraryId} />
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

function BookRow({ book, libraryName }: { book: BookDto; libraryName: string }) {
  const { t } = useTranslation()
  const comment = book.media.comment.replace(/ERR_\d{4}/g, (code) => t(`error_codes.${code}`, code))
  const to = book.oneshot ? `/oneshots/${book.seriesId}` : `/books/${book.id}`

  return (
    <TableRow>
      <TableCell>{libraryName}</TableCell>
      <TableCell>
        <Link to={to} className="text-inherit hover:underline">
          {book.name}
        </Link>
      </TableCell>
      <TableCell>
        <Badge
          variant={
            book.media.status === 'ERROR'
              ? 'destructive'
              : book.media.status === 'UNSUPPORTED'
                ? 'warning'
                : 'outline'
          }
        >
          {t(`enums.media_status.${book.media.status}`, book.media.status)}
        </Badge>
      </TableCell>
      <TableCell className="max-w-[280px] whitespace-normal">{comment}</TableCell>
      <TableCell>{book.media.mediaType}</TableCell>
      <TableCell className="max-w-[280px] truncate" title={book.url}>
        {book.url}
      </TableCell>
      <TableCell>{book.size}</TableCell>
      <TableCell>{book.deleted ? <Badge variant="destructive">{t('common.unavailable')}</Badge> : null}</TableCell>
    </TableRow>
  )
}
