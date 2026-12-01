import { useMemo, type ReactNode } from 'react'

import { useMe } from '@/api/authHooks'
import { useUserClientSettings } from '@/api/settingsHooks'
import { CardSharedDataContext } from './cardSharedData'

/** One responsive identity/preferences subscription per card collection, not per card. */
export function CardSharedDataProvider({ children }: { children: ReactNode }) {
  const { data: user } = useMe()
  const { data: settings } = useUserClientSettings()
  const stretch = settings?.['webui.poster.stretch']?.value === 'true'
  const blurUnread = settings?.['webui.poster.blur_unread']?.value === 'true'
  const value = useMemo(() => ({ user, posterPreferences: { stretch, blurUnread } }), [user, stretch, blurUnread])

  return <CardSharedDataContext.Provider value={value}>{children}</CardSharedDataContext.Provider>
}
