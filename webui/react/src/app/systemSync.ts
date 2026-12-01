import { useEffect } from 'react'

import i18n from '@/lib/i18n'
import { useMediaQuery } from '@/lib/useMediaQuery'
import { useUiStore } from '@/stores/uiStore'

export type ResolvedTheme = 'light' | 'dark'

const THEME_COLOR_DARK = '#181825'
const THEME_COLOR_LIGHT = '#eff1f5'

export function useResolvedTheme(): ResolvedTheme {
  const themeMode = useUiStore((state) => state.themeMode)
  const prefersDark = useMediaQuery('(prefers-color-scheme: dark)')

  if (themeMode === 'dark') return 'dark'
  if (themeMode === 'light') return 'light'
  return prefersDark ? 'dark' : 'light'
}

export function useThemeModeSync(): void {
  const resolved = useResolvedTheme()

  useEffect(() => {
    const root = document.documentElement
    root.classList.remove('light', 'dark')
    root.classList.add(resolved)
    root.style.colorScheme = resolved
    const meta = document.querySelector<HTMLMetaElement>('meta[name="theme-color"]')
    if (meta) meta.content = resolved === 'dark' ? THEME_COLOR_DARK : THEME_COLOR_LIGHT
  }, [resolved])
}

export function useLocaleSync(): void {
  const locale = useUiStore((state) => state.locale)

  useEffect(() => {
    document.documentElement.lang = locale
    if (i18n.resolvedLanguage !== locale) void i18n.changeLanguage(locale)
  }, [locale])
}
