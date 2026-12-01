import { useTranslation } from 'react-i18next'

import { Spinner } from '@/components/ui/spinner'

export function FullPageLoader({ label }: { label?: string }) {
  const { t } = useTranslation()
  return (
    <div className="grid min-h-dvh place-items-center bg-background">
      <div className="flex flex-col items-center gap-4">
        <Spinner className="size-9" />
        <p className="text-sm text-muted-foreground">{label ?? t('common.loading')}</p>
      </div>
    </div>
  )
}
