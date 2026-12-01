import { useEffect, useRef, useState } from 'react'
import { zodResolver } from '@hookform/resolvers/zod'
import { AlertCircle } from 'lucide-react'
import { Controller, useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { z } from 'zod'

import { useBatchBookUpdate, useBookMutations, useBookThumbnails } from '@/api/bookHooks'
import type { AuthorDto, BookDto, BookMetadataUpdateDto, WebLinkDto } from '@/api/types'
import { LockToggle } from '@/components/LockToggle'
import { PosterManager, type PosterManagerHandle } from '@/components/PosterManager'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Separator } from '@/components/ui/separator'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { Textarea } from '@/components/ui/textarea'
import { errorMessage } from '@/lib/errors'
import { translatePlural } from '@/lib/plural'
import { apiUrl } from '@/lib/urls'
import { useUiStore } from '@/stores/uiStore'

const schema = z.object({
  title: z.string().min(1, 'validation.required'),
  number: z.string().min(1, 'validation.required'),
  numberSort: z
    .string()
    .refine((value) => value === '' || Number.isFinite(Number(value)), 'validation.number_invalid'),
  summary: z.string(),
  releaseDate: z.string(),
  authors: z.string(),
  tags: z.string(),
  isbn: z.string(),
  links: z.string(),
  titleLock: z.boolean(),
  numberLock: z.boolean(),
  numberSortLock: z.boolean(),
  summaryLock: z.boolean(),
  releaseDateLock: z.boolean(),
  authorsLock: z.boolean(),
  tagsLock: z.boolean(),
  isbnLock: z.boolean(),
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

function parseAuthors(value: string): AuthorDto[] {
  return value
    .split('\n')
    .map((line) => line.trim())
    .filter(Boolean)
    .map((line) => {
      const [name, ...rest] = line.split(',')
      return { name: name.trim(), role: rest.join(',').trim() || 'writer' }
    })
    .filter((author) => author.name)
}

function serializeAuthors(authors: AuthorDto[]): string {
  return authors.map((author) => `${author.name}, ${author.role}`).join('\n')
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

function defaultValuesFor(book: BookDto | undefined): FormValues {
  const meta = book?.metadata
  return {
    title: meta?.title ?? '',
    number: meta?.number ?? '',
    numberSort: meta !== undefined ? String(meta.numberSort) : '',
    summary: meta?.summary ?? '',
    releaseDate: meta?.releaseDate ? meta.releaseDate.slice(0, 10) : '',
    authors: meta ? serializeAuthors(meta.authors) : '',
    tags: meta ? meta.tags.join(', ') : '',
    isbn: meta?.isbn ?? '',
    links: meta ? serializeLinks(meta.links) : '',
    titleLock: meta?.titleLock ?? false,
    numberLock: meta?.numberLock ?? false,
    numberSortLock: meta?.numberSortLock ?? false,
    summaryLock: meta?.summaryLock ?? false,
    releaseDateLock: meta?.releaseDateLock ?? false,
    authorsLock: meta?.authorsLock ?? false,
    tagsLock: meta?.tagsLock ?? false,
    isbnLock: meta?.isbnLock ?? false,
    linksLock: meta?.linksLock ?? false,
  }
}

function buildPayload(values: FormValues, dirty: Partial<Record<keyof FormValues, boolean>>): BookMetadataUpdateDto {
  const payload: BookMetadataUpdateDto = {}
  if (dirty.title) payload.title = values.title
  if (dirty.titleLock) payload.titleLock = values.titleLock
  if (dirty.number) payload.number = values.number
  if (dirty.numberLock) payload.numberLock = values.numberLock
  if (dirty.numberSort) payload.numberSort = Number(values.numberSort)
  if (dirty.numberSortLock) payload.numberSortLock = values.numberSortLock
  if (dirty.summary) payload.summary = values.summary
  if (dirty.summaryLock) payload.summaryLock = values.summaryLock
  if (dirty.releaseDate) payload.releaseDate = values.releaseDate ? `${values.releaseDate}T00:00:00Z` : undefined
  if (dirty.releaseDateLock) payload.releaseDateLock = values.releaseDateLock
  if (dirty.authors) payload.authors = parseAuthors(values.authors)
  if (dirty.authorsLock) payload.authorsLock = values.authorsLock
  if (dirty.tags) payload.tags = splitList(values.tags)
  if (dirty.tagsLock) payload.tagsLock = values.tagsLock
  if (dirty.isbn) payload.isbn = values.isbn
  if (dirty.isbnLock) payload.isbnLock = values.isbnLock
  if (dirty.links) payload.links = parseLinks(values.links)
  if (dirty.linksLock) payload.linksLock = values.linksLock
  return payload
}

interface EditBooksDialogProps {
  open: boolean
  book?: BookDto
  books?: BookDto[]
  onClose: () => void
}

export function EditBooksDialog({ open, book, books, onClose }: EditBooksDialogProps) {
  const { t } = useTranslation()
  const locale = useUiStore((state) => state.locale)
  const targets = books && books.length > 0 ? books : book ? [book] : []
  const base = targets[0]
  const isBatch = targets.length > 1
  const mutations = useBookMutations(base?.id)
  const batch = useBatchBookUpdate()
  const [tab, setTab] = useState<'general' | 'poster'>('general')
  const [submitError, setSubmitError] = useState<string | null>(null)
  const posterRef = useRef<PosterManagerHandle>(null)
  const thumbnails = useBookThumbnails(base?.id, open && !isBatch)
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
          await batch.mutateAsync({ bookIds: targets.map((item) => item.id), metadata: payload })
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
    options: { multiline?: boolean; rows?: number; required?: boolean; helper?: string; type?: string } = {},
  ) => (
    <Controller
      name={name}
      control={control}
      render={({ field: props }) => (
        <div className="flex flex-1 flex-col gap-1.5">
          <Label htmlFor={`edit-book-${name}`} className="text-xs text-muted-foreground">
            {label}
            {options.required && <span className="text-destructive">*</span>}
          </Label>
          <div className="flex items-start gap-1.5">
            <div className="pt-1">{lockAdornment(name)}</div>
            <div className="flex-1 space-y-1">
              {options.multiline ? (
                <Textarea
                  id={`edit-book-${name}`}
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
                  id={`edit-book-${name}`}
                  {...props}
                  type={options.type}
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
              ? translatePlural(t, locale, 'dialog.edit_books.dialog_title_multiple', targets.length)
              : t('dialog.edit_books.dialog_title_single', { book: base?.metadata.title ?? '' })}
          </DialogTitle>
        </DialogHeader>

        <Tabs value={isBatch ? 'general' : tab} onValueChange={(value) => setTab(value as 'general' | 'poster')} className="gap-4">
          {!isBatch && (
            <TabsList>
              <TabsTrigger value="general">{t('dialog.edit_books.tab_general')}</TabsTrigger>
              <TabsTrigger value="poster">{t('dialog.edit_books.tab_poster')}</TabsTrigger>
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
                  imageUrl={(thumbnailId) => apiUrl(`/api/v1/books/${base.id}/thumbnails/${thumbnailId}`)}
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
              {t('dialog.edit_books.tab_general')}
            </h3>
            {field('title', t('dialog.edit_books.field_title'), { required: true })}
            <div className="flex flex-col gap-4 sm:flex-row">
              {field('number', t('dialog.edit_books.field_number'), { required: true })}
              {field('numberSort', t('dialog.edit_books.field_number_sort'), {
                helper: t('dialog.edit_books.field_number_sort_hint'),
              })}
            </div>
            {field('summary', t('dialog.edit_books.field_summary'), { multiline: true, rows: 3 })}
            {field('releaseDate', t('dialog.edit_books.field_release_date'), { type: 'date' })}

            <Separator />
            <h3 className="text-xs font-semibold uppercase tracking-wide text-muted-foreground">
              {t('dialog.edit_books.tab_authors')}
            </h3>
            {field('authors', t('dialog.edit_books.tab_authors'), {
              multiline: true,
              rows: 3,
              helper: t('hints.authors_per_line'),
            })}

            <Separator />
            <h3 className="text-xs font-semibold uppercase tracking-wide text-muted-foreground">
              {t('dialog.edit_books.tab_tags')}
            </h3>
            {field('tags', t('dialog.edit_books.field_tags'), { helper: t('hints.comma_separated') })}
            {field('isbn', t('dialog.edit_books.field_isbn'))}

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
            {t('dialog.edit_books.button_cancel')}
          </Button>
          <Button
            onClick={() => void submit()}
            disabled={isSubmitting || mutations.update.isPending || batch.isPending}
          >
            {t('dialog.edit_books.button_confirm')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
