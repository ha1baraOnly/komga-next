import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { urls } from '@/lib/urls'

/** Explicit recovery also handles a lazy chunk removed by a server update. */
export function RouteErrorBoundary() {
  const { t } = useTranslation()
  return (
    <main className="grid min-h-dvh place-items-center bg-background p-6">
      <div className="flex max-w-md flex-col items-center gap-4 text-center">
        <h1 className="text-2xl font-semibold tracking-tight text-foreground">{t('page_load_error.title')}</h1>
        <p className="text-sm text-muted-foreground">{t('page_load_error.description')}</p>
        <Button onClick={() => window.location.reload()}>{t('page_load_error.reload')}</Button>
        <Button variant="ghost" asChild>
          <a href={urls.base}>{t('common.back_home')}</a>
        </Button>
      </div>
    </main>
  )
}
