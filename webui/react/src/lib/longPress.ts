/**
 * Framework-independent long-press gesture tracker.
 *
 * The component feeds it pointer coordinates and button info; the tracker fires once the
 * pointer has been down for `ms` without moving beyond `moveThreshold` pixels. After firing,
 * the click event synthesized on release must be swallowed — otherwise it would navigate or
 * immediately toggle the just-selected item again. `consumeClickSuppression()` implements
 * that one-shot swallow and is re-armed automatically when a new gesture starts.
 */
export class LongPressTracker {
  private timer: ReturnType<typeof setTimeout> | undefined
  private startX = 0
  private startY = 0
  private active = false
  private suppressClick = false

  constructor(
    private readonly onFire: () => void,
    private readonly ms = 500,
    private readonly moveThreshold = 10,
  ) {}

  /** Whether a gesture that can still fire or suppress a context menu is in progress. */
  get tracking(): boolean {
    return this.active
  }

  /** True from the moment the gesture fires until the next click consumes it (or a new gesture starts). */
  get suppressingContextMenu(): boolean {
    return this.suppressClick || this.active
  }

  /** Begin tracking. `button` must be the primary button; anything else is ignored. */
  start(x: number, y: number, button: number): void {
    this.end()
    this.suppressClick = false
    if (button !== 0) return
    this.active = true
    this.startX = x
    this.startY = y
    this.timer = setTimeout(() => {
      this.timer = undefined
      this.active = false
      this.suppressClick = true
      this.onFire()
    }, this.ms)
  }

  move(x: number, y: number): void {
    if (!this.active) return
    if (Math.abs(x - this.startX) > this.moveThreshold || Math.abs(y - this.startY) > this.moveThreshold) {
      this.end()
    }
  }

  /** Cancel the pending gesture (pointerup, pointercancel, pointerleave). A completed fire is unaffected. */
  end(): void {
    this.active = false
    if (this.timer !== undefined) {
      clearTimeout(this.timer)
      this.timer = undefined
    }
  }

  /**
   * One-shot check for the click handler: returns true exactly once after a fired gesture,
   * so the synthesized click is swallowed without eating unrelated later clicks.
   */
  consumeClickSuppression(): boolean {
    if (!this.suppressClick) return false
    this.suppressClick = false
    return true
  }

  dispose(): void {
    this.end()
    this.suppressClick = false
  }
}
