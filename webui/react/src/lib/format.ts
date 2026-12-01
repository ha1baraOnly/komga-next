const DATE_ONLY = /^\d{4}-\d{2}-\d{2}$/

function parse(value: string): Date {
  return DATE_ONLY.test(value) ? new Date(`${value}T00:00:00Z`) : new Date(value)
}

export function formatDate(value: string | undefined, locale: string): string {
  if (!value) return ''
  const date = parse(value)
  if (Number.isNaN(date.getTime())) return value
  return new Intl.DateTimeFormat(locale, { dateStyle: 'medium', timeZone: 'UTC' }).format(date)
}

export function formatDateTime(value: string | undefined, locale: string): string {
  if (!value) return ''
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return value
  return new Intl.DateTimeFormat(locale, { dateStyle: 'long', timeStyle: 'medium' }).format(date)
}

export function formatYear(value: string | undefined): string {
  if (!value) return ''
  const date = parse(value)
  if (Number.isNaN(date.getTime())) return value.slice(0, 4)
  return new Intl.DateTimeFormat('en', { year: 'numeric', timeZone: 'UTC' }).format(date)
}

export function formatBytes(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes <= 0) return '0 B'
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  const exponent = Math.min(Math.floor(Math.log(bytes) / Math.log(1024)), units.length - 1)
  const value = bytes / 1024 ** exponent
  return `${value.toFixed(value >= 10 || exponent === 0 ? 0 : 1)} ${units[exponent]}`
}
