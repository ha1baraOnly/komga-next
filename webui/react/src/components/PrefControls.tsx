import { Languages, Monitor, Moon, Sun, type LucideIcon } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Label } from '@/components/ui/label'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { cn } from '@/lib/utils'
import { useUiStore, type AppLocale, type ThemeMode } from '@/stores/uiStore'

const themeIcons: Record<ThemeMode, LucideIcon> = {
  system: Monitor,
  light: Sun,
  dark: Moon,
}

const themeModes: ThemeMode[] = ['system', 'light', 'dark']
const locales: AppLocale[] = ['en', 'zh-Hans']

export function ThemeModeSelect({ label, fullWidth = false }: { label?: string; fullWidth?: boolean }) {
  const { t } = useTranslation()
  const themeMode = useUiStore((state) => state.themeMode)
  const setThemeMode = useUiStore((state) => state.setThemeMode)

  return (
    <div className={cn('flex flex-col gap-1.5', fullWidth ? 'w-full' : 'min-w-[150px]')}>
      <Label htmlFor="theme-mode-select" className="text-xs text-muted-foreground">
        {label ?? t('common.theme')}
      </Label>
      <Select value={themeMode} onValueChange={(value) => setThemeMode(value as ThemeMode)}>
        <SelectTrigger id="theme-mode-select" className={cn(fullWidth && 'w-full')}>
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          {themeModes.map((mode) => {
            const Icon = themeIcons[mode]
            return (
              <SelectItem key={mode} value={mode}>
                <span className="inline-flex items-center gap-2">
                  <Icon className="size-4" />
                  <span>{t(`theme.${mode}`)}</span>
                </span>
              </SelectItem>
            )
          })}
        </SelectContent>
      </Select>
    </div>
  )
}

export function LocaleSelect({ label, fullWidth = false }: { label?: string; fullWidth?: boolean }) {
  const { t } = useTranslation()
  const locale = useUiStore((state) => state.locale)
  const setLocale = useUiStore((state) => state.setLocale)

  return (
    <div className={cn('flex flex-col gap-1.5', fullWidth ? 'w-full' : 'min-w-[140px]')}>
      <Label htmlFor="locale-select" className="text-xs text-muted-foreground">
        {label ?? t('common.language')}
      </Label>
      <Select value={locale} onValueChange={(value) => setLocale(value as AppLocale)}>
        <SelectTrigger id="locale-select" className={cn(fullWidth && 'w-full')}>
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          {locales.map((item) => (
            <SelectItem key={item} value={item}>
              <span className="inline-flex items-center gap-2">
                <Languages className="size-4" />
                <span>{t(`language.${item}`)}</span>
              </span>
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
    </div>
  )
}

export function PrefControls() {
  return (
    <div className="flex w-full flex-col gap-3 sm:flex-row">
      <div className="flex-1">
        <ThemeModeSelect fullWidth />
      </div>
      <div className="flex-1">
        <LocaleSelect fullWidth />
      </div>
    </div>
  )
}
