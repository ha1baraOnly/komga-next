import { useEffect } from 'react'
import { useTranslation } from 'react-i18next'
import { Link as RouterLink, useNavigate } from 'react-router'

import { EmptyState } from '@/components/EmptyState'
import { Button } from '@/components/ui/button'
import { useLibraryPinning } from '@/hooks/useLibraryPinning'

export function NoPinnedLibraries() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const pinning = useLibraryPinning()

  useEffect(() => {
    if (pinning.ready && pinning.pinned.length > 0) {
      navigate('/', { replace: true })
    }
  }, [pinning.ready, pinning.pinned.length, navigate])

  return (
    <div className="py-12">
      <EmptyState
        title={t('no_libraries_pinned.title')}
        subtitle={t('no_libraries_pinned.subtitle')}
        action={
          <Button asChild>
            <RouterLink to="/libraries/all">{t('common.all_libraries')}</RouterLink>
          </Button>
        }
      />
    </div>
  )
}
