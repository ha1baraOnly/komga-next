import { useState } from 'react'
import { KeyRound, Pencil, Plus, Shield, ShieldCheck, Trash2, User } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { useMe } from '@/api/authHooks'
import type { UserDto } from '@/api/types'
import {
  useAdminAuthenticationActivity,
  useLatestAuthenticationActivity,
  useUserMutations,
  useUsers,
} from '@/api/userHooks'
import { ConfirmationDialog } from '@/components/ConfirmationDialog'
import { EmptyState } from '@/components/EmptyState'
import { PaginationBar } from '@/components/PaginationBar'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Spinner } from '@/components/ui/spinner'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'
import { formatDateTime } from '@/lib/format'
import { escapeHtml } from '@/lib/html'
import { usePageSize, useUiStore } from '@/stores/uiStore'

import { PasswordChangeDialog } from '@/features/account/PasswordChangeDialog'

import { UserAddDialog } from './UserAddDialog'
import { UserEditDialog } from './UserEditDialog'
import { UserRestrictionsEditDialog } from './UserRestrictionsEditDialog'

export function SettingsUsers() {
  const { t } = useTranslation()
  const locale = useUiStore((state) => state.locale)
  const { data: me } = useMe()
  const users = useUsers()
  const mutations = useUserMutations()

  const [addOpen, setAddOpen] = useState(false)
  const [editUser, setEditUser] = useState<UserDto | undefined>()
  const [restrictionsUser, setRestrictionsUser] = useState<UserDto | undefined>()
  const [passwordUser, setPasswordUser] = useState<UserDto | undefined>()
  const [deleteUser, setDeleteUser] = useState<UserDto | undefined>()

  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = usePageSize('users')
  const activity = useAdminAuthenticationActivity({ page: page - 1, size: pageSize })

  return (
    <div className="flex flex-col gap-8">
      <div className="flex justify-end">
        <Button onClick={() => setAddOpen(true)}>
          <Plus className="size-4" />
          {t('dialog.add_user.dialog_title')}
        </Button>
      </div>

      {mutations.remove.isError && (
        <Alert variant="destructive">
          <AlertDescription>
            {mutations.remove.error instanceof Error ? mutations.remove.error.message : t('common.error')}
          </AlertDescription>
        </Alert>
      )}

      {users.isLoading ? (
        <div className="grid place-items-center py-16">
          <Spinner className="size-8" />
        </div>
      ) : (
        <div className="overflow-hidden rounded-lg border bg-card">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>{t('common.email')}</TableHead>
                <TableHead>{t('common.roles')}</TableHead>
                <TableHead>{t('settings_user.latest_activity_label')}</TableHead>
                <TableHead className="text-right" />
              </TableRow>
            </TableHeader>
            <TableBody>
              {(users.data ?? []).map((user) => (
                <UserRow
                  key={user.id}
                  user={user}
                  isSelf={user.id === me?.id}
                  locale={locale}
                  onEdit={() => setEditUser(user)}
                  onRestrictions={() => setRestrictionsUser(user)}
                  onPassword={() => setPasswordUser(user)}
                  onDelete={() => setDeleteUser(user)}
                />
              ))}
            </TableBody>
          </Table>
        </div>
      )}

      <div className="flex flex-col gap-4">
        <h3 className="text-base font-semibold">{t('users.authentication_activity')}</h3>
        {activity.isLoading ? (
          <div className="grid place-items-center py-12">
            <Spinner className="size-8" />
          </div>
        ) : !activity.data || activity.data.totalElements === 0 ? (
          <EmptyState title={t('common.nothing_to_show')} />
        ) : (
          <>
            <div className="overflow-hidden rounded-lg border bg-card">
              <Table>
                <TableHeader>
                  <TableRow className="[&>th]:whitespace-nowrap">
                    <TableHead>{t('authentication_activity.datetime')}</TableHead>
                    <TableHead>{t('authentication_activity.email')}</TableHead>
                    <TableHead>{t('authentication_activity.ip')}</TableHead>
                    <TableHead>{t('authentication_activity.user_agent')}</TableHead>
                    <TableHead>{t('authentication_activity.source')}</TableHead>
                    <TableHead>{t('authentication_activity.api_key')}</TableHead>
                    <TableHead>{t('authentication_activity.success')}</TableHead>
                    <TableHead>{t('authentication_activity.error')}</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {activity.data.content.map((entry, index) => (
                    <TableRow key={`${entry.dateTime}-${index}`}>
                      <TableCell>{formatDateTime(entry.dateTime, locale)}</TableCell>
                      <TableCell>{entry.email}</TableCell>
                      <TableCell>{entry.ip}</TableCell>
                      <TableCell className="max-w-[260px] truncate" title={entry.userAgent ?? ''}>
                        {entry.userAgent}
                      </TableCell>
                      <TableCell>{entry.source}</TableCell>
                      <TableCell>{entry.apiKeyComment}</TableCell>
                      <TableCell>
                        <Badge variant={entry.success ? 'success' : 'destructive'}>
                          {entry.success ? '✓' : '✕'}
                        </Badge>
                      </TableCell>
                      <TableCell>{entry.error}</TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </div>
            <PaginationBar
              page={page}
              totalPages={activity.data.totalPages}
              pageSize={pageSize}
              onPageChange={setPage}
              onPageSizeChange={(size) => {
                setPageSize(size)
                setPage(1)
              }}
            />
          </>
        )}
      </div>

      <UserAddDialog open={addOpen} onClose={() => setAddOpen(false)} />
      <UserEditDialog open={Boolean(editUser)} user={editUser} onClose={() => setEditUser(undefined)} />
      <UserRestrictionsEditDialog
        open={Boolean(restrictionsUser)}
        user={restrictionsUser}
        onClose={() => setRestrictionsUser(undefined)}
      />
      <PasswordChangeDialog
        open={Boolean(passwordUser)}
        userId={passwordUser?.id}
        onClose={() => setPasswordUser(undefined)}
      />
      <ConfirmationDialog
        open={Boolean(deleteUser)}
        title={t('dialog.delete_user.dialog_title')}
        description={
          <span
            dangerouslySetInnerHTML={{
              __html: t('dialog.delete_user.warning_html', { name: escapeHtml(deleteUser?.email ?? '') }),
            }}
          />
        }
        confirmLabel={t('dialog.delete_user.button_confirm')}
        destructive
        busy={mutations.remove.isPending}
        onConfirm={() => {
          if (!deleteUser) return
          mutations.remove.mutate(deleteUser.id, { onSuccess: () => setDeleteUser(undefined) })
        }}
        onClose={() => setDeleteUser(undefined)}
      />
    </div>
  )
}

interface UserRowProps {
  user: UserDto
  isSelf: boolean
  locale: string
  onEdit: () => void
  onRestrictions: () => void
  onPassword: () => void
  onDelete: () => void
}

function UserRow({ user, isSelf, locale, onEdit, onRestrictions, onPassword, onDelete }: UserRowProps) {
  const { t } = useTranslation()
  const latest = useLatestAuthenticationActivity(user.id)
  const isAdmin = user.roles.includes('ADMIN')

  return (
    <TableRow>
      <TableCell>
        <div className="flex items-center gap-2">
          {isAdmin ? (
            <ShieldCheck className="size-4 shrink-0 text-primary" />
          ) : (
            <User className="size-4 shrink-0 text-muted-foreground" />
          )}
          <span className="text-sm">{user.email}</span>
        </div>
      </TableCell>
      <TableCell>
        <div className="flex flex-wrap gap-1">
          {user.roles.map((role) => (
            <Badge key={role} variant="outline">
              {t(`user_roles.${role}`, role)}
            </Badge>
          ))}
        </div>
      </TableCell>
      <TableCell>
        <span className="text-sm text-muted-foreground">
          {latest.data
            ? t('settings_user.latest_activity', { date: formatDateTime(latest.data.dateTime, locale) })
            : t('settings_user.no_recent_activity')}
        </span>
      </TableCell>
      <TableCell className="text-right">
        <div className="inline-flex items-center gap-0.5">
          <Tooltip>
            <TooltipTrigger asChild>
              <span>
                <Button
                  variant="ghost"
                  size="icon-sm"
                  aria-label={t('settings_user.edit_restrictions')}
                  disabled={isAdmin}
                  onClick={onRestrictions}
                >
                  <Shield className="size-4" />
                </Button>
              </span>
            </TooltipTrigger>
            <TooltipContent>{t('settings_user.edit_restrictions')}</TooltipContent>
          </Tooltip>
          <Tooltip>
            <TooltipTrigger asChild>
              <Button
                variant="ghost"
                size="icon-sm"
                aria-label={t('settings_user.change_password')}
                onClick={onPassword}
              >
                <KeyRound className="size-4" />
              </Button>
            </TooltipTrigger>
            <TooltipContent>{t('settings_user.change_password')}</TooltipContent>
          </Tooltip>
          <Tooltip>
            <TooltipTrigger asChild>
              <span>
                <Button
                  variant="ghost"
                  size="icon-sm"
                  aria-label={t('settings_user.edit_user')}
                  disabled={isSelf}
                  onClick={onEdit}
                >
                  <Pencil className="size-4" />
                </Button>
              </span>
            </TooltipTrigger>
            <TooltipContent>{t('settings_user.edit_user')}</TooltipContent>
          </Tooltip>
          <Tooltip>
            <TooltipTrigger asChild>
              <span>
                <Button
                  variant="ghost"
                  size="icon-sm"
                  className="text-destructive hover:text-destructive"
                  aria-label={t('menu.delete')}
                  disabled={isSelf}
                  onClick={onDelete}
                >
                  <Trash2 className="size-4" />
                </Button>
              </span>
            </TooltipTrigger>
            <TooltipContent>{t('menu.delete')}</TooltipContent>
          </Tooltip>
        </div>
      </TableCell>
    </TableRow>
  )
}
