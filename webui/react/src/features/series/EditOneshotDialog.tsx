import { useEffect, useMemo, useRef, useState } from 'react'
import { AlertCircle } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { useBookMutations, useBookThumbnails, useBooksList } from '@/api/bookHooks'
import { useSeriesMutations } from '@/api/seriesHooks'
import type { BookDto, SeriesDto } from '@/api/types'
import { LockToggle } from '@/components/LockToggle'
import { PosterManager, type PosterManagerHandle } from '@/components/PosterManager'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Separator } from '@/components/ui/separator'
import { Spinner } from '@/components/ui/spinner'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { Textarea } from '@/components/ui/textarea'
import { errorMessage } from '@/lib/errors'
import { translatePlural } from '@/lib/plural'
import { apiUrl } from '@/lib/urls'
import { useUiStore } from '@/stores/uiStore'

const STATUSES = ['ENDED', 'ONGOING', 'ABANDONED', 'HIATUS'] as const
const DIRECTIONS = ['LEFT_TO_RIGHT', 'RIGHT_TO_LEFT', 'VERTICAL', 'WEBTOON'] as const
const EMPTY_DIRECTION = '__none__'

interface SeriesForm {
  title: string
  titleLock: boolean
  titleSort: string
  titleSortLock: boolean
  summary: string
  summaryLock: boolean
  status: string
  statusLock: boolean
  readingDirection: string
  readingDirectionLock: boolean
  publisher: string
  publisherLock: boolean
  language: string
  languageLock: boolean
  ageRating: string
  ageRatingLock: boolean
  genres: string
  genresLock: boolean
  tags: string
  tagsLock: boolean
}

interface BookForm {
  title: string
  titleLock: boolean
  number: string
  numberLock: boolean
  summary: string
  summaryLock: boolean
  releaseDate: string
  releaseDateLock: boolean
  tags: string
  tagsLock: boolean
}

type SeriesValueField = Exclude<keyof SeriesForm, `${string}Lock`>
type SeriesLockField = `${SeriesValueField}Lock`
type BookValueField = Exclude<keyof BookForm, `${string}Lock`>
type BookLockField = `${BookValueField}Lock`

interface EditOneshotDialogProps {
  open: boolean
  series: SeriesDto
  onClose: () => void
}

export function EditOneshotDialog({ open, series, onClose }: EditOneshotDialogProps) {
  const { t } = useTranslation()
  const locale = useUiStore((state) => state.locale)
  const bookSearch = useMemo(
    () => ({ condition: { seriesId: { operator: 'is', value: series.id } as const } }),
    [series.id],
  )
  const books = useBooksList(bookSearch, { size: 1 }, open)
  const book = books.data?.content[0]
  const seriesMutations = useSeriesMutations(series.id)
  const bookMutations = useBookMutations(book?.id)
  const [tab, setTab] = useState<'general' | 'poster'>('general')
  const posterRef = useRef<PosterManagerHandle>(null)
  const thumbnails = useBookThumbnails(book?.id, open && Boolean(book))

  const [seriesForm, setSeriesForm] = useState<SeriesForm>(() => seriesDefaults(series))
  const [bookForm, setBookForm] = useState<BookForm>(() => bookDefaults(undefined))

  useEffect(() => {
    if (!open) return
    setSeriesForm(seriesDefaults(series))
    setBookForm(bookDefaults(book))
    setTab('general')
  }, [book, open, series])

  const saving = seriesMutations.update.isPending || bookMutations.update.isPending
  const error = seriesMutations.update.error ?? bookMutations.update.error

  const save = async () => {
    if (!book) return
    try {
      await posterRef.current?.commit()
      const seriesPayload = diffSeries(series, seriesForm)
      if (Object.keys(seriesPayload).length > 0) await seriesMutations.update.mutateAsync(seriesPayload)
      const bookPayload = diffBook(book, bookForm)
      if (Object.keys(bookPayload).length > 0) await bookMutations.update.mutateAsync(bookPayload)
      onClose()
    } catch {
      // Mutations expose their error state in the dialog.
    }
  }

  const changeSeries = (name: SeriesValueField, value: string) => {
    const lockName = `${name}Lock` as SeriesLockField
    setSeriesForm((current) => ({ ...current, [name]: value, [lockName]: true }))
  }
  const changeBook = (name: BookValueField, value: string) => {
    const lockName = `${name}Lock` as BookLockField
    setBookForm((current) => ({ ...current, [name]: value, [lockName]: true }))
  }
  const toggleSeriesLock = (name: SeriesValueField) => {
    const lockName = `${name}Lock` as SeriesLockField
    setSeriesForm((current) => ({ ...current, [lockName]: !current[lockName] }))
  }
  const toggleBookLock = (name: BookValueField) => {
    const lockName = `${name}Lock` as BookLockField
    setBookForm((current) => ({ ...current, [lockName]: !current[lockName] }))
  }

  const seriesLockAdornment = (name: SeriesValueField) => {
    const lockName = `${name}Lock` as SeriesLockField
    return <LockToggle locked={seriesForm[lockName]} onToggle={() => toggleSeriesLock(name)} />
  }
  const bookLockAdornment = (name: BookValueField) => {
    const lockName = `${name}Lock` as BookLockField
    return <LockToggle locked={bookForm[lockName]} onToggle={() => toggleBookLock(name)} />
  }

  const seriesField = (
    name: SeriesValueField,
    label: string,
    options: { multiline?: boolean; rows?: number; helper?: string } = {},
  ) => (
    <div className="flex flex-1 flex-col gap-1.5">
      <Label htmlFor={`oneshot-series-${name}`} className="text-xs text-muted-foreground">
        {label}
      </Label>
      <div className="flex items-start gap-1.5">
        <div className="pt-1">{seriesLockAdornment(name)}</div>
        <div className="flex-1 space-y-1">
          {options.multiline ? (
            <Textarea
              id={`oneshot-series-${name}`}
              rows={options.rows ?? 2}
              value={seriesForm[name]}
              onChange={(event) => changeSeries(name, event.target.value)}
            />
          ) : (
            <Input
              id={`oneshot-series-${name}`}
              value={seriesForm[name]}
              onChange={(event) => changeSeries(name, event.target.value)}
            />
          )}
          {options.helper && <p className="text-xs text-muted-foreground">{options.helper}</p>}
        </div>
      </div>
    </div>
  )

  const bookField = (
    name: BookValueField,
    label: string,
    options: { multiline?: boolean; rows?: number; helper?: string; type?: string } = {},
  ) => (
    <div className="flex flex-1 flex-col gap-1.5">
      <Label htmlFor={`oneshot-book-${name}`} className="text-xs text-muted-foreground">
        {label}
      </Label>
      <div className="flex items-start gap-1.5">
        <div className="pt-1">{bookLockAdornment(name)}</div>
        <div className="flex-1 space-y-1">
          {options.multiline ? (
            <Textarea
              id={`oneshot-book-${name}`}
              rows={options.rows ?? 2}
              value={bookForm[name]}
              onChange={(event) => changeBook(name, event.target.value)}
            />
          ) : (
            <Input
              id={`oneshot-book-${name}`}
              type={options.type}
              value={bookForm[name]}
              onChange={(event) => changeBook(name, event.target.value)}
            />
          )}
          {options.helper && <p className="text-xs text-muted-foreground">{options.helper}</p>}
        </div>
      </div>
    </div>
  )

  return (
    <Dialog open={open} onOpenChange={(next) => !next && onClose()}>
      <DialogContent className="max-w-3xl">
        <DialogHeader>
          <DialogTitle>{t('dialog.edit_books.dialog_title_single', { book: book?.metadata.title ?? '' })}</DialogTitle>
        </DialogHeader>

        <Tabs value={tab} onValueChange={(value) => setTab(value as 'general' | 'poster')} className="gap-4">
          <TabsList>
            <TabsTrigger value="general">{t('dialog.edit_books.tab_general')}</TabsTrigger>
            <TabsTrigger value="poster">{t('dialog.edit_books.tab_poster')}</TabsTrigger>
          </TabsList>
          {error && (
            <Alert variant="destructive">
              <AlertCircle />
              <AlertDescription>{errorMessage(error, t('common.error'))}</AlertDescription>
            </Alert>
          )}

          <TabsContent value="poster" forceMount className={tab === 'poster' ? 'mt-0 block' : 'hidden'}>
            {book && (
              <PosterManager
                ref={posterRef}
                open={open}
                thumbnails={thumbnails.data}
                imageUrl={(thumbnailId) => apiUrl(`/api/v1/books/${book.id}/thumbnails/${thumbnailId}`)}
                upload={(input) => bookMutations.uploadThumbnail.mutateAsync(input)}
                select={(thumbnailId) => bookMutations.selectThumbnail.mutateAsync(thumbnailId)}
                remove={(thumbnailId) => bookMutations.deleteThumbnail.mutateAsync(thumbnailId)}
              />
            )}
          </TabsContent>

          <TabsContent value="general" forceMount className={tab === 'general' ? 'mt-0 flex flex-col gap-4' : 'hidden'}>
            {books.isLoading ? (
              <div className="grid place-items-center py-8">
                <Spinner />
              </div>
            ) : (
              <>
                <h3 className="text-xs font-semibold uppercase tracking-wide text-muted-foreground">
                  {translatePlural(t, locale, 'common.series', 1)}
                </h3>
                <div className="flex flex-col gap-4 sm:flex-row">
                  {seriesField('title', t('dialog.edit_series.field_title'))}
                  {seriesField('titleSort', t('dialog.edit_series.field_sort_title'))}
                </div>
                {seriesField('summary', t('dialog.edit_series.field_summary'), { multiline: true, rows: 2 })}

                <div className="flex flex-col gap-4 sm:flex-row">
                  <div className="flex flex-1 flex-col gap-1.5">
                    <Label htmlFor="oneshot-series-status" className="text-xs text-muted-foreground">
                      {t('dialog.edit_series.field_status')}
                    </Label>
                    <div className="flex items-center gap-1.5">
                      {seriesLockAdornment('status')}
                      <Select value={seriesForm.status} onValueChange={(value) => changeSeries('status', value)}>
                        <SelectTrigger id="oneshot-series-status" className="w-full">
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

                  <div className="flex flex-1 flex-col gap-1.5">
                    <Label htmlFor="oneshot-series-direction" className="text-xs text-muted-foreground">
                      {t('dialog.edit_series.field_reading_direction')}
                    </Label>
                    <div className="flex items-center gap-1.5">
                      {seriesLockAdornment('readingDirection')}
                      <Select
                        value={seriesForm.readingDirection || EMPTY_DIRECTION}
                        onValueChange={(value) => changeSeries('readingDirection', value === EMPTY_DIRECTION ? '' : value)}
                      >
                        <SelectTrigger id="oneshot-series-direction" className="w-full">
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
                </div>

                <div className="flex flex-col gap-4 sm:flex-row">
                  {seriesField('publisher', t('dialog.edit_series.field_publisher'))}
                  {seriesField('language', t('dialog.edit_series.field_language'))}
                </div>
                {seriesField('ageRating', t('dialog.edit_series.field_age_rating'))}
                {seriesField('genres', t('dialog.edit_series.field_genres'), { helper: t('hints.comma_separated') })}
                {seriesField('tags', t('dialog.edit_series.field_tags'), { helper: t('hints.comma_separated') })}

                <Separator />
                <h3 className="text-xs font-semibold uppercase tracking-wide text-muted-foreground">{t('common.book')}</h3>
                <div className="flex flex-col gap-4 sm:flex-row">
                  {bookField('title', t('dialog.edit_books.field_title'))}
                  {bookField('number', t('dialog.edit_books.field_number'))}
                </div>
                {bookField('summary', t('dialog.edit_books.field_summary'), { multiline: true, rows: 2 })}
                <div className="flex flex-col gap-4 sm:flex-row">
                  {bookField('releaseDate', t('dialog.edit_books.field_release_date'), { type: 'date' })}
                  {bookField('tags', t('dialog.edit_books.field_tags'), { helper: t('hints.comma_separated') })}
                </div>
              </>
            )}
          </TabsContent>
        </Tabs>

        <DialogFooter>
          <Button variant="ghost" onClick={onClose}>
            {t('dialog.edit_books.button_cancel')}
          </Button>
          <Button onClick={() => void save()} disabled={saving || !book}>
            {t('dialog.edit_books.button_confirm')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

function seriesDefaults(series: SeriesDto): SeriesForm {
  const meta = series.metadata
  return {
    title: meta.title,
    titleLock: meta.titleLock,
    titleSort: meta.titleSort,
    titleSortLock: meta.titleSortLock,
    summary: meta.summary,
    summaryLock: meta.summaryLock,
    status: meta.status,
    statusLock: meta.statusLock,
    readingDirection: meta.readingDirection,
    readingDirectionLock: meta.readingDirectionLock,
    publisher: meta.publisher,
    publisherLock: meta.publisherLock,
    language: meta.language,
    languageLock: meta.languageLock,
    ageRating: meta.ageRating !== undefined && meta.ageRating !== null ? String(meta.ageRating) : '',
    ageRatingLock: meta.ageRatingLock,
    genres: meta.genres.join(', '),
    genresLock: meta.genresLock,
    tags: meta.tags.join(', '),
    tagsLock: meta.tagsLock,
  }
}

function bookDefaults(book: BookDto | undefined): BookForm {
  const meta = book?.metadata
  return {
    title: meta?.title ?? '',
    titleLock: meta?.titleLock ?? false,
    number: meta?.number ?? '',
    numberLock: meta?.numberLock ?? false,
    summary: meta?.summary ?? '',
    summaryLock: meta?.summaryLock ?? false,
    releaseDate: meta?.releaseDate ? meta.releaseDate.slice(0, 10) : '',
    releaseDateLock: meta?.releaseDateLock ?? false,
    tags: meta ? meta.tags.join(', ') : '',
    tagsLock: meta?.tagsLock ?? false,
  }
}

function splitList(value: string): string[] {
  return value
    .split(',')
    .map((item) => item.trim())
    .filter(Boolean)
}

function diffSeries(series: SeriesDto, form: SeriesForm) {
  const payload: import('@/api/types').SeriesMetadataUpdateDto = {}
  const meta = series.metadata
  if (form.title !== meta.title) payload.title = form.title
  if (form.titleLock !== meta.titleLock) payload.titleLock = form.titleLock
  if (form.titleSort !== meta.titleSort) payload.titleSort = form.titleSort
  if (form.titleSortLock !== meta.titleSortLock) payload.titleSortLock = form.titleSortLock
  if (form.summary !== meta.summary) payload.summary = form.summary
  if (form.summaryLock !== meta.summaryLock) payload.summaryLock = form.summaryLock
  if (form.status !== meta.status) payload.status = form.status as SeriesDto['metadata']['status']
  if (form.statusLock !== meta.statusLock) payload.statusLock = form.statusLock
  if (form.readingDirection !== meta.readingDirection) {
    payload.readingDirection = form.readingDirection as SeriesDto['metadata']['readingDirection']
  }
  if (form.readingDirectionLock !== meta.readingDirectionLock) {
    payload.readingDirectionLock = form.readingDirectionLock
  }
  if (form.publisher !== meta.publisher) payload.publisher = form.publisher
  if (form.publisherLock !== meta.publisherLock) payload.publisherLock = form.publisherLock
  if (form.language !== meta.language) payload.language = form.language
  if (form.languageLock !== meta.languageLock) payload.languageLock = form.languageLock
  const ageRating = form.ageRating === '' ? null : Number(form.ageRating)
  if (ageRating !== (meta.ageRating ?? null)) payload.ageRating = ageRating
  if (form.ageRatingLock !== meta.ageRatingLock) payload.ageRatingLock = form.ageRatingLock
  if (form.genres !== meta.genres.join(', ')) payload.genres = splitList(form.genres)
  if (form.genresLock !== meta.genresLock) payload.genresLock = form.genresLock
  if (form.tags !== meta.tags.join(', ')) payload.tags = splitList(form.tags)
  if (form.tagsLock !== meta.tagsLock) payload.tagsLock = form.tagsLock
  return payload
}

function diffBook(book: BookDto, form: BookForm) {
  const payload: import('@/api/types').BookMetadataUpdateDto = {}
  const meta = book.metadata
  if (form.title !== meta.title) payload.title = form.title
  if (form.titleLock !== meta.titleLock) payload.titleLock = form.titleLock
  if (form.number !== meta.number) payload.number = form.number
  if (form.numberLock !== meta.numberLock) payload.numberLock = form.numberLock
  if (form.summary !== meta.summary) payload.summary = form.summary
  if (form.summaryLock !== meta.summaryLock) payload.summaryLock = form.summaryLock
  const originalDate = meta.releaseDate ? meta.releaseDate.slice(0, 10) : ''
  if (form.releaseDate !== originalDate && form.releaseDate) payload.releaseDate = `${form.releaseDate}T00:00:00Z`
  if (form.releaseDateLock !== meta.releaseDateLock) payload.releaseDateLock = form.releaseDateLock
  if (form.tags !== meta.tags.join(', ')) payload.tags = splitList(form.tags)
  if (form.tagsLock !== meta.tagsLock) payload.tagsLock = form.tagsLock
  return payload
}
