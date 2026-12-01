import { useTranslation } from 'react-i18next'

import { Label } from '@/components/ui/label'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Separator } from '@/components/ui/separator'
import { Sheet, SheetContent, SheetHeader, SheetTitle } from '@/components/ui/sheet'
import { Switch } from '@/components/ui/switch'
import { PAGE_LAYOUTS, type PageLayout } from '@/lib/bookSpreads'
import { READER_NEXT_BOOK_MODES, type ReaderNextBookMode } from '@/lib/readerNextBook'
import type { ContinuousScale, PagedScale, ReaderBackground, ReaderDirection } from '@/stores/readerStore'

import {
  CONTINUOUS_SCALES,
  PAGE_MARGIN_VALUES,
  PAGED_SCALES,
  READER_BACKGROUNDS,
  READER_DIRECTIONS,
  SIDE_PADDING_VALUES,
} from './readerSettingsOptions'

export interface ReaderSettingsValue {
  direction: ReaderDirection
  pageLayout: PageLayout
  backgroundColor: ReaderBackground
  pagedScale: PagedScale
  continuousScale: ContinuousScale
  sidePadding: number
  pageMargin: number
  swipe: boolean
  animations: boolean
  alwaysFullscreen: boolean
  nextBookMode: ReaderNextBookMode
}

export type ReaderSettingsPatch = Omit<ReaderSettingsValue, 'direction'>

interface ReaderSettingsDrawerProps {
  open: boolean
  value: ReaderSettingsValue
  showNextBookMode: boolean
  fullscreenEnabled: boolean
  onClose: () => void
  onDirectionChange: (direction: ReaderDirection) => void
  onChange: (patch: Partial<ReaderSettingsPatch>) => void
}

function SectionLabel({ children }: { children: string }) {
  return <h3 className="text-xs font-bold uppercase tracking-wider text-muted-foreground">{children}</h3>
}

export function ReaderSettingsDrawer({
  open,
  value,
  showNextBookMode,
  fullscreenEnabled,
  onClose,
  onDirectionChange,
  onChange,
}: ReaderSettingsDrawerProps) {
  const { t } = useTranslation()
  const webtoon = value.direction === 'WEBTOON'

  return (
    <Sheet open={open} onOpenChange={(next) => !next && onClose()}>
      <SheetContent side="right" className="w-full max-w-[380px] p-0">
        <SheetHeader className="border-b border-border px-5 py-4">
          <SheetTitle>{t('bookreader.reader_settings')}</SheetTitle>
        </SheetHeader>
        <div className="flex flex-1 flex-col gap-4 overflow-y-auto p-5">
          <SectionLabel>{t('bookreader.settings.general')}</SectionLabel>

          <div className="flex flex-col gap-1.5">
            <Label htmlFor="reader-mode" className="text-xs text-muted-foreground">
              {t('bookreader.settings.reading_mode')}
            </Label>
            <Select value={value.direction} onValueChange={(next) => onDirectionChange(next as ReaderDirection)}>
              <SelectTrigger id="reader-mode" className="w-full">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {READER_DIRECTIONS.map((direction) => (
                  <SelectItem key={direction} value={direction}>
                    {t(`enums.reading_direction.${direction}`)}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>

          <Label htmlFor="reader-animations" className="cursor-pointer justify-between font-normal">
            <span>{t('bookreader.settings.animate_page_transitions')}</span>
            <Switch
              id="reader-animations"
              checked={value.animations}
              onCheckedChange={(checked) => onChange({ animations: checked })}
            />
          </Label>

          <Label htmlFor="reader-swipe" className="cursor-pointer justify-between font-normal">
            <span>{t('bookreader.settings.gestures')}</span>
            <Switch
              id="reader-swipe"
              checked={value.swipe}
              onCheckedChange={(checked) => onChange({ swipe: checked })}
            />
          </Label>

          <Label htmlFor="reader-fullscreen" className="cursor-pointer justify-between font-normal">
            <span>{t('bookreader.settings.always_fullscreen')}</span>
            <Switch
              id="reader-fullscreen"
              checked={value.alwaysFullscreen}
              disabled={!fullscreenEnabled}
              onCheckedChange={(checked) => onChange({ alwaysFullscreen: checked })}
            />
          </Label>

          {showNextBookMode && (
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="reader-next-mode" className="text-xs text-muted-foreground">
                {t('bookreader.settings.next_book_mode')}
              </Label>
              <Select
                value={value.nextBookMode}
                onValueChange={(next) => onChange({ nextBookMode: next as ReaderNextBookMode })}
              >
                <SelectTrigger id="reader-next-mode" className="w-full">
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

          <Separator />
          <SectionLabel>{t('bookreader.settings.display')}</SectionLabel>

          <div className="flex flex-col gap-1.5">
            <Label htmlFor="reader-bg" className="text-xs text-muted-foreground">
              {t('bookreader.settings.background_color')}
            </Label>
            <Select
              value={value.backgroundColor}
              onValueChange={(next) => onChange({ backgroundColor: next as ReaderBackground })}
            >
              <SelectTrigger id="reader-bg" className="w-full">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {READER_BACKGROUNDS.map((background) => (
                  <SelectItem key={background} value={background}>
                    {t(`bookreader.settings.background_colors.${background}`)}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>

          {webtoon ? (
            <>
              <Separator />
              <SectionLabel>{t('bookreader.settings.webtoon')}</SectionLabel>
              <div className="flex flex-col gap-1.5">
                <Label htmlFor="reader-continuous-scale" className="text-xs text-muted-foreground">
                  {t('bookreader.settings.scale_type')}
                </Label>
                <Select
                  value={value.continuousScale}
                  onValueChange={(next) => onChange({ continuousScale: next as ContinuousScale })}
                >
                  <SelectTrigger id="reader-continuous-scale" className="w-full">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    {CONTINUOUS_SCALES.map((scale) => (
                      <SelectItem key={scale} value={scale}>
                        {t(`bookreader.scale_type.continuous_${scale}`)}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </div>
              <div className="flex flex-col gap-1.5">
                <Label htmlFor="reader-side-padding" className="text-xs text-muted-foreground">
                  {t('bookreader.settings.side_padding')}
                </Label>
                <Select
                  value={String(value.sidePadding)}
                  onValueChange={(next) => onChange({ sidePadding: Number(next) })}
                >
                  <SelectTrigger id="reader-side-padding" className="w-full">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    {SIDE_PADDING_VALUES.map((padding) => (
                      <SelectItem key={padding} value={String(padding)}>
                        {padding === 0 ? t('bookreader.settings.side_padding_none') : `${padding}%`}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </div>
              <div className="flex flex-col gap-1.5">
                <Label htmlFor="reader-page-margin" className="text-xs text-muted-foreground">
                  {t('bookreader.settings.page_margin')}
                </Label>
                <Select
                  value={String(value.pageMargin)}
                  onValueChange={(next) => onChange({ pageMargin: Number(next) })}
                >
                  <SelectTrigger id="reader-page-margin" className="w-full">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    {PAGE_MARGIN_VALUES.map((margin) => (
                      <SelectItem key={margin} value={String(margin)}>
                        {margin === 0 ? t('bookreader.settings.side_padding_none') : `${margin}px`}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </div>
            </>
          ) : (
            <>
              <Separator />
              <SectionLabel>{t('bookreader.settings.paged')}</SectionLabel>
              <div className="flex flex-col gap-1.5">
                <Label htmlFor="reader-paged-scale" className="text-xs text-muted-foreground">
                  {t('bookreader.settings.scale_type')}
                </Label>
                <Select
                  value={value.pagedScale}
                  onValueChange={(next) => onChange({ pagedScale: next as PagedScale })}
                >
                  <SelectTrigger id="reader-paged-scale" className="w-full">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    {PAGED_SCALES.map((scale) => (
                      <SelectItem key={scale} value={scale}>
                        {t(`bookreader.scale_type.${scale.replaceAll('-', '_')}`)}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </div>
              <div className="flex flex-col gap-1.5">
                <Label htmlFor="reader-page-layout" className="text-xs text-muted-foreground">
                  {t('bookreader.settings.page_layout')}
                </Label>
                <Select
                  value={value.pageLayout}
                  onValueChange={(next) => onChange({ pageLayout: next as PageLayout })}
                >
                  <SelectTrigger id="reader-page-layout" className="w-full">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    {PAGE_LAYOUTS.map((layout) => (
                      <SelectItem key={layout} value={layout}>
                        {t(`bookreader.paged_reader_layout.${layout.replaceAll('-', '_')}`)}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </div>
            </>
          )}

          <p className="pt-1 text-xs text-muted-foreground">{t('reader.settings_hint')}</p>
        </div>
      </SheetContent>
    </Sheet>
  )
}
