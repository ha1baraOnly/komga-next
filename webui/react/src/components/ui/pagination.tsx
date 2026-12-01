import type { ComponentProps } from 'react'
import { ChevronLeft, ChevronRight, MoreHorizontal } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { cn } from '@/lib/utils'

export function Pagination({ className, ...props }: ComponentProps<'nav'>) {
  const { t } = useTranslation()
  return (
    <nav
      role="navigation"
      aria-label={t('a11y.pagination')}
      data-slot="pagination"
      className={cn('flex items-center justify-center', className)}
      {...props}
    />
  )
}

export function PaginationContent({ className, ...props }: ComponentProps<'ul'>) {
  return <ul data-slot="pagination-content" className={cn('flex flex-row items-center gap-1', className)} {...props} />
}

export function PaginationItem(props: ComponentProps<'li'>) {
  return <li data-slot="pagination-item" {...props} />
}

export function PaginationButton({
  className,
  isActive,
  ...props
}: ComponentProps<'button'> & { isActive?: boolean }) {
  return (
    <button
      type="button"
      aria-current={isActive ? 'page' : undefined}
      data-slot="pagination-button"
      data-active={isActive}
      className={cn(
        'inline-flex h-8 min-w-8 cursor-pointer items-center justify-center rounded-full px-2 text-sm font-medium transition-colors outline-none hover:bg-accent/60 hover:text-accent-foreground focus-visible:ring-2 focus-visible:ring-ring disabled:pointer-events-none disabled:opacity-40',
        isActive && 'bg-accent text-accent-foreground font-semibold',
        className,
      )}
      {...props}
    />
  )
}

export function PaginationPrevious({ className, ...props }: ComponentProps<'button'>) {
  const { t } = useTranslation()
  return (
    <PaginationButton aria-label={t('a11y.previous_page')} className={cn('size-8 p-0', className)} {...props}>
      <ChevronLeft className="size-4" />
    </PaginationButton>
  )
}

export function PaginationNext({ className, ...props }: ComponentProps<'button'>) {
  const { t } = useTranslation()
  return (
    <PaginationButton aria-label={t('a11y.next_page')} className={cn('size-8 p-0', className)} {...props}>
      <ChevronRight className="size-4" />
    </PaginationButton>
  )
}

export function PaginationEllipsis({ className, ...props }: ComponentProps<'span'>) {
  return (
    <span aria-hidden="true" data-slot="pagination-ellipsis" className={cn('flex size-8 items-center justify-center text-muted-foreground', className)} {...props}>
      <MoreHorizontal className="size-4" />
    </span>
  )
}
