import { useTranslation } from 'react-i18next'

import { useMetrics } from '@/api/adminHooks'
import type { MetricDto } from '@/api/types'
import { Card, CardContent } from '@/components/ui/card'
import { Progress } from '@/components/ui/progress'
import { Spinner } from '@/components/ui/spinner'
import { formatBytes } from '@/lib/format'

const METRICS = [
  'komga.tasks.execution',
  'komga.series',
  'komga.books',
  'komga.collections',
  'komga.readlists',
  'komga.sidecars',
  'komga.books.filesize',
  'process.uptime',
] as const

function value(metric: MetricDto | undefined, statistic = 'VALUE'): number | undefined {
  return metric?.measurements.find((measurement) => measurement.statistic === statistic)?.value
}

export function MetricsView() {
  const { t } = useTranslation()
  const results = useMetrics(METRICS)
  const metrics = Object.fromEntries(METRICS.map((name, index) => [name, results[index]])) as Record<
    (typeof METRICS)[number],
    ReturnType<typeof useMetrics>[number]
  >
  const loading = results.some((result) => result.isLoading)
  const tasks = metrics['komga.tasks.execution'].data
  const uptime = value(metrics['process.uptime'].data)

  return (
    <div className="flex flex-col gap-6">
      {loading ? (
        <div className="grid place-items-center py-16">
          <Spinner className="size-8" />
        </div>
      ) : (
        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3">
          <Card>
            <CardContent className="pt-6">
              <h3 className="text-sm font-medium text-muted-foreground">{t('metrics.tasks_executed')}</h3>
              <p className="mt-2 text-2xl font-bold">{value(tasks, 'COUNT') ?? 0}</p>
              <DividerBar value={value(tasks, 'COUNT') ?? 0} max={Math.max(value(tasks, 'COUNT') ?? 0, 1)} />
            </CardContent>
          </Card>

          <Card>
            <CardContent className="pt-6">
              <h3 className="text-sm font-medium text-muted-foreground">{t('metrics.tasks_total_time')}</h3>
              <p className="mt-2 text-2xl font-bold">{Math.round(value(tasks, 'TOTAL_TIME') ?? 0)} s</p>
            </CardContent>
          </Card>

          <Card>
            <CardContent className="pt-6">
              <h3 className="text-sm font-medium text-muted-foreground">{t('common.disk_space')}</h3>
              <p className="mt-2 text-2xl font-bold">{formatBytes(value(metrics['komga.books.filesize'].data) ?? 0)}</p>
            </CardContent>
          </Card>

          <MetricCard title={t('history.header.series')} metric={metrics['komga.series'].data} />
          <MetricCard title={t('common.books')} metric={metrics['komga.books'].data} />
          <MetricCard title={t('common.collections')} metric={metrics['komga.collections'].data} />
          <MetricCard title={t('common.readlists')} metric={metrics['komga.readlists'].data} />
          <MetricCard title={t('common.sidecars')} metric={metrics['komga.sidecars'].data} />
          {uptime !== undefined && (
            <Card>
              <CardContent className="pt-6">
                <h3 className="text-sm font-medium text-muted-foreground">{t('admin.uptime')}</h3>
                <p className="mt-2 text-2xl font-bold">{formatDuration(uptime)}</p>
              </CardContent>
            </Card>
          )}
        </div>
      )}
    </div>
  )
}

function MetricCard({ title, metric }: { title: string; metric: MetricDto | undefined }) {
  const count = value(metric) ?? 0
  return (
    <Card>
      <CardContent className="pt-6">
        <h3 className="text-sm font-medium text-muted-foreground">{title}</h3>
        <p className="mt-2 text-2xl font-bold">{Math.round(count)}</p>
      </CardContent>
    </Card>
  )
}

function DividerBar({ value, max }: { value: number; max: number }) {
  return <Progress value={Math.min(100, (value / max) * 100)} className="mt-3" />
}

function formatDuration(seconds: number): string {
  const total = Math.floor(seconds)
  const days = Math.floor(total / 86400)
  const hours = Math.floor((total % 86400) / 3600)
  const minutes = Math.floor((total % 3600) / 60)
  if (days > 0) return `${days}d ${hours}h`
  if (hours > 0) return `${hours}h ${minutes}m`
  return `${minutes}m`
}
