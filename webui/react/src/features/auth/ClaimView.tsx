import { useMemo, useState } from 'react'
import { zodResolver } from '@hookform/resolvers/zod'
import { useQueryClient } from '@tanstack/react-query'
import { AlertCircle } from 'lucide-react'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { Link as RouterLink, Navigate, useNavigate } from 'react-router'
import { z } from 'zod'

import { claimServer } from '@/api/auth'
import { useClaimStatus } from '@/api/authHooks'
import { queryKeys } from '@/api/queryKeys'
import { BrandMark } from '@/components/BrandMark'
import { FullPageLoader } from '@/components/FullPageLoader'
import { PrefControls } from '@/components/PrefControls'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { errorMessage } from '@/lib/errors'

interface ClaimForm {
  email: string
  password: string
  confirmPassword: string
}

export function ClaimView() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const claim = useClaimStatus()
  const [claimError, setClaimError] = useState<string | null>(null)
  const [submitting, setSubmitting] = useState(false)

  const schema = useMemo(
    () =>
      z
        .object({
          email: z
            .string()
            .min(1, t('validation.email_required'))
            .refine((value) => /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(value), t('validation.email_invalid')),
          password: z.string().min(6, t('claim.password_too_short')),
          confirmPassword: z.string().min(1, t('validation.password_required')),
        })
        .refine((values) => values.password === values.confirmPassword, {
          path: ['confirmPassword'],
          message: t('claim.password_mismatch'),
        }),
    [t],
  )

  const {
    register,
    handleSubmit,
    formState: { errors },
  } = useForm<ClaimForm>({
    resolver: zodResolver(schema),
    defaultValues: { email: '', password: '', confirmPassword: '' },
  })

  if (claim.isLoading) return <FullPageLoader />
  if (claim.data?.isClaimed) return <Navigate to="/login" replace />

  const submit = handleSubmit(async (values) => {
    setClaimError(null)
    setSubmitting(true)
    try {
      const user = await claimServer(values.email, values.password)
      queryClient.setQueryData(queryKeys.users.me, user)
      navigate('/', { replace: true })
    } catch (error) {
      setClaimError(errorMessage(error, t('claim.failed')))
    } finally {
      setSubmitting(false)
    }
  })

  return (
    <main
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
              <div>
                <h1 className="text-2xl font-semibold tracking-tight text-foreground">{t('claim.title')}</h1>
                <p className="mt-2 text-sm text-muted-foreground">{t('claim.description')}</p>
              </div>

              {claimError && (
                <Alert variant="destructive">
                  <AlertCircle />
                  <AlertDescription>{claimError}</AlertDescription>
                </Alert>
              )}

              <form onSubmit={submit} noValidate className="flex flex-col gap-4">
                <div className="flex flex-col gap-1.5">
                  <Label htmlFor="claim-email">{t('claim.email')}</Label>
                  <Input
                    id="claim-email"
                    {...register('email')}
                    type="email"
                    autoComplete="username"
                    aria-invalid={Boolean(errors.email)}
                  />
                  {errors.email?.message && <p className="text-xs text-destructive">{errors.email.message}</p>}
                </div>

                <div className="flex flex-col gap-1.5">
                  <Label htmlFor="claim-password">{t('claim.password')}</Label>
                  <Input
                    id="claim-password"
                    {...register('password')}
                    type="password"
                    autoComplete="new-password"
                    aria-invalid={Boolean(errors.password)}
                  />
                  {errors.password?.message && <p className="text-xs text-destructive">{errors.password.message}</p>}
                </div>

                <div className="flex flex-col gap-1.5">
                  <Label htmlFor="claim-confirm-password">{t('claim.confirm_password')}</Label>
                  <Input
                    id="claim-confirm-password"
                    {...register('confirmPassword')}
                    type="password"
                    autoComplete="new-password"
                    aria-invalid={Boolean(errors.confirmPassword)}
                  />
                  {errors.confirmPassword?.message && (
                    <p className="text-xs text-destructive">{errors.confirmPassword.message}</p>
                  )}
                </div>

                <Button type="submit" size="lg" disabled={submitting}>
                  {submitting ? t('claim.creating') : t('claim.submit')}
                </Button>
                <Button variant="ghost" asChild>
                  <RouterLink to="/login">{t('common.back_home')}</RouterLink>
                </Button>
              </form>

              <PrefControls />
            </div>
          </CardContent>
        </Card>
      </div>
    </main>
  )
}
