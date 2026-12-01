import { useMemo, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  AlertCircle,
  ArrowLeft,
  BookOpen,
  Check,
  ChevronLeft,
  ChevronRight,
  Copy,
  Download,
  EyeOff,
  Images,
  ListPlus,
  Menu,
  MoreVertical,
  Pencil,
  Trash2,
  XCircle,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Link as RouterLink, useLocation, useNavigate, useParams } from 'react-router'

import { useMe } from '@/api/authHooks'
import { useBook, useBookMutations, useBookReadLists, useBooksList, useNextBook, usePreviousBook } from '@/api/bookHooks'
import { useReadList, useReadListBooks } from '@/api/collectionHooks'
import { useLibrary } from '@/api/libraryHooks'
import { queryKeys } from '@/api/queryKeys'
import {
  deleteReadList,
  getReadListBookSiblingNext,
  getReadListBookSiblingPrevious,
  updateReadList,
} from '@/api/readlists'
import { useSeries } from '@/api/seriesHooks'
import { DeleteConfirmationDialog } from '@/components/DeleteConfirmationDialog'
import {
  DetailAuthorsRows,
  DetailChipList,
  DetailFactRow,
  DetailLinkChips,
  DetailPoster,
  DetailRow,
  DetailSectionCard,
} from '@/components/DetailLayout'
import { EmptyState } from '@/components/EmptyState'
import { ReadListAddToDialog } from '@/components/ReadListAddToDialog'
import { ReadMore } from '@/components/ReadMore'
import { ThumbnailExplorerDialog } from '@/components/ThumbnailExplorerDialog'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { Separator } from '@/components/ui/separator'
import { Spinner } from '@/components/ui/spinner'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'
import { readRouteForBookMedia } from '@/lib/bookFormat'
import { getBookProgressRatio, getBookReadStatus } from '@/lib/bookProgress'
import { bookFormatBadgeVariant, groupAndSortAuthors } from '@/lib/detailMetadata'
import { seriesBookFilterLink } from '@/lib/filterLinks'
import { formatDate, formatDateTime } from '@/lib/format'
import { translatePlural } from '@/lib/plural'
import { bookFileUrl, bookThumbnailUrl } from '@/lib/urls'
import { cn } from '@/lib/utils'
import { useUiStore } from '@/stores/uiStore'

import { LazyEditBooksDialog as EditBooksDialog } from './LazyEditBooksDialog'

function formatBookNumber(value: string): string {
  const trimmed = value.trim()
  if (!trimmed) return ''
  return /^\d+(\.\d+)?$/.test(trimmed) ? `#${trimmed}` : trimmed
}

export function BrowseBook() {
  const { t } = useTranslation()
  const locale = useUiStore((state) => state.locale)
  const { bookId } = useParams()
  const navigate = useNavigate()
  const location = useLocation()
  const { data: user } = useMe()
  const book = useBook(bookId)
  const series = useSeries(book.data?.seriesId)
  const library = useLibrary(book.data?.libraryId)
  const readListContext = useMemo(() => {
    const params = new URLSearchParams(location.search)
    const contextId = params.get('contextId')
    return params.get('context') === 'READLIST' && contextId ? { id: contextId } : undefined
  }, [location.search])
  const contextReadList = Boolean(readListContext)
  const readListContextData = useReadList(readListContext?.id)
  const previous = usePreviousBook(bookId, !contextReadList)
  const next = useNextBook(bookId, !contextReadList)
  const readListPrevious = useQuery({
    queryKey: queryKeys.books.readerPrevious(bookId ?? '', readListContext?.id),
    enabled: Boolean(bookId && readListContext),
    retry: false,
    queryFn: async () => {
      try {
        return await getReadListBookSiblingPrevious(readListContext?.id as string, bookId as string)
      } catch {
        return null
      }
    },
  })
  const readListNext = useQuery({
    queryKey: queryKeys.books.readerNext(bookId ?? '', 'readlist', readListContext?.id, undefined),
    enabled: Boolean(bookId && readListContext),
    retry: false,
    queryFn: async () => {
      try {
        return await getReadListBookSiblingNext(readListContext?.id as string, bookId as string)
      } catch {
        return null
      }
    },
  })
  const siblingReadListBooks = useReadListBooks(readListContext?.id, { unpaged: true }, contextReadList)
  const siblingSeriesBooks = useBooksList(
    { condition: { seriesId: { operator: 'is', value: book.data?.seriesId ?? '' } } },
    { unpaged: true, sort: ['metadata.numberSort'] },
    !contextReadList && Boolean(book.data?.seriesId),
  )
  const siblings = contextReadList ? (siblingReadListBooks.data?.content ?? []) : (siblingSeriesBooks.data?.content ?? [])
  const readLists = useBookReadLists(bookId)
  const queryClient = useQueryClient()
  const removeFromReadList = useMutation({
    mutationFn: async ({ readListId, remaining }: { readListId: string; remaining: string[] }) => {
      if (remaining.length === 0) await deleteReadList(readListId)
      else await updateReadList(readListId, { bookIds: remaining })
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['books', 'readlists'] })
      void queryClient.invalidateQueries({ queryKey: ['readlists'] })
    },
  })
  const mutations = useBookMutations(bookId)

  const [editOpen, setEditOpen] = useState(false)
  const [addingToReadList, setAddingToReadList] = useState(false)
  const [thumbnailsOpen, setThumbnailsOpen] = useState(false)
  const [confirmDelete, setConfirmDelete] = useState(false)
  const [copiedPath, setCopiedPath] = useState(false)

  const isAdmin = user?.roles.includes('ADMIN') ?? false
  const canDownload = isAdmin || (user?.roles.includes('FILE_DOWNLOAD') ?? false)
  const groupedAuthors = useMemo(
    () => groupAndSortAuthors(book.data?.metadata.authors ?? []),
    [book.data?.metadata.authors],
  )

  if (book.isLoading) {
    return (
      <div className="grid place-items-center py-20">
        <Spinner className="size-8" />
      </div>
    )
  }
  if (book.isError || !book.data) {
    return <EmptyState title={t('common.error')} subtitle={t('search.no_results')} />
  }

  const item = book.data
  const seriesTitle = series.data?.metadata.title ?? item.seriesTitle
  const readRoute = readRouteForBookMedia(item.id, item.media)
  const readStatus = getBookReadStatus(item)
  const progress = getBookProgressRatio(item)
  const pagesLeft = Math.max(0, item.media.pagesCount - (item.readProgress?.page ?? 0))
  const canRead = item.media.status === 'READY' && !item.deleted
  const previousBook = contextReadList ? readListPrevious.data : previous.data
  const nextBook = contextReadList ? readListNext.data : next.data
  const formatBadge = bookFormatBadgeVariant(item.media)
  const filePath = item.url || item.name
  const sortedTags = [...item.metadata.tags].sort((a, b) => a.localeCompare(b))
  const bookReadLists = readLists.data ?? []

  const hasMetadata = Boolean(
    groupedAuthors.length > 0 ||
      sortedTags.length > 0 ||
      item.metadata.isbn ||
      item.metadata.links.length > 0 ||
      bookReadLists.length > 0,
  )

  const contextQuery = (incognito = false, page?: number) => {
    const params = new URLSearchParams()
    if (readListContext) {
      params.set('context', 'READLIST')
      params.set('contextId', readListContext.id)
    }
    if (incognito) params.set('incognito', 'true')
    if (page !== undefined) params.set('page', String(page))
    const serialized = params.toString()
    return serialized ? `?${serialized}` : ''
  }

  const openRead = (incognito = false) => {
    navigate(`${readRoute}${contextQuery(incognito)}`)
  }

  const detailRoute = (target: typeof item) => {
    return `${target.oneshot ? `/oneshots/${target.seriesId}` : `/books/${target.id}`}${contextQuery()}`
  }

  const copyFilePath = async () => {
    try {
      await navigator.clipboard.writeText(filePath)
      setCopiedPath(true)
      window.setTimeout(() => setCopiedPath(false), 1800)
    } catch {
      // Clipboard API may be unavailable in non-secure contexts
    }
  }

  const progressCaption =
    readStatus === 'IN_PROGRESS'
      ? translatePlural(t, locale, 'common.pages_left', pagesLeft)
      : readStatus === 'READ' && item.readProgress
        ? t('common.read_on', { date: formatDate(item.readProgress.readDate, locale) })
        : undefined

  return (
    <div className="flex flex-col gap-5">
      {/* Slim navigation & utility bar */}
      <div className="flex flex-wrap items-center gap-2">
        <Button variant="ghost" size="sm" asChild className="-ml-2 max-w-[60%] gap-1.5 text-muted-foreground hover:text-foreground">
          <RouterLink to={readListContext ? `/readlists/${readListContext.id}` : `/series/${item.seriesId}`}>
            <ArrowLeft className="size-4 shrink-0" />
            <span className="truncate">
              {readListContext ? (readListContextData.data?.name ?? t('common.back')) : seriesTitle}
            </span>
          </RouterLink>
        </Button>

        <div className="flex-1" />

        <div className="flex items-center rounded-full border border-border/70 bg-card/60 p-0.5">
          <Tooltip>
            <TooltipTrigger asChild>
              <span>
                <Button
                  variant="ghost"
                  size="icon-xs"
                  aria-label={t('common.previous')}
                  disabled={!previousBook}
                  onClick={() => previousBook && navigate(detailRoute(previousBook))}
                >
                  <ChevronLeft className="size-4" />
                </Button>
              </span>
            </TooltipTrigger>
            <TooltipContent>{t('common.previous')}</TooltipContent>
          </Tooltip>

          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button
                variant="ghost"
                size="icon-xs"
                aria-label={t('a11y.jump_within_context')}
                disabled={siblings.length === 0}
              >
                <Menu className="size-3.5" />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end" className="max-h-[70vh] w-[260px]">
              {siblings.map((sibling) => (
                <DropdownMenuItem
                  key={sibling.id}
                  onSelect={() => navigate(detailRoute(sibling))}
                  className={cn(
                    'whitespace-normal',
                    sibling.id === item.id && 'bg-secondary font-semibold text-secondary-foreground',
                  )}
                >
                  {contextReadList && !sibling.oneshot
                    ? `${sibling.seriesTitle} ${sibling.metadata.number}: ${sibling.metadata.title}`
                    : contextReadList && sibling.oneshot
                      ? sibling.metadata.title
                      : `${sibling.metadata.number} - ${sibling.metadata.title}`}
                </DropdownMenuItem>
              ))}
            </DropdownMenuContent>
          </DropdownMenu>

          <Tooltip>
            <TooltipTrigger asChild>
              <span>
                <Button
                  variant="ghost"
                  size="icon-xs"
                  aria-label={t('common.next')}
                  disabled={!nextBook}
                  onClick={() => nextBook && navigate(detailRoute(nextBook))}
                >
                  <ChevronRight className="size-4" />
                </Button>
              </span>
            </TooltipTrigger>
            <TooltipContent>{t('common.next')}</TooltipContent>
          </Tooltip>
        </div>

        {isAdmin && (
          <Tooltip>
            <TooltipTrigger asChild>
              <Button variant="ghost" size="icon-sm" aria-label={t('menu.edit_metadata')} onClick={() => setEditOpen(true)}>
                <Pencil className="size-4" />
              </Button>
            </TooltipTrigger>
            <TooltipContent>{t('menu.edit_metadata')}</TooltipContent>
          </Tooltip>
        )}

        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <Button variant="ghost" size="icon-sm" aria-label={t('common.actions')}>
              <MoreVertical className="size-4" />
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end">
            <DropdownMenuLabel className="max-w-56 truncate">{item.metadata.title}</DropdownMenuLabel>
            <DropdownMenuSeparator />
            <DropdownMenuItem onSelect={() => mutations.markRead.mutate()}>{t('menu.mark_read')}</DropdownMenuItem>
            <DropdownMenuItem onSelect={() => mutations.markUnread.mutate()}>{t('menu.mark_unread')}</DropdownMenuItem>
            {isAdmin && <DropdownMenuSeparator />}
            {isAdmin && (
              <DropdownMenuItem onSelect={() => setAddingToReadList(true)}>
                <ListPlus className="size-4" />
                {t('menu.add_to_readlist')}
              </DropdownMenuItem>
            )}
            {isAdmin && <DropdownMenuItem onSelect={() => mutations.analyze.mutate()}>{t('menu.analyze')}</DropdownMenuItem>}
            {isAdmin && (
              <DropdownMenuItem onSelect={() => mutations.refreshMetadata.mutate()}>
                {t('menu.refresh_metadata')}
              </DropdownMenuItem>
            )}
            {isAdmin && <DropdownMenuSeparator />}
            {isAdmin && (
              <DropdownMenuItem variant="destructive" onSelect={() => setConfirmDelete(true)}>
                <Trash2 className="size-4" />
                {t('menu.delete')}
              </DropdownMenuItem>
            )}
          </DropdownMenuContent>
        </DropdownMenu>
      </div>

      {/* Editorial hero */}
      <section className="flex flex-col gap-5 sm:flex-row sm:items-start sm:gap-6">
        <DetailPoster
          src={bookThumbnailUrl(item.id)}
          alt={item.metadata.title}
          unread={readStatus === 'UNREAD'}
          progress={progress}
          unavailable={item.deleted}
          caption={progressCaption}
        />

        <div className="flex min-w-0 max-w-4xl flex-1 flex-col gap-3">
          <div className="flex flex-col gap-1.5">
            <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
              <h1 className="text-sm font-semibold leading-snug text-primary">
                <RouterLink to={`/series/${item.seriesId}`} className="hover:underline">
                  {seriesTitle}
                </RouterLink>
              </h1>
              {library.data && (
                <>
                  <span aria-hidden className="text-muted-foreground/45">
                    ·
                  </span>
                  <RouterLink
                    to={`/libraries/${item.libraryId}`}
                    className="text-xs text-muted-foreground transition-colors hover:text-foreground hover:underline"
                  >
                    {t('searchbox.in_library', { library: library.data.name })}
                  </RouterLink>
                </>
              )}
              {readListContextData.data && (
                <Badge variant="info" className="text-[11px]">
                  {t('browse_book.navigation_within_readlist', { name: readListContextData.data.name })}
                </Badge>
              )}
            </div>

            <h2 className="text-2xl font-bold leading-tight tracking-tight text-foreground sm:text-3xl">
              {item.metadata.title}
            </h2>

            <DetailFactRow
              className="pt-0.5"
              items={[
                <Badge key="format" variant={formatBadge.variant}>
                  {formatBadge.label}
                </Badge>,
                item.metadata.number && (
                  <span key="number" className="font-medium text-foreground/85 tabular-nums">
                    {formatBookNumber(item.metadata.number)}
                  </span>
                ),
                <span key="pages" className="tabular-nums">
                  {item.media.status === 'UNKNOWN'
                    ? t('book_card.unknown')
                    : translatePlural(t, locale, 'common.pages_n', item.media.pagesCount)}
                </span>,
                <span key="size" className="tabular-nums">
                  {item.size}
                </span>,
                item.metadata.releaseDate && (
                  <span key="date">{formatDate(item.metadata.releaseDate, locale)}</span>
                ),
                item.media.status === 'OUTDATED' && (
                  <Tooltip key="outdated">
                    <TooltipTrigger asChild>
                      <Badge variant="warning">{t('common.outdated')}</Badge>
                    </TooltipTrigger>
                    <TooltipContent>{t('browse_book.outdated_tooltip')}</TooltipContent>
                  </Tooltip>
                ),
                item.media.status === 'ERROR' && (
                  <Badge key="error" variant="destructive">
                    {t('book_card.error')}
                  </Badge>
                ),
                item.media.status === 'UNSUPPORTED' && (
                  <Badge key="unsupported" variant="warning">
                    {t('book_card.unsupported')}
                  </Badge>
                ),
                item.deleted && (
                  <Badge key="deleted" variant="destructive">
                    {t('common.unavailable')}
                  </Badge>
                ),
              ]}
            />
          </div>

          <div className="flex flex-wrap items-center gap-2">
            <Button disabled={!canRead} onClick={() => openRead()}>
              <BookOpen className="size-4" />
              {t('common.read')}
            </Button>
            <Tooltip>
              <TooltipTrigger asChild>
                <span>
                  <Button
                    variant="outline"
                    size="icon"
                    disabled={!canRead}
                    aria-label={t('browse_book.read_incognito')}
                    onClick={() => openRead(true)}
                  >
                    <EyeOff className="size-4" />
                  </Button>
                </span>
              </TooltipTrigger>
              <TooltipContent>{t('browse_book.read_incognito')}</TooltipContent>
            </Tooltip>
            {canDownload && !item.deleted && (
              <Button variant="outline" asChild>
                <a href={bookFileUrl(item.id)}>
                  <Download className="size-4" />
                  {t('common.download')}
                </a>
              </Button>
            )}
            {item.media.status !== 'UNKNOWN' && !item.deleted && (
              <Button variant="outline" onClick={() => setThumbnailsOpen(true)}>
                <Images className="size-4" />
                {t('common.choose_image')}
              </Button>
            )}
          </div>

          {item.media.comment && (
            <Alert variant="destructive" className="max-w-2xl">
              <AlertCircle />
              <AlertDescription>{item.media.comment}</AlertDescription>
            </Alert>
          )}

          {item.metadata.summary && <ReadMore text={item.metadata.summary} collapsedLength={320} className="max-w-[68ch]" />}
        </div>
      </section>

      <Separator />

      {/* Structured details cards */}
      <div className={cn('grid grid-cols-1 gap-4', hasMetadata ? 'lg:grid-cols-2' : 'max-w-2xl')}>
        {hasMetadata && (
          <DetailSectionCard title={t('detail.catalog')}>
            <DetailAuthorsRows
              groupedAuthors={groupedAuthors}
              linkFor={(role, name) => seriesBookFilterLink(item.seriesId, role, name)}
            />

            {sortedTags.length > 0 && (
              <DetailRow label={t('common.tags')}>
                <DetailChipList
                  items={sortedTags.map((tag) => ({
                    key: tag,
                    label: tag,
                    to: seriesBookFilterLink(item.seriesId, 'tag', tag),
                  }))}
                />
              </DetailRow>
            )}

            {item.metadata.isbn && (
              <DetailRow label={t('browse_book.isbn')}>
                <span className="font-mono text-xs text-foreground">{item.metadata.isbn}</span>
              </DetailRow>
            )}

            {item.metadata.links.length > 0 && (
              <DetailRow label={t('browse_book.links')}>
                <DetailLinkChips links={item.metadata.links} />
              </DetailRow>
            )}

            {bookReadLists.length > 0 && (
              <DetailRow label={t('common.readlists')}>
                <div className="flex flex-wrap gap-1.5">
                  {bookReadLists.map((readList) => (
                    <Badge key={readList.id} variant="muted" className={cn('gap-1.5', isAdmin && 'pr-1')}>
                      <RouterLink to={`/readlists/${readList.id}`} className="hover:underline">
                        {readList.name}
                      </RouterLink>
                      {isAdmin && (
                        <Tooltip>
                          <TooltipTrigger asChild>
                            <button
                              type="button"
                              disabled={removeFromReadList.isPending}
                              aria-label={t('browse_book.remove_from_readlist')}
                              onClick={() =>
                                removeFromReadList.mutate({
                                  readListId: readList.id,
                                  remaining: readList.bookIds.filter((id) => id !== item.id),
                                })
                              }
                              className="inline-flex cursor-pointer text-muted-foreground hover:text-destructive disabled:opacity-50"
                            >
                              <XCircle className="size-3.5" />
                            </button>
                          </TooltipTrigger>
                          <TooltipContent>{t('browse_book.remove_from_readlist')}</TooltipContent>
                        </Tooltip>
                      )}
                    </Badge>
                  ))}
                </div>
              </DetailRow>
            )}
          </DetailSectionCard>
        )}

        <DetailSectionCard title={t('detail.file_info')}>
          <DetailRow label={t('browse_book.format')}>
            <div className="flex flex-wrap items-center gap-2">
              <Badge variant={formatBadge.variant}>{formatBadge.label}</Badge>
              {item.media.mediaType && (
                <span className="font-mono text-xs text-muted-foreground">{item.media.mediaType}</span>
              )}
            </div>
          </DetailRow>

          <DetailRow label={t('browse_book.size')}>
            <span className="tabular-nums">{item.size}</span>
          </DetailRow>

          <DetailRow label={t('browse_book.file')}>
            <div className="flex items-start gap-2">
              <span className="min-w-0 flex-1 break-words [overflow-wrap:anywhere] font-mono text-xs leading-relaxed text-muted-foreground">
                {filePath}
              </span>
              <Tooltip>
                <TooltipTrigger asChild>
                  <Button
                    variant="ghost"
                    size="icon-xs"
                    aria-label={copiedPath ? t('common.copied') : t('detail.copy_path')}
                    onClick={() => void copyFilePath()}
                    className="shrink-0 text-muted-foreground hover:text-foreground"
                  >
                    {copiedPath ? <Check className="size-3.5 text-success" /> : <Copy className="size-3.5" />}
                  </Button>
                </TooltipTrigger>
                <TooltipContent>{copiedPath ? t('common.copied') : t('detail.copy_path')}</TooltipContent>
              </Tooltip>
            </div>
          </DetailRow>

          <DetailRow label={t('browse_book.date_created')}>
            <span className="tabular-nums text-muted-foreground">{formatDateTime(item.created, locale)}</span>
          </DetailRow>

          <DetailRow label={t('browse_book.date_modified')}>
            <span className="tabular-nums text-muted-foreground">{formatDateTime(item.lastModified, locale)}</span>
          </DetailRow>
        </DetailSectionCard>
      </div>

      <EditBooksDialog open={editOpen} book={item} onClose={() => setEditOpen(false)} />
      <ReadListAddToDialog open={addingToReadList} bookIds={[item.id]} onClose={() => setAddingToReadList(false)} />
      <ThumbnailExplorerDialog
        open={thumbnailsOpen}
        bookId={item.id}
        pagesCount={item.media.pagesCount}
        onClose={() => setThumbnailsOpen(false)}
        onSelectPage={(page) => {
          setThumbnailsOpen(false)
          navigate(`${readRoute}${contextQuery(false, page)}`)
        }}
      />

      <DeleteConfirmationDialog
        open={confirmDelete}
        dialogKey="dialog.delete_book"
        count={1}
        name={item.name}
        busy={mutations.remove.isPending}
        onClose={() => setConfirmDelete(false)}
        onConfirm={() => {
          mutations.remove.mutate(undefined, {
            onSuccess: () => {
              setConfirmDelete(false)
              navigate(`/series/${item.seriesId}`)
            },
          })
        }}
      />
    </div>
  )
}
