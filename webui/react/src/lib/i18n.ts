import i18n from 'i18next'
import { initReactI18next } from 'react-i18next'

import { resources } from './locales/resources'

export { mergeMessages, normalizeMessagePlaceholders } from './locales/messages'
export { resources } from './locales/resources'

function initialLocale(): 'en' | 'zh-Hans' {
  try {
    const raw = window.localStorage.getItem('komga-react:ui')
    if (raw) {
      const parsed = JSON.parse(raw) as { state?: { locale?: unknown } }
      if (parsed.state?.locale === 'zh-Hans' || parsed.state?.locale === 'en') return parsed.state.locale
    }
  } catch {
    // Fall through to the browser language when storage is unavailable.
  }
  if (typeof navigator !== 'undefined' && navigator.language.toLowerCase().startsWith('zh')) return 'zh-Hans'
  return 'en'
}

void i18n.use(initReactI18next).init({
  resources,
  lng: initialLocale(),
  fallbackLng: 'en',
  interpolation: { escapeValue: false },
  returnNull: false,
})

export default i18n