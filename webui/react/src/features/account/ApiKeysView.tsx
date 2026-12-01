import { useState } from 'react'
import { Plus, RefreshCw, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { useApiKeyMutations, useApiKeys, useSyncPointMutation } from '@/api/accountHooks'
import type { ApiKeyDto } from '@/api/types'
import { ConfirmationDialog } from '@/components/ConfirmationDialog'
import { EmptyState } from '@/components/EmptyState'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Separator } from '@/components/ui/separator'
import { Spinner } from '@/components/ui/spinner'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'
import { errorMessage } from '@/lib/errors'
import { formatDateTime } from '@/lib/format'
import { useUiStore } from '@/stores/uiStore'

import { ApiKeyAddDialog } from './ApiKeyAddDialog'

export function ApiKeysView() {
  const { t } = useTranslation()
  const locale = useUiStore((state) => state.locale)
  const keys = useApiKeys()
  const mutations = useApiKeyMutations()
  const syncPoints = useSyncPointMutation()
  const [addOpen, setAddOpen] = useState(false)
  const [deleting, setDeleting] = useState<ApiKeyDto | null>(null)
  const [syncing, setSyncing] = useState<ApiKeyDto | null>(null)

  return (
    <div className="flex max-w-[900px] flex-col gap-6">
      <div className="flex items-center justify-end gap-4">
        <Button onClick={() => setAddOpen(true)}>
          <Plus className="size-4" />
          {t('account_settings.api_key.generate_api_key')}
        </Button>
      </div>

      {(mutations.remove.isError || syncPoints.isError) && (
        <Alert variant="destructive">
          <AlertDescription>{errorMessage(mutations.remove.error ?? syncPoints.error, t('common.error'))}</AlertDescription>
        </Alert>
      )}

      {keys.isLoading ? (
        <div className="grid place-items-center py-16">
          <Spinner className="size-8" />
        </div>
      ) : !keys.data || keys.data.length === 0 ? (
        <EmptyState
          title={t('account_settings.api_key.no_keys')}
          action={
            <Button onClick={() => setAddOpen(true)}>
              {t('account_settings.api_key.generate_api_key')}
            </Button>
          }
        />
      ) : (
        <div className="rounded-lg border bg-card">
          {keys.data.map((apiKey, index) => (
            <div key={apiKey.id}>
              <div className="flex items-center gap-4 p-4">
                <div className="min-w-0 flex-1">
                  <p className="text-base">{apiKey.comment}</p>
                  <p className="text-xs text-muted-foreground">
                    {t('account_settings.api_key.created_date', { date: formatDateTime(apiKey.createdDate, locale) })}
                  </p>
                </div>
                <Tooltip>
                  <TooltipTrigger asChild>
                    <Button
                      variant="ghost"
                      size="icon-sm"
                      aria-label={t('account_settings.api_key.force_kobo_sync')}
                      onClick={() => setSyncing(apiKey)}
                    >
                      <RefreshCw className="size-4" />
                    </Button>
                  </TooltipTrigger>
                  <TooltipContent>{t('account_settings.api_key.force_kobo_sync')}</TooltipContent>
                </Tooltip>
                <Tooltip>
                  <TooltipTrigger asChild>
                    <Button
                      variant="ghost"
                      size="icon-sm"
                      aria-label={t('common.delete')}
                      onClick={() => setDeleting(apiKey)}
                    >
                      <Trash2 className="size-4" />
                    </Button>
                  </TooltipTrigger>
                  <TooltipContent>{t('common.delete')}</TooltipContent>
                </Tooltip>
              </div>
              {index !== keys.data!.length - 1 && <Separator />}
            </div>
          ))}
        </div>
      )}

      <ApiKeyAddDialog open={addOpen} onClose={() => setAddOpen(false)} />

      <ConfirmationDialog
        open={Boolean(deleting)}
        title={t('dialog.delete_apikey.dialog_title')}
        description={t('dialog.delete_apikey.confirm_delete', { name: deleting?.comment ?? '' })}
        confirmLabel={t('dialog.delete_apikey.button_confirm')}
        destructive
        busy={mutations.remove.isPending}
        onClose={() => setDeleting(null)}
        onConfirm={() => {
          if (!deleting) return
          mutations.remove.mutate(deleting.id, { onSuccess: () => setDeleting(null) })
        }}
      />

      <ConfirmationDialog
        open={Boolean(syncing)}
        title={t('dialog.force_kobo_sync.dialog_title')}
        description={t('dialog.force_kobo_sync.warning_html', { name: syncing?.comment ?? '' })}
        confirmLabel={t('common.i_understand')}
        busy={syncPoints.isPending}
        onClose={() => setSyncing(null)}
        onConfirm={() => {
          if (!syncing) return
          syncPoints.mutate(syncing.id, { onSuccess: () => setSyncing(null) })
        }}
      />
    </div>
  )
}
