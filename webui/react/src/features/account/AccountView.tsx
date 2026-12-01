import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { useMe } from '@/api/authHooks'
import { FullPageLoader } from '@/components/FullPageLoader'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'

import { PasswordChangeDialog } from './PasswordChangeDialog'

export function AccountView() {
  const { t } = useTranslation()
  const { data: user, isLoading } = useMe()
  const [passwordOpen, setPasswordOpen] = useState(false)

  if (isLoading || !user) return <FullPageLoader />

  return (
    <div className="flex max-w-[720px] flex-col gap-6">
      <div className="flex flex-col gap-1.5">
        <Label htmlFor="account-email">{t('common.email')}</Label>
        <Input id="account-email" value={user.email} readOnly />
      </div>

      <div className="flex flex-col gap-2">
        <span className="text-xs font-medium uppercase tracking-wide text-muted-foreground">
          {t('common.roles')}
        </span>
        <div className="flex flex-wrap gap-2">
          {(user.roles.length > 0 ? user.roles : ['USER']).map((role) => (
            <Badge key={role} variant="secondary">
              {t(`user_roles.${role}`, role)}
            </Badge>
          ))}
        </div>
      </div>

      <div>
        <Button onClick={() => setPasswordOpen(true)}>
          {t('account_settings.change_password')}
        </Button>
      </div>

      <PasswordChangeDialog open={passwordOpen} userId={user.id} onClose={() => setPasswordOpen(false)} />
    </div>
  )
}
