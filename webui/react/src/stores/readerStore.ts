import { create } from 'zustand'
import { persist } from 'zustand/middleware'

import type { PageLayout } from '@/lib/bookSpreads'
import { AUTO_READ_DEFAULTS, normalizeAutoReadSettings, type AutoReadSettings } from '@/lib/readerAutoRead'
import type { ReaderNextBookMode } from '@/lib/readerNextBook'

export type ReaderDirection = 'LEFT_TO_RIGHT' | 'RIGHT_TO_LEFT' | 'VERTICAL' | 'WEBTOON'
export type ReaderBackground = 'black' | 'gray' | 'white'
export type PagedScale = 'screen' | 'width' | 'width-shrink-only' | 'height' | 'original'
export type ContinuousScale = 'width' | 'original'

interface ReaderSettings {
  readingDirection: ReaderDirection
  pageLayout: PageLayout
  pagedScale: PagedScale
  continuousScale: ContinuousScale
  sidePadding: number
  pageMargin: number
  backgroundColor: ReaderBackground
  swipe: boolean
  animations: boolean
  alwaysFullscreen: boolean
  nextBookMode: ReaderNextBookMode
  autoRead: AutoReadSettings
}

interface ReaderState extends ReaderSettings {
  update: (patch: Partial<ReaderSettings>) => void
}

export const useReaderStore = create<ReaderState>()(
  persist(
    (set) => ({
      readingDirection: 'LEFT_TO_RIGHT',
      pageLayout: 'single',
      pagedScale: 'screen',
      continuousScale: 'width',
      sidePadding: 0,
      pageMargin: 0,
      backgroundColor: 'black',
      swipe: false,
      animations: true,
      alwaysFullscreen: false,
      nextBookMode: 'series',
      autoRead: AUTO_READ_DEFAULTS,
      update: (patch) => set((state) => ({
        ...state,
        ...patch,
        autoRead: patch.autoRead ? normalizeAutoReadSettings(patch.autoRead) : state.autoRead,
      })),
    }),
    {
      name: 'komga-react:reader',
      version: 1,
      partialize: (state) => ({
        readingDirection: state.readingDirection,
        pageLayout: state.pageLayout,
        pagedScale: state.pagedScale,
        continuousScale: state.continuousScale,
        sidePadding: state.sidePadding,
        pageMargin: state.pageMargin,
        backgroundColor: state.backgroundColor,
        swipe: state.swipe,
        animations: state.animations,
        alwaysFullscreen: state.alwaysFullscreen,
        nextBookMode: state.nextBookMode,
        autoRead: state.autoRead,
      }),
      merge: (persisted, current) => {
        const saved = (persisted ?? {}) as Partial<ReaderSettings>
        return {
          ...current,
          ...saved,
          autoRead: normalizeAutoReadSettings(saved.autoRead),
        }
      },
    },
  ),
)
