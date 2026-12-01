import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { LongPressTracker } from './longPress'

describe('LongPressTracker', () => {
  beforeEach(() => {
    vi.useFakeTimers()
  })

  afterEach(() => {
    vi.useRealTimers()
  })

  function makeTracker(ms = 500) {
    const onFire = vi.fn()
    return { tracker: new LongPressTracker(onFire, ms), onFire }
  }

  it('fires after the delay when the pointer stays down', () => {
    const { tracker, onFire } = makeTracker()
    tracker.start(100, 100, 0)
    vi.advanceTimersByTime(499)
    expect(onFire).not.toHaveBeenCalled()
    vi.advanceTimersByTime(1)
    expect(onFire).toHaveBeenCalledTimes(1)
  })

  it('does not fire when released before the delay', () => {
    const { tracker, onFire } = makeTracker()
    tracker.start(100, 100, 0)
    vi.advanceTimersByTime(300)
    tracker.end()
    vi.advanceTimersByTime(500)
    expect(onFire).not.toHaveBeenCalled()
  })

  it('cancels when the pointer moves beyond the threshold', () => {
    const { tracker, onFire } = makeTracker()
    tracker.start(100, 100, 0)
    tracker.move(111, 100)
    vi.advanceTimersByTime(600)
    expect(onFire).not.toHaveBeenCalled()
  })

  it('still fires for wiggle within the threshold', () => {
    const { tracker, onFire } = makeTracker()
    tracker.start(100, 100, 0)
    tracker.move(109, 105)
    tracker.move(95, 98)
    vi.advanceTimersByTime(500)
    expect(onFire).toHaveBeenCalledTimes(1)
  })

  it('ignores non-primary buttons', () => {
    const { tracker, onFire } = makeTracker()
    tracker.start(100, 100, 2)
    vi.advanceTimersByTime(600)
    expect(onFire).not.toHaveBeenCalled()
    expect(tracker.tracking).toBe(false)
  })

  it('suppresses exactly one click after firing', () => {
    const { tracker } = makeTracker()
    tracker.start(100, 100, 0)
    vi.advanceTimersByTime(500)
    expect(tracker.consumeClickSuppression()).toBe(true)
    expect(tracker.consumeClickSuppression()).toBe(false)
  })

  it('does not suppress clicks when the gesture never fired', () => {
    const { tracker } = makeTracker()
    tracker.start(100, 100, 0)
    tracker.end()
    expect(tracker.consumeClickSuppression()).toBe(false)
  })

  it('re-arms cleanly when a new gesture starts before the click arrives', () => {
    const { tracker, onFire } = makeTracker()
    tracker.start(100, 100, 0)
    vi.advanceTimersByTime(500)
    // No click consumed (browser swallowed it); a new gesture must clear stale suppression.
    tracker.start(50, 50, 0)
    expect(tracker.consumeClickSuppression()).toBe(false)
    vi.advanceTimersByTime(500)
    expect(onFire).toHaveBeenCalledTimes(2)
  })

  it('reports context menu suppression while tracking and after firing', () => {
    const { tracker } = makeTracker()
    expect(tracker.suppressingContextMenu).toBe(false)
    tracker.start(100, 100, 0)
    expect(tracker.suppressingContextMenu).toBe(true)
    vi.advanceTimersByTime(500)
    expect(tracker.tracking).toBe(false)
    expect(tracker.suppressingContextMenu).toBe(true)
    tracker.consumeClickSuppression()
    expect(tracker.suppressingContextMenu).toBe(false)
  })

  it('dispose cancels a pending gesture', () => {
    const { tracker, onFire } = makeTracker()
    tracker.start(100, 100, 0)
    tracker.dispose()
    vi.advanceTimersByTime(600)
    expect(onFire).not.toHaveBeenCalled()
  })
})
