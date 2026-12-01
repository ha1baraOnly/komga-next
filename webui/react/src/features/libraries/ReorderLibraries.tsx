import { GripVertical, Home, Pin, PinOff, X } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { useDragSort } from '@/hooks/useDragSort'
import { useLibraryPinning } from '@/hooks/useLibraryPinning'
import { cn } from '@/lib/utils'

interface ReorderLibrariesProps {
  onDismiss: () => void
}

export function ReorderLibraries({ onDismiss }: ReorderLibrariesProps) {
  const { t } = useTranslation()
  const { ordered, patchLibrary, reorder } = useLibraryPinning()

  const items = ordered.map((entry) => ({ id: entry.library.id, name: entry.library.name, unpinned: entry.unpinned }))
  const { handleProps, rowStyle, drag } = useDragSort({
    items,
    onReorder: (next) => reorder(next.map((item) => item.id)),
  })

  return (
    <div className="py-2">
      <ul className="flex flex-col gap-0.5 px-2">
        <li className="flex items-center justify-between px-2 py-1.5">
          <span className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
            {t('common.reorder')}
          </span>
          <Button variant="ghost" size="icon-xs" aria-label={t('common.close')} onClick={onDismiss}>
            <X className="size-4" />
          </Button>
        </li>
        <li className="flex items-center gap-2.5 rounded-xl px-2.5 py-2 text-sm text-muted-foreground opacity-50">
          <Home className="size-4 shrink-0" />
          <span>{t('navigation.home')}</span>
        </li>
        {items.map((item, index) => (
          <li
            key={item.id}
            data-drag-row
            style={rowStyle(index)}
            className={cn(
              'flex items-center gap-1.5 rounded-xl bg-background px-1.5 py-1.5 text-sm',
              drag && 'touch-none select-none',
            )}
          >
            <Button
              variant="ghost"
              size="icon-xs"
              aria-label={`${t('common.reorder')}: ${item.name}`}
              className="cursor-grab touch-none text-muted-foreground active:cursor-grabbing"
              {...handleProps(index)}
            >
              <GripVertical className="size-4" />
            </Button>
            <span className={cn('min-w-0 flex-1 truncate text-foreground', item.unpinned && 'opacity-55')}>
              {item.name}
            </span>
            <Button
              variant="ghost"
              size="icon-xs"
              aria-label={item.unpinned ? t('common.pin') : t('common.unpin')}
              onClick={() => patchLibrary(item.id, { unpinned: !item.unpinned })}
            >
              {item.unpinned ? <PinOff className="size-4 text-muted-foreground" /> : <Pin className="size-4" />}
            </Button>
          </li>
        ))}
      </ul>
    </div>
  )
}
