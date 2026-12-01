import { http } from './client'
import { pageQuery } from './pageParams'
import type { HistoricalEventDto, MetricDto, Page, PageRequest, TaskQueueStatusDto } from './types'

type HistoricalEventsPage = Omit<Page<HistoricalEventDto>, 'pageable'>

export function getTaskQueue(): Promise<TaskQueueStatusDto> {
  return http.get<TaskQueueStatusDto>('/api/v1/tasks')
}

export function clearTaskQueue(): Promise<number> {
  return http.delete<number>('/api/v1/tasks')
}

export function getHistoricalEvents(pageRequest?: PageRequest): Promise<HistoricalEventsPage> {
  return http.get<HistoricalEventsPage>('/api/v1/history', { query: pageQuery(pageRequest) })
}

export function getMetric(name: string): Promise<MetricDto> {
  return http.get<MetricDto>(`/actuator/metrics/${encodeURIComponent(name)}`)
}
