import type { LoaderFunctionArgs } from 'react-router'

import { queryClient } from '@/api/queryClient'
import { queryKeys } from '@/api/queryKeys'
import { librariesQueryOptions, meQueryOptions, userClientSettingsQueryOptions } from '@/api/sessionQueries'

/** Start independent session work while React Router imports the protected route. */
export function prepareSession({ request }: LoaderFunctionArgs) {
  void queryClient.fetchQuery(meQueryOptions).then((user) => {
    // A logout, identity change or abandoned route must not start old-user work.
    if (request.signal.aborted || !user || queryClient.getQueryData(queryKeys.users.me) !== user) return
    void queryClient.prefetchQuery(librariesQueryOptions)
    void queryClient.prefetchQuery(userClientSettingsQueryOptions)
  }).catch(() => {
    // RequireAuth owns authentication errors, retries and redirects.
  })
  return null
}
