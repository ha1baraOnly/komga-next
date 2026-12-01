import { useCallback, useEffect, useMemo, useState } from 'react'
import { AlertTriangle, Pencil } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Link as RouterLink, Navigate, useParams } from 'react-router'

import { useMe } from '@/api/authHooks'
import { useInfiniteBooksList, useInfiniteBooksOnDeck } from '@/api/bookHooks'
import { shelfFetchNext, shelfItems } from '@/api/infiniteShelf'
import { useLibraries } from '@/api/libraryHooks'
import { useInfiniteNewSeries, useInfiniteUpdatedSeries } from '@/api/seriesHooks'
import { useUserClientSettingMutations, useUserClientSettings } from '@/api/settingsHooks'
import { CLIENT_SETTING, RECOMMENDED_DEFAULT } from '@/api/types'
import type { BookDto, RecommendedViewConfig, RecommendedViewSection, SeriesDto } from '@/api/types'
import { EmptyState } from '@/components/EmptyState'
import { LibraryNav } from '@/components/LibraryNav'
import { BookCard, HorizontalShelf, SeriesCard } from '@/components/MediaCard'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Spinner } from '@/components/ui/spinner'
import { usePinnedLibraryIds } from '@/hooks/useLibraryPinning'
import { bookLibraryCondition } from '@/lib/searchConditions'

import { EditRecommendedDialog } from './EditRecommendedDialog'

interface DashboardViewProps {
  libraryId?: string
}

function BookShelf({
  title,
  books,
  loading,
  context,
  onNearEnd,
}: {
  title: string
  books: BookDto[] | undefined
  loading: boolean
  context: 'pages' | 'releaseDate' | 'dateAdded' | 'readDate'
  onNearEnd?: () => void
}) {
  if (!loading && (!books || books.length === 0)) return null
  return (
    <section>
      <h3 className="mb-3 text-[1.1rem] font-semibold tracking-tight text-foreground">{title}</h3>
      <HorizontalShelf onNearEnd={onNearEnd}>
        {books?.map((book) => <BookCard key={book.id} book={book} context={context} />)}
      </HorizontalShelf>
    </section>
  )
}

function SeriesShelf({
  title,
  series,
  loading,
  onNearEnd,
}: {
  title: string
  series: SeriesDto[] | undefined
  loading: boolean
  onNearEnd?: () => void
}) {
  if (!loading && (!series || series.length === 0)) return null
  return (
    <section>
      <h3 className="mb-3 text-[1.1rem] font-semibold tracking-tight text-foreground">{title}</h3>
      <HorizontalShelf onNearEnd={onNearEnd}>
        {series?.map((item) => <SeriesCard key={item.id} series={item} />)}
      </HorizontalShelf>
    </section>
  )
}

function Section({
  section,
  libraryIds,
  onReady,
}: {
  section: RecommendedViewSection
  libraryIds: string[]
  onReady: (section: RecommendedViewSection) => void
}) {
  const { t } = useTranslation()
  const monthAgo = useMemo(() => {
    const date = new Date()
    date.setMonth(date.getMonth() - 1)
    return date.toISOString()
  }, [])

  const keepReading = useInfiniteBooksList(
    {
      condition: {
        allOf: [
          { readStatus: { operator: 'is', value: 'IN_PROGRESS' } },
          bookLibraryCondition(libraryIds),
        ],
      },
    },
    ['readProgress.readDate,desc'],
    section === 'KEEP_READING',
  )
  const recentlyAddedBooks = useInfiniteBooksList(
    { condition: bookLibraryCondition(libraryIds) },
    ['createdDate,desc'],
    section === 'RECENTLY_ADDED_BOOKS',
  )
  const recentlyReleasedBooks = useInfiniteBooksList(
    {
      condition: {
        allOf: [bookLibraryCondition(libraryIds), { releaseDate: { operator: 'after', dateTime: monthAgo } }],
      },
    },
    ['metadata.releaseDate,desc'],
    section === 'RECENTLY_RELEASED_BOOKS',
  )
  const recentlyReadBooks = useInfiniteBooksList(
    {
      condition: {
        allOf: [bookLibraryCondition(libraryIds), { readStatus: { operator: 'is', value: 'READ' } }],
      },
    },
    ['readProgress.readDate,desc'],
    section === 'RECENTLY_READ_BOOKS',
  )
  const onDeck = useInfiniteBooksOnDeck(libraryIds, section === 'ON_DECK')
  const newSeries = useInfiniteNewSeries(libraryIds, section === 'RECENTLY_ADDED_SERIES')
  const updatedSeries = useInfiniteUpdatedSeries(libraryIds, section === 'RECENTLY_UPDATED_SERIES')
  const loading = {
    KEEP_READING: keepReading.isLoading,
    ON_DECK: onDeck.isLoading,
    RECENTLY_RELEASED_BOOKS: recentlyReleasedBooks.isLoading,
    RECENTLY_ADDED_BOOKS: recentlyAddedBooks.isLoading,
    RECENTLY_ADDED_SERIES: newSeries.isLoading,
    RECENTLY_UPDATED_SERIES: updatedSeries.isLoading,
    RECENTLY_READ_BOOKS: recentlyReadBooks.isLoading,
  }[section]
  useEffect(() => {
    if (!loading) onReady(section)
  }, [loading, onReady, section])

  switch (section) {
    case 'KEEP_READING':
      return (
        <BookShelf
          title={t('dashboard.keep_reading')}
          books={shelfItems(keepReading.data)}
          loading={keepReading.isLoading}
          context="pages"
          onNearEnd={shelfFetchNext(keepReading)}
        />
      )
    case 'ON_DECK':
      return (
        <BookShelf
          title={t('dashboard.on_deck')}
          books={shelfItems(onDeck.data)}
          loading={onDeck.isLoading}
          context="pages"
          onNearEnd={shelfFetchNext(onDeck)}
        />
      )
    case 'RECENTLY_RELEASED_BOOKS':
      return (
        <BookShelf
          title={t('dashboard.recently_released_books')}
          books={shelfItems(recentlyReleasedBooks.data)}
          loading={recentlyReleasedBooks.isLoading}
          context="releaseDate"
          onNearEnd={shelfFetchNext(recentlyReleasedBooks)}
        />
      )
    case 'RECENTLY_ADDED_BOOKS':
      return (
        <BookShelf
          title={t('dashboard.recently_added_books')}
          books={shelfItems(recentlyAddedBooks.data)}
          loading={recentlyAddedBooks.isLoading}
          context="dateAdded"
          onNearEnd={shelfFetchNext(recentlyAddedBooks)}
        />
      )
    case 'RECENTLY_ADDED_SERIES':
      return (
        <SeriesShelf
          title={t('dashboard.recently_added_series')}
          series={shelfItems(newSeries.data)}
          loading={newSeries.isLoading}
          onNearEnd={shelfFetchNext(newSeries)}
        />
      )
    case 'RECENTLY_UPDATED_SERIES':
      return (
        <SeriesShelf
          title={t('dashboard.recently_updated_series')}
          series={shelfItems(updatedSeries.data)}
          loading={updatedSeries.isLoading}
          onNearEnd={shelfFetchNext(updatedSeries)}
        />
      )
    case 'RECENTLY_READ_BOOKS':
      return (
        <BookShelf
          title={t('dashboard.recently_read_books')}
          books={shelfItems(recentlyReadBooks.data)}
          loading={recentlyReadBooks.isLoading}
          context="readDate"
          onNearEnd={shelfFetchNext(recentlyReadBooks)}
        />
      )
    default:
      return null
  }
}

function DashboardShelves({ config, libraryIds }: { config: RecommendedViewConfig; libraryIds: string[] }) {
  const [settled, setSettled] = useState(() => new Set<RecommendedViewSection>())
  const onReady = useCallback((section: RecommendedViewSection) => {
    setSettled((previous) => (previous.has(section) ? previous : new Set(previous).add(section)))
  }, [])
  const ready = config.sections.every(({ section }) => settled.has(section))

  return (
    <div aria-busy={!ready}>
      {!ready && (
        <div className="grid place-items-center py-20">
          <Spinner className="size-8" />
        </div>
      )}
      <div className={ready ? 'flex flex-col gap-6' : 'hidden'}>
        {config.sections.map(({ section }) => (
          <Section key={section} section={section} libraryIds={libraryIds} onReady={onReady} />
        ))}
      </div>
    </div>
  )
}

export function DashboardView({ libraryId }: DashboardViewProps) {
  const { t } = useTranslation()
  const params = useParams()
  const { data: user } = useMe()
  const libraries = useLibraries()
  const settings = useUserClientSettings()
  const settingsMutations = useUserClientSettingMutations()
  const [dialogOpen, setDialogOpen] = useState(false)

  const routeLibraryId = libraryId ?? params.libraryId
  const currentLibraryId = routeLibraryId === 'all' ? undefined : routeLibraryId
  const { ids: pinnedIds, ready: pinnedReady } = usePinnedLibraryIds()
  const libraryIds = useMemo(() => {
    if (currentLibraryId) return [currentLibraryId]
    return pinnedIds
  }, [currentLibraryId, pinnedIds])

  const settingsKey = `${CLIENT_SETTING.RECOMMENDED}.${currentLibraryId ?? 'all'}`.toLowerCase()
  const config = useMemo<RecommendedViewConfig>(() => {
    const raw = settings.data?.[settingsKey]?.value
    if (!raw) return RECOMMENDED_DEFAULT
    try {
      return JSON.parse(raw) as RecommendedViewConfig
    } catch {
      return RECOMMENDED_DEFAULT
    }
  }, [settings.data, settingsKey])

  const saveConfig = useCallback(
    (next: RecommendedViewConfig) => {
      settingsMutations.update.mutate(
        { [settingsKey]: { value: JSON.stringify(next) } },
        { onSuccess: () => setDialogOpen(false) },
      )
    },
    [settingsKey, settingsMutations.update],
  )

  const resetConfig = useCallback(() => {
    settingsMutations.remove.mutate([settingsKey], { onSuccess: () => setDialogOpen(false) })
  }, [settingsKey, settingsMutations.remove])

  if (libraries.isLoading || settings.isLoading) {
    return (
      <div className="grid place-items-center py-20">
        <Spinner className="size-8" />
      </div>
    )
  }

  if (!libraries.data || libraries.data.length === 0) {
    return (
      <EmptyState
        title={t('dashboard.empty')}
        subtitle={t('dashboard.empty_hint')}
        action={
          user?.roles.includes('ADMIN') ? (
            <Button asChild>
              <RouterLink to="/admin/settings">{t('welcome.add_library')}</RouterLink>
            </Button>
          ) : undefined
        }
      />
    )
  }

  if (!currentLibraryId && pinnedReady && pinnedIds.length === 0) {
    return <Navigate to="/no-pins" replace />
  }

  if (!currentLibraryId && !pinnedReady) {
    return (
      <div className="grid place-items-center py-20">
        <Spinner className="size-8" />
      </div>
    )
  }

  return (
    <div className="flex flex-col gap-6">
      {routeLibraryId && routeLibraryId !== 'all' && <LibraryNav libraryId={routeLibraryId} />}

      {settings.isError && (
        <Alert variant="warning">
          <AlertTriangle />
          <AlertDescription>{t('common.error')}</AlertDescription>
        </Alert>
      )}

      <DashboardShelves
        key={JSON.stringify([libraryIds, config.sections])}
        config={config}
        libraryIds={libraryIds}
      />

      <Button
        size="icon"
        aria-label={t('dialog.edit_recommended.dialog_title')}
        onClick={() => setDialogOpen(true)}
        className="fixed bottom-[max(1.5rem,calc(env(safe-area-inset-bottom)+1rem))] right-4 z-20 size-12 rounded-2xl bg-accent text-accent-foreground shadow-(--komga-elevation-2) hover:bg-primary hover:text-primary-foreground hover:shadow-(--komga-elevation-3) sm:right-6"
      >
        <Pencil className="size-5" />
      </Button>

      <EditRecommendedDialog
        open={dialogOpen}
        config={config}
        busy={settingsMutations.update.isPending || settingsMutations.remove.isPending}
        onClose={() => setDialogOpen(false)}
        onSave={saveConfig}
        onReset={resetConfig}
      />
    </div>
  )
}
