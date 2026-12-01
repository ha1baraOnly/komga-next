import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { useUserClientSettingMutations, useUserClientSettings } from '@/api/settingsHooks'
import { CLIENT_SETTING } from '@/api/types'
import { FullPageLoader } from '@/components/FullPageLoader'
import { PrefControls } from '@/components/PrefControls'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Label } from '@/components/ui/label'
import { Separator } from '@/components/ui/separator'
import { Switch } from '@/components/ui/switch'
import { errorMessage } from '@/lib/errors'

export function UIPreferencesView() {
  const { t } = useTranslation()
  const settings = useUserClientSettings()
  const mutations = useUserClientSettingMutations()
  const [stretch, setStretch] = useState(false)
  const [blurUnread, setBlurUnread] = useState(false)

  useEffect(() => {
    if (!settings.data) return
    setStretch(settings.data[CLIENT_SETTING.POSTER_STRETCH]?.value === 'true')
    setBlurUnread(settings.data[CLIENT_SETTING.POSTER_BLUR_UNREAD]?.value === 'true')
  }, [settings.data])

  if (settings.isLoading) return <FullPageLoader />

  const dirty =
    stretch !== (settings.data?.[CLIENT_SETTING.POSTER_STRETCH]?.value === 'true') ||
    blurUnread !== (settings.data?.[CLIENT_SETTING.POSTER_BLUR_UNREAD]?.value === 'true')

  const save = () => {
    mutations.update.mutate({
      [CLIENT_SETTING.POSTER_STRETCH]: { value: String(stretch) },
      [CLIENT_SETTING.POSTER_BLUR_UNREAD]: { value: String(blurUnread) },
    })
  }

  return (
    <div className="flex max-w-[720px] flex-col gap-6">
      <PrefControls />

      <Separator />

      {mutations.update.isError && (
        <Alert variant="destructive">
          <AlertDescription>{errorMessage(mutations.update.error, t('common.error'))}</AlertDescription>
        </Alert>
      )}

      <div className="flex flex-col gap-3">
        <div className="flex items-center gap-3">
          <Switch id="pref-poster-stretch" checked={stretch} onCheckedChange={setStretch} />
          <Label htmlFor="pref-poster-stretch">{t('ui_settings.label_poster_stretch')}</Label>
        </div>
        <div className="flex items-center gap-3">
          <Switch id="pref-poster-blur" checked={blurUnread} onCheckedChange={setBlurUnread} />
          <Label htmlFor="pref-poster-blur">{t('ui_settings.label_poster_blur_unread')}</Label>
        </div>
      </div>

      <div className="flex gap-3">
        <Button
          variant="outline"
          disabled={!dirty}
          onClick={() => {
            setStretch(settings.data?.[CLIENT_SETTING.POSTER_STRETCH]?.value === 'true')
            setBlurUnread(settings.data?.[CLIENT_SETTING.POSTER_BLUR_UNREAD]?.value === 'true')
          }}
        >
          {t('common.discard')}
        </Button>
        <Button disabled={!dirty || mutations.update.isPending} onClick={save}>
          {t('common.save_changes')}
        </Button>
      </div>
    </div>
  )
}
