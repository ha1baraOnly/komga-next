import { useEffect, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { useLibraries } from '@/api/libraryHooks'
import { useSeriesList } from '@/api/seriesHooks'
import type { SeriesDto, SeriesSearch } from '@/api/types'
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Spinner } from '@/components/ui/spinner'
import { apiUrl } from '@/lib/urls'

interface SeriesPickerDialogProps {
  open: boolean
  includeOneshots?: boolean
  onSelect: (series: SeriesDto) => void
  onClose: () => void
}

export function SeriesPickerDialog({ open, includeOneshots = true, onSelect, onClose }: SeriesPickerDialogProps) {
  const { t } = useTranslation()
  const [search, setSearch] = useState('')
  const [debounced, setDebounced] = useState('')
  const libraries = useLibraries()

  useEffect(() => {
    if (open) {
      setSearch('')
      setDebounced('')
    }
  }, [open])

  useEffect(() => {
    const timer = window.setTimeout(() => setDebounced(search.trim()), 400)
    return () => window.clearTimeout(timer)
  }, [search])

  const searchRequest = useMemo<SeriesSearch>(
    () => ({
      fullTextSearch: debounced || undefined,
      condition: includeOneshots ? undefined : { allOf: [{ oneshot: { operator: 'isFalse' } }] },
    }),
    [debounced, includeOneshots],
  )
  const results = useSeriesList(searchRequest, { unpaged: true }, open && debounced.length > 0)

  const libraryName = (libraryId: string) => libraries.data?.find((library) => library.id === libraryId)?.name ?? ''

  return (
    <Dialog open={open} onOpenChange={(next) => !next && onClose()}>
      <DialogContent className="max-w-lg">
        <DialogHeader>
          <DialogTitle>{t('dialog.series_picker.title')}</DialogTitle>
        </DialogHeader>
        <Input
          // eslint-disable-next-line jsx-a11y/no-autofocus -- The opened series picker starts with searching for a series.
          autoFocus
          aria-label={t('dialog.series_picker.label_search_series')}
          placeholder={t('dialog.series_picker.label_search_series')}
          value={search}
          onChange={(event) => setSearch(event.target.value)}
        />
        <div className="max-h-[55vh] space-y-0.5 overflow-y-auto">
          {results.isFetching && (
            <div className="grid place-items-center py-6">
              <Spinner className="size-6" />
            </div>
          )}
          {!results.isFetching && debounced && (results.data?.content.length ?? 0) === 0 && (
            <p className="py-4 text-sm text-muted-foreground">{t('dialog.series_picker.no_results')}</p>
          )}
          {results.data?.content.map((series) => (
            <button
              key={series.id}
              type="button"
              onClick={() => onSelect(series)}
              className="flex w-full cursor-pointer items-center gap-3 rounded-xl px-2.5 py-2 text-left transition-colors hover:bg-accent/60 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
            >
              <img
                src={apiUrl(`/api/v1/series/${series.id}/thumbnail`)}
                alt=""
                className="h-12 w-8 shrink-0 rounded object-cover"
              />
              <div className="min-w-0 flex-1">
                <div className="truncate text-sm font-medium text-foreground">{series.metadata.title}</div>
                <div className="flex gap-2 text-xs text-muted-foreground">
                  <span>{t('searchbox.in_library', { library: libraryName(series.libraryId) })}</span>
                  {series.booksMetadata.releaseDate && <span>{series.booksMetadata.releaseDate.slice(0, 4)}</span>}
                </div>
              </div>
            </button>
          ))}
        </div>
      </DialogContent>
    </Dialog>
  )
}
