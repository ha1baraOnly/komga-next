/** Builds the browse-libraries URL preset with one filter value (metadata chip navigation). */
export function libraryFilterLink(libraryId: string, key: string, value: string): string {
  const params = new URLSearchParams()
  params.append(key, value)
  return `/libraries/${libraryId}?${params.toString()}`
}

/** Builds the series browse URL preset with one book filter value (metadata chip navigation). */
export function seriesBookFilterLink(seriesId: string, key: string, value: string): string {
  const params = new URLSearchParams()
  params.append(key, value)
  return `/series/${seriesId}?${params.toString()}`
}
