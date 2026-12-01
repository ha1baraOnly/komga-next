import { useEffect } from 'react'
import { zodResolver } from '@hookform/resolvers/zod'
import { Controller, useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { z } from 'zod'

import { useUserMutations } from '@/api/userHooks'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { errorMessage } from '@/lib/errors'
import { USER_ROLES } from '@/lib/userRoles'

const schema = z.object({
  email: z.email('dialog.add_user.field_email_error'),
  password: z.string().min(6, 'claim.password_too_short'),
  roles: z.array(z.string()),
})

type FormValues = z.infer<typeof schema>

const DEFAULT_ROLES = ['FILE_DOWNLOAD', 'PAGE_STREAMING']

interface UserAddDialogProps {
  open: boolean
  onClose: () => void
}

export function UserAddDialog({ open, onClose }: UserAddDialogProps) {
  const { t } = useTranslation()
  const mutations = useUserMutations()
  const resetCreateMutation = mutations.create.reset
  const {
    register,
    control,
    handleSubmit,
    reset,
    formState: { errors },
  } = useForm<FormValues>({
    resolver: zodResolver(schema),
    defaultValues: { email: '', password: '', roles: DEFAULT_ROLES },
  })

  useEffect(() => {
    if (open) {
      reset({ email: '', password: '', roles: DEFAULT_ROLES })
      resetCreateMutation()
    }
  }, [open, reset, resetCreateMutation])

  const submit = handleSubmit((values) => {
    mutations.create.mutate(values, { onSuccess: onClose })
  })

  return (
    <Dialog open={open} onOpenChange={(next) => !next && onClose()}>
      <DialogContent className="sm:max-w-sm">
        <DialogHeader>
          <DialogTitle>{t('dialog.add_user.dialog_title')}</DialogTitle>
        </DialogHeader>
        <div className="flex flex-col gap-4 pt-1">
          {mutations.create.isError && (
            <Alert variant="destructive">
              <AlertDescription>{errorMessage(mutations.create.error, t('common.error'))}</AlertDescription>
            </Alert>
          )}
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="add-user-email">{t('dialog.add_user.field_email')}</Label>
            <Input id="add-user-email" {...register('email')} aria-invalid={Boolean(errors.email)} />
            {errors.email && (
              <p className="text-xs text-destructive">{t(errors.email.message ?? 'dialog.add_user.field_email_error')}</p>
            )}
          </div>
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="add-user-password">{t('dialog.add_user.field_password')}</Label>
            <Input
              id="add-user-password"
              {...register('password')}
              type="password"
              autoComplete="new-password"
              aria-invalid={Boolean(errors.password)}
            />
            {errors.password && (
              <p className="text-xs text-destructive">{t(errors.password.message ?? 'claim.password_too_short')}</p>
            )}
          </div>
          <div className="flex flex-col gap-2">
            <span className="text-xs font-medium text-muted-foreground">{t('common.roles')}</span>
            <Controller
              control={control}
              name="roles"
              render={({ field }) => (
                <div className="flex flex-col gap-2">
                  {USER_ROLES.map((role) => (
                    <div key={role} className="flex items-center gap-2">
                      <Checkbox
                        id={`add-role-${role}`}
                        checked={field.value.includes(role)}
                        onCheckedChange={(checked) =>
                          field.onChange(
                            checked === true
                              ? [...field.value, role]
                              : field.value.filter((value) => value !== role),
                          )
                        }
                      />
                      <Label htmlFor={`add-role-${role}`} className="font-normal">
                        {t(`user_roles.${role}`)}
                      </Label>
                    </div>
                  ))}
                </div>
              )}
            />
          </div>
        </div>
        <DialogFooter>
          <Button variant="ghost" onClick={onClose}>
            {t('dialog.add_user.button_cancel')}
          </Button>
          <Button onClick={() => void submit()} disabled={mutations.create.isPending}>
            {t('dialog.add_user.button_confirm')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
