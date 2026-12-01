import { http } from './client'
import type { ClientSettings, SettingsDto, SettingsUpdateDto } from './types'

const API = '/api/v1/client-settings'

const SERVER_API = '/api/v1/settings'

export function updateUserClientSettings(settings: Record<string, { value: string }>): Promise<void> {
  return http.patch<void>(`${API}/user`, settings)
}

export function deleteUserClientSettings(keys: string[]): Promise<void> {
  return http.delete<void>(`${API}/user`, { body: keys })
}


export function getSettings(): Promise<SettingsDto> {
  return http.get<SettingsDto>(SERVER_API)
}

export function updateSettings(settings: SettingsUpdateDto): Promise<void> {
  return http.patch<void>(SERVER_API, settings)
}

export function getGlobalClientSettings(): Promise<ClientSettings> {
  return http.get<ClientSettings>(`${API}/global`)
}

export function updateGlobalClientSettings(settings: Record<string, { value: string; allowUnauthorized: boolean }>): Promise<void> {
  return http.patch<void>(`${API}/global`, settings)
}
