/**
 * Pure logic for fixed-row-height drag sorting (recommended sections, readlist
 * elements). Rows are uniform, so the drop target is simple arithmetic on the
 * pointer offset; keeping this framework-free makes it trivially testable.
 */

/** Move the item at `from` to index `to`, shifting the in-between rows. */
export function moveItem<T>(items: T[], from: number, to: number): T[] {
  if (from === to || from < 0 || from >= items.length) return items
  const clamped = Math.max(0, Math.min(items.length - 1, to))
  const next = items.slice()
  const [item] = next.splice(from, 1)
  next.splice(clamped, 0, item)
  return next
}

/**
 * Drop target index for a drag started at `from` with pointer displacement `dy`
 * on rows of `rowHeight` px. Rounds to the nearest row boundary so small jitter
 * does not flip the target back and forth.
 */
export function dragTargetIndex(from: number, dy: number, rowHeight: number, count: number): number {
  if (rowHeight <= 0 || count <= 0) return from
  const target = from + Math.round(dy / rowHeight)
  return Math.max(0, Math.min(count - 1, target))
}

/**
 * Visual shift (in row units) for a non-dragged row at `index` while the row
 * `from` is dragged toward `target`: rows between the two positions step aside
 * by one row to vacate the drop slot. Returns -1, 0 or 1.
 */
export function rowShift(index: number, from: number, target: number): number {
  if (from === target) return 0
  if (from < target && index > from && index <= target) return -1
  if (from > target && index >= target && index < from) return 1
  return 0
}
