import { useEffect, useRef, useState } from 'react'
import { zodResolver } from '@hookform/resolvers/zod'
import { AlertCircle } from 'lucide-react'
import { Controller, useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { z } from 'zod'

import { useSeriesBatchUpdate, useSeriesMutations, useSeriesThumbnails } from '@/api/seriesHooks'
import type { SeriesDto, SeriesMetadataUpdateDto, WebLinkDto } from '@/api/types'
import { LockToggle } from '@/components/LockToggle'
import { PosterManager, type PosterManagerHandle } from '@/components/PosterManager'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Separator } from '@/components/ui/separator'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { Textarea } from '@/components/ui/textarea'
import { errorMessage } from '@/lib/errors'
import { translatePlural } from '@/lib/plural'
import { apiUrl } from '@/lib/urls'
import { useUiStore } from '@/stores/uiStore'

const STATUSES = ['ENDED', 'ONGOING', 'ABANDONED', 'HIATUS'] as const
const DIRECTIONS = ['LEFT_TO_RIGHT', 'RIGHT_TO_LEFT', 'VERTICAL', 'WEBTOON'] as const
const EMPTY_DIRECTION = '__none__'

const schema = z.object({
  title: z.string().min(1, 'validation.required'),
  titleSort: z.string().min(1, 'validation.required'),
  summary: z.string(),
  status: z.enum(STATUSES),
  readingDirection: z.union([z.enum(DIRECTIONS), z.literal('')]),
  publisher: z.string(),
  language: z.string(),
  ageRating: z.string(),
  totalBookCount: z.string(),
  genres: z.string(),
  tags: z.string(),
  sharingLabels: z.string(),
  alternativeTitles: z.string(),
  links: z.string(),
  titleLock: z.boolean(),
  titleSortLock: z.boolean(),
  summaryLock: z.boolean(),
  statusLock: z.boolean(),
  readingDirectionLock: z.boolean(),
  publisherLock: z.boolean(),
  languageLock: z.boolean(),
  ageRatingLock: z.boolean(),
  totalBookCountLock: z.boolean(),
  genresLock: z.boolean(),
  tagsLock: z.boolean(),
  sharingLabelsLock: z.boolean(),
  alternativeTitlesLock: z.boolean(),
  linksLock: z.boolean(),
})

type FormValues = z.infer<typeof schema>
type ValueField = Exclude<keyof FormValues, `${string}Lock`>
type LockField = `${ValueField}Lock`

function splitList(value: string): string[] {
  return value
    .split(',')
    .map((item) => item.trim())
    .filter(Boolean)
}

function joinList(values: string[]): string {
  return values.join(', ')
}

function parseLinks(value: string): WebLinkDto[] {
  return value
    .split('\n')
    .map((line) => line.trim())
    .filter(Boolean)
    .flatMap((line) => {
      const [label, ...rest] = line.split('|')
      const url = rest.join('|').trim()
      return label?.trim() && url ? [{ label: label.trim(), url }] : []
    })
}

function serializeLinks(links: WebLinkDto[]): string {
  return links.map((link) => `${link.label} | ${link.url}`).join('\n')
}

function parseAlternateTitles(value: string) {
  return value
    .split('\n')
    .map((line) => line.trim())
    .filter(Boolean)
    .flatMap((line) => {
      const [label, ...rest] = line.split('|')
      const title = rest.join('|').trim()
      return label?.trim() && title ? [{ label: label.trim(), title }] : []
    })
}

function serializeAlternateTitles(titles: SeriesDto['metadata']['alternateTitles']): string {
  return titles.map((title) => `${title.label} | ${title.title}`).join('\n')
}

function defaultValuesFor(series: SeriesDto | undefined): FormValues {
  const meta = series?.metadata
  return {
    title: meta?.title ?? '',
    titleSort: meta?.titleSort ?? '',
    summary: meta?.summary ?? '',
    status: meta?.status ?? 'ONGOING',
    readingDirection: meta?.readingDirection || '',
    publisher: meta?.publisher ?? '',
    language: meta?.language ?? '',
    ageRating: meta?.ageRating !== undefined ? String(meta.ageRating) : '',
    totalBookCount: meta?.totalBookCount !== undefined ? String(meta.totalBookCount) : '',
    genres: meta ? joinList(meta.genres) : '',
    tags: meta ? joinList(meta.tags) : '',
    sharingLabels: meta ? joinList(meta.sharingLabels) : '',
    alternativeTitles: meta ? serializeAlternateTitles(meta.alternateTitles) : '',
    links: meta ? serializeLinks(meta.links) : '',
    titleLock: meta?.titleLock ?? false,
    titleSortLock: meta?.titleSortLock ?? false,
    summaryLock: meta?.summaryLock ?? false,
    statusLock: meta?.statusLock ?? false,
    readingDirectionLock: meta?.readingDirectionLock ?? false,
    publisherLock: meta?.publisherLock ?? false,
    languageLock: meta?.languageLock ?? false,
    ageRatingLock: meta?.ageRatingLock ?? false,
    totalBookCountLock: meta?.totalBookCountLock ?? false,
    genresLock: meta?.genresLock ?? false,
    tagsLock: meta?.tagsLock ?? false,
    sharingLabelsLock: meta?.sharingLabelsLock ?? false,
    alternativeTitlesLock: meta?.alternateTitlesLock ?? false,
    linksLock: meta?.linksLock ?? false,
  }
}

function buildPayload(values: FormValues, dirty: Partial<Record<keyof FormValues, boolean>>): SeriesMetadataUpdateDto {
  const payload: SeriesMetadataUpdateDto = {}
  if (dirty.title) payload.title = values.title
  if (dirty.titleLock) payload.titleLock = values.titleLock
  if (dirty.titleSort) payload.titleSort = values.titleSort
  if (dirty.titleSortLock) payload.titleSortLock = values.titleSortLock
  if (dirty.summary) payload.summary = values.summary
  if (dirty.summaryLock) payload.summaryLock = values.summaryLock
  if (dirty.status) payload.status = values.status
  if (dirty.statusLock) payload.statusLock = values.statusLock
  if (dirty.readingDirection) payload.readingDirection = values.readingDirection
  if (dirty.readingDirectionLock) payload.readingDirectionLock = values.readingDirectionLock
  if (dirty.publisher) payload.publisher = values.publisher
  if (dirty.publisherLock) payload.publisherLock = values.publisherLock
  if (dirty.language) payload.language = values.language
  if (dirty.languageLock) payload.languageLock = values.languageLock
  if (dirty.ageRating) payload.ageRating = values.ageRating === '' ? null : Number(values.ageRating)
  if (dirty.ageRatingLock) payload.ageRatingLock = values.ageRatingLock
  if (dirty.totalBookCount) payload.totalBookCount = values.totalBookCount === '' ? null : Number(values.totalBookCount)
  if (dirty.totalBookCountLock) payload.totalBookCountLock = values.totalBookCountLock
  if (dirty.genres) payload.genres = splitList(values.genres)
  if (dirty.genresLock) payload.genresLock = values.genresLock
  if (dirty.tags) payload.tags = splitList(values.tags)
  if (dirty.tagsLock) payload.tagsLock = values.tagsLock
  if (dirty.sharingLabels) payload.sharingLabels = splitList(values.sharingLabels)
  if (dirty.sharingLabelsLock) payload.sharingLabelsLock = values.sharingLabelsLock
  if (dirty.alternativeTitles) payload.alternateTitles = parseAlternateTitles(values.alternativeTitles)
  if (dirty.alternativeTitlesLock) payload.alternateTitlesLock = values.alternativeTitlesLock
  if (dirty.links) payload.links = parseLinks(values.links)
  if (dirty.linksLock) payload.linksLock = values.linksLock
  return payload
}

interface EditSeriesDialogProps {
  open: boolean
  series?: SeriesDto
  seriesList?: SeriesDto[]
  onClose: () => void
}

export function EditSeriesDialog({ open, series, seriesList, onClose }: EditSeriesDialogProps) {
  const { t } = useTranslation()
  const locale = useUiStore((state) => state.locale)
  const targets = seriesList && seriesList.length > 0 ? seriesList : series ? [series] : []
  const base = targets[0]
  const isBatch = targets.length > 1
  const mutations = useSeriesMutations(base?.id)
  const batch = useSeriesBatchUpdate()
  const [tab, setTab] = useState<'general' | 'poster'>('general')
  const [submitError, setSubmitError] = useState<string | null>(null)
  const posterRef = useRef<PosterManagerHandle>(null)
  const thumbnails = useSeriesThumbnails(base?.id, open && !isBatch)
  const {
    control,
    handleSubmit,
    reset,
    getValues,
    setValue,
    formState: { errors, dirtyFields, isSubmitting },
  } = useForm<FormValues>({ resolver: zodResolver(schema), defaultValues: defaultValuesFor(base) })

  useEffect(() => {
    if (open && base) {
      reset(defaultValuesFor(base))
      setTab('general')
      setSubmitError(null)
    }
  }, [base, open, reset])

  const submit = handleSubmit(async (values) => {
    setSubmitError(null)
    try {
      if (!isBatch) await posterRef.current?.commit()
      const payload = buildPayload(values, dirtyFields)
      if (Object.keys(payload).length > 0) {
        if (isBatch) {
          await batch.mutateAsync({ seriesIds: targets.map((item) => item.id), metadata: payload })
        } else {
          await mutations.update.mutateAsync(payload)
        }
      }
      onClose()
    } catch (cause) {
      setSubmitError(errorMessage(cause, t('common.error')))
    }
  })

  const lockAdornment = (name: ValueField) => {
    const lockName = `${name}Lock` as LockField
    return (
      <Controller
        name={lockName}
        control={control}
        render={({ field: lockProps }) => (
          <LockToggle locked={Boolean(lockProps.value)} onToggle={() => lockProps.onChange(!lockProps.value)} />
        )}
      />
    )
  }

  const autoLock = (name: ValueField) => {
    const lockName = `${name}Lock` as LockField
    if (!getValues(lockName)) setValue(lockName, true, { shouldDirty: true })
  }

  const field = (
    name: ValueField,
    label: string,
    options: { multiline?: boolean; rows?: number; required?: boolean; helper?: string } = {},
  ) => (
    <Controller
      name={name}
      control={control}
      render={({ field: props }) => (
        <div className="flex flex-1 flex-col gap-1.5">
          <Label htmlFor={`edit-series-${name}`} className="text-xs text-muted-foreground">
            {label}
            {options.required && <span className="text-destructive">*</span>}
          </Label>
          <div className="flex items-start gap-1.5">
            <div className="pt-1">{lockAdornment(name)}</div>
            <div className="flex-1 space-y-1">
              {options.multiline ? (
                <Textarea
                  id={`edit-series-${name}`}
                  {...props}
                  rows={options.rows ?? 3}
                  onChange={(event) => {
                    props.onChange(event)
                    autoLock(name)
                  }}
                  aria-invalid={Boolean(errors[name])}
                />
              ) : (
                <Input
                  id={`edit-series-${name}`}
                  {...props}
                  onChange={(event) => {
                    props.onChange(event)
                    autoLock(name)
                  }}
                  aria-invalid={Boolean(errors[name])}
                />
              )}
              {errors[name] ? (
                <p className="text-xs text-destructive">{t(errors[name]?.message ?? 'common.error')}</p>
              ) : options.helper ? (
                <p className="text-xs text-muted-foreground">{options.helper}</p>
              ) : null}
            </div>
          </div>
        </div>
      )}
    />
  )

  return (
    <Dialog open={open} onOpenChange={(next) => !next && onClose()}>
      <DialogContent className="max-w-3xl">
        <DialogHeader>
          <DialogTitle>
            {isBatch
              ? translatePlural(t, locale, 'dialog.edit_series.dialog_title_multiple', targets.length)
              : t('dialog.edit_series.dialog_title_single', { series: base?.metadata.title ?? '' })}
          </DialogTitle>
        </DialogHeader>

        <Tabs value={isBatch ? 'general' : tab} onValueChange={(value) => setTab(value as 'general' | 'poster')} className="gap-4">
          {!isBatch && (
            <TabsList>
              <TabsTrigger value="general">{t('dialog.edit_series.tab_general')}</TabsTrigger>
              <TabsTrigger value="poster">{t('dialog.edit_series.tab_poster')}</TabsTrigger>
            </TabsList>
          )}

          {(submitError || mutations.update.isError || batch.isError) && (
            <Alert variant="destructive">
              <AlertCircle />
              <AlertDescription>
                {submitError ?? errorMessage(mutations.update.error ?? batch.error, t('common.error'))}
              </AlertDescription>
            </Alert>
          )}

          {!isBatch && (
            <TabsContent value="poster" forceMount className={tab === 'poster' ? 'mt-0 block' : 'hidden'}>
              {base && (
                <PosterManager
                  ref={posterRef}
                  open={open}
                  thumbnails={thumbnails.data}
                  imageUrl={(thumbnailId) => apiUrl(`/api/v1/series/${base.id}/thumbnails/${thumbnailId}`)}
                  upload={(input) => mutations.uploadThumbnail.mutateAsync(input)}
                  select={(thumbnailId) => mutations.selectThumbnail.mutateAsync(thumbnailId)}
                  remove={(thumbnailId) => mutations.deleteThumbnail.mutateAsync(thumbnailId)}
                />
              )}
            </TabsContent>
          )}

          <TabsContent
            value="general"
            forceMount
            {...(isBatch ? { role: 'presentation', 'aria-labelledby': undefined, tabIndex: undefined } : {})}
            className={tab === 'general' || isBatch ? 'mt-0 flex flex-col gap-4' : 'hidden'}
          >
            <h3 className="text-xs font-semibold uppercase tracking-wide text-muted-foreground">
              {t('dialog.edit_series.tab_titles')}
            </h3>
            {field('title', t('dialog.edit_series.field_title'), { required: true })}
            {field('titleSort', t('dialog.edit_series.field_sort_title'), { required: true })}
            {field('summary', t('dialog.edit_series.field_summary'), { multiline: true, rows: 3 })}
            {field('alternativeTitles', t('dialog.edit_series.tab_titles'), {
              multiline: true,
              rows: 2,
              helper: t('hints.alternate_titles_per_line'),
            })}

            <Separator />
            <h3 className="text-xs font-semibold uppercase tracking-wide text-muted-foreground">
              {t('dialog.edit_series.tab_general')}
            </h3>
            <div className="flex flex-col gap-4 sm:flex-row">
              <Controller
                name="status"
                control={control}
                render={({ field: props }) => (
                  <div className="flex flex-1 flex-col gap-1.5">
                    <Label htmlFor="edit-series-status" className="text-xs text-muted-foreground">
                      {t('dialog.edit_series.field_status')}
                    </Label>
                    <div className="flex items-center gap-1.5">
                      {lockAdornment('status')}
                      <Select
                        value={props.value}
                        onValueChange={(value) => {
                          props.onChange(value)
                          autoLock('status')
                        }}
                      >
                        <SelectTrigger id="edit-series-status" className="w-full">
                          <SelectValue />
                        </SelectTrigger>
                        <SelectContent>
                          {STATUSES.map((status) => (
                            <SelectItem key={status} value={status}>
                              {t(`enums.series_status.${status}`)}
                            </SelectItem>
                          ))}
                        </SelectContent>
                      </Select>
                    </div>
                  </div>
                )}
              />
              <Controller
                name="readingDirection"
                control={control}
                render={({ field: props }) => (
                  <div className="flex flex-1 flex-col gap-1.5">
                    <Label htmlFor="edit-series-direction" className="text-xs text-muted-foreground">
                      {t('dialog.edit_series.field_reading_direction')}
                    </Label>
                    <div className="flex items-center gap-1.5">
                      {lockAdornment('readingDirection')}
                      <Select
                        value={props.value || EMPTY_DIRECTION}
                        onValueChange={(value) => {
                          props.onChange(value === EMPTY_DIRECTION ? '' : value)
                          autoLock('readingDirection')
                        }}
                      >
                        <SelectTrigger id="edit-series-direction" className="w-full">
                          <SelectValue />
                        </SelectTrigger>
                        <SelectContent>
                          <SelectItem value={EMPTY_DIRECTION}>—</SelectItem>
                          {DIRECTIONS.map((direction) => (
                            <SelectItem key={direction} value={direction}>
                              {t(`enums.reading_direction.${direction}`)}
                            </SelectItem>
                          ))}
                        </SelectContent>
                      </Select>
                    </div>
                  </div>
                )}
              />
            </div>

            <div className="flex flex-col gap-4 sm:flex-row">
              {field('publisher', t('dialog.edit_series.field_publisher'))}
              {field('language', t('dialog.edit_series.field_language'), {
                helper: t('dialog.edit_series.field_language_hint'),
              })}
            </div>
            <div className="flex flex-col gap-4 sm:flex-row">
              {field('ageRating', t('dialog.edit_series.field_age_rating'))}
              {field('totalBookCount', t('dialog.edit_series.field_total_book_count'))}
            </div>

            <Separator />
            <h3 className="text-xs font-semibold uppercase tracking-wide text-muted-foreground">
              {t('dialog.edit_series.tab_tags')}
            </h3>
            {field('genres', t('dialog.edit_series.field_genres'), { helper: t('hints.comma_separated') })}
            {field('tags', t('dialog.edit_series.field_tags'), { helper: t('hints.comma_separated') })}

            <Separator />
            <h3 className="text-xs font-semibold uppercase tracking-wide text-muted-foreground">
              {t('dialog.edit_series.tab_sharing')}
            </h3>
            {field('sharingLabels', t('dialog.edit_series.field_labels'), { helper: t('hints.comma_separated') })}

            <Separator />
            <h3 className="text-xs font-semibold uppercase tracking-wide text-muted-foreground">
              {t('dialog.edit_books.tab_links')}
            </h3>
            {field('links', t('dialog.edit_books.tab_links'), {
              multiline: true,
              rows: 2,
              helper: t('hints.links_per_line'),
            })}
          </TabsContent>
        </Tabs>

        <DialogFooter>
          <Button variant="ghost" onClick={onClose}>
            {t('dialog.edit_series.button_cancel')}
          </Button>
          <Button
            onClick={() => void submit()}
            disabled={isSubmitting || mutations.update.isPending || batch.isPending}
          >
            {t('dialog.edit_series.button_confirm')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
