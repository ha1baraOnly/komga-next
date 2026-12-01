// Table-of-contents flattening for the EPUB reader navigation drawer.
// Mirrors webui/legacy/src/functions/toc.ts: entries below `maxLevel` are flattened
// into their parent group with indentation levels, matching the legacy drawer layout.
export interface EpubTocEntry {
  title: string
  href?: string
  children?: EpubTocEntry[]
  current?: boolean
  level?: number
}

export function flattenToc(toc: EpubTocEntry[], maxLevel = 0, currentLevel = 0, active?: string): EpubTocEntry[] {
  const result: EpubTocEntry[] = []

  for (const item of toc) {
    const flat = Object.assign({}, item, { level: currentLevel }) as EpubTocEntry
    if (flat.href === active) flat.current = true
    const children: EpubTocEntry[] = []
    if (item.children) {
      children.push(...flattenToc(item.children, maxLevel, currentLevel + 1, active))
    }
    if (currentLevel >= maxLevel) {
      delete flat.children
      result.push(flat)
      result.push(...children)
    } else {
      flat.children = children.length > 0 ? children : undefined
      result.push(flat)
    }
  }

  return result
}
