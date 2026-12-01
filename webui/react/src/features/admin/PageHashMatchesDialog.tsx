import { useState } from 'react'
import { ArrowDown, ArrowUp, Trash2 } from 'lucide-react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'

import { bookPageThumbnailUrl, deleteSingleMatch } from '@/api/pageHashes'
import type { PageHashMatchDto } from '@/api/pageHashes'
import { usePageHashMatches } from '@/api/pageHashHooks'
import { PaginationBar } from '@/components/PaginationBar'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Spinner } from '@/components/ui/spinner'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'

type SortKey = 'url' | 'fileName' | 'pageNumber' | 'bookId'

interface PageHashMatchesDialogProps {
  hash: string | undefined
  open: boolean
  onClose: () => void
}

/** Server-paginated table of every page matching a hash, with per-match delete (legacy parity). */
export function PageHashMatchesDialog({ hash, open, onClose }: PageHashMatchesDialogProps) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(10)
  const [sort, setSort] = useState<{ key: SortKey; descending: boolean }>({ key: 'url', descending: false })

  const matches = usePageHashMatches(open ? hash : undefined, {
    page: page - 1,
    size: pageSize,
    sort: [`${sort.key},${sort.descending ? 'desc' : 'asc'}`],
  })

  const removeMatch = useMutation({
    mutationFn: (match: PageHashMatchDto) => deleteSingleMatch(hash ?? '', match),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['page-hashes'] })
    },
  })

  const toggleSort = (key: SortKey) => {
    setPage(1)
    setSort((current) =>
      current.key === key ? { key, descending: !current.descending } : { key, descending: false },
    )
  }

  const rows = matches.data?.content ?? []

  return (
    <Dialog open={open} onOpenChange={(next) => !next && onClose()}>
      <DialogContent className="flex max-h-[85vh] flex-col sm:max-w-5xl">
        <DialogHeader>
          <DialogTitle>{t('duplicate_pages.matches_dialog_title', { hash: hash ?? '' })}</DialogTitle>
        </DialogHeader>
        <div className="min-h-0 flex-1 overflow-auto border-y">
          {matches.isLoading ? (
            <div className="grid place-items-center py-12">
              <Spinner className="size-8" />
            </div>
          ) : (
            <Table containerClassName="overflow-visible">
              <TableHeader className="sticky top-0 z-10 bg-background">
                <TableRow>
                  {(
                    [
                      ['url', 'common.url'],
                      ['fileName', 'common.filename'],
                      ['pageNumber', 'common.page_number'],
                    ] as [SortKey, string][]
                  ).map(([key, labelKey]) => (
                    <TableHead
                      key={key}
                      aria-sort={sort.key === key ? (sort.descending ? 'descending' : 'ascending') : 'none'}
                    >
                      <button
                        type="button"
                        className="inline-flex items-center gap-1 hover:text-foreground"
                        onClick={() => toggleSort(key)}
                      >
                        {t(labelKey)}
                        {sort.key === key &&
                          (sort.descending ? (
                            <ArrowDown className="size-3.5" aria-hidden="true" />
                          ) : (
                            <ArrowUp className="size-3.5" aria-hidden="true" />
                          ))}
                      </button>
                    </TableHead>
                  ))}
                  <TableHead>{t('common.page')}</TableHead>
                  <TableHead>{t('menu.delete')}</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {rows.map((match) => (
                  <TableRow key={`${match.bookId}:${match.pageNumber}`}>
                    <TableCell className="max-w-[360px] truncate">
                      <Link to={`/books/${match.bookId}`} className="text-primary hover:underline">
                        {match.url}
                      </Link>
                    </TableCell>
                    <TableCell>{match.fileName}</TableCell>
                    <TableCell>{match.pageNumber}</TableCell>
                    <TableCell>
                      <img
                        src={bookPageThumbnailUrl(match.bookId, match.pageNumber)}
                        alt=""
                        loading="lazy"
                        className="block max-h-[160px] max-w-[120px] object-contain"
                      />
                    </TableCell>
                    <TableCell>
                      <Button
                        variant="ghost"
                        size="icon-sm"
                        className="text-destructive hover:text-destructive"
                        aria-label={t('menu.delete')}
                        disabled={removeMatch.isPending}
                        onClick={() => removeMatch.mutate(match)}
                      >
                        <Trash2 className="size-4" />
                      </Button>
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          )}
        </div>
        <div className="flex flex-col gap-2">
          {matches.data && matches.data.totalPages > 0 && (
            <PaginationBar
              page={page}
              totalPages={matches.data.totalPages}
              pageSize={pageSize}
              pageSizes={[10, 20, 50]}
              onPageChange={setPage}
              onPageSizeChange={(size) => {
                setPageSize(size)
                setPage(1)
              }}
            />
          )}
          <DialogFooter>
            <Button variant="ghost" onClick={onClose}>
              {t('common.close')}
            </Button>
          </DialogFooter>
        </div>
      </DialogContent>
    </Dialog>
  )
}
