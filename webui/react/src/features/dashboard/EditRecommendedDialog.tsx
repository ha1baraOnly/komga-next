import { useEffect, useState } from 'react'
import { GripVertical } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import type { RecommendedViewConfig, RecommendedViewSection } from '@/api/types'
import { RECOMMENDED_DEFAULT } from '@/api/types'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Switch } from '@/components/ui/switch'
import { useDragSort } from '@/hooks/useDragSort'
import { cn } from '@/lib/utils'

const ALL_SECTIONS: RecommendedViewSection[] = [
  'KEEP_READING',
  'ON_DECK',
  'RECENTLY_RELEASED_BOOKS',
  'RECENTLY_ADDED_BOOKS',
  'RECENTLY_ADDED_SERIES',
  'RECENTLY_UPDATED_SERIES',
  'RECENTLY_READ_BOOKS',
]

interface EditRecommendedDialogProps {
  open: boolean
  config: RecommendedViewConfig
  busy?: boolean
  onClose: () => void
  onSave: (config: RecommendedViewConfig) => void
  onReset: () => void
}

export function EditRecommendedDialog({ open, config, busy, onClose, onSave, onReset }: EditRecommendedDialogProps) {
  const { t } = useTranslation()
  const [ordered, setOrdered] = useState<RecommendedViewSection[]>([])
  const [enabled, setEnabled] = useState<Record<string, boolean>>({})

  useEffect(() => {
    if (!open) return
    const current = config.sections.map((section) => section.section)
    const missing = ALL_SECTIONS.filter((section) => !current.includes(section))
    const rows = [...current, ...missing]
    setOrdered(rows)
    setEnabled(Object.fromEntries(rows.map((section) => [section, current.includes(section)])))
  }, [config, open])

  const { drag, handleProps, rowStyle } = useDragSort({ items: ordered, onReorder: setOrdered })

  const toggle = (section: RecommendedViewSection) => {
    setEnabled((current) => ({ ...current, [section]: !current[section] }))
  }

  const save = () => {
    onSave({ sections: ordered.filter((section) => enabled[section]).map((section) => ({ section })) })
  }

  return (
    <Dialog open={open} onOpenChange={(next) => !next && onClose()}>
      <DialogContent className="max-w-sm">
        <DialogHeader>
          <DialogTitle>{t('dialog.edit_recommended.dialog_title')}</DialogTitle>
        </DialogHeader>
        <ul className="flex flex-col divide-y divide-border">
          {ordered.map((section, index) => (
            <li
              key={section}
              data-drag-row
              style={rowStyle(index)}
              className={cn(
                'flex items-center gap-2 bg-popover py-2',
                drag && 'touch-none select-none',
              )}
            >
              <Button
                variant="ghost"
                size="icon-xs"
                aria-label={t('common.reorder')}
                {...handleProps(index)}
                className="cursor-grab touch-none text-muted-foreground active:cursor-grabbing"
              >
                <GripVertical className="size-4" />
              </Button>
              <span className="flex-1 text-sm text-foreground">{t(`dashboard.${section.toLowerCase()}`)}</span>
              <Switch
                checked={Boolean(enabled[section])}
                onCheckedChange={() => toggle(section)}
                aria-label={t(`dashboard.${section.toLowerCase()}`)}
              />
            </li>
          ))}
        </ul>
        <DialogFooter>
          <Button variant="ghost" onClick={onReset} disabled={busy}>
            {t('dialog.edit_recommended.button_reset')}
          </Button>
          <Button variant="ghost" onClick={onClose} disabled={busy}>
            {t('common.cancel')}
          </Button>
          <Button disabled={busy} onClick={save}>
            {t('dialog.edit_recommended.button_confirm')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

export { RECOMMENDED_DEFAULT }
