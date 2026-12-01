export type Messages = Record<string, unknown>

export function mergeMessages(base: Messages, overrides: Messages): Messages {
  const merged: Messages = { ...base }
  for (const [key, value] of Object.entries(overrides)) {
    const existing = merged[key]
    if (isRecord(existing) && isRecord(value)) merged[key] = mergeMessages(existing, value)
    else merged[key] = value
  }
  return merged
}

function isRecord(value: unknown): value is Messages {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

/**
 * The migrated Vue messages interpolate with `{name}` while i18next only parses `{{name}}`.
 * Rewrite single-brace placeholders in the generated resources, leaving React-owned
 * `{{name}}` strings untouched so both message sources keep working.
 */
export function normalizeMessagePlaceholders(value: unknown): unknown {
  if (typeof value === 'string') {
    return value.replace(/\{\{(\w+)\}\}|\{(\w+)\}/g, (whole, doubled, single) =>
      doubled ? whole : `{{${single}}}`,
    )
  }
  if (Array.isArray(value)) return value.map(normalizeMessagePlaceholders)
  if (isRecord(value)) {
    return Object.fromEntries(
      Object.entries(value).map(([key, entry]) => [key, normalizeMessagePlaceholders(entry)]),
    )
  }
  return value
}
