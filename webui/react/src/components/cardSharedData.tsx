import { createContext, useContext } from 'react'

import type { UserDto } from '@/api/types'

export interface CardPosterPreferences {
  stretch: boolean
  blurUnread: boolean
}

interface CardSharedData {
  user: UserDto | null | undefined
  posterPreferences: CardPosterPreferences
}

export const CardSharedDataContext = createContext<CardSharedData | undefined>(undefined)

export function useCardSharedData(): CardSharedData {
  const value = useContext(CardSharedDataContext)
  if (!value) throw new Error('Media cards must be rendered inside CardSharedDataProvider')
  return value
}
