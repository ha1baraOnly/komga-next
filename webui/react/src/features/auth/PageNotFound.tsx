import { useTranslation } from 'react-i18next'
import { Link as RouterLink } from 'react-router'

import { Button } from '@/components/ui/button'

export function PageNotFound() {
  const { t } = useTranslation()

  return (
    <main className="grid min-h-dvh place-items-center bg-background p-6">
      <div className="flex flex-col items-center gap-4 text-center">
        <p className="text-4xl font-bold tracking-tight text-primary" aria-hidden>
          404
        </p>
        <h1 className="text-lg font-semibold text-foreground">{t('notfound.title')}</h1>
        <p className="text-sm text-muted-foreground">{t('notfound.description')}</p>
        <Button asChild>
          <RouterLink to="/">{t('common.back_home')}</RouterLink>
        </Button>
      </div>
    </main>
  )
}
