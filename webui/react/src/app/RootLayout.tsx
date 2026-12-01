import { useEffect } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { Outlet, useMatches, useNavigate } from 'react-router'

import { setUnauthorizedHandler } from '@/api/client'
import { urls } from '@/lib/urls'

import { useLocaleSync, useThemeModeSync } from './systemSync'
import { useReaderProgressAuth } from './useReaderProgressAuth'

function useDocumentTitle(): void {
  const { t } = useTranslation()
  const handle = useMatches().at(-1)?.handle as { titleKey?: string } | undefined
  const titleKey = handle?.titleKey

  useEffect(() => {
    if (titleKey) document.title = t('page_title.format', { page: t(titleKey) })
  }, [t, titleKey])
}

function useUnauthorizedRedirect(): void {
  const navigate = useNavigate()
  const queryClient = useQueryClient()

  useEffect(() => {
    setUnauthorizedHandler(() => {
      const path = window.location.pathname
      if (path.startsWith('/login') || path.startsWith('/claim') || path.startsWith('/startup')) return
      queryClient.clear()
      navigate('/login', { replace: true })
    })
    return () => setUnauthorizedHandler(undefined)
  }, [navigate, queryClient])
}

function useOAuth2PopupBridge(): void {
  useEffect(() => {
    if (window.name !== 'oauth2Login' || !window.opener) return
    const params = new URLSearchParams(window.location.search)
    if (params.get('server_redirect') !== 'Y') return

    const opener = window.opener as Window
    if (params.get('error')) opener.location.href = window.location.href
    else opener.location.href = `${urls.pageOrigin}${urls.base}`
    window.close()
  }, [])
}

export function RootLayout() {
  useThemeModeSync()
  useLocaleSync()
  useDocumentTitle()
  useUnauthorizedRedirect()
  useOAuth2PopupBridge()
  useReaderProgressAuth()
  return <Outlet />
}
