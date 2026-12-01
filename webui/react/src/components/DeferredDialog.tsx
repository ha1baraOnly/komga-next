import { Suspense, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { Dialog, DialogContent, DialogTitle } from '@/components/ui/dialog'
import { Spinner } from '@/components/ui/spinner'

/** Keep closed dialogs out of the render tree so their lazy modules stay unloaded. */
export function DeferredDialog({
  open,
  onClose,
  children,
}: {
  open: boolean
  onClose: () => void
  children: ReactNode
}) {
  const { t } = useTranslation()
  if (!open) return null
  return (
    <Suspense
      fallback={
        <Dialog open onOpenChange={(next) => !next && onClose()}>
          <DialogContent className="sm:max-w-xs" showCloseButton={false}>
            <DialogTitle className="sr-only">{t('common.loading')}</DialogTitle>
            <div className="flex items-center gap-3" role="status">
              <Spinner className="size-6" />
              <span className="text-sm">{t('common.loading')}</span>
            </div>
          </DialogContent>
        </Dialog>
      }
    >
      {children}
    </Suspense>
  )
}
