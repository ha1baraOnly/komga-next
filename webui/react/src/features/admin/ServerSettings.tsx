import { useEffect, useState } from 'react'
import { zodResolver } from '@hookform/resolvers/zod'
import { Controller, useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { z } from 'zod'

import { useServerSettings, useServerSettingsMutation } from '@/api/settingsHooks'
import type { SettingsDto, SettingsUpdateDto, ThumbnailSize } from '@/api/types'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Spinner } from '@/components/ui/spinner'
import { errorMessage } from '@/lib/errors'

const THUMBNAIL_SIZES: ThumbnailSize[] = ['DEFAULT', 'MEDIUM', 'LARGE', 'XLARGE']

const schema = z.object({
  deleteEmptyCollections: z.boolean(),
  deleteEmptyReadLists: z.boolean(),
  rememberMeDurationDays: z.number().int().min(1, 'validation.one_or_more'),
  taskPoolSize: z.number().int().min(1, 'validation.one_or_more'),
  thumbnailSize: z.enum(['DEFAULT', 'MEDIUM', 'LARGE', 'XLARGE']),
})

type FormValues = z.infer<typeof schema>

function toForm(settings: SettingsDto): FormValues {
  return {
    deleteEmptyCollections: settings.deleteEmptyCollections,
    deleteEmptyReadLists: settings.deleteEmptyReadLists,
    rememberMeDurationDays: settings.rememberMeDurationDays,
    taskPoolSize: settings.taskPoolSize,
    thumbnailSize: settings.thumbnailSize,
  }
}

function toPatch(values: FormValues, settings: SettingsDto): SettingsUpdateDto {
  const patch: SettingsUpdateDto = {}
  if (values.deleteEmptyCollections !== settings.deleteEmptyCollections)
    patch.deleteEmptyCollections = values.deleteEmptyCollections
  if (values.deleteEmptyReadLists !== settings.deleteEmptyReadLists) patch.deleteEmptyReadLists = values.deleteEmptyReadLists
  if (values.rememberMeDurationDays !== settings.rememberMeDurationDays)
    patch.rememberMeDurationDays = values.rememberMeDurationDays
  if (values.taskPoolSize !== settings.taskPoolSize) patch.taskPoolSize = values.taskPoolSize
  if (values.thumbnailSize !== settings.thumbnailSize) patch.thumbnailSize = values.thumbnailSize
  return patch
}

export function ServerSettings() {
  const { t } = useTranslation()
  const settings = useServerSettings()
  const mutation = useServerSettingsMutation()
  const [saved, setSaved] = useState(false)
  const {
    control,
    register,
    handleSubmit,
    reset,
    formState: { errors, isDirty },
  } = useForm<FormValues>({ resolver: zodResolver(schema) })

  useEffect(() => {
    if (settings.data) reset(toForm(settings.data))
  }, [settings.data, reset])

  useEffect(() => {
    if (isDirty) setSaved(false)
  }, [isDirty])

  const submit = handleSubmit((values) => {
    if (!settings.data) return
    setSaved(false)
    mutation.mutate(toPatch(values, settings.data), {
      onSuccess: () => {
        setSaved(true)
        reset(values)
      },
    })
  })

  if (settings.isLoading) {
    return (
      <div className="grid place-items-center py-16">
        <Spinner className="size-8" />
      </div>
    )
  }

  if (settings.isError || !settings.data) {
    return (
      <Alert variant="destructive">
        <AlertDescription>{errorMessage(settings.error, t('common.error'))}</AlertDescription>
      </Alert>
    )
  }

  const current = settings.data

  return (
    <div className="flex max-w-[760px] flex-col gap-6">
      {mutation.isError && (
        <Alert variant="destructive">
          <AlertDescription>{errorMessage(mutation.error, t('common.error'))}</AlertDescription>
        </Alert>
      )}
      {saved && (
        <Alert variant="success">
          <AlertDescription>{t('admin.settings_saved')}</AlertDescription>
        </Alert>
      )}

      <form className="flex flex-col gap-4" onSubmit={(event) => void submit(event)} noValidate>
        <div className="flex max-w-[280px] flex-col gap-1.5">
          <Label htmlFor="thumbnail-size">{t('server_settings.label_thumbnail_size')}</Label>
          <Controller
            control={control}
            name="thumbnailSize"
            render={({ field }) => (
              <Select value={field.value} onValueChange={field.onChange}>
                <SelectTrigger id="thumbnail-size">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {THUMBNAIL_SIZES.map((size) => (
                    <SelectItem key={size} value={size}>
                      {t(`enums.thumbnail_size.${size}`)}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            )}
          />
        </div>

        <Controller
          control={control}
          name="deleteEmptyCollections"
          render={({ field }) => (
            <div className="flex items-center gap-2">
              <Checkbox
                id="delete-empty-collections"
                checked={field.value}
                onCheckedChange={(checked) => field.onChange(checked === true)}
              />
              <Label htmlFor="delete-empty-collections" className="font-normal">
                {t('server_settings.label_delete_empty_collections')}
              </Label>
            </div>
          )}
        />
        <Controller
          control={control}
          name="deleteEmptyReadLists"
          render={({ field }) => (
            <div className="flex items-center gap-2">
              <Checkbox
                id="delete-empty-readlists"
                checked={field.value}
                onCheckedChange={(checked) => field.onChange(checked === true)}
              />
              <Label htmlFor="delete-empty-readlists" className="font-normal">
                {t('server_settings.label_delete_empty_readlists')}
              </Label>
            </div>
          )}
        />

        <div className="flex max-w-[280px] flex-col gap-1.5">
          <Label htmlFor="task-pool-size">{t('server_settings.label_task_pool_size')}</Label>
          <Input
            id="task-pool-size"
            {...register('taskPoolSize', { valueAsNumber: true })}
            type="number"
            aria-invalid={Boolean(errors.taskPoolSize)}
          />
          {errors.taskPoolSize && (
            <p className="text-xs text-destructive">{t(errors.taskPoolSize.message ?? 'common.error')}</p>
          )}
        </div>

        <div className="flex max-w-[280px] flex-col gap-1.5">
          <Label htmlFor="remember-me-duration">{t('server_settings.label_rememberme_duration')}</Label>
          <Input
            id="remember-me-duration"
            {...register('rememberMeDurationDays', { valueAsNumber: true })}
            type="number"
            aria-invalid={Boolean(errors.rememberMeDurationDays)}
          />
          <p className={errors.rememberMeDurationDays ? 'text-xs text-destructive' : 'text-xs text-muted-foreground'}>
            {errors.rememberMeDurationDays
              ? t(errors.rememberMeDurationDays.message ?? 'common.error')
              : t('server_settings.requires_restart')}
          </p>
        </div>

        <div className="flex gap-3">
          <Button type="button" variant="outline" disabled={!isDirty} onClick={() => reset(toForm(current))}>
            {t('common.discard')}
          </Button>
          <Button type="submit" disabled={!isDirty || mutation.isPending}>
            {t('common.save_changes')}
          </Button>
        </div>
      </form>

      <Card>
        <CardContent className="pt-6">
          <h3 className="mb-3 text-base font-semibold">{t('admin.server_info')}</h3>
          <div className="flex flex-col gap-2">
            <InfoRow label={t('server_settings.label_server_port')} value={current.serverPort?.effectiveValue} />
            <InfoRow
              label={t('server_settings.label_server_context_path')}
              value={current.serverContextPath?.effectiveValue}
            />
            <InfoRow label={t('server_settings.label_kepubify_path')} value={current.kepubifyPath?.effectiveValue} />
          </div>
        </CardContent>
      </Card>
    </div>
  )
}

function InfoRow({ label, value }: { label: string; value: string | number | null | undefined }) {
  return (
    <div className="flex flex-col gap-0.5 text-sm sm:flex-row sm:gap-4">
      <span className="text-muted-foreground sm:min-w-[200px]">{label}</span>
      <span className="break-all">{value === null || value === undefined || value === '' ? '—' : String(value)}</span>
    </div>
  )
}
