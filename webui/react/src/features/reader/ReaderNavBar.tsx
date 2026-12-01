import { memo, useEffect, useState } from 'react'
import { ChevronLeft, ChevronRight, ChevronsLeft, ChevronsRight, Redo2, Undo2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { Slider } from '@/components/ui/slider'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'

interface ReaderNavBarProps {
  page: number
  pageCount: number
  siblingPrevious: boolean
  onPreviousBook: () => Promise<void> | void
  onNextBook: () => Promise<void> | void
  onGoToPage: (page: number) => void
  onGoFirst: () => void
  onGoLast: () => void
  onGoPrevious: () => void
  onGoNext: () => void
}

export const ReaderNavBar = memo(function ReaderNavBar({
  page,
  pageCount,
  siblingPrevious,
  onPreviousBook,
  onNextBook,
  onGoToPage,
  onGoFirst,
  onGoLast,
  onGoPrevious,
  onGoNext,
}: ReaderNavBarProps) {
  const { t } = useTranslation()
  const [sliderPage, setSliderPage] = useState<number | null>(null)

  useEffect(() => {
    setSliderPage(null)
  }, [page])

  return (
    <div className="absolute inset-x-0 bottom-0 z-20 border-t border-border bg-sidebar/95 px-2 py-1 pb-[max(0.25rem,env(safe-area-inset-bottom))] text-sidebar-foreground backdrop-blur-xs">
      <div className="flex items-center gap-1">
        <Tooltip>
          <TooltipTrigger asChild>
            <span>
              <Button
                variant="ghost"
                size="icon-sm"
                onClick={() => void onPreviousBook()}
                disabled={!siblingPrevious}
                aria-label={t('reader.previous_book')}
              >
                <Undo2 className="size-4" />
              </Button>
            </span>
          </TooltipTrigger>
          <TooltipContent>{t('reader.previous_book')}</TooltipContent>
        </Tooltip>

        <Tooltip>
          <TooltipTrigger asChild>
            <Button
              variant="ghost"
              size="icon-sm"
              onClick={onGoFirst}
              aria-label={t('reader.first_page')}
              className="hidden sm:inline-flex"
            >
              <ChevronsLeft className="size-4" />
            </Button>
          </TooltipTrigger>
          <TooltipContent>{t('reader.first_page')}</TooltipContent>
        </Tooltip>

        <Button variant="ghost" size="icon-sm" onClick={onGoPrevious} aria-label={t('reader.previous_page')}>
          <ChevronLeft className="size-4" />
        </Button>

        <span className="min-w-9 text-center text-xs tabular-nums">{sliderPage ?? page}</span>

        <Slider
          min={1}
          max={Math.max(1, pageCount)}
          value={[sliderPage ?? page]}
          onValueChange={([value]) => {
            if (value !== undefined) setSliderPage(value)
          }}
          onValueCommit={([value]) => {
            setSliderPage(null)
            if (value !== undefined) onGoToPage(value)
          }}
          className="flex-1"
        />

        <span className="min-w-9 text-center text-xs tabular-nums">{pageCount}</span>

        <Button variant="ghost" size="icon-sm" onClick={onGoNext} aria-label={t('reader.next_page')}>
          <ChevronRight className="size-4" />
        </Button>

        <Tooltip>
          <TooltipTrigger asChild>
            <Button
              variant="ghost"
              size="icon-sm"
              onClick={onGoLast}
              aria-label={t('reader.last_page')}
              className="hidden sm:inline-flex"
            >
              <ChevronsRight className="size-4" />
            </Button>
          </TooltipTrigger>
          <TooltipContent>{t('reader.last_page')}</TooltipContent>
        </Tooltip>

        <Tooltip>
          <TooltipTrigger asChild>
            <Button variant="ghost" size="icon-sm" onClick={() => void onNextBook()} aria-label={t('reader.next_book')}>
              <Redo2 className="size-4" />
            </Button>
          </TooltipTrigger>
          <TooltipContent>{t('reader.next_book')}</TooltipContent>
        </Tooltip>
      </div>
    </div>
  )
})
