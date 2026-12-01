import { useState } from 'react'
import { ChevronDown, ChevronUp } from 'lucide-react'

import { Button } from '@/components/ui/button'
import { Collapsible, CollapsibleContent } from '@/components/ui/collapsible'
import { cn } from '@/lib/utils'

import type { EpubTocEntry } from './epubToc'

interface TocListProps {
  toc: EpubTocEntry[]
  onGoto: (entry: EpubTocEntry) => void
}

function TocRow({
  entry,
  depth,
  onGoto,
}: {
  entry: EpubTocEntry
  depth: number
  onGoto: (entry: EpubTocEntry) => void
}) {
  return (
    <button
      type="button"
      onClick={() => onGoto(entry)}
      style={{ paddingLeft: `${16 + depth * 16}px` }}
      className={cn(
        'flex w-full cursor-pointer items-center py-1.5 pr-3 text-left text-sm transition-colors hover:bg-accent/60 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring',
        entry.current ? 'bg-secondary font-semibold text-secondary-foreground' : 'text-foreground',
      )}
    >
      <span className="truncate">{entry.title || entry.href || '—'}</span>
    </button>
  )
}

function TocGroup({ entry, onGoto }: { entry: EpubTocEntry; onGoto: (entry: EpubTocEntry) => void }) {
  const [open, setOpen] = useState(true)

  return (
    <Collapsible open={open} onOpenChange={setOpen}>
      <div className="flex items-center pr-1">
        <div className="min-w-0 flex-1">
          <TocRow entry={entry} depth={0} onGoto={onGoto} />
        </div>
        <Button variant="ghost" size="icon-xs" onClick={() => setOpen((value) => !value)} aria-label="toggle">
          {open ? <ChevronUp className="size-4" /> : <ChevronDown className="size-4" />}
        </Button>
      </div>
      <CollapsibleContent>
        <div>
          {(entry.children ?? []).map((child, index) => (
            <TocRow key={index} entry={child} depth={Math.max((child.level ?? 1) - 1, 0) + 1} onGoto={onGoto} />
          ))}
        </div>
      </CollapsibleContent>
    </Collapsible>
  )
}

export function TocList({ toc, onGoto }: TocListProps) {
  return (
    <div className="flex flex-col">
      {toc.map((entry, index) =>
        entry.children ? (
          <TocGroup key={index} entry={entry} onGoto={onGoto} />
        ) : (
          <TocRow key={index} entry={entry} depth={0} onGoto={onGoto} />
        ),
      )}
    </div>
  )
}
