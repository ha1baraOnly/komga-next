import { useEffect, useMemo, useState } from 'react'
import { ArrowDownWideNarrow, ArrowUpNarrowWide, ChevronDown, X } from 'lucide-react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { useNavigate, useParams } from 'react-router'

import type { PageHashAction, PageHashKnownDto, PageHashUnknownDto } from '@/api/pageHashes'
import {
  createOrUpdatePageHash,
  deleteAllMatches,
  pageHashKnownThumbnailUrl,
  pageHashUnknownThumbnailUrl,
} from '@/api/pageHashes'
import { useKnownPageHashes, useUnknownPageHashes } from '@/api/pageHashHooks'
import { ConfirmationDialog } from '@/components/ConfirmationDialog'
import { EmptyState } from '@/components/EmptyState'
import { PaginationBar } from '@/components/PaginationBar'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import { Spinner } from '@/components/ui/spinner'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { errorMessage } from '@/lib/errors'
import { usePageSize } from '@/stores/uiStore'
import { PageHashImageDialog, PageHashKnownCard, PageHashUnknownCard } from './PageHashCards'
import { PageHashMatchesDialog } from './PageHashMatchesDialog'

interface SortOption {
  key: string
  labelKey: string
}

interface SortState {
  key: string
  descending: boolean
}

function nextSort(current: SortState, key: string): SortState {
  if (current.key === key) return { key, descending: !current.descending }
  return { key, descending: true }
}

interface SortButtonsProps {
  options: SortOption[]
  sort: SortState
  onChange: (sort: SortState) => void
}

function SortButtons({ options, sort, onChange }: SortButtonsProps) {
  const { t } = useTranslation()
  return (
    <>
      {options.map((option) => (
        <Button
          key={option.key}
          size="sm"
          variant={sort.key === option.key ? 'default' : 'ghost'}
          onClick={() => onChange(nextSort(sort, option.key))}
        >
          {t(option.labelKey)}
          {sort.key === option.key &&
            (sort.descending ? <ArrowDownWideNarrow className="size-3.5" /> : <ArrowUpNarrowWide className="size-3.5" />)}
        </Button>
      ))}
    </>
  )
}

const KNOWN_SORT_OPTIONS: SortOption[] = [
  { key: 'deleteSize', labelKey: 'duplicate_pages.filter.delete_size' },
  { key: 'fileSize', labelKey: 'duplicate_pages.filter.size' },
  { key: 'deleteCount', labelKey: 'duplicate_pages.filter.delete_count' },
  { key: 'matchCount', labelKey: 'duplicate_pages.filter.match_count' },
  { key: 'createdDate', labelKey: 'duplicate_pages.filter.date_added' },
  { key: 'lastModifiedDate', labelKey: 'duplicate_pages.filter.date_modified' },
]

const UNKNOWN_SORT_OPTIONS: SortOption[] = [
  { key: 'totalSize', labelKey: 'duplicate_pages.filter.total_size' },
  { key: 'fileSize', labelKey: 'duplicate_pages.filter.size' },
  { key: 'matchCount', labelKey: 'duplicate_pages.filter.count' },
]

const ALL_ACTIONS: PageHashAction[] = ['DELETE_AUTO', 'DELETE_MANUAL', 'IGNORE']

function KnownPanel() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = usePageSize('duplicate-pages-known')
  const [sort, setSort] = useState<SortState>({ key: 'deleteSize', descending: true })
  const [actions, setActions] = useState<PageHashAction[]>(['DELETE_AUTO', 'DELETE_MANUAL'])
  const [error, setError] = useState<string | null>(null)

  const [imageUrl, setImageUrl] = useState<string | undefined>()
  const [matchesHash, setMatchesHash] = useState<string | undefined>()

  const query = useKnownPageHashes(actions, {
    page: page - 1,
    size: pageSize,
    sort: [`${sort.key},${sort.descending ? 'desc' : 'asc'}`],
  })

  const invalidate = () => void queryClient.invalidateQueries({ queryKey: ['page-hashes'] })

  const updateAction = useMutation({
    mutationFn: ({ hash, action }: { hash: PageHashKnownDto; action: PageHashAction }) =>
      createOrUpdatePageHash({ hash: hash.hash, size: hash.size, action }),
    onSuccess: invalidate,
    onError: (cause) => setError(errorMessage(cause, t('common.error'))),
  })

  const deleteMatches = useMutation({
    mutationFn: (hash: PageHashKnownDto) => deleteAllMatches(hash.hash),
    onSuccess: invalidate,
    onError: (cause) => setError(errorMessage(cause, t('common.error'))),
  })

  const elements = query.data?.content ?? []

  const toggleAction = (action: PageHashAction) => {
    setPage(1)
    setActions((current) =>
      current.includes(action) ? current.filter((item) => item !== action) : [...current, action],
    )
  }

  return (
    <div className="flex flex-1 flex-col gap-4">
      <Alert variant="warning">
        <AlertDescription>{t('duplicate_pages.info')}</AlertDescription>
      </Alert>

      <div className="flex flex-wrap items-center gap-2">
        {query.data && <Badge variant="secondary">{query.data.totalElements}</Badge>}
        <div className="flex-1" />
        <Popover>
          <PopoverTrigger asChild>
            <Button variant="outline" size="sm" className="w-full justify-between font-normal sm:w-auto sm:min-w-[220px]">
              <span className="truncate">
                {actions.length > 0
                  ? actions.map((action) => t(`enums.page_hash_action.${action}`)).join(', ')
                  : t('duplicate_pages.filter.action')}
              </span>
              <ChevronDown className="size-4 shrink-0 opacity-60" />
            </Button>
          </PopoverTrigger>
          <PopoverContent align="end" className="w-60 p-2">
            <div className="flex flex-col gap-1">
              {ALL_ACTIONS.map((action) => (
                <label
                  key={action}
                  className="flex cursor-pointer items-center gap-2 rounded-sm px-2 py-1.5 text-sm hover:bg-accent"
                >
                  <Checkbox checked={actions.includes(action)} onCheckedChange={() => toggleAction(action)} />
                  <span>{t(`enums.page_hash_action.${action}`)}</span>
                </label>
              ))}
            </div>
          </PopoverContent>
        </Popover>
        <SortButtons
          options={KNOWN_SORT_OPTIONS}
          sort={sort}
          onChange={(next) => {
            setPage(1)
            setSort(next)
          }}
        />
      </div>

      {error && (
        <Alert variant="destructive" className="flex items-center justify-between gap-2">
          <AlertDescription>{error}</AlertDescription>
          <Button variant="ghost" size="icon-xs" aria-label={t('common.close')} onClick={() => setError(null)}>
            <X className="size-3.5" />
          </Button>
        </Alert>
      )}

      {query.isLoading ? (
        <div className="grid place-items-center py-16">
          <Spinner className="size-8" />
        </div>
      ) : !query.data || query.data.totalElements === 0 ? (
        <EmptyState title={t('duplicate_pages.empty_title_known')} />
      ) : (
        <>
          <div className="flex flex-wrap gap-4">
            {elements.map((element) => (
              <PageHashKnownCard
                key={element.hash}
                hash={element}
                busy={updateAction.isPending || deleteMatches.isPending}
                onImageClick={() => setImageUrl(pageHashKnownThumbnailUrl(element.hash))}
                onMatchesClick={() => setMatchesHash(element.hash)}
                onActionChange={(action) => updateAction.mutate({ hash: element, action })}
                onDeleteMatches={() => deleteMatches.mutate(element)}
              />
            ))}
          </div>
          <PaginationBar
            page={page}
            totalPages={query.data.totalPages}
            pageSize={pageSize}
            onPageChange={setPage}
            onPageSizeChange={(size) => {
              setPageSize(size)
              setPage(1)
            }}
          />
        </>
      )}

      <PageHashImageDialog url={imageUrl} open={!!imageUrl} onClose={() => setImageUrl(undefined)} />
      <PageHashMatchesDialog hash={matchesHash} open={!!matchesHash} onClose={() => setMatchesHash(undefined)} />
    </div>
  )
}

function UnknownPanel() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = usePageSize('duplicate-pages-unknown')
  const [sort, setSort] = useState<SortState>({ key: 'totalSize', descending: true })
  const [error, setError] = useState<string | null>(null)
  const [hiddenHashes, setHiddenHashes] = useState<string[]>([])

  const [imageUrl, setImageUrl] = useState<string | undefined>()
  const [matchesHash, setMatchesHash] = useState<string | undefined>()
  const [confirmBulk, setConfirmBulk] = useState<PageHashAction | undefined>()

  const query = useUnknownPageHashes({
    page: page - 1,
    size: pageSize,
    sort: [`${sort.key},${sort.descending ? 'desc' : 'asc'}`],
  })

  const invalidate = () => void queryClient.invalidateQueries({ queryKey: ['page-hashes'] })

  const createAction = useMutation({
    mutationFn: ({ hash, action }: { hash: PageHashUnknownDto; action: PageHashAction }) =>
      createOrUpdatePageHash({ hash: hash.hash, size: hash.size, action }),
    onError: (cause) => setError(errorMessage(cause, t('common.error'))),
  })

  // Hide cards once their creation succeeded (legacy parity); refetch when the whole page is handled.
  useEffect(() => {
    if (query.data && hiddenHashes.length > 0 && query.data.content.every((x) => hiddenHashes.includes(x.hash))) {
      setHiddenHashes([])
      invalidate()
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [hiddenHashes, query.data])

  const elements = useMemo(() => query.data?.content ?? [], [query.data])
  const remaining = elements.filter((x) => !hiddenHashes.includes(x.hash))

  const markOne = async (hash: PageHashUnknownDto, action: PageHashAction) => {
    try {
      await createAction.mutateAsync({ hash, action })
      setHiddenHashes((current) => (current.includes(hash.hash) ? current : [...current, hash.hash]))
    } catch {
      // error banner is set by the mutation onError
    }
  }

  const markRemaining = async (action: PageHashAction) => {
    setConfirmBulk(undefined)
    for (const hash of remaining) {
      await markOne(hash, action)
    }
  }

  return (
    <div className="flex flex-1 flex-col gap-4">
      <Alert variant="warning">
        <AlertDescription>{t('duplicate_pages.info')}</AlertDescription>
      </Alert>

      <div className="flex flex-wrap items-center gap-2">
        {query.data && <Badge variant="secondary">{query.data.totalElements}</Badge>}
        <div className="flex-1" />
        <SortButtons
          options={UNKNOWN_SORT_OPTIONS}
          sort={sort}
          onChange={(next) => {
            setPage(1)
            setSort(next)
          }}
        />
      </div>

      {error && (
        <Alert variant="destructive" className="flex items-center justify-between gap-2">
          <AlertDescription>{error}</AlertDescription>
          <Button variant="ghost" size="icon-xs" aria-label={t('common.close')} onClick={() => setError(null)}>
            <X className="size-3.5" />
          </Button>
        </Alert>
      )}

      {query.isLoading ? (
        <div className="grid place-items-center py-16">
          <Spinner className="size-8" />
        </div>
      ) : !query.data || query.data.totalElements === 0 ? (
        <EmptyState title={t('duplicate_pages.empty_title')} />
      ) : (
        <>
          <div className="flex flex-wrap gap-4">
            {elements
              .filter((element) => !hiddenHashes.includes(element.hash))
              .map((element) => (
                <PageHashUnknownCard
                  key={element.hash}
                  hash={element}
                  busy={createAction.isPending}
                  onImageClick={() => setImageUrl(pageHashUnknownThumbnailUrl(element.hash))}
                  onMatchesClick={() => setMatchesHash(element.hash)}
                  onActionChange={(action) => void markOne(element, action)}
                />
              ))}
          </div>

          <div className="flex flex-wrap justify-center gap-4">
            <Button variant="ghost" disabled={remaining.length < 1 || createAction.isPending} onClick={() => void markRemaining('IGNORE')}>
              {t('duplicate_pages.action_ignore_remaining', { count: remaining.length })}
            </Button>
            <Button
              variant="ghost"
              className="text-warning hover:text-warning"
              disabled={remaining.length < 1 || createAction.isPending}
              onClick={() => setConfirmBulk('DELETE_MANUAL')}
            >
              {t('duplicate_pages.action_manual_delete_remaining', { count: remaining.length })}
            </Button>
            <Button
              variant="ghost"
              className="text-warning hover:text-warning"
              disabled={remaining.length < 1 || createAction.isPending}
              onClick={() => setConfirmBulk('DELETE_AUTO')}
            >
              {t('duplicate_pages.action_auto_delete_remaining', { count: remaining.length })}
            </Button>
          </div>

          <PaginationBar
            page={page}
            totalPages={query.data.totalPages}
            pageSize={pageSize}
            pageSizes={[1, 2, 5, 10, 20, 50]}
            onPageChange={setPage}
            onPageSizeChange={(size) => {
              setPageSize(size)
              setPage(1)
            }}
          />
        </>
      )}

      <PageHashImageDialog url={imageUrl} open={!!imageUrl} onClose={() => setImageUrl(undefined)} />
      <PageHashMatchesDialog hash={matchesHash} open={!!matchesHash} onClose={() => setMatchesHash(undefined)} />
      <ConfirmationDialog
        open={!!confirmBulk}
        title={t(`duplicate_pages.action_${confirmBulk === 'DELETE_AUTO' ? 'auto' : 'manual'}_delete_remaining`, {
          count: remaining.length,
        })}
        description={t(`duplicate_pages.confirm_${confirmBulk === 'DELETE_AUTO' ? 'auto' : 'manual'}_delete_remaining`, {
          count: remaining.length,
        })}
        destructive
        onConfirm={() => confirmBulk && void markRemaining(confirmBulk)}
        onClose={() => setConfirmBulk(undefined)}
      />
    </div>
  )
}

export function DuplicatePages() {
  const { t } = useTranslation()
  const { tab } = useParams<{ tab: string }>()
  const navigate = useNavigate()
  const active = tab === 'known' ? 'known' : 'unknown'

  return (
    <div className="flex flex-1 flex-col gap-4">
      <Tabs
        activationMode="manual"
        value={active}
        onValueChange={(value) => {
          if (value !== active) navigate(`/admin/duplicate-pages/${value}`, { replace: true })
        }}
      >
        <TabsList>
          <TabsTrigger value="unknown" aria-controls={undefined}>{t('duplicate_pages.new')}</TabsTrigger>
          <TabsTrigger value="known" aria-controls={undefined}>{t('duplicate_pages.known')}</TabsTrigger>
        </TabsList>
      </Tabs>
      {active === 'known' ? <KnownPanel /> : <UnknownPanel />}
    </div>
  )
}
