import { useTranslation } from 'react-i18next'

import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Label } from '@/components/ui/label'
import { Slider } from '@/components/ui/slider'
import { Switch } from '@/components/ui/switch'
import { AUTO_READ_INTERVAL_MAX, AUTO_READ_INTERVAL_MIN } from '@/lib/readerAutoRead'

interface AutoReadSettingsDialogProps {
  open: boolean
  interval: number
  autoNext: boolean
  onClose: () => void
  onChange: (patch: { interval?: number; autoNext?: boolean }) => void
}

export function AutoReadSettingsDialog({ open, interval, autoNext, onClose, onChange }: AutoReadSettingsDialogProps) {
  const { t } = useTranslation()

  return (
    <Dialog open={open} onOpenChange={(next) => !next && onClose()}>
      <DialogContent className="max-w-sm">
        <DialogHeader>
          <DialogTitle>{t('bookreader.auto_read.settings')}</DialogTitle>
        </DialogHeader>
        <div className="flex flex-col gap-6 pt-2">
          <div className="flex flex-col gap-3">
            <Label className="text-sm font-normal">
              {t('bookreader.auto_read.interval')}: {interval}s
            </Label>
            <Slider
              value={[interval]}
              min={AUTO_READ_INTERVAL_MIN}
              max={AUTO_READ_INTERVAL_MAX}
              step={1}
              onValueChange={([value]) => {
                if (value !== undefined) onChange({ interval: value })
              }}
            />
          </div>
          <Label htmlFor="auto-read-next" className="cursor-pointer justify-between font-normal">
            <span>{t('bookreader.auto_read.auto_next')}</span>
            <Switch
              id="auto-read-next"
              checked={autoNext}
              onCheckedChange={(checked) => onChange({ autoNext: checked })}
            />
          </Label>
        </div>
      </DialogContent>
    </Dialog>
  )
}
