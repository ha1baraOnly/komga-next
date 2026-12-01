import { useEffect, useRef, useState, type MouseEvent, type ReactNode } from 'react'
import {
  Activity,
  BookOpen,
  Bookmark,
  Check,
  ChevronDown,
  Copy,
  FileSearch,
  FileUp,
  History,
  Home,
  ImageOff,
  KeyRound,
  Languages,
  Layers,
  ListPlus,
  LogOut,
  Menu,
  Monitor,
  Moon,
  Plus,
  Search,
  Server,
  Settings,
  Shield,
  ShieldCheck,
  SlidersHorizontal,
  Sun,
  User,
  Users,
  BarChart3,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Link as RouterLink, Outlet, useLocation, useNavigate } from 'react-router'

import { useLogoutMutation, useMe } from '@/api/authHooks'
import { useLibraries } from '@/api/libraryHooks'
import { BrandMark } from '@/components/BrandMark'
import { SearchBox } from '@/components/SearchBox'
import { Avatar, AvatarFallback } from '@/components/ui/avatar'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from '@/components/ui/collapsible'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import { Sheet, SheetContent, SheetTitle } from '@/components/ui/sheet'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'
import { LazyLibraryEditDialog } from '@/features/admin/LazyLibraryEditDialog'
import { LibrariesActionsMenu } from '@/features/libraries/LibrariesActionsMenu'
import { LibraryActionsMenu } from '@/features/libraries/LibraryActionsMenu'
import { ReorderLibraries } from '@/features/libraries/ReorderLibraries'
import { useLibraryPinning } from '@/hooks/useLibraryPinning'
import { useMediaQuery } from '@/lib/useMediaQuery'
import { cn } from '@/lib/utils'
import { useUiStore, type AppLocale, type ThemeMode } from '@/stores/uiStore'

import { useSseInvalidation } from './useSseInvalidation'

const DRAWER_WIDTH = 256
const COLLAPSED_WIDTH = 80
const DRAWER_NAV_ID = 'main-navigation'
const MAIN_CONTENT_ID = 'main-content'

const THEME_MODES: ThemeMode[] = ['system', 'light', 'dark']
const LOCALES: AppLocale[] = ['en', 'zh-Hans']

interface NavItem {
  label: string
  icon: ReactNode
  to: string
  match?: (pathname: string) => boolean
}

function LibraryAvatar({ name, active = false }: { name: string; active?: boolean }) {
  return (
    <span
      aria-hidden
      className={cn(
        'grid size-6 shrink-0 place-items-center rounded-lg text-xs font-bold leading-none transition-colors',
        active ? 'bg-accent text-accent-foreground' : 'bg-popover text-muted-foreground',
      )}
    >
      {(name.trim()[0] ?? '?').toUpperCase()}
    </span>
  )
}

function NavSection({
  sectionKey,
  label,
  rail,
  actions,
  children,
}: {
  sectionKey: string
  label: string
  rail: boolean
  actions?: ReactNode
  children: ReactNode
}) {
  const collapsedSections = useUiStore((state) => state.sidebarSectionsCollapsed)
  const toggleSidebarSection = useUiStore((state) => state.toggleSidebarSection)
  const sectionCollapsed = collapsedSections[sectionKey] ?? false
  const listId = `navigation-${sectionKey}`

  if (rail) {
    return <ul className="mt-2 flex flex-col gap-0.5">{children}</ul>
  }

  return (
    <Collapsible open={!sectionCollapsed} onOpenChange={() => toggleSidebarSection(sectionKey)} className="mt-3">
      <div className="mb-0.5 flex items-center px-3">
        <CollapsibleTrigger asChild>
          <button
            type="button"
            aria-label={label}
            aria-controls={listId}
            className="flex min-h-8 min-w-0 flex-1 cursor-pointer items-center gap-1.5 rounded-full px-2.5 py-1 text-left transition-colors hover:bg-accent/40 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
          >
            <ChevronDown
              className={cn(
                'size-4 shrink-0 text-muted-foreground transition-transform duration-150',
                sectionCollapsed && '-rotate-90',
              )}
            />
            <span className="truncate text-xs font-semibold tracking-wide text-muted-foreground">{label}</span>
          </button>
        </CollapsibleTrigger>
        {actions}
      </div>
      <CollapsibleContent>
        <ul id={listId} className="flex flex-col gap-0.5">
          {children}
        </ul>
      </CollapsibleContent>
    </Collapsible>
  )
}

export function AppShell() {
  const { t } = useTranslation()
  const isDesktop = useMediaQuery('(min-width: 768px)')
  const location = useLocation()
  const { pathname } = location
  const previousPath = useRef(pathname)
  const mainRef = useRef<HTMLElement>(null)
  const scrollPositions = useRef(new Map<string, number>())
  const locationKeyRef = useRef(location.key)
  const navigate = useNavigate()
  const { data: user } = useMe()
  const libraries = useLibraries()
  const logout = useLogoutMutation()
  const collapsed = useUiStore((state) => state.sidebarCollapsed)
  const libraryTabs = useUiStore((state) => state.libraryTabs)
  const themeMode = useUiStore((state) => state.themeMode)
  const locale = useUiStore((state) => state.locale)
  const setThemeMode = useUiStore((state) => state.setThemeMode)
  const setLocale = useUiStore((state) => state.setLocale)
  const toggleSidebar = useUiStore((state) => state.toggleSidebar)
  const [mobileOpen, setMobileOpen] = useState(false)
  const mobileNavigatedRef = useRef(false)
  const [addingLibrary, setAddingLibrary] = useState(false)
  const [reordering, setReordering] = useState(false)
  const [moreExpanded, setMoreExpanded] = useState(false)
  const [accountOpen, setAccountOpen] = useState(false)
  const pinning = useLibraryPinning()

  useSseInvalidation(Boolean(user))

  useEffect(() => {
    locationKeyRef.current = location.key
  }, [location.key])

  useEffect(() => {
    const main = mainRef.current
    if (!main) return
    const onScroll = () => scrollPositions.current.set(locationKeyRef.current, main.scrollTop)
    main.addEventListener('scroll', onScroll, { passive: true })
    return () => main.removeEventListener('scroll', onScroll)
  }, [])

  useEffect(() => {
    if (previousPath.current === pathname) return
    previousPath.current = pathname
    const frame = requestAnimationFrame(() => {
      mainRef.current?.focus()
      mainRef.current?.scrollTo({ top: scrollPositions.current.get(location.key) ?? 0 })
    })
    return () => cancelAnimationFrame(frame)
  }, [pathname, location.key])

  const isAdmin = user?.roles.includes('ADMIN') ?? false
  const width = isDesktop ? (collapsed ? COLLAPSED_WIDTH : DRAWER_WIDTH) : DRAWER_WIDTH
  const rail = collapsed && isDesktop

  useEffect(() => {
    const inLibrary = (libraryId: string) =>
      pathname === `/libraries/${libraryId}` || pathname.startsWith(`/libraries/${libraryId}/`)
    if (pinning.unpinned.some((library) => inLibrary(library.id))) {
      setMoreExpanded(true)
    } else if (pinning.pinned.some((library) => inLibrary(library.id))) {
      setMoreExpanded(false)
    }
  }, [pathname, pinning.pinned, pinning.unpinned])

  const signOut = async () => {
    setAccountOpen(false)
    try {
      await logout.mutateAsync()
    } catch {
      // Logout is best effort: the local session is cleared even if the server call fails.
    }
    navigate('/login', { replace: true })
  }

  const libraryLandingPath = (libraryId: string): string => {
    const remembered = libraryTabs[libraryId]
    if (remembered === 'books') return `/libraries/${libraryId}/books`
    if (remembered === 'recommended' && libraryId !== 'all') return `/libraries/${libraryId}/recommended`
    if (remembered === 'collections') return `/libraries/${libraryId}/collections`
    if (remembered === 'readlists') return `/libraries/${libraryId}/readlists`
    return `/libraries/${libraryId}`
  }

  const closeMobileForLink = (event: MouseEvent<HTMLAnchorElement>, to: string) => {
    if (
      !isDesktop &&
      to !== pathname &&
      event.button === 0 &&
      !event.defaultPrevented &&
      !event.metaKey &&
      !event.ctrlKey &&
      !event.shiftKey &&
      !event.altKey
    ) {
      mobileNavigatedRef.current = true
    }
    setMobileOpen(false)
  }

  const renderItem = (item: NavItem, actions?: (item: NavItem) => ReactNode) => {
    const current = pathname === item.to
    const active = item.match ? item.match(pathname) : current || pathname.startsWith(`${item.to}/`)

    if (rail) {
      return (
        <li key={item.to} className="mb-0.5 flex justify-center">
          <Tooltip>
            <TooltipTrigger asChild>
              <RouterLink
                to={item.to}
                aria-current={current ? 'page' : active ? 'location' : undefined}
                aria-label={item.label}
                onClick={() => setMobileOpen(false)}
                className="group/rail flex min-h-10 items-center justify-center rounded-xl px-1 outline-none focus-visible:ring-2 focus-visible:ring-ring"
              >
                <span
                  className={cn(
                    'grid h-8 w-14 place-items-center rounded-full transition-colors',
                    active
                      ? 'bg-secondary text-secondary-foreground'
                      : 'text-muted-foreground group-hover/rail:bg-accent/50 group-hover/rail:text-foreground',
                  )}
                >
                  {item.icon}
                </span>
              </RouterLink>
            </TooltipTrigger>
            <TooltipContent side="right">{item.label}</TooltipContent>
          </Tooltip>
        </li>
      )
    }

    const trailing = actions ? actions(item) : undefined
    return (
      <li key={item.to} className="relative my-0.5 px-3">
        <RouterLink
          to={item.to}
          aria-current={current ? 'page' : active ? 'location' : undefined}
          onClick={(event) => closeMobileForLink(event, item.to)}
          className={cn(
            'flex min-h-11 items-center gap-3 rounded-full px-3.5 text-sm transition-colors outline-none focus-visible:ring-2 focus-visible:ring-ring',
            trailing && 'pr-11',
            active
              ? 'bg-secondary font-semibold text-secondary-foreground'
              : 'font-medium text-muted-foreground hover:bg-accent/50 hover:text-foreground',
          )}
        >
          <span className="flex size-5 shrink-0 items-center justify-center">{item.icon}</span>
          <span className="truncate">{item.label}</span>
        </RouterLink>
        {trailing && (
          <div className="absolute right-4 top-1/2 flex -translate-y-1/2 items-center">{trailing}</div>
        )}
      </li>
    )
  }

  const primaryItems: NavItem[] = [
    { label: t('navigation.home'), icon: <Home className="size-4" />, to: '/', match: (path) => path === '/' },
    {
      label: t('common.all_libraries'),
      icon: <BookOpen className="size-4" />,
      to: libraryLandingPath('all'),
      match: (path) =>
        (path === '/libraries/all' || path.startsWith('/libraries/all/')) &&
        path !== '/libraries/all/collections' &&
        path !== '/libraries/all/readlists',
    },
    {
      label: t('common.collections'),
      icon: <Layers className="size-4" />,
      to: '/collections',
      match: (path) =>
        path === '/collections' || path.startsWith('/collections/') || path === '/libraries/all/collections',
    },
    {
      label: t('common.readlists'),
      icon: <Bookmark className="size-4" />,
      to: '/readlists',
      match: (path) => path === '/readlists' || path.startsWith('/readlists/') || path === '/libraries/all/readlists',
    },
  ]

  const accountItems: NavItem[] = [
    { label: t('account_settings.my_account'), icon: <User className="size-4" />, to: '/account/profile' },
    { label: t('common.ui'), icon: <SlidersHorizontal className="size-4" />, to: '/account/preferences' },
    { label: t('users.api_keys'), icon: <KeyRound className="size-4" />, to: '/account/api-keys' },
    { label: t('users.authentication_activity'), icon: <Shield className="size-4" />, to: '/account/activity' },
  ]

  const adminItems: NavItem[] = [
    { label: t('common.settings'), icon: <Settings className="size-4" />, to: '/admin/settings' },
    { label: t('server.tab_title'), icon: <Server className="size-4" />, to: '/admin/server' },
    { label: t('common.ui'), icon: <SlidersHorizontal className="size-4" />, to: '/admin/ui' },
    { label: t('users.users'), icon: <Users className="size-4" />, to: '/admin/users' },
    { label: t('admin.library_management'), icon: <ShieldCheck className="size-4" />, to: '/admin/management' },
    { label: t('history.title'), icon: <History className="size-4" />, to: '/admin/history' },
    { label: t('metrics.title'), icon: <BarChart3 className="size-4" />, to: '/admin/metrics' },
    { label: t('media_analysis.media_analysis'), icon: <Activity className="size-4" />, to: '/admin/media-analysis' },
    { label: t('duplicates.title'), icon: <Copy className="size-4" />, to: '/admin/duplicate-files' },
    { label: t('duplicate_pages.title'), icon: <FileSearch className="size-4" />, to: '/admin/duplicate-pages' },
    { label: t('missing_posters.title'), icon: <ImageOff className="size-4" />, to: '/admin/missing-posters' },
    { label: t('book_import.title'), icon: <FileUp className="size-4" />, to: '/import/books' },
    { label: t('data_import.tab_title'), icon: <ListPlus className="size-4" />, to: '/import/readlist' },
  ]

  const libraryMatch = (libraryId: string) => (path: string) =>
    path === `/libraries/${libraryId}` || path.startsWith(`/libraries/${libraryId}/`)

  const themeIcon =
    themeMode === 'dark' ? (
      <Moon className="size-4" />
    ) : themeMode === 'light' ? (
      <Sun className="size-4" />
    ) : (
      <Monitor className="size-4" />
    )

  const userInitial = (user?.email?.trim()[0] ?? 'K').toUpperCase()

  const drawerContent = (
    <nav id={DRAWER_NAV_ID} aria-label={t('a11y.main_navigation')} className="flex h-full flex-col">
      <RouterLink
        to="/"
        aria-label={t('a11y.home_link')}
        aria-current={pathname === '/' ? 'page' : undefined}
        onClick={(event) => closeMobileForLink(event, '/')}
        className={cn(
          'flex h-[60px] shrink-0 items-center gap-3 outline-none focus-visible:ring-2 focus-visible:ring-ring md:h-[68px]',
          rail ? 'justify-center px-0' : 'justify-start px-6',
        )}
      >
        <BrandMark height={28} />
        {!rail && <span className="text-[1.15rem] font-semibold tracking-tight text-foreground">Komga</span>}
      </RouterLink>

      <div className="flex-1 overflow-y-auto py-1">
        {reordering ? (
          <ReorderLibraries onDismiss={() => setReordering(false)} />
        ) : (
          <>
            <ul className="flex flex-col gap-0.5">{primaryItems.map((item) => renderItem(item))}</ul>

            <NavSection
              sectionKey="libraries"
              label={t('navigation.libraries')}
              rail={rail}
              actions={
                <div className="flex items-center">
                  {isAdmin && (
                    <Button
                      variant="ghost"
                      size="icon-xs"
                      aria-label={t('welcome.add_library')}
                      onClick={(event) => {
                        event.stopPropagation()
                        setAddingLibrary(true)
                      }}
                    >
                      <Plus className="size-4" />
                    </Button>
                  )}
                  <LibrariesActionsMenu
                    libraries={libraries.data ?? []}
                    onReorder={pinning.ready ? () => setReordering(true) : undefined}
                  />
                </div>
              }
            >
              {rail
                ? pinning.ordered.map((entry) => {
                    const active = libraryMatch(entry.library.id)(pathname)
                    return renderItem(
                      {
                        label: entry.library.name,
                        icon: <LibraryAvatar name={entry.library.name} active={active} />,
                        to: libraryLandingPath(entry.library.id),
                        match: libraryMatch(entry.library.id),
                      },
                      () => <LibraryActionsMenu library={entry.library} />,
                    )
                  })
                : pinning.pinned.map((library) => {
                    const active = libraryMatch(library.id)(pathname)
                    return renderItem(
                      {
                        label: library.name,
                        icon: <LibraryAvatar name={library.name} active={active} />,
                        to: libraryLandingPath(library.id),
                        match: libraryMatch(library.id),
                      },
                      () => <LibraryActionsMenu library={library} />,
                    )
                  })}
              {!rail && pinning.unpinned.length > 0 && (
                <li>
                  <Collapsible open={moreExpanded} onOpenChange={setMoreExpanded}>
                    <div className="my-0.5 px-3">
                      <CollapsibleTrigger asChild>
                        <button
                          type="button"
                          className="flex min-h-[38px] w-full cursor-pointer items-center gap-2 rounded-full px-3.5 text-sm font-medium text-muted-foreground transition-colors hover:bg-accent/50 hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                        >
                          <ChevronDown
                            className={cn(
                              'size-4 transition-transform duration-150',
                              !moreExpanded && '-rotate-90',
                            )}
                          />
                          <span>{t('common.more')}</span>
                        </button>
                      </CollapsibleTrigger>
                    </div>
                    <CollapsibleContent>
                      <ul className="flex flex-col gap-0.5">
                        {pinning.unpinned.map((library) => {
                          const active = libraryMatch(library.id)(pathname)
                          return renderItem(
                            {
                              label: library.name,
                              icon: <LibraryAvatar name={library.name} active={active} />,
                              to: libraryLandingPath(library.id),
                              match: libraryMatch(library.id),
                            },
                            () => <LibraryActionsMenu library={library} />,
                          )
                        })}
                      </ul>
                    </CollapsibleContent>
                  </Collapsible>
                </li>
              )}
            </NavSection>

            {isAdmin && (
              <NavSection sectionKey="admin" label={t('user_roles.ADMIN')} rail={rail}>
                {adminItems.map((item) => renderItem(item))}
              </NavSection>
            )}
          </>
        )}
      </div>
    </nav>
  )

  return (
    <div className="flex h-dvh overflow-hidden bg-sidebar text-sidebar-foreground">
      <a
        href={`#${MAIN_CONTENT_ID}`}
        className="sr-only fixed left-2 top-2 z-50 rounded-full bg-accent px-4 py-2 text-sm font-semibold text-accent-foreground focus:not-sr-only focus:outline-none focus:ring-2 focus:ring-ring"
      >
        {t('a11y.skip_to_main')}
      </a>

      {isDesktop ? (
        <aside
          style={{ width }}
          className="shrink-0 overflow-x-hidden bg-transparent transition-[width] duration-200 ease-out"
        >
          {drawerContent}
        </aside>
      ) : (
        <Sheet open={mobileOpen} onOpenChange={setMobileOpen}>
          <SheetContent
            side="left"
            showCloseButton={false}
            onCloseAutoFocus={(event) => {
              if (mobileNavigatedRef.current) {
                mobileNavigatedRef.current = false
                event.preventDefault()
                mainRef.current?.focus()
              }
            }}
            className="w-[256px] max-w-[85vw] rounded-r-3xl border-none bg-sidebar p-0 pt-[env(safe-area-inset-top)] pb-[env(safe-area-inset-bottom)] pl-[env(safe-area-inset-left)]"
          >
            <SheetTitle className="sr-only">{t('common.navigation_menu')}</SheetTitle>
            {drawerContent}
          </SheetContent>
        </Sheet>
      )}

      <div className="flex min-w-0 flex-1 flex-col">
        <header className="flex min-h-[60px] items-center gap-2 px-3 pt-[env(safe-area-inset-top)] md:min-h-[68px] md:gap-4 md:px-5">
          <Button
            variant="ghost"
            size="icon"
            aria-label={t('common.navigation_menu')}
            aria-expanded={isDesktop ? !rail : mobileOpen}
            aria-controls={isDesktop || mobileOpen ? DRAWER_NAV_ID : undefined}
            onClick={() => (isDesktop ? toggleSidebar() : setMobileOpen((open) => !open))}
            className="text-foreground"
          >
            <Menu className="size-5" />
          </Button>

          <div className="hidden min-w-0 flex-1 items-center sm:flex">
            <SearchBox />
          </div>

          <div className="flex flex-1 items-center gap-2 sm:hidden">
            <BrandMark height={24} />
            <span className="text-[1.05rem] font-semibold text-foreground">Komga</span>
          </div>

          <div className="flex shrink-0 items-center gap-1">
            <Tooltip>
              <TooltipTrigger asChild>
                <Button
                  variant="ghost"
                  size="icon"
                  asChild
                  className="text-muted-foreground sm:hidden"
                >
                  <RouterLink to="/search" aria-label={t('search.search')}>
                    <Search className="size-4" />
                  </RouterLink>
                </Button>
              </TooltipTrigger>
              <TooltipContent>{t('search.search')}</TooltipContent>
            </Tooltip>

            <DropdownMenu>
              <Tooltip>
                <TooltipTrigger asChild>
                  <DropdownMenuTrigger asChild>
                    <Button variant="ghost" size="icon" aria-label={t('common.theme')} className="text-muted-foreground">
                      {themeIcon}
                    </Button>
                  </DropdownMenuTrigger>
                </TooltipTrigger>
                <TooltipContent>{t('common.theme')}</TooltipContent>
              </Tooltip>
              <DropdownMenuContent align="end">
                {THEME_MODES.map((mode) => (
                  <DropdownMenuItem
                    key={mode}
                    onSelect={() => setThemeMode(mode)}
                    className={cn(themeMode === mode && 'bg-secondary font-semibold text-secondary-foreground')}
                  >
                    {mode === 'dark' ? (
                      <Moon className="size-4" />
                    ) : mode === 'light' ? (
                      <Sun className="size-4" />
                    ) : (
                      <Monitor className="size-4" />
                    )}
                    <span className="flex-1">{t(`theme.${mode}`)}</span>
                    {themeMode === mode && <Check className="size-4" />}
                  </DropdownMenuItem>
                ))}
              </DropdownMenuContent>
            </DropdownMenu>

            <DropdownMenu>
              <Tooltip>
                <TooltipTrigger asChild>
                  <DropdownMenuTrigger asChild>
                    <Button
                      variant="ghost"
                      size="icon"
                      aria-label={t('common.language')}
                      className="text-muted-foreground"
                    >
                      <Languages className="size-4" />
                    </Button>
                  </DropdownMenuTrigger>
                </TooltipTrigger>
                <TooltipContent>{t('common.language')}</TooltipContent>
              </Tooltip>
              <DropdownMenuContent align="end">
                {LOCALES.map((item) => (
                  <DropdownMenuItem
                    key={item}
                    onSelect={() => setLocale(item)}
                    className={cn(locale === item && 'bg-secondary font-semibold text-secondary-foreground')}
                  >
                    <span className="flex-1">{t(`language.${item}`)}</span>
                    {locale === item && <Check className="size-4" />}
                  </DropdownMenuItem>
                ))}
              </DropdownMenuContent>
            </DropdownMenu>

            <Popover open={accountOpen} onOpenChange={setAccountOpen}>
              <Tooltip>
                <TooltipTrigger asChild>
                  <PopoverTrigger asChild>
                    <button
                      type="button"
                      aria-label={t('account_settings.my_account')}
                      className="ml-0.5 inline-flex cursor-pointer rounded-full p-0.5 outline-none focus-visible:ring-2 focus-visible:ring-ring"
                    >
                      <Avatar className="size-[34px]">
                        <AvatarFallback className="text-sm font-bold">{userInitial}</AvatarFallback>
                      </Avatar>
                    </button>
                  </PopoverTrigger>
                </TooltipTrigger>
                <TooltipContent>{user?.email ?? t('account_settings.my_account')}</TooltipContent>
              </Tooltip>
              <PopoverContent
                align="end"
                className="w-[304px] max-w-[calc(100vw-1rem)] rounded-[28px] p-4 shadow-(--komga-elevation-3)"
              >
                <div className="flex flex-col gap-3">
                  <div className="flex items-center gap-3 px-1">
                    <Avatar className="size-12">
                      <AvatarFallback className="text-lg font-bold">{userInitial}</AvatarFallback>
                    </Avatar>
                    <div className="min-w-0 flex-1">
                      <div className="truncate text-sm font-semibold text-foreground">{user?.email ?? ''}</div>
                      {user && user.roles.length > 0 && (
                        <div className="mt-1 flex flex-wrap gap-1">
                          {user.roles.slice(0, 3).map((role) => (
                            <Badge key={role} variant="muted" className="h-5 px-1.5 text-[11px]">
                              {t(`user_roles.${role}`, role)}
                            </Badge>
                          ))}
                        </div>
                      )}
                    </div>
                  </div>

                  <div className="rounded-[18px] bg-muted p-1">
                    <ul className="flex flex-col gap-0.5">
                      {accountItems.map((item) => {
                        const active = pathname === item.to || pathname.startsWith(`${item.to}/`)
                        return (
                          <li key={item.to}>
                            <RouterLink
                              to={item.to}
                              onClick={() => setAccountOpen(false)}
                              className={cn(
                                'flex min-h-10 items-center gap-2.5 rounded-[14px] px-3 text-sm transition-colors',
                                active
                                  ? 'bg-secondary font-semibold text-secondary-foreground'
                                  : 'font-medium text-foreground hover:bg-accent/50',
                              )}
                            >
                              {item.icon}
                              <span>{item.label}</span>
                            </RouterLink>
                          </li>
                        )
                      })}
                    </ul>
                  </div>

                  <Button variant="outline" className="w-full" onClick={() => void signOut()}>
                    <LogOut className="size-4" />
                    {t('common.sign_out')}
                  </Button>
                </div>
              </PopoverContent>
            </Popover>
          </div>
        </header>

        <main
          id={MAIN_CONTENT_ID}
          ref={mainRef}
          tabIndex={-1}
          className="flex min-h-0 flex-1 flex-col overflow-y-auto bg-background outline-none md:rounded-tl-3xl md:[scrollbar-gutter:stable]"
        >
          <div className="flex grow flex-col p-4 pb-[max(1rem,env(safe-area-inset-bottom))] md:p-6 [&>*]:grow [&:has(.komga-library-nav)]:pt-0 [&:has(.komga-pagination-bar)]:pb-0">
            <Outlet />
          </div>
        </main>
      </div>

      {addingLibrary && <LazyLibraryEditDialog open onClose={() => setAddingLibrary(false)} />}
    </div>
  )
}
