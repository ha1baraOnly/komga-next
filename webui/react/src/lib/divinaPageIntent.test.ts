import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest'

import { DivinaPageIntent, isReaderNavigationKey } from './divinaPageIntent'
import { emptyState, failure, progressFixture, storedOperations } from './readerProgressTestUtils'

describe('Divina page intent', () => {
  beforeEach(() => { vi.useFakeTimers() })
  afterEach(() => { vi.clearAllTimers(); vi.useRealTimers() })

  test('restoring a completed snapshot after 409 never rebases the rejected page', async () => {
    const f = progressFixture()
    f.outbox.confirm('user-a')
    let { session } = await f.outbox.prepare('book')
    const intent = new DivinaPageIntent(page => {
      f.outbox.capture(session, 'comic', { page, modified: new Date().toISOString() })
    })

    expect(intent.restore(7, false)).toBe(7)
    expect(intent.restore(1, false)).toBe(1)
    expect(storedOperations(f.storage)).toHaveLength(0)
    intent.navigate(2, false)
    f.send.mockRejectedValueOnce(failure(409))
    await f.outbox.flush('book')
    expect(storedOperations(f.storage)).toHaveLength(0)

    f.getState.mockResolvedValue({
      ...emptyState('2'),
      progress: { page: 10, completed: true, readDate: '', created: '', lastModified: '' },
    })
    const restored = await f.outbox.prepare('book')
    session = restored.session
    expect(restored.state.progress?.completed).toBe(true)
    expect(intent.restore(1, false)).toBe(1)
    expect(storedOperations(f.storage)).toHaveLength(0)
    expect(f.send).toHaveBeenCalledTimes(1)

    intent.navigate(3, false)
    expect(storedOperations(f.storage)).toHaveLength(1)
    expect(JSON.parse(storedOperations(f.storage)[0].body)).toMatchObject({ page: 3, baseRevision: '2' })
    f.outbox.destroy()
  })

  test('Webtoon restoration and programmatic jumps ignore scroll callbacks until user scrolling', () => {
    const report = vi.fn()
    const intent = new DivinaPageIntent(report)

    expect(intent.restore(4, true)).toBe(4)
    expect(intent.scroll(3)).toBeUndefined()
    expect(report).not.toHaveBeenCalled()

    intent.beginUserScroll()
    expect(intent.scroll(5)).toBe(5)
    expect(report).toHaveBeenLastCalledWith(5)

    expect(intent.navigate(8, true)).toBe(8)
    expect(report).toHaveBeenLastCalledWith(8)
    expect(intent.scroll(9)).toBeUndefined()
    expect(report).toHaveBeenCalledTimes(2)

    intent.beginUserScroll()
    expect(intent.scroll(9)).toBe(9)
    expect(report).toHaveBeenLastCalledWith(9)

    intent.suppressProgrammaticScroll()
    expect(intent.scroll(10)).toBeUndefined()
    expect(report).toHaveBeenCalledTimes(3)
  })

  test('recognizes all page-navigation keys while retaining other shortcuts', () => {
    for (const key of ['ArrowLeft', 'ArrowRight', 'ArrowUp', 'ArrowDown', 'Home', 'End', 'PageUp', 'PageDown', ' ']) {
      expect(isReaderNavigationKey(key)).toBe(true)
    }
    for (const key of ['Escape', 'Enter', 'l', 'm', 's']) expect(isReaderNavigationKey(key)).toBe(false)
  })
})
