import { useCallback, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { useImportBook } from '@/api/bookHooks'
import { useTransientBookMutations } from '@/api/transientBookHooks'
import type { BookCopyMode, BookImportDto, SeriesDto, TransientBookDto } from '@/api/types'
import { EmptyState } from '@/components/EmptyState'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Spinner } from '@/components/ui/spinner'
import { ApiError, errorMessage } from '@/lib/errors'
import { useUiStore } from '@/stores/uiStore'

import { SeriesPickerDialog } from '@/features/series/SeriesPickerDialog'

import { FileBrowserDialog } from './FileBrowserDialog'
import { ImportBookRow } from './ImportBookRow'

export function ImportBooks() {
  const { t } = useTranslation()
  const importPath = useUiStore((state) => state.importPath)
  const setImportPath = useUiStore((state) => state.setImportPath)
  const [browserOpen, setBrowserOpen] = useState(false)
  const [books, setBooks] = useState<TransientBookDto[]>([])
  const [selected, setSelected] = useState<number[]>([])
  const [payloads, setPayloads] = useState<Record<number, BookImportDto | undefined>>({})
  const [copyMode, setCopyMode] = useState<BookCopyMode>('HARDLINK')
  const [scanned, setScanned] = useState(false)
  const [rescanRequired, setRescanRequired] = useState(false)
  const [imported, setImported] = useState(false)
  const [importing, setImporting] = useState(false)
  const [importError, setImportError] = useState<string | null>(null)
  const [bulkSeries, setBulkSeries] = useState<SeriesDto | undefined>(undefined)
  const [seriesPickerOpen, setSeriesPickerOpen] = useState(false)

  const transient = useTransientBookMutations()
  const importMutation = useImportBook()

  const capacityExceeded =
    transient.scan.error instanceof ApiError &&
    transient.scan.error.status === 503 &&
    transient.scan.error.message.includes('TRANSIENT_CACHE_CAPACITY')

  const scan = async () => {
    setBooks([])
    setScanned(false)
    setRescanRequired(false)
    setImported(false)
    setPayloads({})
    setBulkSeries(undefined)
    try {
      const result = await transient.scan.mutateAsync(importPath)
      setBooks(result)
      setSelected(result.map((_, index) => index))
      setScanned(true)
    } catch {
      setScanned(true)
    }
  }

  const onPayloadChange = useCallback((index: number, payload: BookImportDto | undefined) => {
    setPayloads((current) => {
      if (current[index] === payload) return current
      if (payload === undefined) {
        if (!(index in current)) return current
        const next = { ...current }
        delete next[index]
        return next
      }
      return { ...current, [index]: payload }
    })
  }, [])

  const onRescanRequired = useCallback(() => setRescanRequired(true), [])

  const importSelected = async () => {
    const batch = selected.map((index) => payloads[index]).filter((payload): payload is BookImportDto => Boolean(payload))
    if (batch.length === 0) return
    setImporting(true)
    setImportError(null)
    try {
      for (const payload of batch) {
        await importMutation.mutateAsync(payload)
      }
      setImported(true)
    } catch (cause) {
      setImportError(errorMessage(cause, t('common.error')))
    } finally {
      setImporting(false)
    }
  }

  const allSelected = books.length > 0 && selected.length === books.length
  const selectableCount = useMemo(() => selected.filter((index) => payloads[index]).length, [payloads, selected])

  return (
    <div className="flex flex-col gap-6">
      <Alert variant="info">
        <AlertDescription className="flex flex-col gap-2">
          <p>{t('book_import.info_part1')}</p>
          <p>{t('book_import.info_part2')}</p>
        </AlertDescription>
      </Alert>

      <div className="flex flex-col gap-3 sm:flex-row sm:items-end">
        <div className="flex flex-1 flex-col gap-1.5">
          <Label htmlFor="import-path">{t('book_import.field_import_path')}</Label>
          <Input
            id="import-path"
            value={importPath}
            onChange={(event) => setImportPath(event.target.value)}
          />
        </div>
        <Button variant="outline" onClick={() => setBrowserOpen(true)}>
          {t('book_import.button_browse')}
        </Button>
        <Button disabled={!importPath || transient.scan.isPending} onClick={() => void scan()}>
          {t('book_import.button_scan')}
        </Button>
      </div>

      {capacityExceeded && (
        <Alert variant="warning">
          <AlertDescription>{t('book_import.capacity_exceeded')}</AlertDescription>
        </Alert>
      )}
      {rescanRequired && (
        <Alert variant="warning" className="flex items-center justify-between gap-4">
          <AlertDescription>{t('book_import.rescan_required')}</AlertDescription>
          <Button size="sm" variant="outline" onClick={() => void scan()}>
            {t('book_import.button_scan')}
          </Button>
        </Alert>
      )}
      {transient.scan.isError && !capacityExceeded && (
        <Alert variant="destructive">
          <AlertDescription>{errorMessage(transient.scan.error, t('common.error'))}</AlertDescription>
        </Alert>
      )}
      {transient.scan.isPending && (
        <div role="progressbar" className="h-1.5 w-full overflow-hidden rounded-full bg-primary/20">
          <div className="h-full w-1/3 animate-pulse rounded-full bg-primary" />
        </div>
      )}
      {importError && (
        <Alert variant="destructive">
          <AlertDescription>{importError}</AlertDescription>
        </Alert>
      )}
      {imported && (
        <Alert variant="success">
          <AlertDescription>{t('import.success', { count: selected.filter((index) => payloads[index]).length })}</AlertDescription>
        </Alert>
      )}

      {scanned && !transient.scan.isPending && books.length === 0 ? (
        <EmptyState title={t('book_import.no_files_found')} subtitle={t('book_import.try_another_directory')} />
      ) : (
        books.length > 0 && (
          <>
            <div className="flex flex-col gap-3 sm:flex-row sm:items-center">
              <div className="flex items-center gap-2">
                <Checkbox
                  id="import-select-all"
                  checked={allSelected ? true : selected.length > 0 ? 'indeterminate' : false}
                  onCheckedChange={(checked) => setSelected(checked === true ? books.map((_, index) => index) : [])}
                />
                <Label htmlFor="import-select-all" className="font-normal">
                  {t('common.n_selected', { count: selected.length })}
                </Label>
              </div>
              <div className="min-w-[160px]">
                <Select value={copyMode} onValueChange={(value) => setCopyMode(value as BookCopyMode)}>
                  <SelectTrigger aria-label={t('import.copy_mode')}>
                    <SelectValue placeholder={t('import.copy_mode')} />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="HARDLINK">{t('enums.copy_mode.HARDLINK')}</SelectItem>
                    <SelectItem value="MOVE">{t('enums.copy_mode.MOVE')}</SelectItem>
                  </SelectContent>
                </Select>
              </div>
              <Button variant="outline" disabled={selected.length === 0} onClick={() => setSeriesPickerOpen(true)}>
                {t('book_import.button_select_series')}
              </Button>
              <div className="hidden flex-1 sm:block" />
              <Button
                className={imported ? 'bg-success text-success-foreground hover:bg-success/90' : undefined}
                disabled={selectableCount === 0 || importing || imported}
                onClick={() => void importSelected()}
              >
                {importing && <Spinner className="size-4" />}
                {t('book_import.button_import')}
              </Button>
            </div>
            <div className="flex flex-col gap-2">
              {books.map((book, index) => (
                <div key={book.id} className="flex items-start gap-2">
                  <Checkbox
                    className="mt-3.5"
                    checked={selected.includes(index)}
                    onCheckedChange={(checked) =>
                      setSelected((current) =>
                        checked === true ? [...current, index] : current.filter((item) => item !== index),
                      )
                    }
                  />
                  <div className="min-w-0 flex-1">
                    <ImportBookRow
                      book={book}
                      forcedSeries={selected.includes(index) ? bulkSeries : undefined}
                      copyMode={copyMode}
                      onPayloadChange={(payload) => onPayloadChange(index, payload)}
                      onRescanRequired={onRescanRequired}
                    />
                  </div>
                </div>
              ))}
            </div>
          </>
        )
      )}

      <FileBrowserDialog
        open={browserOpen}
        path={importPath}
        onSelect={(path) => setImportPath(path)}
        onClose={() => setBrowserOpen(false)}
      />
      <SeriesPickerDialog
        open={seriesPickerOpen}
        includeOneshots={false}
        onSelect={(series) => {
          setBulkSeries(series)
          setSeriesPickerOpen(false)
        }}
        onClose={() => setSeriesPickerOpen(false)}
      />
    </div>
  )
}
