import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'

import {
  changeMyPassword,
  createApiKey,
  deleteApiKey,
  deleteMySyncPoints,
  getApiKeys,
  getMyAuthenticationActivity,
  updatePassword,
} from './users'
import { queryKeys } from './queryKeys'
import type { ApiKeyRequestDto, ChangePasswordDto, PageRequest, PasswordUpdateDto } from './types'

export function useApiKeys() {
  return useQuery({ queryKey: queryKeys.users.apiKeys, queryFn: getApiKeys })
}

export function useApiKeyMutations() {
  const queryClient = useQueryClient()
  const invalidate = () => void queryClient.invalidateQueries({ queryKey: queryKeys.users.apiKeys })

  const create = useMutation({
    mutationFn: (request: ApiKeyRequestDto) => createApiKey(request),
    onSuccess: invalidate,
  })
  const remove = useMutation({ mutationFn: (apiKeyId: string) => deleteApiKey(apiKeyId), onSuccess: invalidate })

  return { create, remove }
}

export function useMyAuthenticationActivity(pageRequest?: PageRequest) {
  return useQuery({
    queryKey: queryKeys.users.activity(pageRequest),
    queryFn: () => getMyAuthenticationActivity(pageRequest),
    placeholderData: (previous) => previous,
  })
}

export function useChangeMyPasswordMutation() {
  return useMutation({
    mutationFn: (request: ChangePasswordDto) => changeMyPassword(request),
  })
}

export function useSetUserPasswordMutation(userId: string | undefined) {
  return useMutation({
    mutationFn: (password: PasswordUpdateDto) => updatePassword(userId as string, password),
  })
}

export function useSyncPointMutation() {
  return useMutation({ mutationFn: (apiKeyId: string) => deleteMySyncPoints(apiKeyId) })
}
