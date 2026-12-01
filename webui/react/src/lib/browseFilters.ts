// Browse filter state model and URL (de)serialization.
//
// URL contract (shared by every browse page):
//   ?genre=Action&genre=Comedy   included values (repeated params)
//   ?genre-x=Horror              excluded values (repeated params, `-x` key suffix)
//   ?genre.mode=all              group match mode (absent means "any")
//   ?sort=metadata.titleSort,asc&page=3&pageSize=40
//
// Values need no escaping beyond standard URLSearchParams encoding because
// inclusions and exclusions travel in separate params.

/** Sentinel meaning "has any value" (isNotNull); its excluded form means "has none" (isNull). */
export const FILTER_ANY_VALUE = '__any__'

export interface FilterValueState {
  value: string
  exclude: boolean
}

/** Active selections per filter group key. */
export type ActiveFilters = Record<string, FilterValueState[]>

/** Per-group match mode: true = allOf, absent/false = anyOf. */
export type FilterModes = Record<string, boolean>

const EXCLUDE_SUFFIX = '-x'
const MODE_SUFFIX = '.mode'

export function isExcludeParamKey(key: string): boolean {
  return key.endsWith(EXCLUDE_SUFFIX)
}

export function isModeParamKey(key: string): boolean {
  return key.endsWith(MODE_SUFFIX)
}

/** Cycles one value through none -> include -> exclude -> none (legacy tri-state parity). */
export function cycleFilterValue(
  current: FilterValueState[],
  value: string,
): { values: FilterValueState[]; addedExclude: boolean } {
  const existing = current.find((entry) => entry.value === value)
  if (!existing) {
    return { values: [...current, { value, exclude: false }], addedExclude: false }
  }
  if (!existing.exclude) {
    return {
      values: current.map((entry) => (entry.value === value ? { value, exclude: true } : entry)),
      addedExclude: true,
    }
  }
  return { values: current.filter((entry) => entry.value !== value), addedExclude: false }
}

/** Parses the filter params of one group key out of the URL search params. */
export function parseGroupParam(params: URLSearchParams, key: string): FilterValueState[] {
  const includes = params.getAll(key).map((value) => ({ value, exclude: false }))
  const excludes = params.getAll(`${key}${EXCLUDE_SUFFIX}`).map((value) => ({ value, exclude: true }))
  return [...includes, ...excludes]
}

/** Parses all declared filter keys. Unknown keys are ignored by design. */
export function parseFiltersParam(params: URLSearchParams, keys: string[]): ActiveFilters {
  const result: ActiveFilters = {}
  for (const key of keys) {
    const values = parseGroupParam(params, key)
    if (values.length > 0) result[key] = values
  }
  return result
}

export function parseModesParam(params: URLSearchParams, keys: string[]): FilterModes {
  const result: FilterModes = {}
  for (const key of keys) {
    if (params.get(`${key}${MODE_SUFFIX}`) === 'all') result[key] = true
  }
  return result
}

/** Writes one group's values into the params (replacing existing entries). */
export function writeGroupParam(params: URLSearchParams, key: string, values: FilterValueState[], allOf: boolean): void {
  params.delete(key)
  params.delete(`${key}${EXCLUDE_SUFFIX}`)
  params.delete(`${key}${MODE_SUFFIX}`)
  for (const entry of values) {
    params.append(entry.exclude ? `${key}${EXCLUDE_SUFFIX}` : key, entry.value)
  }
  if (allOf) params.set(`${key}${MODE_SUFFIX}`, 'all')
}

/** Removes every param belonging to the declared filter keys. */
export function clearFiltersParam(params: URLSearchParams, keys: string[]): void {
  for (const key of keys) {
    params.delete(key)
    params.delete(`${key}${EXCLUDE_SUFFIX}`)
    params.delete(`${key}${MODE_SUFFIX}`)
  }
}

export function filtersEmpty(filters: ActiveFilters): boolean {
  return Object.values(filters).every((values) => values.length === 0)
}

/**
 * Builds the condition list for active filters.
 *
 * Group semantics: included values combine with anyOf/allOf per group mode;
 * excluded values are always allOf'ed; the two partials are ANDed together.
 * This matches legacy for pure-include / pure-exclude groups and keeps mixed
 * groups meaningful (legacy produced near-vacuous anyOf matches there).
 *
 * A factory returns one condition (composite ranges wrap themselves with the
 * domain's own allOf/anyOf helpers) or undefined to drop the value.
 */
export function buildFilterConditions<T>(
  filters: ActiveFilters,
  modes: FilterModes,
  factories: Record<string, (value: string, exclude: boolean) => T | undefined>,
  anyOf: (conditions: T[]) => T,
  allOf: (conditions: T[]) => T,
): T[] {
  const conditions: T[] = []
  for (const key of Object.keys(factories)) {
    const values = filters[key] ?? []
    if (values.length === 0) continue
    const factory = factories[key]
    const includes: T[] = []
    const excludes: T[] = []
    for (const entry of values) {
      const made = factory(entry.value, entry.exclude)
      if (made === undefined) continue
      if (entry.exclude) excludes.push(made)
      else includes.push(made)
    }
    if (includes.length === 1) conditions.push(includes[0])
    else if (includes.length > 1) conditions.push(modes[key] ? allOf(includes) : anyOf(includes))
    if (excludes.length === 1) conditions.push(excludes[0])
    else if (excludes.length > 1) conditions.push(allOf(excludes))
  }
  return conditions
}
