import { ALargeSmall, AlignJustify, Minus, Plus } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { Label } from '@/components/ui/label'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Sheet, SheetContent, SheetHeader, SheetTitle } from '@/components/ui/sheet'
import { Slider } from '@/components/ui/slider'
import { Switch } from '@/components/ui/switch'
import { ToggleGroup, ToggleGroupItem } from '@/components/ui/toggle-group'
import { READER_NEXT_BOOK_MODES, type ReaderNextBookMode } from '@/lib/readerNextBook'
import { cn } from '@/lib/utils'
import {
  EPUB_COLUMN_COUNTS,
  EPUB_READING_DIRECTIONS,
  type EpubAppearance,
  type EpubColumnCount,
  type EpubReadingDirection,
} from '@/stores/epubReaderStore'

export interface EpubSettingsValue {
  direction: EpubReadingDirection
  alwaysFullscreen: boolean
  navigationClick: boolean
  navigationButtons: boolean
  nextBookMode: ReaderNextBookMode
  fontFamily: string
  appearance: EpubAppearance
  verticalScroll: boolean
  columnCount: EpubColumnCount
  fontSize: number
  lineHeight: number
  pageMargins: number
}

export type EpubSettingsPatch = Partial<EpubSettingsValue>

interface EpubSettingsDrawerProps {
  open: boolean
  value: EpubSettingsValue
  fixedLayout: boolean
  fontFamilies: { text: string; value: string }[]
  showNextBookMode: boolean
  fullscreenEnabled: boolean
  onClose: () => void
  onChange: (patch: EpubSettingsPatch) => void
}

function SectionLabel({ children }: { children: string }) {
  return <h3 className="text-xs font-bold uppercase tracking-wider text-muted-foreground">{children}</h3>
}

const APPEARANCES: { value: EpubAppearance; labelKey: string; color: string; textColor: string }[] = [
  { value: 'readium-default-on', labelKey: 'enums.epubreader.appearances.day', color: '#ffffff', textColor: '#000000' },
  { value: 'readium-sepia-on', labelKey: 'enums.epubreader.appearances.sepia', color: '#faf4e8', textColor: '#5b5852' },
  { value: 'readium-night-on', labelKey: 'enums.epubreader.appearances.night', color: '#000000', textColor: '#dadada' },
]

function navigationModeValue(click: boolean, buttons: boolean): string {
  return `${buttons ? 'button' : ''}${click ? 'click' : ''}` || 'button'
}

export function EpubSettingsDrawer({
  open,
  value,
  fixedLayout,
  fontFamilies,
  showNextBookMode,
  fullscreenEnabled,
  onClose,
  onChange,
}: EpubSettingsDrawerProps) {
  const { t } = useTranslation()

  return (
    <Sheet open={open} onOpenChange={(next) => !next && onClose()}>
      <SheetContent side="right" className="w-full max-w-[380px] p-0">
        <SheetHeader className="border-b border-border px-5 py-4">
          <SheetTitle>{t('bookreader.reader_settings')}</SheetTitle>
        </SheetHeader>
        <div className="flex flex-1 flex-col gap-4 overflow-y-auto p-5 pb-8">
          <SectionLabel>{t('bookreader.settings.general')}</SectionLabel>

          {fixedLayout && (
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="epub-direction" className="text-xs text-muted-foreground">
                {t('bookreader.settings.reading_mode')}
              </Label>
              <Select
                value={value.direction}
                onValueChange={(next) => onChange({ direction: next as EpubReadingDirection })}
              >
                <SelectTrigger id="epub-direction" className="w-full">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {EPUB_READING_DIRECTIONS.map((direction) => (
                    <SelectItem key={direction} value={direction}>
                      {t(`enums.epubreader.reading_direction.${direction}`)}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>
          )}

          <Label htmlFor="epub-fullscreen" className="cursor-pointer justify-between font-normal">
            <span>{t('bookreader.settings.always_fullscreen')}</span>
            <Switch
              id="epub-fullscreen"
              checked={value.alwaysFullscreen}
              disabled={!fullscreenEnabled}
              onCheckedChange={(checked) => onChange({ alwaysFullscreen: checked })}
            />
          </Label>

          <div className="flex flex-col gap-1.5">
            <Label htmlFor="epub-nav-mode" className="text-xs text-muted-foreground">
              {t('epubreader.settings.navigation_mode')}
            </Label>
            <Select
              value={navigationModeValue(value.navigationClick, value.navigationButtons)}
              onValueChange={(mode) =>
                onChange({ navigationButtons: mode.includes('button'), navigationClick: mode.includes('click') })
              }
            >
              <SelectTrigger id="epub-nav-mode" className="w-full">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="button">{t('epubreader.settings.navigation_options.buttons')}</SelectItem>
                <SelectItem value="click">{t('epubreader.settings.navigation_options.click')}</SelectItem>
                <SelectItem value="buttonclick">{t('epubreader.settings.navigation_options.both')}</SelectItem>
              </SelectContent>
            </Select>
          </div>

          {showNextBookMode && (
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="epub-next-mode" className="text-xs text-muted-foreground">
                {t('bookreader.settings.next_book_mode')}
              </Label>
              <Select
                value={value.nextBookMode}
                onValueChange={(next) => onChange({ nextBookMode: next as ReaderNextBookMode })}
              >
                <SelectTrigger id="epub-next-mode" className="w-full">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {READER_NEXT_BOOK_MODES.map((mode) => (
                    <SelectItem key={mode} value={mode}>
                      {t(`bookreader.settings.next_book_mode_${mode.replaceAll('-', '_')}`)}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>
          )}

          <SectionLabel>{t('bookreader.settings.display')}</SectionLabel>

          {fontFamilies.length > 1 && (
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="epub-font-family" className="text-xs text-muted-foreground">
                {t('epubreader.settings.font_family')}
              </Label>
              <Select value={value.fontFamily} onValueChange={(next) => onChange({ fontFamily: next })}>
                <SelectTrigger id="epub-font-family" className="w-full">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {fontFamilies.map((family) => (
                    <SelectItem key={family.value} value={family.value}>
                      {family.text}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>
          )}

          <div className="flex flex-col gap-1.5">
            <span className="text-xs text-muted-foreground">{t('epubreader.settings.viewing_theme')}</span>
            <div className="flex gap-2">
              {APPEARANCES.map((appearance) => (
                <button
                  key={appearance.value}
                  type="button"
                  onClick={() => onChange({ appearance: appearance.value })}
                  style={{ backgroundColor: appearance.color, color: appearance.textColor }}
                  className={cn(
                    'h-8 min-w-12 cursor-pointer rounded-full border border-border px-3 text-xs font-semibold transition-opacity hover:opacity-85 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring',
                    value.appearance === appearance.value && 'ring-2 ring-primary ring-offset-2 ring-offset-sidebar',
                  )}
                >
                  {t(appearance.labelKey)}
                </button>
              ))}
            </div>
          </div>

          {!fixedLayout && (
            <div className="flex flex-col gap-1.5">
              <span className="text-xs text-muted-foreground">{t('epubreader.settings.layout')}</span>
              <ToggleGroup
                type="single"
                value={value.verticalScroll ? 'scroll' : 'paginated'}
                onValueChange={(next) => {
                  if (next === 'scroll' || next === 'paginated') onChange({ verticalScroll: next === 'scroll' })
                }}
              >
                <ToggleGroupItem value="paginated">{t('epubreader.settings.layout_paginated')}</ToggleGroupItem>
                <ToggleGroupItem value="scroll">{t('epubreader.settings.layout_scroll')}</ToggleGroupItem>
              </ToggleGroup>
            </div>
          )}

          {!value.verticalScroll && (
            <div className="flex flex-col gap-1.5">
              <span className="text-xs text-muted-foreground">{t('epubreader.settings.column_count')}</span>
              <ToggleGroup
                type="single"
                value={value.columnCount}
                onValueChange={(next) => {
                  if (next) onChange({ columnCount: next as EpubColumnCount })
                }}
              >
                {EPUB_COLUMN_COUNTS.map((count) => (
                  <ToggleGroupItem key={count} value={count}>
                    {t(`enums.epubreader.column_count.${count === 'auto' ? 'auto' : count === '1' ? 'one' : 'two'}`)}
                  </ToggleGroupItem>
                ))}
              </ToggleGroup>
            </div>
          )}

          <div className="flex flex-col gap-1.5">
            <span className="flex items-center gap-1.5 text-xs text-muted-foreground">
              <ALargeSmall className="size-4" />
              {value.fontSize}%
            </span>
            <div className="inline-flex w-fit items-center gap-1">
              <Button
                variant="outline"
                size="icon-sm"
                onClick={() => onChange({ fontSize: value.fontSize - 10 })}
                aria-label="decrease font size"
              >
                <Minus className="size-4" />
              </Button>
              <Button
                variant="outline"
                size="icon-sm"
                onClick={() => onChange({ fontSize: value.fontSize + 10 })}
                aria-label="increase font size"
              >
                <Plus className="size-4" />
              </Button>
            </div>
          </div>

          <div className="flex flex-col gap-1.5">
            <span className="flex items-center gap-1.5 text-xs text-muted-foreground">
              <AlignJustify className="size-4" />
              {Math.round(value.lineHeight * 100)}%
            </span>
            <div className="inline-flex w-fit items-center gap-1">
              <Button
                variant="outline"
                size="icon-sm"
                onClick={() => onChange({ lineHeight: value.lineHeight - 0.1 })}
                aria-label="decrease line height"
              >
                <Minus className="size-4" />
              </Button>
              <Button
                variant="outline"
                size="icon-sm"
                onClick={() => onChange({ lineHeight: value.lineHeight + 0.1 })}
                aria-label="increase line height"
              >
                <Plus className="size-4" />
              </Button>
            </div>
          </div>

          <div className="flex flex-col gap-2">
            <span className="text-xs text-muted-foreground">{t('epubreader.settings.page_margins')}</span>
            <Slider
              value={[value.pageMargins]}
              min={0.5}
              max={4}
              step={0.25}
              onValueChange={([next]) => {
                if (next !== undefined) onChange({ pageMargins: next })
              }}
            />
          </div>
        </div>
      </SheetContent>
    </Sheet>
  )
}
