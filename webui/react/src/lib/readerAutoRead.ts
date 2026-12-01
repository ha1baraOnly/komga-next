// Discretised auto-read settings, ported from webui/legacy/src/functions/reader-auto-read.ts.
export interface AutoReadSettings {
  interval: number
  autoNext: boolean
}

export interface AutoReadReaderRef {
  next(): void
}

export const AUTO_READ_DEFAULTS: AutoReadSettings = {
  interval: 5,
  autoNext: true,
}

export const AUTO_READ_INTERVAL_MIN = 1
export const AUTO_READ_INTERVAL_MAX = 30

export function isValidAutoReadInterval(value: number): boolean {
  return Number.isFinite(value) && value >= AUTO_READ_INTERVAL_MIN && value <= AUTO_READ_INTERVAL_MAX
}

// Applies compatibility defaults for persisted objects missing the autoRead keys.
export function normalizeAutoReadSettings(persisted: Partial<AutoReadSettings> | undefined): AutoReadSettings {
  return {
    interval: persisted && isValidAutoReadInterval(persisted.interval as number)
      ? persisted.interval as number
      : AUTO_READ_DEFAULTS.interval,
    autoNext: persisted && typeof persisted.autoNext === 'boolean'
      ? persisted.autoNext
      : AUTO_READ_DEFAULTS.autoNext,
  }
}
