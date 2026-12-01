import { useEffect, useState } from 'react'
import { ChevronLeft, ChevronRight } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog'

interface ViewerPage {
  number: number
  url: string
}

interface TransientBookViewerDialogProps {
  open: boolean
  leftPages: ViewerPage[]
  rightPages?: ViewerPage[]
  onClose: () => void
}

export function TransientBookViewerDialog({ open, leftPages, rightPages, onClose }: TransientBookViewerDialogProps) {
  const { t } = useTranslation()
  const [index, setIndex] = useState(0)
  const comparison = (rightPages?.length ?? 0) > 0
  const max = Math.max(leftPages.length, rightPages?.length ?? 0)

  useEffect(() => {
    if (open) setIndex(0)
  }, [open])

  const clamp = (value: number) => Math.min(Math.max(value, 0), Math.max(max - 1, 0))

  return (
    <Dialog open={open} onOpenChange={(next) => !next && onClose()}>
      <DialogContent className="sm:max-w-5xl">
        <DialogHeader>
          <DialogTitle>
            {comparison ? t('dialog.transient_book_viewer.title_comparison') : t('dialog.transient_book_viewer.title')}
          </DialogTitle>
        </DialogHeader>
        <div className="flex flex-col gap-3 border-t pt-3">
          <div className="flex items-center justify-center gap-4">
            <Button
              variant="ghost"
              size="icon-sm"
              aria-label={t('common.previous')}
              onClick={() => setIndex((current) => clamp(current - 1))}
              disabled={index <= 0}
            >
              <ChevronLeft className="size-4" />
            </Button>
            <span className="text-sm">
              {t('dialog.transient_book_viewer.page_of_pages', { page: index + 1, pages: Math.max(max, 1) })}
            </span>
            <Button
              variant="ghost"
              size="icon-sm"
              aria-label={t('common.next')}
              onClick={() => setIndex((current) => clamp(current + 1))}
              disabled={index >= max - 1}
            >
              <ChevronRight className="size-4" />
            </Button>
          </div>
          <div className="flex justify-center gap-2">
            {[leftPages, rightPages]
              .filter((pages): pages is ViewerPage[] => Boolean(pages))
              .map((pages, column) => (
                <div
                  key={column}
                  className="grid min-h-[240px] flex-1 place-items-center rounded-md bg-[var(--komga-surface-crust)]"
                >
                  {pages[index] ? (
                    <img
                      src={pages[index].url}
                      alt=""
                      className="max-h-[70vh] max-w-full object-contain"
                    />
                  ) : (
                    <span className="text-xs text-muted-foreground">—</span>
                  )}
                </div>
              ))}
          </div>
        </div>
      </DialogContent>
    </Dialog>
  )
}
