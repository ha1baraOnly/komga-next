import type { TFunction } from 'i18next'
import { describe, expect, it } from 'vitest'

import { translatePlural } from './plural'

const messages: Record<string, string> = {
  'common.books_n': 'No book | 1 book | {count} books',
  'dialog.edit_books.dialog_title_multiple': 'Edit {count} book | Edit {count} books',
}

const t = ((key: string) => messages[key] ?? key) as unknown as TFunction

describe('translatePlural', () => {
  it('selects the zero, one and other forms', () => {
    expect(translatePlural(t, 'en', 'common.books_n', 0)).toBe('No book')
    expect(translatePlural(t, 'en', 'common.books_n', 1)).toBe('1 book')
    expect(translatePlural(t, 'en', 'common.books_n', 3)).toBe('3 books')
  })

  it('selects between two forms', () => {
    expect(translatePlural(t, 'en', 'dialog.edit_books.dialog_title_multiple', 1)).toBe('Edit 1 book')
    expect(translatePlural(t, 'en', 'dialog.edit_books.dialog_title_multiple', 4)).toBe('Edit 4 books')
  })

  it('returns plain messages untouched', () => {
    expect(translatePlural(t, 'en', 'some.plain.key', 2)).toBe('some.plain.key')
  })
})
