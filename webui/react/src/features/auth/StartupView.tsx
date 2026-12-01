import { useEffect, useRef } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { useNavigate, useSearchParams } from 'react-router'

import { exchangeXAuthToken } from '@/api/auth'
import { meQueryOptions } from '@/api/sessionQueries'
import { BrandMark } from '@/components/BrandMark'
import { Spinner } from '@/components/ui/spinner'

export function StartupView() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const [params] = useSearchParams()
  const started = useRef(false)

  useEffect(() => {
    if (started.current) return
    started.current = true

    const redirectParam = params.get('redirect')
    const redirect =
      redirectParam && redirectParam.startsWith('/') && !redirectParam.startsWith('//') ? redirectParam : '/'

    void (async () => {
      try {
        const token = params.get('xAuthToken')
        if (token) await exchangeXAuthToken(token)
        await queryClient.fetchQuery({ ...meQueryOptions, staleTime: 0 })
        navigate(redirect, { replace: true })
      } catch {
        navigate(`/login?redirect=${encodeURIComponent(redirect)}`, { replace: true })
      }
    })()
  }, [navigate, params, queryClient])

  return (
    <main className="grid min-h-dvh place-items-center bg-background">
      <div className="flex flex-col items-center gap-5">
        <BrandMark height={56} />
        <Spinner className="size-8" />
        <p className="text-sm text-muted-foreground">{t('startup.title')}</p>
      </div>
    </main>
  )
}
