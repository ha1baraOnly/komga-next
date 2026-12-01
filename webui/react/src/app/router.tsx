import { createBrowserRouter, matchRoutes, Navigate, type RouteObject } from 'react-router'

import { queryClient } from '@/api/queryClient'
import { meQueryOptions } from '@/api/sessionQueries'

import { FullPageLoader } from '@/components/FullPageLoader'
import { PageNotFound } from '@/features/auth/PageNotFound'
import { RequireAdmin } from '@/features/auth/RequireAdmin'
import { RequireAuth } from '@/features/auth/RequireAuth'
import { StartupView } from '@/features/auth/StartupView'
import { WelcomeView } from '@/features/auth/WelcomeView'
import { urls } from '@/lib/urls'

import { AppShell } from './AppShell'
import { RootLayout } from './RootLayout'
import { prepareSession } from './prepareSession'
import { RouteErrorBoundary } from './RouteErrorBoundary'

const routes: RouteObject[] = [
    {
      element: <RootLayout />,
      errorElement: <RouteErrorBoundary />,
      HydrateFallback: FullPageLoader,
      children: [
        { path: '/startup', handle: { titleKey: 'startup.title' }, element: <StartupView /> },
        {
          path: '/login',
          handle: { titleKey: 'login.login' },
          lazy: async () => ({ Component: (await import('@/features/auth/LoginView')).LoginView }),
        },
        {
          path: '/claim',
          handle: { titleKey: 'claim.title' },
          lazy: async () => ({ Component: (await import('@/features/auth/ClaimView')).ClaimView }),
        },
        {
          id: 'authenticated',
          element: <RequireAuth />,
          loader: prepareSession,
          children: [
            {
              element: <AppShell />,
              children: [
                {
                  index: true,
                  handle: { titleKey: 'navigation.home' },
                  lazy: async () => ({ Component: (await import('@/features/dashboard/DashboardView')).DashboardView }),
                },
                { path: 'welcome', handle: { titleKey: 'welcome.welcome_message' }, element: <WelcomeView /> },
                {
                  path: 'no-pins',
                  handle: { titleKey: 'no_libraries_pinned.title' },
                  lazy: async () => ({
                    Component: (await import('@/features/dashboard/NoPinnedLibraries')).NoPinnedLibraries,
                  }),
                },
                {
                  path: 'libraries/:libraryId',
                  handle: { titleKey: 'library_navigation.browse_series' },
                  lazy: async () => ({
                    Component: (await import('@/features/libraries/BrowseLibraries')).BrowseLibraries,
                  }),
                },
                {
                  path: 'libraries/:libraryId/books',
                  handle: { titleKey: 'library_navigation.browse_books' },
                  lazy: async () => ({ Component: (await import('@/features/libraries/BrowseBooks')).BrowseBooks }),
                },
                {
                  path: 'libraries/:libraryId/recommended',
                  handle: { titleKey: 'library_navigation.recommended' },
                  lazy: async () => ({ Component: (await import('@/features/dashboard/DashboardView')).DashboardView }),
                },
                {
                  path: 'libraries/:libraryId/collections',
                  handle: { titleKey: 'common.collections' },
                  lazy: async () => ({
                    Component: (await import('@/features/collections/BrowseCollections')).BrowseCollections,
                  }),
                },
                {
                  path: 'libraries/:libraryId/readlists',
                  handle: { titleKey: 'common.readlists' },
                  lazy: async () => ({ Component: (await import('@/features/readlists/BrowseReadLists')).BrowseReadLists }),
                },
                {
                  path: 'series/:seriesId',
                  handle: { titleKey: 'page_title.series_details' },
                  lazy: async () => ({ Component: (await import('@/features/series/BrowseSeries')).BrowseSeries }),
                },
                {
                  path: 'books/:bookId',
                  handle: { titleKey: 'page_title.book_details' },
                  lazy: async () => ({ Component: (await import('@/features/books/BrowseBook')).BrowseBook }),
                },
                {
                  path: 'oneshots/:seriesId',
                  handle: { titleKey: 'common.oneshot' },
                  lazy: async () => ({ Component: (await import('@/features/series/BrowseOneshot')).BrowseOneshot }),
                },
                {
                  // Canonical implementation lives at the scoped route; the global URL
                  // stays as a redirect so existing bookmarks and sidebar links keep working.
                  path: 'collections',
                  element: <Navigate to="/libraries/all/collections" replace />,
                },
                {
                  path: 'collections/:collectionId',
                  handle: { titleKey: 'page_title.collection_details' },
                  lazy: async () => ({
                    Component: (await import('@/features/collections/BrowseCollection')).BrowseCollection,
                  }),
                },
                {
                  path: 'readlists',
                  element: <Navigate to="/libraries/all/readlists" replace />,
                },
                {
                  path: 'readlists/:readListId',
                  handle: { titleKey: 'common.readlist' },
                  lazy: async () => ({ Component: (await import('@/features/readlists/BrowseReadList')).BrowseReadList }),
                },
                {
                  path: 'import/books',
                  handle: { titleKey: 'book_import.title' },
                  lazy: async () => ({ Component: (await import('@/features/import/ImportBooks')).ImportBooks }),
                },
                {
                  path: 'import/readlist',
                  handle: { titleKey: 'data_import.tab_title' },
                  lazy: async () => ({ Component: (await import('@/features/import/ImportReadList')).ImportReadList }),
                },
                {
                  path: 'search',
                  handle: { titleKey: 'search.search' },
                  lazy: async () => ({ Component: (await import('@/features/search/SearchView')).SearchView }),
                },
                {
                  path: 'account/profile',
                  handle: { titleKey: 'account_settings.my_account' },
                  lazy: async () => ({ Component: (await import('@/features/account/AccountView')).AccountView }),
                },
                {
                  path: 'account/preferences',
                  handle: { titleKey: 'page_title.account_preferences' },
                  lazy: async () => ({
                    Component: (await import('@/features/account/UIPreferencesView')).UIPreferencesView,
                  }),
                },
                {
                  path: 'account/api-keys',
                  handle: { titleKey: 'users.api_keys' },
                  lazy: async () => ({ Component: (await import('@/features/account/ApiKeysView')).ApiKeysView }),
                },
                {
                  path: 'account/activity',
                  handle: { titleKey: 'users.authentication_activity' },
                  lazy: async () => ({ Component: (await import('@/features/account/ActivityView')).ActivityView }),
                },
                {
                  element: <RequireAdmin />,
                  children: [
                    { path: 'admin', element: <Navigate to="/admin/settings" replace /> },
                    {
                      path: 'admin/settings',
                      handle: { titleKey: 'server_settings.server_settings' },
                      lazy: async () => ({ Component: (await import('@/features/admin/ServerSettings')).ServerSettings }),
                    },
                    {
                      path: 'admin/server',
                      handle: { titleKey: 'server.tab_title' },
                      lazy: async () => ({ Component: (await import('@/features/admin/SettingsServer')).SettingsServer }),
                    },
                    {
                      path: 'admin/ui',
                      handle: { titleKey: 'page_title.admin_ui' },
                      lazy: async () => ({ Component: (await import('@/features/admin/UISettings')).UISettings }),
                    },
                    {
                      path: 'admin/users',
                      handle: { titleKey: 'users.users' },
                      lazy: async () => ({ Component: (await import('@/features/admin/SettingsUsers')).SettingsUsers }),
                    },
                    {
                      path: 'admin/management',
                      handle: { titleKey: 'server.server_management.section_title' },
                      lazy: async () => ({ Component: (await import('@/features/admin/ServerManagement')).ServerManagement }),
                    },
                    {
                      path: 'admin/history',
                      handle: { titleKey: 'history.title' },
                      lazy: async () => ({ Component: (await import('@/features/admin/HistoryView')).HistoryView }),
                    },
                    {
                      path: 'admin/metrics',
                      handle: { titleKey: 'metrics.title' },
                      lazy: async () => ({ Component: (await import('@/features/admin/MetricsView')).MetricsView }),
                    },
                    {
                      path: 'admin/media-analysis',
                      handle: { titleKey: 'media_analysis.media_analysis' },
                      lazy: async () => ({ Component: (await import('@/features/admin/MediaAnalysis')).MediaAnalysis }),
                    },
                    {
                      path: 'admin/duplicate-files',
                      handle: { titleKey: 'duplicates.title' },
                      lazy: async () => ({ Component: (await import('@/features/admin/DuplicateFiles')).DuplicateFiles }),
                    },
                    {
                      path: 'admin/duplicate-pages',
                      lazy: async () => ({ Component: (await import('@/features/admin/DuplicatePagesRedirect')).DuplicatePagesRedirect }),
                    },
                    {
                      path: 'admin/duplicate-pages/:tab',
                      lazy: async () => ({ Component: (await import('@/features/admin/DuplicatePages')).DuplicatePages }),
                    },
                    {
                      path: 'admin/missing-posters',
                      handle: { titleKey: 'missing_posters.title' },
                      lazy: async () => ({ Component: (await import('@/features/admin/MissingPosters')).MissingPosters }),
                    },
                  ],
                },
              ],
            },
            {
              path: 'read/:bookId',
              // DivinaReader sets a title from the loaded book.
              lazy: async () => ({ Component: (await import('@/features/reader/DivinaReader')).DivinaReader }),
            },
            {
              path: 'read-epub/:bookId',
              handle: { titleKey: 'page_title.epub_reader' },
              lazy: async () => ({ Component: (await import('@/features/reader/EpubReader')).EpubReader }),
            },
          ],
        },
        { path: '*', handle: { titleKey: 'notfound.title' }, element: <PageNotFound /> },
      ],
    },
]

// Use the same route map to start identity before the matched lazy module's
// preload burst. Public/token-exchange pages must not run this preparation.
if (matchRoutes(routes, window.location, urls.baseNoSlash)?.some((match) => match.route.id === 'authenticated')) {
  void queryClient.prefetchQuery(meQueryOptions)
}

export const router = createBrowserRouter(routes, { basename: urls.baseNoSlash })
