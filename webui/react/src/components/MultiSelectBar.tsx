import type { ReactNode } from 'react'
import {
  BookmarkCheck,
  BookmarkMinus,
  CheckSquare,
  FilePlus,
  ListPlus,
  Pencil,
  TableProperties,
  Trash2,
  X,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'
import { cn } from '@/lib/utils'

interface MultiSelectBarProps {
  count: number
  onClose: () => void
  onSelectAll?: () => void
  onMarkRead?: () => void
  onMarkUnread?: () => void
  onAddToCollection?: () => void
  onAddToReadList?: () => void
  onEdit?: () => void
  onBulkEdit?: () => void
  onDelete?: () => void
  // Render without the sticky full-width chrome so the bar can be embedded inside
  // another sticky header (e.g. the library navigation row).
  embedded?: boolean
}

function ActionButton({ title, onClick, children }: { title: string; onClick: () => void; children: ReactNode }) {
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <Button
          variant="ghost"
          size="icon-sm"
          aria-label={title}
          onClick={onClick}
          className="text-inherit hover:bg-black/10 hover:text-inherit dark:hover:bg-white/10"
        >
          {children}
        </Button>
      </TooltipTrigger>
      <TooltipContent>{title}</TooltipContent>
    </Tooltip>
  )
}

/** Selection toolbar shared by collection, read list and book/series browse pages. */
export function MultiSelectBar({
  count,
  onClose,
  onSelectAll,
  onMarkRead,
  onMarkUnread,
  onAddToCollection,
  onAddToReadList,
  onEdit,
  onBulkEdit,
  onDelete,
  embedded = false,
}: MultiSelectBarProps) {
  const { t } = useTranslation()
  return (
    <div
      className={cn(
        'bg-accent text-accent-foreground',
        embedded
          ? 'mb-2 rounded-[14px] px-2.5 py-1'
          : 'sticky top-2 z-5 rounded-2xl px-3 py-1.5 shadow-(--komga-elevation-1)',
      )}
    >
      <div className="flex flex-wrap items-center gap-1">
        <ActionButton title={t('menu.deselect_all')} onClick={onClose}>
          <X className="size-4" />
        </ActionButton>
        {onSelectAll && (
          <ActionButton title={t('menu.select_all')} onClick={onSelectAll}>
            <CheckSquare className="size-4" />
          </ActionButton>
        )}
        <span className="ml-1 min-w-0 flex-1 truncate text-sm font-semibold sm:ml-2">{t('common.n_selected', { count })}</span>
        {onMarkRead && (
          <ActionButton title={t('menu.mark_read')} onClick={onMarkRead}>
            <BookmarkCheck className="size-4" />
          </ActionButton>
        )}
        {onMarkUnread && (
          <ActionButton title={t('menu.mark_unread')} onClick={onMarkUnread}>
            <BookmarkMinus className="size-4" />
          </ActionButton>
        )}
        {onAddToCollection && (
          <ActionButton title={t('menu.add_to_collection')} onClick={onAddToCollection}>
            <ListPlus className="size-4" />
          </ActionButton>
        )}
        {onAddToReadList && (
          <ActionButton title={t('menu.add_to_readlist')} onClick={onAddToReadList}>
            <FilePlus className="size-4" />
          </ActionButton>
        )}
        {onBulkEdit && (
          <ActionButton title={t('menu.bulk_edit_metadata')} onClick={onBulkEdit}>
            <TableProperties className="size-4" />
          </ActionButton>
        )}
        {onEdit && (
          <ActionButton title={t('menu.edit_metadata')} onClick={onEdit}>
            <Pencil className="size-4" />
          </ActionButton>
        )}
        {onDelete && (
          <ActionButton title={t('menu.delete')} onClick={onDelete}>
            <Trash2 className="size-4" />
          </ActionButton>
        )}
      </div>
    </div>
  )
}
