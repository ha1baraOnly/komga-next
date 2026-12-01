import { useEffect, useMemo, useRef, useState } from 'react'
import { AlertCircle, AlertTriangle, Copy, Lock, LockOpen, Minus, Plus } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { usePerBookMetadataUpdate } from '@/api/bookHooks'
import type { BookDto, BookMetadataUpdateDto } from '@/api/types'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'
import { errorMessage } from '@/lib/errors'
import { translatePlural } from '@/lib/plural'
import { useUiStore } from '@/stores/uiStore'

type Field = 'title' | 'number' | 'numberSort' | 'releaseDate' | 'isbn'

interface Row {
  title: string
  titleLock: boolean
  number: string
  numberLock: boolean
  numberSort: string
  numberSortLock: boolean
  releaseDate: string
  releaseDateLock: boolean
  isbn: string
  isbnLock: boolean
}

interface BulkEditBooksDialogProps {
  open: boolean
  books: BookDto[]
  onClose: () => void
}

function rowFor(book: BookDto): Row {
  return {
    title: book.metadata.title,
    titleLock: book.metadata.titleLock,
    number: book.metadata.number,
    numberLock: book.metadata.numberLock,
    numberSort: String(book.metadata.numberSort),
    numberSortLock: book.metadata.numberSortLock,
    releaseDate: (book.metadata.releaseDate ?? '').slice(0, 10),
    releaseDateLock: book.metadata.releaseDateLock,
    isbn: book.metadata.isbn,
    isbnLock: book.metadata.isbnLock,
  }
}

function validDate(value: string): boolean {
  if (!value) return true
  if (!/^\d{4}-\d{2}-\d{2}$/.test(value)) return false
  const date = new Date(`${value}T00:00:00Z`)
  return !Number.isNaN(date.getTime()) && date.toISOString().slice(0, 10) === value
}

function validIsbn(value: string): boolean {
  const digits = value.replace(/[-\s]/g, '')
  if (!digits) return true
  if (!/^\d{13}$/.test(digits)) return false
  const sum = digits
    .slice(0, 12)
    .split('')
    .reduce((total, digit, index) => total + Number(digit) * (index % 2 === 0 ? 1 : 3), 0)
  return (10 - (sum % 10)) % 10 === Number(digits[12])
}

function buildPayload(original: Row, current: Row): BookMetadataUpdateDto {
  const payload: BookMetadataUpdateDto = {}
  if (current.title !== original.title || current.titleLock !== original.titleLock) {
    payload.title = current.title
    payload.titleLock = current.titleLock
  }
  if (current.number !== original.number || current.numberLock !== original.numberLock) {
    payload.number = current.number
    payload.numberLock = current.numberLock
  }
  if (current.numberSort !== original.numberSort || current.numberSortLock !== original.numberSortLock) {
    payload.numberSort = Number(current.numberSort)
    payload.numberSortLock = current.numberSortLock
  }
  if (current.releaseDate !== original.releaseDate || current.releaseDateLock !== original.releaseDateLock) {
    payload.releaseDate = current.releaseDate ? `${current.releaseDate}T00:00:00Z` : ''
    payload.releaseDateLock = current.releaseDateLock
  }
  if (current.isbn !== original.isbn || current.isbnLock !== original.isbnLock) {
    payload.isbn = current.isbn
    payload.isbnLock = current.isbnLock
  }
  return payload
}

function bookDisplayName(book: BookDto): string {
  const parts = book.url.split('/').filter(Boolean)
  if (parts.length >= 2) return `${parts[parts.length - 2]}/${parts[parts.length - 1]}`
  return book.name
}

export function BulkEditBooksDialog({ open, books, onClose }: BulkEditBooksDialogProps) {
  const { t } = useTranslation()
  const locale = useUiStore((state) => state.locale)
  const [rows, setRows] = useState<Record<string, Row>>({})
  const [original, setOriginal] = useState<Record<string, Row>>({})
  const mutation = usePerBookMetadataUpdate()
  const booksRef = useRef(books)
  booksRef.current = books
  const resetRef = useRef(mutation.reset)
  resetRef.current = mutation.reset
  const bookIds = books.map((book) => book.id).join(',')

  useEffect(() => {
    if (!open) return
    const next = Object.fromEntries(booksRef.current.map((book) => [book.id, rowFor(book)]))
    setRows(next)
    setOriginal(next)
    resetRef.current()
  }, [bookIds, open])

  const update = (bookId: string, field: Field, value: string) => {
    setRows((current) => ({
      ...current,
      [bookId]: { ...current[bookId], [field]: value, [`${field}Lock`]: true },
    }))
  }

  const toggleLock = (bookId: string, field: Field) => {
    setRows((current) => ({
      ...current,
      [bookId]: { ...current[bookId], [`${field}Lock`]: !current[bookId][`${field}Lock` as keyof Row] },
    }))
  }

  const lockStatus = (field: Field): 0 | 1 | 2 => {
    const locked = books.filter((book) => rows[book.id]?.[`${field}Lock` as keyof Row]).length
    if (locked === 0) return 0
    return locked === books.length ? 2 : 1
  }

  const setAllLocks = (field: Field, locked: boolean) => {
    setRows((current) =>
      Object.fromEntries(
        Object.entries(current).map(([bookId, row]) => [bookId, { ...row, [`${field}Lock`]: locked }]),
      ),
    )
  }

  const copyFromNumberSort = () => {
    setRows((current) =>
      Object.fromEntries(
        Object.entries(current).map(([bookId, row]) => [bookId, { ...row, number: row.numberSort }]),
      ),
    )
  }

  const shiftNumberSort = (delta: number) => {
    setRows((current) =>
      Object.fromEntries(
        Object.entries(current).map(([bookId, row]) => {
          const value = Number(row.numberSort)
          if (!Number.isFinite(value)) return [bookId, row]
          return [bookId, { ...row, numberSort: String(value + delta) }]
        }),
      ),
    )
  }

  const errors = useMemo(() => {
    const result: string[] = []
    for (const book of books) {
      const row = rows[book.id]
      if (!row) continue
      if (!row.title.trim()) result.push(t('validation.required'))
      if (!row.number.trim()) result.push(t('validation.required'))
      if (!row.numberSort.trim() || !Number.isFinite(Number(row.numberSort))) result.push(t('validation.number_invalid'))
      if (!validDate(row.releaseDate)) result.push(t('dialog.edit_books.field_release_date_error'))
      if (!validIsbn(row.isbn)) result.push(t('dialog.edit_books.field_isbn_error'))
    }
    return Array.from(new Set(result))
  }, [books, rows, t])

  const submit = () => {
    if (errors.length > 0) return
    const entries = books
      .map((book) => ({ bookId: book.id, metadata: buildPayload(original[book.id], rows[book.id]) }))
      .filter((entry) => Object.keys(entry.metadata).length > 0)
    if (entries.length === 0) {
      onClose()
      return
    }
    mutation.mutate(entries, { onSuccess: onClose })
  }

  const header = (field: Field, label: string) => {
    const status = lockStatus(field)
    return (
      <div className="flex items-center gap-1">
        <Tooltip>
          <TooltipTrigger asChild>
            <Button
              variant="ghost"
              size="icon-xs"
              aria-label={status !== 2 ? t('common.lock_all') : t('common.unlock_all')}
              onClick={() => setAllLocks(field, status !== 2)}
            >
              {status === 0 ? (
                <LockOpen className="size-3.5 text-muted-foreground" />
              ) : (
                <Lock className={status === 2 ? 'size-3.5 text-primary' : 'size-3.5 text-muted-foreground'} />
              )}
            </Button>
          </TooltipTrigger>
          <TooltipContent>{status !== 2 ? t('common.lock_all') : t('common.unlock_all')}</TooltipContent>
        </Tooltip>
        <span className="text-xs font-semibold text-foreground">{label}</span>
        {field === 'number' && (
          <Tooltip>
            <TooltipTrigger asChild>
              <Button
                variant="ghost"
                size="icon-xs"
                onClick={copyFromNumberSort}
                aria-label={t('dialog.edit_books.copy_from', { field: t('dialog.edit_books.field_number_sort') })}
              >
                <Copy className="size-3.5" />
              </Button>
            </TooltipTrigger>
            <TooltipContent>
              {t('dialog.edit_books.copy_from', { field: t('dialog.edit_books.field_number_sort') })}
            </TooltipContent>
          </Tooltip>
        )}
        {field === 'numberSort' && (
          <>
            <Tooltip>
              <TooltipTrigger asChild>
                <Button
                  variant="ghost"
                  size="icon-xs"
                  onClick={() => shiftNumberSort(-1)}
                  aria-label={t('dialog.edit_books.number_sort_decrement')}
                >
                  <Minus className="size-3.5" />
                </Button>
              </TooltipTrigger>
              <TooltipContent>{t('dialog.edit_books.number_sort_decrement')}</TooltipContent>
            </Tooltip>
            <Tooltip>
              <TooltipTrigger asChild>
                <Button
                  variant="ghost"
                  size="icon-xs"
                  onClick={() => shiftNumberSort(1)}
                  aria-label={t('dialog.edit_books.number_sort_increment')}
                >
                  <Plus className="size-3.5" />
                </Button>
              </TooltipTrigger>
              <TooltipContent>{t('dialog.edit_books.number_sort_increment')}</TooltipContent>
            </Tooltip>
          </>
        )}
      </div>
    )
  }

  return (
    <Dialog open={open} onOpenChange={(next) => !next && onClose()}>
      <DialogContent className="max-w-5xl">
        <DialogHeader>
          <DialogTitle>{translatePlural(t, locale, 'dialog.edit_books.dialog_title_multiple', books.length)}</DialogTitle>
        </DialogHeader>

        {mutation.isError && (
          <Alert variant="destructive">
            <AlertCircle />
            <AlertDescription>{errorMessage(mutation.error, t('common.error'))}</AlertDescription>
          </Alert>
        )}
        {errors.length > 0 && (
          <Alert variant="warning">
            <AlertTriangle />
            <AlertDescription>{errors.join(' · ')}</AlertDescription>
          </Alert>
        )}

        <div className="overflow-x-auto">
          <div className="min-w-[720px]">
            <div className="mb-2 flex items-center justify-between">
              <span className="text-xs text-muted-foreground">{t('common.n_selected', { count: books.length })}</span>
            </div>
            <div className="grid grid-cols-[1.6fr_0.7fr_0.8fr_1fr_1.1fr] gap-2 pb-2">
              {header('title', t('dialog.edit_books.field_title'))}
              {header('number', t('dialog.edit_books.field_number'))}
              {header('numberSort', t('dialog.edit_books.field_number_sort'))}
              {header('releaseDate', t('dialog.edit_books.field_release_date'))}
              {header('isbn', t('dialog.edit_books.field_isbn'))}
            </div>
            <div className="flex flex-col gap-3">
              {books.map((book) => {
                const row = rows[book.id]
                if (!row) return null
                return (
                  <div key={book.id} className="border-t border-border pt-2">
                    <span className="mb-1 block text-xs text-muted-foreground">{bookDisplayName(book)}</span>
                    <div className="grid grid-cols-[1.6fr_0.7fr_0.8fr_1fr_1.1fr] gap-2">
                      {(
                        [
                          ['title', row.title, row.titleLock],
                          ['number', row.number, row.numberLock],
                          ['numberSort', row.numberSort, row.numberSortLock],
                          ['releaseDate', row.releaseDate, row.releaseDateLock],
                          ['isbn', row.isbn, row.isbnLock],
                        ] as const
                      ).map(([field, value, locked]) => (
                        <div key={field} className="relative flex items-center">
                          <Button
                            variant="ghost"
                            size="icon-xs"
                            aria-label={t(locked ? 'common.field_unlock' : 'common.field_lock')}
                            onClick={() => toggleLock(book.id, field)}
                            className="absolute left-1 z-1"
                          >
                            {locked ? (
                              <Lock className="size-3.5 text-primary" />
                            ) : (
                              <LockOpen className="size-3.5 text-muted-foreground" />
                            )}
                          </Button>
                          <Input
                            value={value}
                            onChange={(event) => update(book.id, field, event.target.value)}
                            type={field === 'numberSort' ? 'number' : 'text'}
                            placeholder={field === 'releaseDate' ? 'YYYY-MM-DD' : undefined}
                            className="h-8 pl-8 text-xs"
                          />
                        </div>
                      ))}
                    </div>
                  </div>
                )
              })}
            </div>
          </div>
        </div>

        <DialogFooter>
          <Button variant="ghost" onClick={onClose}>
            {t('dialog.edit_books.button_cancel')}
          </Button>
          <Button onClick={submit} disabled={mutation.isPending || errors.length > 0}>
            {t('dialog.edit_books.button_confirm')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
