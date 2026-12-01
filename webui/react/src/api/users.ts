import { http } from './client'
import { pageQuery } from './pageParams'
import type {
  ApiKeyDto,
  ApiKeyRequestDto,
  AuthenticationActivityDto,
  ChangePasswordDto,
  Page,
  PageRequest,
  PasswordUpdateDto,
  UserCreationDto,
  UserDto,
  UserUpdateDto,
} from './types'

const API = '/api/v2/users'

export function getApiKeys(): Promise<ApiKeyDto[]> {
  return http.get<ApiKeyDto[]>(`${API}/me/api-keys`)
}

export function createApiKey(request: ApiKeyRequestDto): Promise<ApiKeyDto> {
  return http.post<ApiKeyDto>(`${API}/me/api-keys`, request)
}

export function deleteApiKey(apiKeyId: string): Promise<void> {
  return http.delete<void>(`${API}/me/api-keys/${encodeURIComponent(apiKeyId)}`)
}

export function getMyAuthenticationActivity(pageRequest?: PageRequest): Promise<Page<AuthenticationActivityDto>> {
  return http.get<Page<AuthenticationActivityDto>>(`${API}/me/authentication-activity`, {
    query: pageQuery(pageRequest),
  })
}

export function updatePassword(userId: string, password: PasswordUpdateDto): Promise<void> {
  return http.patch<void>(`${API}/${encodeURIComponent(userId)}/password`, password)
}

export function changeMyPassword(request: ChangePasswordDto): Promise<void> {
  return http.patch<void>(`${API}/me/password`, request)
}

export function deleteMySyncPoints(apiKeyId: string): Promise<void> {
  return http.delete<void>('/api/v1/syncpoints/me', { query: { key_id: apiKeyId } })
}

export function getUsers(): Promise<UserDto[]> {
  return http.get<UserDto[]>(API)
}

export function getUser(userId: string): Promise<UserDto> {
  return http.get<UserDto>(`${API}/${encodeURIComponent(userId)}`)
}

export function createUser(request: UserCreationDto): Promise<UserDto> {
  return http.post<UserDto>(API, request)
}

export function updateUser(userId: string, request: UserUpdateDto): Promise<UserDto> {
  return http.patch<UserDto>(`${API}/${encodeURIComponent(userId)}`, request)
}

export function deleteUser(userId: string): Promise<void> {
  return http.delete<void>(`${API}/${encodeURIComponent(userId)}`)
}

export function getAllAuthenticationActivity(pageRequest?: PageRequest): Promise<Page<AuthenticationActivityDto>> {
  return http.get<Page<AuthenticationActivityDto>>(`${API}/authentication-activity`, { query: pageQuery(pageRequest) })
}

export function getLatestAuthenticationActivity(userId: string): Promise<AuthenticationActivityDto> {
  return http.get<AuthenticationActivityDto>(`${API}/${encodeURIComponent(userId)}/authentication-activity/latest`)
}
