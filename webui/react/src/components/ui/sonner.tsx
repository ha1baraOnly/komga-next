import { Toaster as Sonner, type ToasterProps } from 'sonner'

import { useResolvedTheme } from '@/app/systemSync'

export function Toaster(props: ToasterProps) {
  const theme = useResolvedTheme()

  return (
    <Sonner
      theme={theme}
      position="bottom-center"
      toastOptions={{
        classNames: {
          toast:
            'rounded-2xl border border-border bg-popover text-popover-foreground shadow-(--komga-elevation-2) text-sm font-medium',
          description: 'text-muted-foreground',
          actionButton: 'bg-primary text-primary-foreground rounded-full',
          cancelButton: 'bg-muted text-muted-foreground rounded-full',
        },
      }}
      {...props}
    />
  )
}
