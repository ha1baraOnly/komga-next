import { useEffect } from 'react'
import { Controller, useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import { useGlobalClientSettingMutation, useGlobalClientSettings } from '@/api/settingsHooks'
import { CLIENT_SETTING } from '@/api/types'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Label } from '@/components/ui/label'
import { RadioGroup, RadioGroupItem } from '@/components/ui/radio-group'
import { Spinner } from '@/components/ui/spinner'
import { Switch } from '@/components/ui/switch'
import { errorMessage } from '@/lib/errors'
import { SERIES_GROUP_ALPHA, SERIES_GROUP_JAPANESE } from '@/lib/seriesGroups'

type FormValues = {
  seriesGroups: 'alpha' | 'japanese'
  oauth2HideLogin: boolean
  oauth2AutoLogin: boolean
}

function readSeriesGroups(value: string | undefined): 'alpha' | 'japanese' {
  if (!value) return 'alpha'
  try {
    const parsed = JSON.parse(value) as { name?: string }
    return parsed.name === 'japanese' ? 'japanese' : 'alpha'
  } catch {
    return 'alpha'
  }
}

function fromSettings(data: Record<string, { value: string }> | undefined): FormValues {
  return {
    seriesGroups: readSeriesGroups(data?.[CLIENT_SETTING.SERIES_GROUPS]?.value),
    oauth2HideLogin: data?.[CLIENT_SETTING.OAUTH2_HIDE_LOGIN]?.value === 'true',
    oauth2AutoLogin: data?.[CLIENT_SETTING.OAUTH2_AUTO_LOGIN]?.value === 'true',
  }
}

export function UISettings() {
  const { t } = useTranslation()
  const settings = useGlobalClientSettings()
  const mutation = useGlobalClientSettingMutation()
  const { control, handleSubmit, reset, formState } = useForm<FormValues>({
    defaultValues: { seriesGroups: 'alpha', oauth2HideLogin: false, oauth2AutoLogin: false },
  })

  useEffect(() => {
    if (!settings.data) return
    reset(fromSettings(settings.data))
  }, [settings.data, reset])

  const submit = handleSubmit((values) => {
    mutation.mutate(
      {
        [CLIENT_SETTING.SERIES_GROUPS]: {
          value: JSON.stringify(values.seriesGroups === 'japanese' ? SERIES_GROUP_JAPANESE : SERIES_GROUP_ALPHA),
          allowUnauthorized: false,
        },
        [CLIENT_SETTING.OAUTH2_HIDE_LOGIN]: { value: String(values.oauth2HideLogin), allowUnauthorized: true },
        [CLIENT_SETTING.OAUTH2_AUTO_LOGIN]: { value: String(values.oauth2AutoLogin), allowUnauthorized: true },
      },
      { onSuccess: () => reset(values) },
    )
  })

  if (settings.isLoading) {
    return (
      <div className="grid place-items-center py-16">
        <Spinner className="size-8" />
      </div>
    )
  }

  if (settings.isError) {
    return (
      <Alert variant="destructive">
        <AlertDescription>{errorMessage(settings.error, t('common.error'))}</AlertDescription>
      </Alert>
    )
  }

  return (
    <form className="flex max-w-[720px] flex-col gap-6" onSubmit={(event) => void submit(event)} noValidate>
      {mutation.isError && (
        <Alert variant="destructive">
          <AlertDescription>{errorMessage(mutation.error, t('common.error'))}</AlertDescription>
        </Alert>
      )}

      <fieldset className="flex flex-col gap-3">
        <legend className="text-sm font-medium">{t('ui_settings.label_series_groups')}</legend>
        <Controller
          control={control}
          name="seriesGroups"
          render={({ field }) => (
            <RadioGroup value={field.value} onValueChange={field.onChange}>
              <div className="flex items-center gap-2">
                <RadioGroupItem value="alpha" id="series-groups-alpha" />
                <Label htmlFor="series-groups-alpha" className="font-normal">
                  {t('ui_settings.series_groups.alpha')}
                </Label>
              </div>
              <div className="flex items-center gap-2">
                <RadioGroupItem value="japanese" id="series-groups-japanese" />
                <Label htmlFor="series-groups-japanese" className="font-normal">
                  {t('ui_settings.series_groups.japanese')}
                </Label>
              </div>
            </RadioGroup>
          )}
        />
      </fieldset>

      <div className="flex flex-col gap-3">
        <h3 className="text-base font-semibold">{t('ui_settings.section_oauth2')}</h3>
        <Controller
          control={control}
          name="oauth2HideLogin"
          render={({ field }) => (
            <div className="flex items-center gap-3">
              <Switch id="oauth2-hide-login" checked={field.value} onCheckedChange={field.onChange} />
              <Label htmlFor="oauth2-hide-login" className="font-normal">
                {t('ui_settings.label_oauth2_hide_login')}
              </Label>
            </div>
          )}
        />
        <Controller
          control={control}
          name="oauth2AutoLogin"
          render={({ field }) => (
            <div className="flex items-center gap-3">
              <Switch id="oauth2-auto-login" checked={field.value} onCheckedChange={field.onChange} />
              <Label htmlFor="oauth2-auto-login" className="font-normal">
                {t('ui_settings.label_oauth2_auto_login')}
              </Label>
            </div>
          )}
        />
        <p className="text-xs text-muted-foreground">{t('ui_settings.tooltip_oauth2_auto_login')}</p>
      </div>

      <div className="flex gap-3">
        <Button type="button" variant="outline" disabled={!formState.isDirty} onClick={() => reset(fromSettings(settings.data))}>
          {t('common.discard')}
        </Button>
        <Button type="submit" disabled={!formState.isDirty || mutation.isPending}>
          {t('common.save_changes')}
        </Button>
      </div>
    </form>
  )
}
