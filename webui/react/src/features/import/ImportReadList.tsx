import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { useReadListMutations } from '@/api/readlistHooks'
import type {
  ReadListRequestBookMatchBookDto,
  ReadListRequestBookMatchSeriesDto,
  ReadListRequestMatchDto,
} from '@/api/types'
import { ConfirmationDialog } from '@/components/ConfirmationDialog'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Table, TableBody, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { errorMessage } from '@/lib/errors'

import { ReadListMatchRow } from './ReadListMatchRow'

type Filter = 'ok' | 'error' | 'duplicate'

export function ImportReadList() {
  const { t } = useTranslation()
  const [file, setFile] = useState<File | null>(null)
  const [result, setResult] = useState<ReadListRequestMatchDto | null>(null)
  const [series, setSeries] = useState<(ReadListRequestBookMatchSeriesDto | undefined)[]>([])
  const [books, setBooks] = useState<(ReadListRequestBookMatchBookDto | undefined)[]>([])
  const [filters, setFilters] = useState<Filter[]>(['ok', 'error', 'duplicate'])
  const [name, setName] = useState('')
  const [summary, setSummary] = useState('')
  const [confirmOpen, setConfirmOpen] = useState(false)
  const [created, setCreated] = useState(false)
  const [createError, setCreateError] = useState<string | null>(null)

  const mutations = useReadListMutations()

  const isDuplicate = (book?: ReadListRequestBookMatchBookDto) =>
    Boolean(book) && books.filter((item) => item?.bookId === book?.bookId).length > 1

  const unmatchedCount = result ? result.requests.length - books.filter(Boolean).length : 0
  const duplicateCount = books.filter(isDuplicate).length

  const nameError = useMemo(() => {
    if (!result) return ''
    if (!name.trim()) return t('common.required')
    return ''
  }, [name, result, t])

  const match = async () => {
    if (!file) return
    setCreated(false)
    setCreateError(null)
    setResult(null)
    let matched: ReadListRequestMatchDto
    try {
      matched = await mutations.importComicRack.mutateAsync(file)
    } catch {
      return
    }
    setResult(matched)
    const nextSeries: (ReadListRequestBookMatchSeriesDto | undefined)[] = []
    const nextBooks: (ReadListRequestBookMatchBookDto | undefined)[] = []
    for (const request of matched.requests) {
      const candidate = request.matches.find((item) => item.series)
      nextSeries.push(candidate?.series)
      nextBooks.push(candidate?.books.find(Boolean))
    }
    setSeries(nextSeries)
    setBooks(nextBooks)
    setName(matched.readListMatch.name)
    setSummary('')
    setFilters(['ok', 'error', 'duplicate'])
  }

  const create = async (bypassMissing: boolean) => {
    if (!result || nameError) return
    if (!bypassMissing && (unmatchedCount > 0 || duplicateCount > 0)) {
      setConfirmOpen(true)
      return
    }
    const bookIds = Array.from(new Set(books.map((book) => book?.bookId).filter((id): id is string => Boolean(id))))
    if (bookIds.length === 0) return
    setCreateError(null)
    try {
      await mutations.create.mutateAsync({ name: name.trim(), summary, bookIds })
      setCreated(true)
      setConfirmOpen(false)
    } catch (cause) {
      setCreateError(errorMessage(cause, t('common.error')))
    }
  }

  return (
    <div className="flex flex-col gap-6">
      <Alert variant="info">
        <AlertDescription>
          <span dangerouslySetInnerHTML={{ __html: t('data_import.comicrack_preambule_html') }} />
        </AlertDescription>
      </Alert>

      <div className="flex flex-col gap-3 sm:flex-row sm:items-center">
        <Button variant="outline" asChild>
          <label className="cursor-pointer">
            {file ? file.name : t('data_import.field_file_label')}
            <input hidden type="file" accept=".cbl" onChange={(event) => setFile(event.target.files?.[0] ?? null)} />
          </label>
        </Button>
        <Button disabled={!file || mutations.importComicRack.isPending} onClick={() => void match()}>
          {t('data_import.button_match')}
        </Button>
      </div>

      {mutations.importComicRack.isPending && (
        <div role="progressbar" className="h-1.5 w-full overflow-hidden rounded-full bg-primary/20">
          <div className="h-full w-1/3 animate-pulse rounded-full bg-primary" />
        </div>
      )}
      {mutations.importComicRack.isError && (
        <Alert variant="destructive">
          <AlertDescription>{errorMessage(mutations.importComicRack.error, t('common.error'))}</AlertDescription>
        </Alert>
      )}
      {createError && (
        <Alert variant="destructive">
          <AlertDescription>{createError}</AlertDescription>
        </Alert>
      )}
      {created && (
        <Alert variant="success">
          <AlertDescription>{t('data_import.readlist_created', { name })}</AlertDescription>
        </Alert>
      )}

      {result && (
        <>
          <div className="flex flex-wrap gap-2">
            {(['ok', 'error', 'duplicate'] as const).map((value) => {
              const active = filters.includes(value)
              return (
                <Button
                  key={value}
                  size="sm"
                  variant={active ? 'default' : 'outline'}
                  className="rounded-full"
                  onClick={() =>
                    setFilters((current) =>
                      current.includes(value) ? current.filter((item) => item !== value) : [...current, value],
                    )
                  }
                >
                  {t(value === 'ok' ? 'common.ok' : value === 'error' ? 'common.error' : 'common.duplicate')}
                </Button>
              )
            })}
          </div>

          <div className="overflow-hidden rounded-lg border bg-card">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>{t('data_import.requested_series')}</TableHead>
                  <TableHead>{t('data_import.requested_number')}</TableHead>
                  <TableHead>{t('book_import.table.series')}</TableHead>
                  <TableHead>{t('common.book')}</TableHead>
                  <TableHead />
                </TableRow>
              </TableHeader>
              <TableBody>
                {result.requests.map((request, index) => {
                  const duplicate = isDuplicate(books[index])
                  const error = !series[index] || !books[index]
                  const hidden =
                    (error && !filters.includes('error')) ||
                    (!error && duplicate && !filters.includes('duplicate')) ||
                    (!error && !duplicate && !filters.includes('ok'))
                  return (
                    <ReadListMatchRow
                      key={index}
                      request={request.request}
                      series={series[index]}
                      book={books[index]}
                      duplicate={duplicate}
                      hidden={hidden}
                      onSeriesChange={(value) =>
                        setSeries((current) => current.map((item, itemIndex) => (itemIndex === index ? value : item)))
                      }
                      onBookChange={(value) =>
                        setBooks((current) => current.map((item, itemIndex) => (itemIndex === index ? value : item)))
                      }
                    />
                  )
                })}
              </TableBody>
            </Table>
          </div>

          <div className="flex flex-col gap-4 md:flex-row md:items-end">
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="import-readlist-name">{t('dialog.edit_readlist.field_name')}</Label>
              <Input
                id="import-readlist-name"
                value={name}
                onChange={(event) => setName(event.target.value)}
                aria-invalid={Boolean(nameError)}
              />
              {nameError && <p className="text-xs text-destructive">{nameError}</p>}
            </div>
            <div className="flex min-w-[200px] flex-1 flex-col gap-1.5">
              <Label htmlFor="import-readlist-summary">{t('dialog.edit_readlist.field_summary')}</Label>
              <Input
                id="import-readlist-summary"
                value={summary}
                onChange={(event) => setSummary(event.target.value)}
              />
            </div>
            <div>
              <Button disabled={!name.trim() || mutations.create.isPending} onClick={() => void create(false)}>
                {t('common.create')}
              </Button>
            </div>
          </div>
        </>
      )}

      <ConfirmationDialog
        open={confirmOpen}
        title={t('data_import.dialog_confirmation.title')}
        description={
          <span>
            {unmatchedCount > 0 && (
              <>
                {t('data_import.dialog_confirmation.body', {
                  unmatched: unmatchedCount,
                  total: result?.requests.length ?? 0,
                })}
                <br />
              </>
            )}
            {duplicateCount > 0 &&
              t('data_import.dialog_confirmation.body2', {
                duplicates: duplicateCount,
                total: result?.requests.length ?? 0,
              })}
          </span>
        }
        confirmLabel={t('data_import.dialog_confirmation.create')}
        busy={mutations.create.isPending}
        onClose={() => setConfirmOpen(false)}
        onConfirm={() => void create(true)}
      />
    </div>
  )
}
