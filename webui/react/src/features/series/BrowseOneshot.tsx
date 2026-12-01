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
  FolderPlus,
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
import { useBookMutations, useBookReadLists, useBooksList } from '@/api/bookHooks'
import { useReadList, useReadListBooks } from '@/api/collectionHooks'
import { deleteCollection, updateCollection } from '@/api/collections'
import { useLibrary } from '@/api/libraryHooks'
import { queryKeys } from '@/api/queryKeys'
import {
  deleteReadList,
  getReadListBookSiblingNext,
  getReadListBookSiblingPrevious,
  updateReadList,
} from '@/api/readlists'
import { useSeries, useSeriesCollections, useSeriesMutations } from '@/api/seriesHooks'
import { CollectionAddToDialog } from '@/components/CollectionAddToDialog'
import { DeleteConfirmationDialog } from '@/components/DeleteConfirmationDialog'
import {
  DetailAlternateSubtitle,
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
import {
  bookFormatBadgeVariant,
  formatLanguageName,
  groupAndSortAuthors,
  seriesStatusBadgeVariant,
} from '@/lib/detailMetadata'
import { libraryFilterLink } from '@/lib/filterLinks'
import { formatDate, formatDateTime, formatYear } from '@/lib/format'
import { translatePlural } from '@/lib/plural'
import { bookFileUrl, seriesThumbnailUrl } from '@/lib/urls'
import { cn } from '@/lib/utils'
import { useUiStore } from '@/stores/uiStore'

import { LazyEditOneshotDialog as EditOneshotDialog } from './LazyEditOneshotDialog'

export function BrowseOneshot() {
  const { t } = useTranslation()
  const locale = useUiStore((state) => state.locale)
  const { seriesId } = useParams()
  const navigate = useNavigate()
  const location = useLocation()
  const queryClient = useQueryClient()
  const { data: user } = useMe()
  const series = useSeries(seriesId)
  const library = useLibrary(series.data?.libraryId)
  const collections = useSeriesCollections(seriesId)
  const readListContext = useMemo(() => {
    const params = new URLSearchParams(location.search)
    const contextId = params.get('contextId')
    return params.get('context') === 'READLIST' && contextId ? { id: contextId } : undefined
  }, [location.search])
  const readListContextData = useReadList(readListContext?.id)
  const bookSearch = useMemo(
    () => ({ condition: { seriesId: { operator: 'is', value: seriesId ?? '' } as const } }),
    [seriesId],
  )
  const books = useBooksList(bookSearch, { size: 1 }, Boolean(seriesId))
  const book = books.data?.content[0]
  const readLists = useBookReadLists(book?.id)
  const bookMutations = useBookMutations(book?.id)
  const seriesMutations = useSeriesMutations(seriesId)

  const contextReadList = Boolean(readListContext)
  const readListPrevious = useQuery({
    queryKey: queryKeys.books.readerPrevious(book?.id ?? '', readListContext?.id),
    enabled: Boolean(book?.id && readListContext),
    retry: false,
    queryFn: async () => {
      try {
        return await getReadListBookSiblingPrevious(readListContext?.id as string, book?.id as string)
      } catch {
        return null
      }
    },
  })
  const readListNext = useQuery({
    queryKey: queryKeys.books.readerNext(book?.id ?? '', 'readlist', readListContext?.id, undefined),
    enabled: Boolean(book?.id && readListContext),
    retry: false,
    queryFn: async () => {
      try {
        return await getReadListBookSiblingNext(readListContext?.id as string, book?.id as string)
      } catch {
        return null
      }
    },
  })
  const siblingReadListBooks = useReadListBooks(readListContext?.id, { unpaged: true }, contextReadList)
  const siblings = siblingReadListBooks.data?.content ?? []

  const removeFromCollection = useMutation({
    mutationFn: async ({ collectionId, remaining }: { collectionId: string; remaining: string[] }) => {
      if (remaining.length === 0) await deleteCollection(collectionId)
      else await updateCollection(collectionId, { seriesIds: remaining })
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['series', 'collections'] })
      void queryClient.invalidateQueries({ queryKey: ['collections'] })
    },
  })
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

  const [editOpen, setEditOpen] = useState(false)
  const [thumbnailsOpen, setThumbnailsOpen] = useState(false)
  const [addingToCollection, setAddingToCollection] = useState(false)
  const [addingToReadList, setAddingToReadList] = useState(false)
  const [confirmDelete, setConfirmDelete] = useState(false)
  const [copiedPath, setCopiedPath] = useState(false)

  const isAdmin = user?.roles.includes('ADMIN') ?? false
  const canDownload = isAdmin || (user?.roles.includes('FILE_DOWNLOAD') ?? false)
  const groupedAuthors = useMemo(
    () => groupAndSortAuthors(book?.metadata.authors ?? []),
    [book?.metadata.authors],
  )

  if (series.isLoading || books.isLoading) {
    return (
      <div className="grid place-items-center py-20">
        <Spinner className="size-8" />
      </div>
    )
  }
  if (!series.data || !book) {
    return <EmptyState title={t('common.error')} subtitle={t('search.no_results')} />
  }

  const item = series.data
  const metadata = item.metadata
  const readRoute = readRouteForBookMedia(book.id, book.media)
  const readStatus = getBookReadStatus(book)
  const progress = getBookProgressRatio(book)
  const pagesLeft = Math.max(0, book.media.pagesCount - (book.readProgress?.page ?? 0))
  const unavailable = item.deleted || book.deleted
  const canRead = book.media.status === 'READY' && !unavailable
  const formatBadge = bookFormatBadgeVariant(book.media)
  const filePath = book.url || book.name
  const summary = book.metadata.summary || metadata.summary || item.booksMetadata.summary

  const sortedGenres = [...metadata.genres].sort((a, b) => a.localeCompare(b))
  const combinedTags = Array.from(new Set([...metadata.tags, ...book.metadata.tags])).sort((a, b) => a.localeCompare(b))
  const combinedLinks = book.metadata.links.length > 0 ? book.metadata.links : metadata.links
  const oneshotCollections = collections.data ?? []
  const oneshotReadLists = readLists.data ?? []
  const hasMetadata = Boolean(
    metadata.publisher ||
      groupedAuthors.length > 0 ||
      combinedTags.length > 0 ||
      book.metadata.isbn ||
      combinedLinks.length > 0 ||
      oneshotCollections.length > 0 ||
      oneshotReadLists.length > 0,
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

  const detailRoute = (target: NonNullable<typeof readListPrevious.data>) =>
    `${target.oneshot ? `/oneshots/${target.seriesId}` : `/books/${target.id}`}${contextQuery()}`

  const previousBook = readListPrevious.data ?? undefined
  const nextBook = readListNext.data ?? undefined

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
      : readStatus === 'READ' && book.readProgress
        ? t('common.read_on', { date: formatDate(book.readProgress.readDate, locale) })
        : undefined

  return (
    <div className="flex flex-col gap-5">
      <div className="flex flex-wrap items-center gap-2">
        <Button variant="ghost" size="sm" asChild className="-ml-2 gap-1.5 text-muted-foreground hover:text-foreground">
          <RouterLink to={readListContext ? `/readlists/${readListContext.id}` : `/libraries/${item.libraryId}`}>
            <ArrowLeft className="size-4" />
            <span className="truncate">
              {readListContext
                ? (readListContextData.data?.name ?? t('common.back'))
                : (library.data?.name ?? t('common.back'))}
            </span>
          </RouterLink>
        </Button>

        <div className="flex-1" />

        {contextReadList && (
          <div className="flex items-center rounded-full border border-border/70 bg-card/60 p-0.5">
            <Button
              variant="ghost"
              size="icon-xs"
              aria-label={t('common.previous')}
              disabled={!previousBook}
              onClick={() => previousBook && navigate(detailRoute(previousBook))}
            >
              <ChevronLeft className="size-4" />
            </Button>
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
                      sibling.id === book.id && 'bg-secondary font-semibold text-secondary-foreground',
                    )}
                  >
                    {sibling.oneshot
                      ? sibling.metadata.title
                      : `${sibling.seriesTitle} ${sibling.metadata.number}: ${sibling.metadata.title}`}
                  </DropdownMenuItem>
                ))}
              </DropdownMenuContent>
            </DropdownMenu>
            <Button
              variant="ghost"
              size="icon-xs"
              aria-label={t('common.next')}
              disabled={!nextBook}
              onClick={() => nextBook && navigate(detailRoute(nextBook))}
            >
              <ChevronRight className="size-4" />
            </Button>
          </div>
        )}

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
            <DropdownMenuLabel className="max-w-56 truncate">{book.metadata.title || metadata.title}</DropdownMenuLabel>
            <DropdownMenuSeparator />
            <DropdownMenuItem onSelect={() => bookMutations.markRead.mutate()}>{t('menu.mark_read')}</DropdownMenuItem>
            <DropdownMenuItem onSelect={() => bookMutations.markUnread.mutate()}>{t('menu.mark_unread')}</DropdownMenuItem>
            {isAdmin && <DropdownMenuSeparator />}
            {isAdmin && (
              <DropdownMenuItem onSelect={() => setAddingToCollection(true)}>
                <FolderPlus className="size-4" />
                {t('menu.add_to_collection')}
              </DropdownMenuItem>
            )}
            {isAdmin && (
              <DropdownMenuItem onSelect={() => setAddingToReadList(true)}>
                <ListPlus className="size-4" />
                {t('menu.add_to_readlist')}
              </DropdownMenuItem>
            )}
            {isAdmin && (
              <DropdownMenuItem onSelect={() => seriesMutations.analyze.mutate()}>{t('menu.analyze')}</DropdownMenuItem>
            )}
            {isAdmin && (
              <DropdownMenuItem onSelect={() => seriesMutations.refreshMetadata.mutate()}>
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
          src={seriesThumbnailUrl(item.id)}
          alt={book.metadata.title || metadata.title}
          unread={readStatus === 'UNREAD'}
          progress={progress}
          unavailable={unavailable}
          caption={progressCaption}
        />

        <div className="flex min-w-0 max-w-4xl flex-1 flex-col gap-3">
          <div className="flex flex-col gap-1.5">
            {readListContextData.data && (
              <Badge variant="info" className="w-fit text-[11px]">
                {t('browse_book.navigation_within_readlist', { name: readListContextData.data.name })}
              </Badge>
            )}
            <h1 className="text-2xl font-bold leading-tight tracking-tight text-foreground sm:text-3xl">
              {book.metadata.title || metadata.title}
            </h1>
            <DetailAlternateSubtitle titles={metadata.alternateTitles} />

            <DetailFactRow
              className="pt-0.5"
              items={[
                <Badge key="oneshot" variant="secondary">
                  {t('common.oneshot')}
                </Badge>,
                <Badge
                  key="status"
                  variant={seriesStatusBadgeVariant(metadata.status)}
                  asChild
                  className="hover:opacity-85"
                >
                  <RouterLink to={libraryFilterLink(item.libraryId, 'status', metadata.status)}>
                    {t(`enums.series_status.${metadata.status}`)}
                  </RouterLink>
                </Badge>,
                <Badge key="format" variant={formatBadge.variant}>
                  {formatBadge.label}
                </Badge>,
                <span key="pages" className="tabular-nums">
                  {book.media.status === 'UNKNOWN'
                    ? t('book_card.unknown')
                    : translatePlural(t, locale, 'common.pages_n', book.media.pagesCount)}
                </span>,
                <span key="size" className="tabular-nums">
                  {book.size}
                </span>,
                (book.metadata.releaseDate || item.booksMetadata.releaseDate) && (
                  <span key="date">
                    {book.metadata.releaseDate
                      ? formatDate(book.metadata.releaseDate, locale)
                      : formatYear(item.booksMetadata.releaseDate)}
                  </span>
                ),
                metadata.language && (
                  <RouterLink
                    key="language"
                    to={libraryFilterLink(item.libraryId, 'language', metadata.language)}
                    className="transition-colors hover:text-foreground hover:underline"
                  >
                    {formatLanguageName(metadata.language, locale)}
                  </RouterLink>
                ),
                metadata.ageRating != null && (
                  <RouterLink
                    key="age"
                    to={libraryFilterLink(item.libraryId, 'ageRating', String(metadata.ageRating))}
                    className="transition-colors hover:text-foreground hover:underline"
                  >
                    {metadata.ageRating}+
                  </RouterLink>
                ),
                metadata.readingDirection && (
                  <span key="direction">{t(`enums.reading_direction.${metadata.readingDirection}`)}</span>
                ),
                book.media.status === 'OUTDATED' && (
                  <Badge key="outdated" variant="warning">
                    {t('common.outdated')}
                  </Badge>
                ),
                unavailable && (
                  <Badge key="unavailable" variant="destructive">
                    {t('common.unavailable')}
                  </Badge>
                ),
              ]}
            />
          </div>

          <div className="flex flex-wrap items-center gap-2">
            <Button disabled={!canRead} onClick={() => navigate(`${readRoute}${contextQuery()}`)}>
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
                    onClick={() => navigate(`${readRoute}${contextQuery(true)}`)}
                  >
                    <EyeOff className="size-4" />
                  </Button>
                </span>
              </TooltipTrigger>
              <TooltipContent>{t('browse_book.read_incognito')}</TooltipContent>
            </Tooltip>
            {canDownload && !unavailable && (
              <Button variant="outline" asChild>
                <a href={bookFileUrl(book.id)}>
                  <Download className="size-4" />
                  {t('common.download')}
                </a>
              </Button>
            )}
            {book.media.status !== 'UNKNOWN' && !unavailable && (
              <Button variant="outline" onClick={() => setThumbnailsOpen(true)}>
                <Images className="size-4" />
                {t('common.choose_image')}
              </Button>
            )}
          </div>

          {book.media.comment && (
            <Alert variant="destructive" className="max-w-2xl">
              <AlertCircle />
              <AlertDescription>{book.media.comment}</AlertDescription>
            </Alert>
          )}

          {summary && <ReadMore text={summary} collapsedLength={320} className="max-w-[68ch]" />}

          {sortedGenres.length > 0 && (
            <div className="pt-0.5">
              <DetailChipList
                items={sortedGenres.map((genre) => ({
                  key: genre,
                  label: genre,
                  to: libraryFilterLink(item.libraryId, 'genre', genre),
                }))}
              />
            </div>
          )}
        </div>
      </section>

      <Separator />

      {/* Structured details cards */}
      <div className={cn('grid grid-cols-1 gap-4', hasMetadata ? 'lg:grid-cols-2' : 'max-w-2xl')}>
        {hasMetadata && (
          <DetailSectionCard title={t('detail.catalog')}>
            {metadata.publisher && (
              <DetailRow label={t('common.publisher')}>
                <DetailChipList
                  items={[
                    {
                      key: metadata.publisher,
                      label: metadata.publisher,
                      to: libraryFilterLink(item.libraryId, 'publisher', metadata.publisher),
                    },
                  ]}
                />
              </DetailRow>
            )}

            <DetailAuthorsRows
              groupedAuthors={groupedAuthors}
              linkFor={(role, name) => libraryFilterLink(item.libraryId, role, name)}
            />

            {combinedTags.length > 0 && (
              <DetailRow label={t('common.tags')}>
                <DetailChipList
                  items={combinedTags.map((tag) => ({
                    key: tag,
                    label: tag,
                    to: libraryFilterLink(item.libraryId, 'tag', tag),
                  }))}
                />
              </DetailRow>
            )}

            {book.metadata.isbn && (
              <DetailRow label={t('browse_book.isbn')}>
                <span className="font-mono text-xs text-foreground">{book.metadata.isbn}</span>
              </DetailRow>
            )}

            {combinedLinks.length > 0 && (
              <DetailRow label={t('browse_book.links')}>
                <DetailLinkChips links={combinedLinks} />
              </DetailRow>
            )}

            {oneshotCollections.length > 0 && (
              <DetailRow label={t('common.collections')}>
                <div className="flex flex-wrap gap-1.5">
                  {oneshotCollections.map((collection) => (
                    <Badge key={collection.id} variant="muted" className={cn('gap-1.5', isAdmin && 'pr-1')}>
                      <RouterLink to={`/collections/${collection.id}`} className="hover:underline">
                        {collection.name}
                      </RouterLink>
                      {isAdmin && (
                        <Tooltip>
                          <TooltipTrigger asChild>
                            <button
                              type="button"
                              disabled={removeFromCollection.isPending}
                              aria-label={t('browse_series.remove_from_collection')}
                              onClick={() =>
                                removeFromCollection.mutate({
                                  collectionId: collection.id,
                                  remaining: collection.seriesIds.filter((id) => id !== item.id),
                                })
                              }
                              className="inline-flex cursor-pointer text-muted-foreground hover:text-destructive disabled:opacity-50"
                            >
                              <XCircle className="size-3.5" />
                            </button>
                          </TooltipTrigger>
                          <TooltipContent>{t('browse_series.remove_from_collection')}</TooltipContent>
                        </Tooltip>
                      )}
                    </Badge>
                  ))}
                </div>
              </DetailRow>
            )}

            {oneshotReadLists.length > 0 && (
              <DetailRow label={t('common.readlists')}>
                <div className="flex flex-wrap gap-1.5">
                  {oneshotReadLists.map((readList) => (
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
                                  remaining: readList.bookIds.filter((id) => id !== book.id),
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
              {book.media.mediaType && (
                <span className="font-mono text-xs text-muted-foreground">{book.media.mediaType}</span>
              )}
            </div>
          </DetailRow>

          <DetailRow label={t('browse_book.size')}>
            <span className="tabular-nums">{book.size}</span>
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
            <span className="tabular-nums text-muted-foreground">{formatDateTime(book.created, locale)}</span>
          </DetailRow>

          <DetailRow label={t('browse_book.date_modified')}>
            <span className="tabular-nums text-muted-foreground">{formatDateTime(book.lastModified, locale)}</span>
          </DetailRow>
        </DetailSectionCard>
      </div>

      <EditOneshotDialog open={editOpen} series={item} onClose={() => setEditOpen(false)} />
      <CollectionAddToDialog
        open={addingToCollection}
        seriesIds={[item.id]}
        onClose={() => setAddingToCollection(false)}
      />
      <ReadListAddToDialog open={addingToReadList} bookIds={[book.id]} onClose={() => setAddingToReadList(false)} />
      <ThumbnailExplorerDialog
        open={thumbnailsOpen}
        bookId={book.id}
        pagesCount={book.media.pagesCount}
        onClose={() => setThumbnailsOpen(false)}
        onSelectPage={(page) => {
          setThumbnailsOpen(false)
          navigate(`${readRoute}${contextQuery(false, page)}`)
        }}
      />

      <DeleteConfirmationDialog
        open={confirmDelete}
        dialogKey="dialog.delete_series"
        count={1}
        name={item.name}
        busy={seriesMutations.remove.isPending}
        onClose={() => setConfirmDelete(false)}
        onConfirm={() => {
          seriesMutations.remove.mutate(undefined, {
            onSuccess: () => {
              setConfirmDelete(false)
              navigate(`/libraries/${item.libraryId}`)
            },
          })
        }}
      />

      {seriesMutations.remove.isError && (
        <Alert variant="destructive">
          <AlertCircle />
          <AlertDescription>{t('common.error')}</AlertDescription>
        </Alert>
      )}
    </div>
  )
}
