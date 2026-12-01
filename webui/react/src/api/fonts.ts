import { http } from './client'

const API = '/api/v1/fonts'

/** Go font contract: server-side font families are `{name, family}` objects. */
export interface FontFamilyDto {
  name: string
  family: string
}

export function getFontFamilies(): Promise<FontFamilyDto[]> {
  return http.get<FontFamilyDto[]>(`${API}/families`)
}
