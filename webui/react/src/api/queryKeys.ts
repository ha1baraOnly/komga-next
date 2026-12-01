import type { ReferentialScope } from './referential'
import type { BookSearch, PageRequest, SeriesSearch } from './types'

export const queryKeys = {
  users: {
    me: ['users', 'me'] as const,
    apiKeys: ['users', 'me', 'api-keys'] as const,
    activity: (pageRequest?: PageRequest) => ['users', 'me', 'authentication-activity', pageRequest] as const,
    list: ['users', 'list'] as const,
    adminActivity: (pageRequest?: PageRequest) => ['users', 'authentication-activity', pageRequest] as const,
    latestActivity: (userId: string) => ['users', userId, 'authentication-activity', 'latest'] as const,
  },
  claim: ['claim'] as const,
  oauth2: {
    providers: ['oauth2', 'providers'] as const,
  },
  clientSettings: {
    global: ['client-settings', 'global'] as const,
    globalAdmin: ['client-settings', 'global', 'admin'] as const,
    user: ['client-settings', 'user'] as const,
  },
  settings: {
    server: ['settings', 'server'] as const,
  },
  fonts: {
    families: ['fonts', 'families'] as const,
  },
  pageHashes: {
    known: (actions: string[] | undefined, pageRequest?: PageRequest) =>
      ['page-hashes', 'known', actions, pageRequest] as const,
    unknown: (pageRequest?: PageRequest) => ['page-hashes', 'unknown', pageRequest] as const,
    matches: (hash: string, pageRequest?: PageRequest) => ['page-hashes', 'matches', hash, pageRequest] as const,
  },
  libraries: {
    all: ['libraries'] as const,
    detail: (libraryId: string) => ['libraries', libraryId] as const,
  },
  series: {
    list: (search: SeriesSearch, pageRequest?: PageRequest) => ['series', 'list', search, pageRequest] as const,
    groups: (search: SeriesSearch) => ['series', 'groups', search] as const,
    detail: (seriesId: string) => ['series', 'detail', seriesId] as const,
    collections: (seriesId: string) => ['series', 'collections', seriesId] as const,
    new: (libraryIds: string[] | undefined, pageRequest?: PageRequest) =>
      ['series', 'new', libraryIds, pageRequest] as const,
    updated: (libraryIds: string[] | undefined, pageRequest?: PageRequest) =>
      ['series', 'updated', libraryIds, pageRequest] as const,
  },
  books: {
    list: (search: BookSearch, pageRequest?: PageRequest) => ['books', 'list', search, pageRequest] as const,
    detail: (bookId: string) => ['books', 'detail', bookId] as const,
    onDeck: (libraryIds: string[] | undefined, pageRequest?: PageRequest) =>
      ['books', 'ondeck', libraryIds, pageRequest] as const,
    next: (bookId: string) => ['books', 'next', bookId] as const,
    previous: (bookId: string) => ['books', 'previous', bookId] as const,
    readerNext: (bookId: string, mode: string, readListId: string | undefined, search: unknown) =>
      ['books', 'reader-next', bookId, mode, readListId, search] as const,
    readerPrevious: (bookId: string, readListId: string | undefined) =>
      ['books', 'reader-previous', bookId, readListId] as const,
    pages: (bookId: string) => ['books', 'pages', bookId] as const,
    readLists: (bookId: string) => ['books', 'readlists', bookId] as const,
    duplicates: (pageRequest?: PageRequest) => ['books', 'duplicates', pageRequest] as const,
  },
  collections: {
    list: (pageRequest?: PageRequest, libraryIds?: string[], search?: string) =>
      ['collections', 'list', pageRequest, libraryIds, search] as const,
    count: (libraryIds?: string[]) => ['collections', 'count', libraryIds] as const,
    detail: (collectionId: string) => ['collections', 'detail', collectionId] as const,
    thumbnails: (collectionId: string) => ['thumbnails', 'collection', collectionId] as const,
    series: (collectionId: string, pageRequest?: PageRequest) =>
      ['collections', 'series', collectionId, pageRequest] as const,
  },
  readLists: {
    list: (pageRequest?: PageRequest, libraryIds?: string[], search?: string) =>
      ['readlists', 'list', pageRequest, libraryIds, search] as const,
    count: (libraryIds?: string[]) => ['readlists', 'count', libraryIds] as const,
    detail: (readListId: string) => ['readlists', 'detail', readListId] as const,
    thumbnails: (readListId: string) => ['thumbnails', 'readList', readListId] as const,
    books: (readListId: string, pageRequest?: PageRequest) =>
      ['readlists', 'books', readListId, pageRequest] as const,
  },
  filesystem: {
    listing: (path: string, showFiles: boolean) => ['filesystem', path, showFiles] as const,
  },
  referential: {
    authors: (search?: string, role?: string, scope?: ReferentialScope) =>
      ['referential', 'authors', search, role, scope] as const,
    genres: (scope?: ReferentialScope) => ['referential', 'genres', scope] as const,
    tags: (scope?: ReferentialScope) => ['referential', 'tags', scope] as const,
    bookTags: (scope?: ReferentialScope) => ['referential', 'book-tags', scope] as const,
    publishers: (scope?: ReferentialScope) => ['referential', 'publishers', scope] as const,
    languages: (scope?: ReferentialScope) => ['referential', 'languages', scope] as const,
    ageRatings: (scope?: ReferentialScope) => ['referential', 'age-ratings', scope] as const,
    sharingLabels: (scope?: ReferentialScope) => ['referential', 'sharing-labels', scope] as const,
    releaseDates: (scope?: ReferentialScope) => ['referential', 'release-dates', scope] as const,
  },
  admin: {
    tasks: ['admin', 'tasks'] as const,
    history: (pageRequest?: PageRequest) => ['admin', 'history', pageRequest] as const,
    metric: (name: string) => ['admin', 'metric', name] as const,
  },
} as const
