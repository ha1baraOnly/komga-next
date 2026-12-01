import { Navigate, Outlet } from 'react-router'

import { useMe } from '@/api/authHooks'
import { FullPageLoader } from '@/components/FullPageLoader'

export function RequireAdmin() {
  const { data: user, isLoading } = useMe()

  if (isLoading) return <FullPageLoader />
  if (!user?.roles.includes('ADMIN')) return <Navigate to="/" replace />

  return <Outlet />
}
