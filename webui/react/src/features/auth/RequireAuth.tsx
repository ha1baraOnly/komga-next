import { useTranslation } from 'react-i18next'
import { Navigate, Outlet, useLocation } from 'react-router'

import { useMe } from '@/api/authHooks'
import { FullPageLoader } from '@/components/FullPageLoader'
import { Button } from '@/components/ui/button'
import { isUnauthorized } from '@/lib/errors'

export function RequireAuth() {
  const { t } = useTranslation()
  const location = useLocation()
  const { data: user, isLoading, isError, error, refetch } = useMe()

  if (isLoading) return <FullPageLoader />

  if (isError) {
    if (isUnauthorized(error)) {
      const redirect = encodeURIComponent(`${location.pathname}${location.search}`)
      return <Navigate to={`/login?redirect=${redirect}`} replace />
    }
    return (
      <div className="mt-16 flex flex-col items-center gap-4 p-8 text-center">
        <h2 className="text-lg font-medium text-foreground">{t('common.error')}</h2>
        <p className="text-sm text-muted-foreground">{error instanceof Error ? error.message : t('auth.failed')}</p>
        <Button onClick={() => void refetch()}>{t('common.retry')}</Button>
      </div>
    )
  }

  if (!user) {
    const redirect = encodeURIComponent(`${location.pathname}${location.search}`)
    return <Navigate to={`/login?redirect=${redirect}`} replace />
  }

  return <Outlet />
}
