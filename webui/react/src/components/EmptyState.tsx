import type { ReactNode } from 'react'
import { Inbox } from 'lucide-react'

interface EmptyStateProps {
  icon?: ReactNode
  title: string
  subtitle?: string
  action?: ReactNode
}

export function EmptyState({ icon, title, subtitle, action }: EmptyStateProps) {
  return (
    <div className="flex flex-col items-center gap-4 py-16 text-center">
      <div className="grid size-[88px] place-items-center rounded-[28px] bg-card text-muted-foreground [&_svg]:size-11">
        {icon ?? <Inbox />}
      </div>
      {/* The title stays available to screen readers but is not shown visually:
          a bare icon reads as "empty" without repeating the obvious in text. */}
      <h3 className="sr-only">{title}</h3>
      {subtitle && <p className="max-w-md text-sm text-muted-foreground">{subtitle}</p>}
      {action}
    </div>
  )
}
