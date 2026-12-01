import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import {
  Pagination,
  PaginationButton,
  PaginationContent,
  PaginationEllipsis,
  PaginationItem,
  PaginationNext,
  PaginationPrevious,
} from '@/components/ui/pagination'
import { getPaginationItems } from '@/lib/pagination'
import { bookPageThumbnailUrl } from '@/lib/urls'
import { cn } from '@/lib/utils'

interface ThumbnailExplorerDialogProps {
  open: boolean
  bookId: string
  pagesCount: number
  initialPage?: number
  title?: string
  onClose: () => void
  onSelectPage?: (page: number) => void
}

const PER_PAGE = 20

export function ThumbnailExplorerDialog({
  open,
  bookId,
  pagesCount,
  initialPage,
  title,
  onClose,
  onSelectPage,
}: ThumbnailExplorerDialogProps) {
  const { t } = useTranslation()
  const [page, setPage] = useState(1)
  const totalPages = Math.max(1, Math.ceil(pagesCount / PER_PAGE))
  const pages = Array.from({ length: pagesCount }, (_, index) => index + 1)
  const visible = pages.slice((page - 1) * PER_PAGE, page * PER_PAGE)

  useEffect(() => {
    if (!open) return
    const initial = Math.min(Math.max(initialPage ?? 1, 1), Math.max(pagesCount, 1))
    setPage(Math.ceil(initial / PER_PAGE))
  }, [open, initialPage, pagesCount])

  const items = getPaginationItems(page, totalPages)

  return (
    <Dialog open={open} onOpenChange={(next) => !next && onClose()}>
      <DialogContent className="max-w-5xl">
        {title && (
          <DialogHeader>
            <DialogTitle>{title}</DialogTitle>
          </DialogHeader>
        )}
        <div className="flex flex-col gap-4">
          <div className="grid grid-cols-[repeat(auto-fill,minmax(110px,1fr))] gap-3">
            {visible.map((number) => (
              <button
                key={number}
                type="button"
                disabled={!onSelectPage}
                onClick={() => onSelectPage?.(number)}
                className={cn(
                  'flex flex-col items-center gap-1 rounded-lg p-1 text-center transition-colors outline-none focus-visible:ring-2 focus-visible:ring-ring',
                  onSelectPage ? 'cursor-pointer hover:bg-accent/50' : 'cursor-default',
                )}
              >
                <img
                  src={bookPageThumbnailUrl(bookId, number)}
                  alt={`${t('common.page')} ${number}`}
                  loading="lazy"
                  className="aspect-[0.7071] w-full rounded bg-(--komga-surface-0) object-contain"
                />
                <span className="text-xs text-muted-foreground">{number}</span>
              </button>
            ))}
          </div>
          {pagesCount > PER_PAGE && (
            <Pagination>
              <PaginationContent>
                <PaginationItem>
                  <PaginationPrevious disabled={page <= 1} onClick={() => setPage((p) => Math.max(1, p - 1))} />
                </PaginationItem>
                {items.map((item, idx) => (
                  <PaginationItem key={typeof item === 'number' ? item : `${item}-${idx}`}>
                    {typeof item === 'number' ? (
                      <PaginationButton
                        isActive={item === page}
                        aria-label={t(item === page ? 'a11y.page_number' : 'a11y.go_to_page', { number: item })}
                        onClick={() => setPage(item)}
                      >
                        {item}
                      </PaginationButton>
                    ) : (
                      <PaginationEllipsis />
                    )}
                  </PaginationItem>
                ))}
                <PaginationItem>
                  <PaginationNext
                    disabled={page >= totalPages}
                    onClick={() => setPage((p) => Math.min(totalPages, p + 1))}
                  />
                </PaginationItem>
              </PaginationContent>
            </Pagination>
          )}
        </div>
      </DialogContent>
    </Dialog>
  )
}
