import { Lock, LockOpen } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'

interface LockToggleProps {
  locked: boolean
  onToggle: () => void
  disabled?: boolean
}

/**
 * Per-field metadata lock switch rendered inside the input's leading slot:
 * locked fields survive automated metadata refreshes; unlocking is the only
 * way to let automation write again.
 */
export function LockToggle({ locked, onToggle, disabled }: LockToggleProps) {
  const { t } = useTranslation()
  const label = t(locked ? 'common.field_unlock' : 'common.field_lock')
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <span className="inline-flex">
          <Button
            variant="ghost"
            size="icon-xs"
            onClick={onToggle}
            disabled={disabled}
            aria-label={label}
            className={locked ? 'text-primary' : 'text-muted-foreground'}
          >
            {locked ? <Lock className="size-4" /> : <LockOpen className="size-4" />}
          </Button>
        </span>
      </TooltipTrigger>
      <TooltipContent>{label}</TooltipContent>
    </Tooltip>
  )
}
