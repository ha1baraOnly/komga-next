import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { useMyAuthenticationActivity } from '@/api/accountHooks'
import { EmptyState } from '@/components/EmptyState'
import { PaginationBar } from '@/components/PaginationBar'
import { Badge } from '@/components/ui/badge'
import { Spinner } from '@/components/ui/spinner'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { formatDateTime } from '@/lib/format'
import { usePageSize, useUiStore } from '@/stores/uiStore'

export function ActivityView() {
  const { t } = useTranslation()
  const locale = useUiStore((state) => state.locale)
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = usePageSize('activity')
  const activity = useMyAuthenticationActivity({ page: page - 1, size: pageSize })

  return (
    <div className="flex flex-col gap-6">
      {activity.isLoading ? (
        <div className="grid place-items-center py-16">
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
                    <TableCell className="max-w-[240px] truncate" title={entry.userAgent ?? ''}>
                      {entry.userAgent}
                    </TableCell>
                    <TableCell>{entry.source}</TableCell>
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
  )
}
