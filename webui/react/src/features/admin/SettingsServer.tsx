import { Separator } from '@/components/ui/separator'

import { ServerManagement } from './ServerManagement'
import { ServerSettings } from './ServerSettings'

export function SettingsServer() {
  return (
    <div className="flex flex-col gap-8">
      <ServerSettings />
      <Separator />
      <ServerManagement />
    </div>
  )
}
