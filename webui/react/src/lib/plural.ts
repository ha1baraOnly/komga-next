import type { TFunction } from 'i18next'

/**
 * Legacy messages encode plural forms as `one | other` or `zero | one | other`,
 * which i18next does not parse from a plain string.
 * Select the right form with Intl.PluralRules and interpolate the count.
 */
export function translatePlural(
  t: TFunction,
  locale: string,
  key: string,
  count: number,
  options: Record<string, unknown> = {},
): string {
  const raw = t(key, { ...options, count })
  if (typeof raw !== 'string' || !raw.includes(' | ')) return raw
  const forms = raw.split(' | ')
  if (forms.length === 2) {
    const index = new Intl.PluralRules(locale).select(count) === 'one' ? 0 : 1
    return interpolateCount(forms[index], count)
  }
  if (forms.length !== 3) return raw
  const index = count === 0 ? 0 : new Intl.PluralRules(locale).select(count) === 'one' ? 1 : 2
  return interpolateCount(forms[index], count)
}

/** Accepts both the legacy `{count}` and the normalized i18next `{{count}}` forms. */
function interpolateCount(message: string, count: number): string {
  return message.replace(/\{\{count\}\}|\{count\}/g, String(count))
}
