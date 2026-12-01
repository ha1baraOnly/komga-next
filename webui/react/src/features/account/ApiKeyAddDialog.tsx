import { useEffect, useState } from 'react'
import { zodResolver } from '@hookform/resolvers/zod'
import { Copy } from 'lucide-react'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { z } from 'zod'

import { useApiKeyMutations } from '@/api/accountHooks'
import type { ApiKeyDto } from '@/api/types'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'
import { errorMessage } from '@/lib/errors'

const schema = z.object({ comment: z.string().trim().min(1) })
type FormValues = z.infer<typeof schema>

interface ApiKeyAddDialogProps {
  open: boolean
  onClose: () => void
}

export function ApiKeyAddDialog({ open, onClose }: ApiKeyAddDialogProps) {
  const { t } = useTranslation()
  const mutations = useApiKeyMutations()
  const [created, setCreated] = useState<ApiKeyDto | null>(null)
  const [copied, setCopied] = useState(false)
  const {
    register,
    handleSubmit,
    reset,
    formState: { errors },
  } = useForm<FormValues>({ resolver: zodResolver(schema), defaultValues: { comment: '' } })

  useEffect(() => {
    if (open) {
      setCreated(null)
      setCopied(false)
      reset({ comment: '' })
    }
  }, [open, reset])

  const submit = handleSubmit((values) => {
    mutations.create.mutate(values, { onSuccess: (apiKey) => setCreated(apiKey) })
  })

  const copy = async () => {
    if (!created) return
    await navigator.clipboard.writeText(created.key)
    setCopied(true)
    window.setTimeout(() => setCopied(false), 2000)
  }

  return (
    <Dialog open={open} onOpenChange={(next) => !next && onClose()}>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>{t('dialog.add_api_key.dialog_title')}</DialogTitle>
        </DialogHeader>
        <div className="flex flex-col gap-4 pt-1">
          <p className="text-sm text-muted-foreground">{t('dialog.add_api_key.context')}</p>
          {mutations.create.isError && (
            <Alert variant="destructive">
              <AlertDescription>{errorMessage(mutations.create.error, t('common.error'))}</AlertDescription>
            </Alert>
          )}
          {!created ? (
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="api-key-comment">{t('dialog.add_api_key.field_comment')}</Label>
              <Input
                id="api-key-comment"
                {...register('comment')}
                aria-invalid={Boolean(errors.comment)}
                // eslint-disable-next-line jsx-a11y/no-autofocus -- Naming the key is the first action in the opened dialog.
                autoFocus
              />
              <p className={errors.comment ? 'text-xs text-destructive' : 'text-xs text-muted-foreground'}>
                {errors.comment ? t('common.required') : t('dialog.add_api_key.field_comment_hint')}
              </p>
            </div>
          ) : (
            <div className="flex flex-col gap-2">
              <Alert variant="info">
                <AlertDescription>{t('dialog.add_api_key.info_copy')}</AlertDescription>
              </Alert>
              <div className="flex items-center gap-2 rounded-md border bg-muted/40 px-3 py-2">
                <code className="flex-1 break-all font-mono text-sm">{created.key}</code>
                <Tooltip open={copied ? true : undefined}>
                  <TooltipTrigger asChild>
                    <Button variant="ghost" size="icon-sm" aria-label={t('common.copied')} onClick={() => void copy()}>
                      <Copy className="size-4" />
                    </Button>
                  </TooltipTrigger>
                  {copied && <TooltipContent>{t('common.copied')}</TooltipContent>}
                </Tooltip>
              </div>
            </div>
          )}
        </div>
        <DialogFooter>
          <Button variant="ghost" onClick={onClose}>
            {t('common.close')}
          </Button>
          {!created && (
            <Button onClick={() => void submit()} disabled={mutations.create.isPending}>
              {t('dialog.add_api_key.button_confirm')}
            </Button>
          )}
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
