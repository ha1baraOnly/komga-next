import { useEffect } from 'react'
import { Controller, useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import type { UserDto } from '@/api/types'
import { useUserMutations } from '@/api/userHooks'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Label } from '@/components/ui/label'
import { errorMessage } from '@/lib/errors'
import { USER_ROLES } from '@/lib/userRoles'

type FormValues = { roles: string[] }

interface UserEditDialogProps {
  open: boolean
  user: UserDto | undefined
  onClose: () => void
}

export function UserEditDialog({ open, user, onClose }: UserEditDialogProps) {
  const { t } = useTranslation()
  const mutations = useUserMutations()
  const resetUpdateMutation = mutations.update.reset
  const { control, handleSubmit, reset } = useForm<FormValues>({ defaultValues: { roles: [] } })

  useEffect(() => {
    if (open && user) {
      reset({ roles: user.roles })
      resetUpdateMutation()
    }
  }, [open, user, reset, resetUpdateMutation])

  const submit = handleSubmit((values) => {
    if (!user) return
    mutations.update.mutate({ userId: user.id, request: { roles: values.roles } }, { onSuccess: onClose })
  })

  return (
    <Dialog open={open} onOpenChange={(next) => !next && onClose()}>
      <DialogContent className="sm:max-w-sm">
        <DialogHeader>
          <DialogTitle>{t('dialog.edit_user.dialog_title')}</DialogTitle>
        </DialogHeader>
        <div className="flex flex-col gap-3 pt-1">
          {mutations.update.isError && (
            <Alert variant="destructive">
              <AlertDescription>{errorMessage(mutations.update.error, t('common.error'))}</AlertDescription>
            </Alert>
          )}
          <p className="text-sm text-muted-foreground">
            {t('dialog.edit_user.label_roles_for', { name: user?.email ?? '' })}
          </p>
          <Controller
            control={control}
            name="roles"
            render={({ field }) => (
              <div className="flex flex-col gap-2">
                {USER_ROLES.map((role) => (
                  <div key={role} className="flex items-center gap-2">
                    <Checkbox
                      id={`edit-role-${role}`}
                      checked={field.value.includes(role)}
                      onCheckedChange={(checked) =>
                        field.onChange(
                          checked === true
                            ? [...field.value, role]
                            : field.value.filter((value) => value !== role),
                        )
                      }
                    />
                    <Label htmlFor={`edit-role-${role}`} className="font-normal">
                      {t(`user_roles.${role}`)}
                    </Label>
                  </div>
                ))}
              </div>
            )}
          />
        </div>
        <DialogFooter>
          <Button variant="ghost" onClick={onClose}>
            {t('dialog.edit_user.button_cancel')}
          </Button>
          <Button onClick={() => void submit()} disabled={mutations.update.isPending}>
            {t('dialog.edit_user.button_confirm')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
