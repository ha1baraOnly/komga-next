import { useTranslation } from 'react-i18next'
import { Link as RouterLink } from 'react-router'

import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'

export function WelcomeView() {
  const { t } = useTranslation()

  return (
    <Card className="mx-auto max-w-2xl rounded-[28px]">
      <CardContent className="p-6 md:p-10">
        <div className="flex flex-col gap-4">
          <h2 className="text-2xl font-semibold tracking-tight text-foreground">{t('welcome.welcome_message')}</h2>
          <p className="text-sm text-muted-foreground">{t('welcome.no_libraries_yet')}</p>
          <div>
            <Button asChild>
              <RouterLink to="/">{t('common.back_home')}</RouterLink>
            </Button>
          </div>
        </div>
      </CardContent>
    </Card>
  )
}
