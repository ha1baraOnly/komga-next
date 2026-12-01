import { useMutation, useQueries, useQuery, useQueryClient } from '@tanstack/react-query'

import { clearTaskQueue, getHistoricalEvents, getMetric, getTaskQueue } from './admin'
import { queryKeys } from './queryKeys'
import type { PageRequest } from './types'

export function useTaskQueue() {
  return useQuery({
    queryKey: queryKeys.admin.tasks,
    queryFn: getTaskQueue,
    refetchInterval: 15_000,
  })
}

export function useClearTaskQueue() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: clearTaskQueue,
    onSuccess: () => void queryClient.invalidateQueries({ queryKey: queryKeys.admin.tasks }),
  })
}

export function useHistoricalEvents(pageRequest?: PageRequest) {
  return useQuery({
    queryKey: queryKeys.admin.history(pageRequest),
    queryFn: () => getHistoricalEvents(pageRequest),
    placeholderData: (previous) => previous,
  })
}

export function useMetrics(names: readonly string[]) {
  return useQueries({
    queries: names.map((name) => ({
      queryKey: queryKeys.admin.metric(name),
      queryFn: () => getMetric(name),
      retry: false,
    })),
  })
}
