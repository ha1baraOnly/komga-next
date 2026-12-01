import { useEffect, useId, useMemo, useRef, useState } from 'react'
import { Loader2, Search, X } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { useNavigate } from 'react-router'

import { useBooksList } from '@/api/bookHooks'
import { useCollections, useReadLists } from '@/api/collectionHooks'
import { useSeriesList } from '@/api/seriesHooks'
import type { BookDto, CollectionDto, ReadListDto, SeriesDto } from '@/api/types'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import { useSearchLibraries } from '@/hooks/useSearchLibraries'
import { translatePlural } from '@/lib/plural'
import { allOfSeries, bookLibraryCondition, seriesLibraryCondition } from '@/lib/searchConditions'
import { apiUrl } from '@/lib/urls'
import { cn } from '@/lib/utils'
import { useUiStore } from '@/stores/uiStore'

type SearchResult =
  | { kind: 'series'; id: string; label: string; sublabel: string; imageUrl: string; to: string }
  | { kind: 'book'; id: string; label: string; sublabel: string; imageUrl: string; to: string }
  | { kind: 'collection'; id: string; label: string; sublabel: string; imageUrl: string; to: string }
  | { kind: 'readlist'; id: string; label: string; sublabel: string; imageUrl: string; to: string }

function resultKey(result: SearchResult): string {
  return `${result.kind}:${result.id}`
}

function seriesResult(series: SeriesDto): SearchResult {
  return {
    kind: 'series',
    id: series.id,
    label: series.metadata.title,
    sublabel: series.booksMetadata.releaseDate ? series.booksMetadata.releaseDate.slice(0, 4) : '',
    imageUrl: apiUrl(`/api/v1/series/${series.id}/thumbnail`),
    to: series.oneshot ? `/oneshots/${series.id}` : `/series/${series.id}`,
  }
}

function bookResult(book: BookDto): SearchResult {
  return {
    kind: 'book',
    id: book.id,
    label: book.metadata.title,
    sublabel: book.oneshot ? '' : `${book.seriesTitle} · ${book.metadata.number}`,
    imageUrl: apiUrl(`/api/v1/books/${book.id}/thumbnail`),
    to: book.oneshot ? `/oneshots/${book.seriesId}` : `/books/${book.id}`,
  }
}

function collectionResult(collection: CollectionDto): SearchResult {
  return {
    kind: 'collection',
    id: collection.id,
    label: collection.name,
    sublabel: '',
    imageUrl: apiUrl(`/api/v1/collections/${collection.id}/thumbnail`),
    to: `/collections/${collection.id}`,
  }
}

function readListResult(readList: ReadListDto): SearchResult {
  return {
    kind: 'readlist',
    id: readList.id,
    label: readList.name,
    sublabel: '',
    imageUrl: apiUrl(`/api/v1/readlists/${readList.id}/thumbnail`),
    to: `/readlists/${readList.id}`,
  }
}

export function SearchBox() {
  const { t } = useTranslation()
  const listboxId = useId()
  const locale = useUiStore((state) => state.locale)
  const navigate = useNavigate()
  const [input, setInput] = useState('')
  const [query, setQuery] = useState('')
  const [resultsOpen, setResultsOpen] = useState(false)
  const [highlighted, setHighlighted] = useState<{ scope: string; key: string } | null>(null)
  const [pickerOpen, setPickerOpen] = useState(false)
  const [pickerFilter, setPickerFilter] = useState('')
  const containerRef = useRef<HTMLDivElement>(null)
  const optionRefs = useRef<Array<HTMLButtonElement | null>>([])
  const { libraries, selectedIds, scoped, toggleLibrary, clearLibraries } = useSearchLibraries()
  const trimmedInput = input.trim()
  const highlightScope = JSON.stringify([trimmedInput, scoped ? selectedIds : []])

  useEffect(() => {
    const handle = window.setTimeout(() => setQuery(trimmedInput), 350)
    return () => window.clearTimeout(handle)
  }, [trimmedInput])

  useEffect(() => {
    const onPointerDown = (event: MouseEvent) => {
      if (!containerRef.current?.contains(event.target as Node)) {
        setResultsOpen(false)
      }
    }
    document.addEventListener('mousedown', onPointerDown)
    return () => document.removeEventListener('mousedown', onPointerDown)
  }, [])

  const enabled = query.length > 0
  const pageRequest = useMemo(() => ({ size: 6 }), [])
  const series = useSeriesList(
    {
      fullTextSearch: query,
      condition: scoped
        ? allOfSeries([{ oneshot: { operator: 'isFalse' } }, seriesLibraryCondition(selectedIds)])
        : { oneshot: { operator: 'isFalse' } },
    },
    pageRequest,
    enabled,
  )
  const books = useBooksList(
    {
      fullTextSearch: query,
      ...(scoped ? { condition: bookLibraryCondition(selectedIds) } : {}),
    },
    pageRequest,
    enabled,
  )
  const collections = useCollections(pageRequest, scoped ? selectedIds : undefined, query, enabled)
  const readLists = useReadLists(pageRequest, scoped ? selectedIds : undefined, query, enabled)

  const hasPlaceholderData =
    series.isPlaceholderData || books.isPlaceholderData || collections.isPlaceholderData || readLists.isPlaceholderData
  const resultsFresh = trimmedInput.length > 0 && query === trimmedInput && !hasPlaceholderData

  const options = useMemo<SearchResult[]>(() => {
    if (!resultsFresh) return []
    return [
      ...(series.data?.content.map(seriesResult) ?? []),
      ...(books.data?.content.map(bookResult) ?? []),
      ...(collections.data?.content.map(collectionResult) ?? []),
      ...(readLists.data?.content.map(readListResult) ?? []),
    ]
  }, [books.data?.content, collections.data?.content, readLists.data?.content, resultsFresh, series.data?.content])
  const loading =
    (trimmedInput.length > 0 && query !== trimmedInput) ||
    series.isFetching ||
    books.isFetching ||
    collections.isFetching ||
    readLists.isFetching

  const showListbox = resultsOpen && trimmedInput.length > 0
  const highlightedIndex = highlighted?.scope === highlightScope
    ? options.findIndex((result) => resultKey(result) === highlighted.key)
    : -1
  const activeIndex = showListbox && options.length > 0 ? Math.max(highlightedIndex, 0) : -1
  const optionId = (index: number) => `${listboxId}-option-${index}`

  useEffect(() => {
    if (activeIndex < 0) return
    optionRefs.current[activeIndex]?.scrollIntoView({ block: 'nearest' })
  }, [activeIndex])

  const grouped = useMemo(() => {
    const groups: { kind: SearchResult['kind']; label: string; items: { result: SearchResult; index: number }[] }[] = []
    const labelFor = (kind: SearchResult['kind']) =>
      kind === 'series'
        ? translatePlural(t, locale, 'common.series', 1)
        : kind === 'book'
          ? t('common.books')
          : kind === 'collection'
            ? t('common.collections')
            : t('common.readlists')
    options.forEach((result, index) => {
      let group = groups.find((g) => g.kind === result.kind)
      if (!group) {
        group = { kind: result.kind, label: labelFor(result.kind), items: [] }
        groups.push(group)
      }
      group.items.push({ result, index })
    })
    return groups
  }, [locale, options, t])

  const scopeChipLabel = useMemo(() => {
    if (!scoped) return ''
    const names = selectedIds
      .map((id) => libraries.find((library) => library.id === id)?.name)
      .filter((name): name is string => Boolean(name))
    if (names.length === 0) return ''
    const [first, ...rest] = names
    return rest.length > 0 ? `${first} +${rest.length}` : first
  }, [libraries, scoped, selectedIds])

  const filteredLibraries = useMemo(() => {
    const keyword = pickerFilter.trim().toLowerCase()
    if (!keyword) return libraries
    return libraries.filter((library) => library.name.toLowerCase().includes(keyword))
  }, [libraries, pickerFilter])

  const selectResult = (result: SearchResult) => {
    navigate(result.to)
    setInput('')
    setQuery('')
    setHighlighted(null)
    setResultsOpen(false)
  }

  const highlightResult = (index: number) => {
    const result = options[index]
    if (!result) return
    const key = resultKey(result)
    setHighlighted((current) =>
      current?.scope === highlightScope && current.key === key ? current : { scope: highlightScope, key },
    )
  }

  return (
    <div
      ref={containerRef}
      onBlur={(event) => {
        if (!containerRef.current?.contains(event.relatedTarget as Node | null)) {
          setResultsOpen(false)
        }
      }}
      className="relative w-full max-w-[560px]"
    >
      <div className="flex h-11 items-center gap-1.5 rounded-full bg-popover px-3.5 transition-[background-color,box-shadow] focus-within:bg-background focus-within:shadow-(--komga-elevation-2)">
        <Search className="size-4 shrink-0 text-muted-foreground" />

        {libraries.length > 1 && (
          <Popover
            open={pickerOpen}
            onOpenChange={(next) => {
              if (next) {
                setResultsOpen(false)
                setPickerFilter('')
              }
              setPickerOpen(next)
            }}
          >
            <div
              className={cn(
                'inline-flex h-6 max-w-[140px] shrink-0 items-center rounded-lg border text-[11.5px] font-medium',
                scoped
                  ? 'border-transparent bg-accent text-accent-foreground'
                  : 'border-border bg-transparent text-foreground',
              )}
            >
              <PopoverTrigger asChild>
                <button
                  type="button"
                  className="truncate px-2 py-0.5 text-left outline-none cursor-pointer"
                >
                  {scopeChipLabel || t('common.all_libraries')}
                </button>
              </PopoverTrigger>
              {scoped && (
                <button
                  type="button"
                  aria-label={t('common.reset_filters')}
                  onClick={(event) => {
                    event.stopPropagation()
                    clearLibraries()
                  }}
                  className="mr-1 inline-flex size-4 items-center justify-center rounded-full hover:bg-black/10 dark:hover:bg-white/10 cursor-pointer"
                >
                  <X className="size-3" />
                </button>
              )}
            </div>
            <PopoverContent align="start" className="w-72 p-0 overflow-hidden rounded-[20px]">
              <div className="flex items-center justify-between pl-4 pr-2 pt-3 pb-1">
                <span className="text-xs font-semibold text-muted-foreground">{t('navigation.libraries')}</span>
                {scoped && (
                  <Button variant="ghost" size="sm" onClick={clearLibraries} className="h-7 px-2 text-xs">
                    {t('common.reset_filters')}
                  </Button>
                )}
              </div>
              <div className="px-2.5 pb-2">
                <Input
                  // eslint-disable-next-line jsx-a11y/no-autofocus -- Opening the library picker moves focus into its filter.
                  autoFocus
                  placeholder={t('searchbox.filter_libraries')}
                  value={pickerFilter}
                  onChange={(event) => setPickerFilter(event.target.value)}
                  className="h-8 rounded-full text-xs"
                />
              </div>
              <div className="max-h-[300px] overflow-y-auto px-1.5 pb-1.5">
                {filteredLibraries.map((library) => {
                  const checked = selectedIds.includes(library.id)
                  const checkboxId = `${listboxId}-lib-${library.id}`
                  return (
                    <label
                      key={library.id}
                      htmlFor={checkboxId}
                      className="flex w-full cursor-pointer items-center gap-2.5 rounded-xl px-2.5 py-1.5 text-left text-sm hover:bg-accent/60"
                    >
                      <Checkbox
                        id={checkboxId}
                        checked={checked}
                        onCheckedChange={() => toggleLibrary(library.id)}
                      />
                      <span className="truncate">{library.name}</span>
                    </label>
                  )
                })}
                {filteredLibraries.length === 0 && (
                  <p className="px-3 py-2 text-sm text-muted-foreground">{t('searchbox.no_results')}</p>
                )}
              </div>
            </PopoverContent>
          </Popover>
        )}

        <input
          type="search"
          role="combobox"
          aria-expanded={showListbox}
          aria-controls={showListbox ? listboxId : undefined}
          aria-activedescendant={activeIndex >= 0 ? optionId(activeIndex) : undefined}
          aria-autocomplete="list"
          aria-label={t('search.search')}
          placeholder={t('search.search')}
          value={input}
          onFocus={() => setResultsOpen(true)}
          onChange={(event) => {
            setInput(event.target.value)
            setHighlighted(null)
            setResultsOpen(true)
          }}
          onKeyDown={(event) => {
            if (event.key === 'ArrowDown') {
              event.preventDefault()
              setResultsOpen(true)
              if (options.length > 0) highlightResult((activeIndex + 1) % options.length)
            } else if (event.key === 'ArrowUp') {
              event.preventDefault()
              setResultsOpen(true)
              if (options.length > 0) highlightResult(activeIndex <= 0 ? options.length - 1 : activeIndex - 1)
            } else if (event.key === 'Escape') {
              setResultsOpen(false)
            } else if (event.key === 'Enter') {
              event.preventDefault()
              if (activeIndex >= 0 && options[activeIndex]) {
                selectResult(options[activeIndex])
              } else if (trimmedInput) {
                navigate(`/search?q=${encodeURIComponent(trimmedInput)}`)
                setInput('')
                setQuery('')
                setHighlighted(null)
                setResultsOpen(false)
              }
            }
          }}
          className="min-w-0 flex-1 bg-transparent text-sm text-foreground outline-none placeholder:text-muted-foreground"
        />

        {loading && <Loader2 className="size-4 shrink-0 animate-spin text-muted-foreground" />}
        {input && !loading && (
          <button
            type="button"
            aria-label={t('common.clear')}
            onClick={() => {
              setInput('')
              setQuery('')
              setHighlighted(null)
            }}
            className="inline-flex size-6 items-center justify-center rounded-full text-muted-foreground hover:bg-accent/60 hover:text-foreground cursor-pointer"
          >
            <X className="size-3.5" />
          </button>
        )}
      </div>

      {showListbox && (
        <div
          id={listboxId}
          role="listbox"
          className="absolute left-0 right-0 top-full z-50 mt-2 max-h-[60vh] overflow-y-auto rounded-[20px] border border-border bg-popover p-1.5 text-popover-foreground shadow-(--komga-elevation-2)"
        >
          {grouped.length === 0 ? (
            <p className="px-3 py-2.5 text-sm text-muted-foreground">
              {loading ? t('common.loading') : query ? t('searchbox.no_results') : t('search.search')}
            </p>
          ) : (
            grouped.map((group) => (
              <div key={group.kind} className="mb-1 last:mb-0">
                <div className="px-3 py-1 text-xs font-semibold text-muted-foreground">{group.label}</div>
                {group.items.map(({ result, index }) => (
                  <button
                    key={resultKey(result)}
                    ref={(node) => {
                      optionRefs.current[index] = node
                    }}
                    id={optionId(index)}
                    type="button"
                    role="option"
                    aria-selected={activeIndex === index}
                    tabIndex={-1}
                    onMouseMove={() => highlightResult(index)}
                    onMouseDown={(event) => event.preventDefault()}
                    onClick={() => selectResult(result)}
                    className={cn(
                      'flex w-full cursor-pointer items-center gap-3 rounded-xl px-2.5 py-1.5 text-left transition-colors',
                      activeIndex === index ? 'bg-accent/70 text-accent-foreground' : 'hover:bg-accent/40',
                    )}
                  >
                    <img src={result.imageUrl} alt="" className="h-12 w-8 shrink-0 rounded object-cover" />
                    <div className="min-w-0 flex-1">
                      <div className="truncate text-sm font-medium">{result.label}</div>
                      {result.sublabel && (
                        <div className="truncate text-xs text-muted-foreground">{result.sublabel}</div>
                      )}
                    </div>
                  </button>
                ))}
              </div>
            ))
          )}
        </div>
      )}
    </div>
  )
}
