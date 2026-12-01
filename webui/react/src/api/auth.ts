import { http } from './client'
import { joinUrlPath, urls } from '@/lib/urls'
import type { ClaimStatus, ClientSettings, OAuth2ProviderDto, UserDto } from './types'

const USERS_API = '/api/v2/users'
const AUTH_API = '/api/v1'

export function getMe(signal?: AbortSignal): Promise<UserDto> {
  return http.get<UserDto>(`${USERS_API}/me`, { signal, timeoutMs: 10_000 })
}

export function getMeWithAuth(username: string, password: string, rememberMe: boolean): Promise<UserDto> {
  return http.get<UserDto>(`${USERS_API}/me`, {
    auth: { username, password },
    query: { 'remember-me': rememberMe },
    timeoutMs: 15_000,
    skipUnauthorizedHandling: true,
  })
}

export function getClaimStatus(): Promise<ClaimStatus> {
  return http.get<ClaimStatus>(`${AUTH_API}/claim`, { skipUnauthorizedHandling: true })
}

export function claimServer(email: string, password: string): Promise<UserDto> {
  return http.post<UserDto>(`${AUTH_API}/claim`, undefined, {
    headers: { 'X-Komga-Email': email, 'X-Komga-Password': password },
    skipUnauthorizedHandling: true,
  })
}

export function logout(): Promise<void> {
  return http.post<void>(`${AUTH_API}/logout`, undefined, { skipUnauthorizedHandling: true })
}

export function exchangeXAuthToken(token: string): Promise<void> {
  return http.get<void>(`${AUTH_API}/login/set-cookie`, {
    headers: { 'X-Auth-Token': token },
    skipUnauthorizedHandling: true,
  })
}

export function getOAuth2Providers(): Promise<OAuth2ProviderDto[]> {
  return http.get<OAuth2ProviderDto[]>(`${AUTH_API}/oauth2/providers`, { skipUnauthorizedHandling: true })
}

export function getGlobalClientSettings(): Promise<ClientSettings> {
  return http.get<ClientSettings>('/api/v1/client-settings/global/list', { skipUnauthorizedHandling: true })
}

export function getUserClientSettings(signal?: AbortSignal): Promise<ClientSettings> {
  return http.get<ClientSettings>('/api/v1/client-settings/user/list', { signal })
}

export function oauth2AuthorizationUrl(registrationId: string): string {
  return joinUrlPath(urls.apiOriginNoSlash, `/oauth2/authorization/${encodeURIComponent(registrationId)}`)
}
