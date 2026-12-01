import { describe, expect, it } from 'vitest'

import i18n, { mergeMessages, normalizeMessagePlaceholders } from './i18n'
import { translatePlural } from './plural'

describe('mergeMessages', () => {
  it('keeps generated translations while overriding React-specific keys', () => {
    const legacy = { common: { email: 'Email', loading: 'Loading items...' }, login: { login: 'Sign in' } }
    const core = { common: { loading: 'Loading…' } }

    expect(mergeMessages(legacy, core)).toEqual({
      common: { email: 'Email', loading: 'Loading…' },
      login: { login: 'Sign in' },
    })
  })

  it('replaces arrays instead of merging them', () => {
    expect(mergeMessages({ values: ['legacy'] }, { values: ['core'] })).toEqual({ values: ['core'] })
  })
})

describe('normalizeMessagePlaceholders', () => {
  it('turns legacy single-brace placeholders into i18next placeholders', () => {
    const legacy = {
      common: { n_selected: '{count} selected' },
      dialog: { title: 'Edit {book}', body: 'Read on {date}' },
    }

    expect(normalizeMessagePlaceholders(legacy)).toEqual({
      common: { n_selected: '{{count}} selected' },
      dialog: { title: 'Edit {{book}}', body: 'Read on {{date}}' },
    })
  })

  it('keeps already normalized placeholders and plain text intact', () => {
    expect(normalizeMessagePlaceholders({ html: '<b>{{name}}</b>', text: 'No braces', values: ['{x}'] })).toEqual({
      html: '<b>{{name}}</b>',
      text: 'No braces',
      values: ['{{x}}'],
    })
  })

  it('interpolates the migrated legacy messages through i18next', () => {
    const translate = i18n.getFixedT('en')

    expect(translate('common.n_selected', { count: 3 })).toBe('3 selected')
    expect(translate('common.books_total', { count: 2, total: 9 })).toBe('2 / 9 books')
    expect(i18n.getFixedT('zh-Hans')('common.n_selected', { count: 3 })).toBe('已选择 3')
    expect(translate('dialog.delete_book.warning_html', { name: 'Saga #1' })).toContain('<b>Saga #1</b>')
  })

  it('keeps the legacy plural messages working after normalization', () => {
    const translate = i18n.getFixedT('en')

    expect(translatePlural(translate, 'en', 'common.pages_left', 0)).toBe('No pages left')
    expect(translatePlural(translate, 'en', 'common.pages_left', 1)).toBe('1 page left')
    expect(translatePlural(translate, 'en', 'common.pages_left', 7)).toBe('7 pages left')
  })
})
