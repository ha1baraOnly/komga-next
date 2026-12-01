import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { cn } from '@/lib/utils'

interface ReadMoreProps {
  text: string
  collapsedLength?: number
  className?: string
  textClassName?: string
}

export function ReadMore({ text, collapsedLength = 320, className, textClassName }: ReadMoreProps) {
  const { t } = useTranslation()
  const [expanded, setExpanded] = useState(false)
  if (!text) return null
  const collapsible = text.length > collapsedLength
  const shown = !collapsible || expanded ? text : `${text.slice(0, collapsedLength).trimEnd()}…`
  return (
    <div className={className}>
      <p className={cn('whitespace-pre-wrap text-sm leading-relaxed text-foreground/80', textClassName)}>{shown}</p>
      {collapsible && (
        <Button variant="link" size="sm" className="mt-1 h-auto px-0 text-xs" onClick={() => setExpanded((value) => !value)}>
          {expanded ? t('read_more.less') : t('read_more.more')}
        </Button>
      )}
    </div>
  )
}
