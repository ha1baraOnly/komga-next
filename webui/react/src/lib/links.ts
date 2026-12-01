/**
 * Metadata links are free-form server data (they can come from imported ComicInfo files), so only
 * absolute http(s) URLs may be rendered as anchors. Everything else is shown as plain text.
 */
export function isSafeWebLink(value: string): boolean {
  try {
    const { protocol } = new URL(value.trim())
    return protocol === 'http:' || protocol === 'https:'
  } catch {
    return false
  }
}
