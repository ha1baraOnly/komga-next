import { useState } from 'react'
import { RefreshCw, Trash2, X } from 'lucide-react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'

import { useDuplicateBooks } from '@/api/bookHooks'
import { deleteBookFile } from '@/api/books'
import type { BookDto } from '@/api/types'
import { ConfirmationDialog } from '@/components/ConfirmationDialog'
import { EmptyState } from '@/components/EmptyState'
import { PaginationBar } from '@/components/PaginationBar'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Spinner } from '@/components/ui/spinner'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'
import { errorMessage } from '@/lib/errors'
import { escapeHtml } from '@/lib/html'
import { usePageSize } from '@/stores/uiStore'

export function DuplicateFiles() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = usePageSize('duplicates')
  const [deleteTarget, setDeleteTarget] = useState<BookDto | undefined>()
  const [error, setError] = useState<string | null>(null)
  const books = useDuplicateBooks({ page: page - 1, size: pageSize, sort: ['fileHash,asc'] })
  const rows = books.data?.content ?? []
  const hashRowSpans = fileHashRowSpans(rows)

  const remove = useMutation({
    mutationFn: (bookId: string) => deleteBookFile(bookId),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['books'] })
      setDeleteTarget(undefined)
    },
    onError: (cause) => setError(errorMessage(cause, t('common.error'))),
  })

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

      {error && (
        <Alert variant="destructive" className="flex items-center justify-between gap-2">
          <AlertDescription>{error}</AlertDescription>
          <Button variant="ghost" size="icon-xs" aria-label={t('common.close')} onClick={() => setError(null)}>
            <X className="size-3.5" />
          </Button>
        </Alert>
      )}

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
                  <TableHead>{t('duplicates.file_hash')}</TableHead>
                  <TableHead>{t('duplicates.url')}</TableHead>
                  <TableHead>{t('duplicates.size')}</TableHead>
                  <TableHead>{t('common.unavailable')}</TableHead>
                  <TableHead className="text-right">{t('menu.delete')}</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {rows.map((book, rowIndex) => (
                  <TableRow key={book.id}>
                    {hashRowSpans.has(rowIndex) && (
                      <TableCell rowSpan={hashRowSpans.get(rowIndex) ?? 1} className="font-mono text-xs">
                        {book.fileHash}
                      </TableCell>
                    )}
                    <TableCell>
                      <Link
                        to={book.oneshot ? `/oneshots/${book.seriesId}` : `/books/${book.id}`}
                        className="text-inherit hover:underline"
                      >
                        {book.url}
                      </Link>
                    </TableCell>
                    <TableCell>{book.size}</TableCell>
                    <TableCell>
                      {book.deleted ? <Badge variant="destructive">{t('common.unavailable')}</Badge> : null}
                    </TableCell>
                    <TableCell className="text-right">
                      <Tooltip>
                        <TooltipTrigger asChild>
                          <Button
                            variant="ghost"
                            size="icon-sm"
                            className="text-destructive hover:text-destructive"
                            aria-label={t('menu.delete')}
                            onClick={() => setDeleteTarget(book)}
                          >
                            <Trash2 className="size-4" />
                          </Button>
                        </TooltipTrigger>
                        <TooltipContent>{t('menu.delete')}</TooltipContent>
                      </Tooltip>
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

      <ConfirmationDialog
        open={Boolean(deleteTarget)}
        title={t('dialog.delete_book.dialog_title')}
        description={
          <span
            dangerouslySetInnerHTML={{
              __html: t('dialog.delete_book.warning_html', { name: escapeHtml(deleteTarget?.name ?? '') }),
            }}
          />
        }
        confirmLabel={t('dialog.delete_book.button_confirm')}
        destructive
        busy={remove.isPending}
        onConfirm={() => deleteTarget && remove.mutate(deleteTarget.id)}
        onClose={() => setDeleteTarget(undefined)}
      />
    </div>
  )
}

function fileHashRowSpans(books: BookDto[]): Map<number, number> {
  const spans = new Map<number, number>()
  let start = 0
  while (start < books.length) {
    let end = start + 1
    while (end < books.length && books[end].fileHash === books[start].fileHash) end += 1
    spans.set(start, end - start)
    start = end
  }
  return spans
}
