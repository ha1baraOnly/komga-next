import { useEffect } from 'react'
import { zodResolver } from '@hookform/resolvers/zod'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { z } from 'zod'

import { useChangeMyPasswordMutation, useSetUserPasswordMutation } from '@/api/accountHooks'
import { useMe } from '@/api/authHooks'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { errorMessage } from '@/lib/errors'

function buildSchema(self: boolean) {
  return z
    .object({
      oldPassword: self ? z.string().min(1, 'validation.required') : z.string(),
      newPassword: z.string().min(6, 'claim.password_too_short'),
      repeatPassword: z.string().min(1, 'validation.required'),
    })
    .refine((values) => values.newPassword === values.repeatPassword, {
      path: ['repeatPassword'],
      message: 'dialog.password_change.field_repeat_password_error',
    })
}

type FormValues = z.infer<ReturnType<typeof buildSchema>>

interface PasswordChangeDialogProps {
  open: boolean
  userId: string | undefined
  onClose: () => void
}

export function PasswordChangeDialog({ open, userId, onClose }: PasswordChangeDialogProps) {
  const { t } = useTranslation()
  const { data: me } = useMe()
  const self = Boolean(userId && me?.id === userId)
  const selfMutation = useChangeMyPasswordMutation()
  const userMutation = useSetUserPasswordMutation(userId)
  const mutation = self ? selfMutation : userMutation
  const {
    register,
    handleSubmit,
    reset,
    formState: { errors },
  } = useForm<FormValues>({
    resolver: zodResolver(buildSchema(self)),
    defaultValues: { oldPassword: '', newPassword: '', repeatPassword: '' },
  })

  useEffect(() => {
    if (open) reset({ oldPassword: '', newPassword: '', repeatPassword: '' })
  }, [open, reset])

  const submit = handleSubmit((values) => {
    if (self) {
      selfMutation.mutate(
        { oldPassword: values.oldPassword, newPassword: values.newPassword },
        { onSuccess: onClose },
      )
      return
    }
    userMutation.mutate({ password: values.newPassword }, { onSuccess: onClose })
  })

  return (
    <Dialog open={open} onOpenChange={(next) => !next && onClose()}>
      <DialogContent className="sm:max-w-sm">
        <DialogHeader>
          <DialogTitle>{t('dialog.password_change.dialog_title')}</DialogTitle>
        </DialogHeader>
        <div className="flex flex-col gap-4 pt-1">
          {mutation.isError && (
            <Alert variant="destructive">
              <AlertDescription>{errorMessage(mutation.error, t('common.error'))}</AlertDescription>
            </Alert>
          )}
          {self && (
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="pw-old">{t('common.password')}</Label>
              <Input
                id="pw-old"
                {...register('oldPassword')}
                type="password"
                // eslint-disable-next-line jsx-a11y/no-autofocus -- The opened self-service dialog starts with the current password.
                autoFocus
                aria-invalid={Boolean(errors.oldPassword)}
              />
              {errors.oldPassword && (
                <p className="text-xs text-destructive">{t(errors.oldPassword.message ?? 'common.error')}</p>
              )}
            </div>
          )}
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="pw-new">{t('dialog.password_change.field_new_password')}</Label>
            <Input
              id="pw-new"
              {...register('newPassword')}
              type="password"
              // eslint-disable-next-line jsx-a11y/no-autofocus -- The opened admin reset dialog starts with the new password.
              autoFocus={!self}
              aria-invalid={Boolean(errors.newPassword)}
            />
            {errors.newPassword && (
              <p className="text-xs text-destructive">{t('dialog.password_change.field_new_password_error')}</p>
            )}
          </div>
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="pw-repeat">{t('dialog.password_change.field_repeat_password')}</Label>
            <Input
              id="pw-repeat"
              {...register('repeatPassword')}
              type="password"
              aria-invalid={Boolean(errors.repeatPassword)}
            />
            {errors.repeatPassword && (
              <p className="text-xs text-destructive">{t('dialog.password_change.field_repeat_password_error')}</p>
            )}
          </div>
        </div>
        <DialogFooter>
          <Button variant="ghost" onClick={onClose}>
            {t('dialog.password_change.button_cancel')}
          </Button>
          <Button onClick={() => void submit()} disabled={mutation.isPending}>
            {t('dialog.password_change.button_confirm')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
