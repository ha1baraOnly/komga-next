/** Separates restored positions and programmatic scrolling from reading intent. */
export class DivinaPageIntent {
  private scrollSuppressed = false

  constructor(private readonly reportPage: (page: number) => void) {}

  restore(page: number, continuous: boolean): number {
    this.scrollSuppressed = continuous
    return page
  }

  navigate(page: number, continuous: boolean): number {
    this.scrollSuppressed = continuous
    this.reportPage(page)
    return page
  }

  suppressProgrammaticScroll(): void {
    this.scrollSuppressed = true
  }

  beginUserScroll(): void {
    this.scrollSuppressed = false
  }

  scroll(page: number): number | undefined {
    if (this.scrollSuppressed) return undefined
    this.reportPage(page)
    return page
  }
}

export function isReaderNavigationKey(key: string): boolean {
  return ['ArrowLeft', 'ArrowRight', 'ArrowUp', 'ArrowDown', 'Home', 'End', 'PageUp', 'PageDown', ' '].includes(key)
}
