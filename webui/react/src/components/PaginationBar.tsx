import { ChevronsLeft, ChevronsRight } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import {
  Pagination,
  PaginationButton,
  PaginationContent,
  PaginationEllipsis,
  PaginationItem,
  PaginationNext,
  PaginationPrevious,
} from '@/components/ui/pagination'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { getPaginationItems } from '@/lib/pagination'
import { useMediaQuery } from '@/lib/useMediaQuery'

interface PaginationBarProps {
  page: number
  totalPages: number
  pageSize: number
  onPageChange: (page: number) => void
  onPageSizeChange: (size: number) => void
  pageSizes?: number[]
}

const PAGE_SIZES = [20, 40, 60, 100]

export function PaginationBar({
  page,
  totalPages,
  pageSize,
  onPageChange,
  onPageSizeChange,
  pageSizes = PAGE_SIZES,
}: PaginationBarProps) {
  const { t } = useTranslation()
  const isSm = useMediaQuery('(min-width: 640px)')
  const count = Math.max(1, totalPages)
  const items = getPaginationItems(page, count, isSm ? 1 : 0, 1)

  return (
    <div className="komga-pagination-bar sticky bottom-0 z-5 flex grow flex-col justify-end">
      <div className="-mx-4 md:-mx-6">
        <div className="flex flex-wrap items-center justify-center gap-2 border-t border-border bg-background px-3 py-2 pb-[max(0.5rem,env(safe-area-inset-bottom))] sm:gap-4 sm:px-4 sm:py-2.5 md:px-6">
          <Pagination>
            <PaginationContent>
              <PaginationItem className="hidden sm:list-item">
                <PaginationButton
                  aria-label={t('a11y.first_page')}
                  disabled={page <= 1}
                  onClick={() => onPageChange(1)}
                  className="size-8 p-0"
                >
                  <ChevronsLeft className="size-4" />
                </PaginationButton>
              </PaginationItem>
              <PaginationItem>
                <PaginationPrevious disabled={page <= 1} onClick={() => onPageChange(Math.max(1, page - 1))} />
              </PaginationItem>
              {items.map((item, idx) => (
                <PaginationItem key={typeof item === 'number' ? item : `${item}-${idx}`}>
                  {typeof item === 'number' ? (
                    <PaginationButton
                      isActive={item === page}
                      aria-label={t(item === page ? 'a11y.page_number' : 'a11y.go_to_page', { number: item })}
                      onClick={() => onPageChange(item)}
                    >
                      {item}
                    </PaginationButton>
                  ) : (
                    <PaginationEllipsis />
                  )}
                </PaginationItem>
              ))}
              <PaginationItem>
                <PaginationNext disabled={page >= count} onClick={() => onPageChange(Math.min(count, page + 1))} />
              </PaginationItem>
              <PaginationItem className="hidden sm:list-item">
                <PaginationButton
                  aria-label={t('a11y.last_page')}
                  disabled={page >= count}
                  onClick={() => onPageChange(count)}
                  className="size-8 p-0"
                >
                  <ChevronsRight className="size-4" />
                </PaginationButton>
              </PaginationItem>
            </PaginationContent>
          </Pagination>

          <Select value={String(pageSize)} onValueChange={(value) => onPageSizeChange(Number(value))}>
            <SelectTrigger
              size="sm"
              aria-label={t('a11y.items_per_page')}
              className="min-w-[84px] rounded-full"
            >
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {pageSizes.map((size) => (
                <SelectItem key={size} value={String(size)}>
                  {size}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </div>
      </div>
    </div>
  )
}
