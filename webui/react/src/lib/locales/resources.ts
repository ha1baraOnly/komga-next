import { coreEn, coreZhHans } from './core.ts'
import migratedEn from './migrated/en.json' with { type: 'json' }
import migratedZhHans from './migrated/zh-Hans.json' with { type: 'json' }
import { mergeMessages, normalizeMessagePlaceholders, type Messages } from './messages.ts'

export const resources = {
  en: {
    translation: normalizeMessagePlaceholders(
      mergeMessages(migratedEn as Messages, coreEn as unknown as Messages),
    ) as Messages,
  },
  'zh-Hans': {
    translation: normalizeMessagePlaceholders(
      mergeMessages(migratedZhHans as Messages, coreZhHans as unknown as Messages),
    ) as Messages,
  },
} satisfies Record<'en' | 'zh-Hans', { translation: Messages }>
