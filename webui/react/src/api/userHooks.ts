import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'

import {
  createUser,
  deleteUser,
  getAllAuthenticationActivity,
  getLatestAuthenticationActivity,
  getUsers,
  updateUser,
} from './users'
import { queryKeys } from './queryKeys'
import type { PageRequest, UserCreationDto, UserUpdateDto } from './types'

export function useUsers() {
  return useQuery({ queryKey: queryKeys.users.list, queryFn: getUsers })
}

export function useAdminAuthenticationActivity(pageRequest?: PageRequest) {
  return useQuery({
    queryKey: queryKeys.users.adminActivity(pageRequest),
    queryFn: () => getAllAuthenticationActivity(pageRequest),
    placeholderData: (previous) => previous,
  })
}

export function useLatestAuthenticationActivity(userId: string | undefined) {
  return useQuery({
    queryKey: queryKeys.users.latestActivity(userId ?? ''),
    queryFn: () => getLatestAuthenticationActivity(userId as string),
    enabled: Boolean(userId),
    retry: false,
    staleTime: 60 * 1000,
  })
}

export function useUserMutations() {
  const queryClient = useQueryClient()
  const invalidate = () => {
    void queryClient.invalidateQueries({ queryKey: queryKeys.users.list })
    void queryClient.invalidateQueries({ queryKey: ['users', 'authentication-activity'] })
  }

  const create = useMutation({ mutationFn: (request: UserCreationDto) => createUser(request), onSuccess: invalidate })
  const update = useMutation({
    mutationFn: ({ userId, request }: { userId: string; request: UserUpdateDto }) => updateUser(userId, request),
    onSuccess: invalidate,
  })
  const remove = useMutation({ mutationFn: (userId: string) => deleteUser(userId), onSuccess: invalidate })

  return { create, update, remove }
}
