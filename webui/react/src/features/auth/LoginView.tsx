import { useMemo, useState } from 'react'
import { zodResolver } from '@hookform/resolvers/zod'
import { AlertCircle, Info } from 'lucide-react'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { Link as RouterLink, useNavigate, useSearchParams } from 'react-router'
import { z } from 'zod'

import { oauth2AuthorizationUrl } from '@/api/auth'
import { useClaimStatus, useLoginMutation, useOAuth2Providers } from '@/api/authHooks'
import { BrandMark } from '@/components/BrandMark'
import { PrefControls } from '@/components/PrefControls'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Separator } from '@/components/ui/separator'
import { errorMessage, isUnauthorized } from '@/lib/errors'

interface LoginForm {
  email: string
  password: string
}

function safeRedirect(value: string | null): string {
  if (!value || !value.startsWith('/') || value.startsWith('//')) return '/'
  return value
}

export function LoginView() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const [params] = useSearchParams()
  const [rememberMe, setRememberMe] = useState(false)
  const [loginError, setLoginError] = useState<string | null>(null)
  const login = useLoginMutation()
  const claim = useClaimStatus()
  const providers = useOAuth2Providers()

  const schema = useMemo(
    () =>
      z.object({
        email: z
          .string()
          .min(1, t('validation.email_required'))
          .refine((value) => /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(value), t('validation.email_invalid')),
        password: z.string().min(1, t('validation.password_required')),
      }),
    [t],
  )

  const {
    register,
    handleSubmit,
    formState: { errors },
  } = useForm<LoginForm>({ resolver: zodResolver(schema), defaultValues: { email: '', password: '' } })

  const unclaimed = claim.data?.isClaimed === false
  const redirect = safeRedirect(params.get('redirect'))
  const oidcError = params.get('error')
  const oauth2Providers = providers.data ?? []

  const submit = handleSubmit(async (values) => {
    setLoginError(null)
    try {
      await login.mutateAsync({ email: values.email, password: values.password, rememberMe })
      navigate(redirect, { replace: true })
    } catch (error) {
      setLoginError(isUnauthorized(error) ? t('auth.invalid_credentials') : errorMessage(error, t('auth.failed')))
    }
  })

  const openOAuth2 = (registrationId: string) => {
    const width = 600
    const height = 600
    const y = window.top!.outerHeight / 2 + window.top!.screenY - height / 2
    const x = window.top!.outerWidth / 2 + window.top!.screenX - width / 2
    window.open(
      oauth2AuthorizationUrl(registrationId),
      'oauth2Login',
      `toolbar=no,location=no,status=no,menubar=no,scrollbars=yes,resizable=yes,top=${y},left=${x},width=${width},height=${height}`,
    )
  }

  return (
    <main
      aria-label={t('login.login')}
      className="grid min-h-dvh place-items-center bg-sidebar px-4 py-10"
      style={{
        backgroundImage:
          'radial-gradient(circle at 18% 12%, color-mix(in srgb, var(--primary) 14%, transparent) 0, transparent 48%), radial-gradient(circle at 82% 88%, color-mix(in srgb, var(--secondary) 16%, transparent) 0, transparent 44%)',
      }}
    >
      <div className="flex w-full max-w-[440px] flex-col gap-5">
        <div className="flex flex-col items-center gap-2">
          <BrandMark height={56} />
          <p className="text-sm text-muted-foreground">{t('app.tagline')}</p>
        </div>

        <Card className="rounded-[28px] bg-background shadow-(--komga-elevation-2)">
          <CardContent className="p-6 sm:p-8">
            <div className="flex flex-col gap-5">
              {unclaimed && (
                <Alert variant="info" className="items-center">
                  <Info />
                  <AlertDescription className="flex flex-1 flex-wrap items-center justify-between gap-2">
                    <span>{t('claim.description')}</span>
                    <Button variant="ghost" size="sm" asChild>
                      <RouterLink to="/claim">{t('login.create_user_account')}</RouterLink>
                    </Button>
                  </AlertDescription>
                </Alert>
              )}

              {oidcError && (
                <Alert variant="destructive">
                  <AlertCircle />
                  <AlertDescription>
                    {t('auth.failed')}: {oidcError}
                  </AlertDescription>
                </Alert>
              )}
              {loginError && (
                <Alert variant="destructive">
                  <AlertCircle />
                  <AlertDescription>{loginError}</AlertDescription>
                </Alert>
              )}

              <form onSubmit={submit} noValidate className="flex flex-col gap-4">
                <div className="flex flex-col gap-1.5">
                  <Label htmlFor="login-email">{t('common.email')}</Label>
                  <Input
                    id="login-email"
                    {...register('email')}
                    type="email"
                    autoComplete="username"
                    aria-invalid={Boolean(errors.email)}
                  />
                  {errors.email?.message && <p className="text-xs text-destructive">{errors.email.message}</p>}
                </div>

                <div className="flex flex-col gap-1.5">
                  <Label htmlFor="login-password">{t('common.password')}</Label>
                  <Input
                    id="login-password"
                    {...register('password')}
                    type="password"
                    autoComplete="current-password"
                    aria-invalid={Boolean(errors.password)}
                  />
                  {errors.password?.message && <p className="text-xs text-destructive">{errors.password.message}</p>}
                </div>

                <Label htmlFor="login-remember" className="cursor-pointer font-normal">
                  <Checkbox
                    id="login-remember"
                    checked={rememberMe}
                    onCheckedChange={(checked) => setRememberMe(checked === true)}
                  />
                  <span>{t('common.remember-me')}</span>
                </Label>

                <Button type="submit" size="lg" disabled={login.isPending || unclaimed}>
                  {login.isPending ? t('common.signing_in') : t('login.login')}
                </Button>
              </form>

              {oauth2Providers.length > 0 && (
                <>
                  <Separator />
                  <div className="flex flex-col gap-2">
                    {oauth2Providers.map((provider) => (
                      <Button
                        key={provider.registrationId}
                        variant="outline"
                        onClick={() => openOAuth2(provider.registrationId)}
                      >
                        {t('auth.oidc_sign_in', { provider: provider.name })}
                      </Button>
                    ))}
                  </div>
                </>
              )}

              <Separator />
              <PrefControls />
            </div>
          </CardContent>
        </Card>
      </div>
    </main>
  )
}
