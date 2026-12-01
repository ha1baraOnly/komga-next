export interface Page<T> {
  content: T[]
  pageable: Pageable
  totalPages: number
  totalElements: number
  last: boolean
  first: boolean
  size: number
  number: number
  numberOfElements: number
  empty: boolean
}

export interface Pageable {
  sort?: Sort
  offset?: number
  pageNumber?: number
  pageSize?: number
  paged?: boolean
  unpaged?: boolean
}

export interface Sort {
  sorted?: boolean
  unsorted?: boolean
  empty?: boolean
}

export type AllowExclude = 'ALLOW_ONLY' | 'EXCLUDE'

export interface AgeRestrictionDto {
  age: number
  restriction: AllowExclude
}

export interface UserDto {
  id: string
  email: string
  roles: string[]
  sharedAllLibraries: boolean
  sharedLibrariesIds?: string[]
  labelsAllow?: string[]
  labelsExclude?: string[]
  ageRestriction?: AgeRestrictionDto
}

export interface ClaimStatus {
  isClaimed: boolean
}

export interface OAuth2ProviderDto {
  name: string
  registrationId: string
}

export interface ClientSettingDto {
  value: string
  allowUnauthorized?: boolean
}

export type ClientSettings = Record<string, ClientSettingDto>

// ---------------------------------------------------------------------------
// Pagination / search
// ---------------------------------------------------------------------------

export interface PageRequest {
  /** Zero-based page index, matching the Spring pageable contract. */
  page?: number
  size?: number
  /** Spring sort strings, for example `metadata.title,asc`. */
  sort?: string[]
  unpaged?: boolean
}

export type ReadStatus = 'UNREAD' | 'IN_PROGRESS' | 'READ'
export type MediaStatus = 'READY' | 'UNKNOWN' | 'ERROR' | 'UNSUPPORTED' | 'OUTDATED'
export type MediaProfile = 'DIVINA' | 'PDF' | 'EPUB'
export type SeriesStatus = 'ENDED' | 'ONGOING' | 'ABANDONED' | 'HIATUS'
export type ReadingDirection = 'LEFT_TO_RIGHT' | 'RIGHT_TO_LEFT' | 'VERTICAL' | 'WEBTOON'
export type UserRole = 'ADMIN' | 'FILE_DOWNLOAD' | 'PAGE_STREAMING' | 'KOBO_SYNC' | 'KOREADER_SYNC'

export interface AuthorDto {
  name: string
  role: string
}

export interface WebLinkDto {
  label: string
  url: string
}

export interface AlternateTitleDto {
  label: string
  title: string
}

export interface AuthorMatch {
  name?: string
  role?: string
}

export interface PosterMatch {
  selected?: boolean
  type?: string
}

export interface SearchOperatorIs<T> {
  operator: 'is'
  value: T
}

export interface SearchOperatorIsNot<T> {
  operator: 'isNot'
  value: T
}

export interface SearchOperatorIsNull {
  operator: 'isNull'
}

export interface SearchOperatorIsNotNull {
  operator: 'isNotNull'
}

export interface SearchOperatorIsTrue {
  operator: 'isTrue'
}

export interface SearchOperatorIsFalse {
  operator: 'isFalse'
}

export interface SearchOperatorBeginsWith {
  operator: 'beginsWith'
  value: string
}

export interface SearchOperatorDoesNotBeginWith {
  operator: 'doesNotBeginWith'
  value: string
}

export interface SearchOperatorAfter {
  operator: 'after'
  dateTime: string
}

export interface SearchOperatorBefore {
  operator: 'before'
  dateTime: string
}

export type EqualityOperator<T> = SearchOperatorIs<T> | SearchOperatorIsNot<T>
export type NullableOperator<T> =
  | EqualityOperator<T>
  | SearchOperatorIsNull
  | SearchOperatorIsNotNull
export type BooleanOperator = SearchOperatorIsTrue | SearchOperatorIsFalse
export type StringOperator = SearchOperatorIs<string> | SearchOperatorBeginsWith | SearchOperatorDoesNotBeginWith
export type DateOperator = SearchOperatorAfter | SearchOperatorBefore | SearchOperatorIsNull | SearchOperatorIsNotNull

export interface SeriesCondition {
  allOf?: SeriesCondition[]
  anyOf?: SeriesCondition[]
  libraryId?: EqualityOperator<string>
  collectionId?: EqualityOperator<string>
  publisher?: NullableOperator<string>
  language?: NullableOperator<string>
  title?: StringOperator
  titleSort?: StringOperator
  tag?: NullableOperator<string>
  genre?: NullableOperator<string>
  sharingLabel?: NullableOperator<string>
  author?: EqualityOperator<AuthorMatch>
  releaseDate?: DateOperator
  oneshot?: BooleanOperator
  deleted?: BooleanOperator
  complete?: BooleanOperator
  readStatus?: EqualityOperator<ReadStatus>
  seriesStatus?: EqualityOperator<SeriesStatus>
  ageRating?: NullableOperator<number>
}

export interface BookCondition {
  allOf?: BookCondition[]
  anyOf?: BookCondition[]
  libraryId?: EqualityOperator<string>
  seriesId?: EqualityOperator<string>
  readListId?: EqualityOperator<string>
  tag?: NullableOperator<string>
  sharingLabel?: NullableOperator<string>
  author?: EqualityOperator<AuthorMatch>
  releaseDate?: DateOperator
  oneshot?: BooleanOperator
  deleted?: BooleanOperator
  readStatus?: EqualityOperator<ReadStatus>
  mediaStatus?: EqualityOperator<MediaStatus>
  mediaProfile?: EqualityOperator<MediaProfile>
  poster?: EqualityOperator<PosterMatch>
  title?: StringOperator
}

export interface SeriesSearch {
  condition?: SeriesCondition
  fullTextSearch?: string
}

export interface BookSearch {
  condition?: BookCondition
  fullTextSearch?: string
}

// ---------------------------------------------------------------------------
// Libraries
// ---------------------------------------------------------------------------

export type ScanInterval = 'DISABLED' | 'HOURLY' | 'EVERY_6H' | 'EVERY_12H' | 'DAILY' | 'WEEKLY'
export type SeriesCover = 'FIRST' | 'FIRST_UNREAD_OR_FIRST' | 'FIRST_UNREAD_OR_LAST' | 'LAST'

export interface LibraryDto {
  id: string
  name: string
  root: string
  importComicInfoBook: boolean
  importComicInfoSeries: boolean
  importComicInfoCollection: boolean
  importComicInfoReadList: boolean
  importComicInfoSeriesAppendVolume: boolean
  importEpubBook: boolean
  importEpubSeries: boolean
  importMylarSeries: boolean
  importLocalArtwork: boolean
  importBarcodeIsbn: boolean
  scanForceModifiedTime: boolean
  scanInterval: ScanInterval
  scanOnStartup: boolean
  scanCbx: boolean
  scanPdf: boolean
  scanEpub: boolean
  scanDirectoryExclusions: string[]
  repairExtensions: boolean
  convertToCbz: boolean
  emptyTrashAfterScan: boolean
  seriesCover: SeriesCover
  hashFiles: boolean
  hashPages: boolean
  hashKoreader: boolean
  analyzeDimensions: boolean
  oneshotsDirectory: string
  unavailable: boolean
}

export type LibraryUpsertDto = Omit<LibraryDto, 'id' | 'unavailable'>

// ---------------------------------------------------------------------------
// Series / books
// ---------------------------------------------------------------------------

export interface SeriesMetadataDto {
  status: SeriesStatus
  statusLock: boolean
  created: string
  lastModified: string
  title: string
  titleLock: boolean
  titleSort: string
  titleSortLock: boolean
  summary: string
  summaryLock: boolean
  readingDirection: ReadingDirection | ''
  readingDirectionLock: boolean
  publisher: string
  publisherLock: boolean
  ageRating?: number
  ageRatingLock: boolean
  language: string
  languageLock: boolean
  genres: string[]
  genresLock: boolean
  tags: string[]
  tagsLock: boolean
  totalBookCount?: number
  totalBookCountLock: boolean
  sharingLabels: string[]
  sharingLabelsLock: boolean
  links: WebLinkDto[]
  linksLock: boolean
  alternateTitles: AlternateTitleDto[]
  alternateTitlesLock: boolean
}

export interface SeriesBooksMetadataDto {
  created: string
  lastModified: string
  authors: AuthorDto[]
  tags: string[]
  releaseDate: string
  summary: string
  summaryNumber: string
}

export interface SeriesDto {
  id: string
  libraryId: string
  name: string
  url: string
  created: string
  lastModified: string
  booksCount: number
  booksReadCount: number
  booksUnreadCount: number
  booksInProgressCount: number
  metadata: SeriesMetadataDto
  booksMetadata: SeriesBooksMetadataDto
  deleted: boolean
  oneshot: boolean
}

export interface GroupCountDto {
  group: string
  count: number
}

export interface SeriesThumbnailDto {
  id: string
  seriesId: string
  type: string
  selected: boolean
  mediaType: string
  fileSize: number
  width: number
  height: number
}

export interface MediaDto {
  status: MediaStatus
  mediaType: string
  pagesCount: number
  comment: string
  mediaProfile: MediaProfile
  epubDivinaCompatible: boolean
  epubIsKepub: boolean
}

export interface BookMetadataDto {
  created: string
  lastModified: string
  title: string
  titleLock: boolean
  summary: string
  summaryLock: boolean
  number: string
  numberLock: boolean
  numberSort: number
  numberSortLock: boolean
  releaseDate?: string
  releaseDateLock: boolean
  authors: AuthorDto[]
  authorsLock: boolean
  tags: string[]
  tagsLock: boolean
  isbn: string
  isbnLock: boolean
  links: WebLinkDto[]
  linksLock: boolean
}

export interface ReadProgressDto {
  page: number
  completed: boolean
  readDate: string
  created: string
  lastModified: string
}

export interface BookDto {
  id: string
  seriesId: string
  seriesTitle: string
  libraryId: string
  name: string
  url: string
  number: number
  created: string
  lastModified: string
  sizeBytes: number
  size: string
  media: MediaDto
  metadata: BookMetadataDto
  readProgress?: ReadProgressDto
  deleted: boolean
  fileHash: string
  oneshot: boolean
}

export interface PageDto {
  number: number
  fileName: string
  mediaType: string
  width?: number
  height?: number
  sizeBytes?: number
  size: string
}

export interface BookThumbnailDto {
  id: string
  bookId: string
  type: string
  selected: boolean
  mediaType: string
  fileSize: number
  width: number
  height: number
}

export interface SeriesMetadataUpdateDto {
  status?: SeriesStatus
  statusLock?: boolean
  title?: string
  titleLock?: boolean
  titleSort?: string
  titleSortLock?: boolean
  summary?: string
  summaryLock?: boolean
  readingDirection?: ReadingDirection | ''
  readingDirectionLock?: boolean
  publisher?: string
  publisherLock?: boolean
  ageRating?: number | null
  ageRatingLock?: boolean
  language?: string
  languageLock?: boolean
  genres?: string[]
  genresLock?: boolean
  tags?: string[]
  tagsLock?: boolean
  totalBookCount?: number | null
  totalBookCountLock?: boolean
  sharingLabels?: string[]
  sharingLabelsLock?: boolean
  links?: WebLinkDto[]
  linksLock?: boolean
  alternateTitles?: AlternateTitleDto[]
  alternateTitlesLock?: boolean
}

export interface BookMetadataUpdateDto {
  title?: string
  titleLock?: boolean
  summary?: string
  summaryLock?: boolean
  number?: string
  numberLock?: boolean
  numberSort?: number
  numberSortLock?: boolean
  releaseDate?: string
  releaseDateLock?: boolean
  authors?: AuthorDto[]
  authorsLock?: boolean
  tags?: string[]
  tagsLock?: boolean
  isbn?: string
  isbnLock?: boolean
  links?: WebLinkDto[]
  linksLock?: boolean
}

// ---------------------------------------------------------------------------
// Collections / read lists
// ---------------------------------------------------------------------------

export interface CollectionDto {
  id: string
  name: string
  ordered: boolean
  filtered: boolean
  seriesIds: string[]
  createdDate: string
  lastModifiedDate: string
}

export interface ReadListDto {
  id: string
  name: string
  summary: string
  ordered: boolean
  filtered: boolean
  bookIds: string[]
  createdDate: string
  lastModifiedDate: string
}

export interface CollectionCreationDto {
  name: string
  ordered: boolean
  seriesIds: string[]
}

export interface CollectionUpdateDto {
  name?: string
  ordered?: boolean
  seriesIds?: string[]
}

export interface ReadListCreationDto {
  name: string
  summary?: string
  bookIds: string[]
}

export interface ReadListUpdateDto {
  name?: string
  summary?: string
  bookIds?: string[]
}

export interface CollectionThumbnailDto {
  id: string
  collectionId: string
  type: string
  selected: boolean
  mediaType: string
  fileSize: number
  width: number
  height: number
}

export interface ReadListThumbnailDto {
  id: string
  readListId: string
  type: string
  selected: boolean
  mediaType: string
  fileSize: number
  width: number
  height: number
}

export interface BookMetadataBatchUpdateDto {
  bookIds: string[]
  metadata: BookMetadataUpdateDto
}

export type BookCopyMode = 'COPY' | 'MOVE' | 'HARDLINK'

export interface BookImportDto {
  sourceFile: string
  seriesId: string
  upgradeBookId?: string
  destinationName?: string
  copyMode?: BookCopyMode
}

// ---------------------------------------------------------------------------
// Account
// ---------------------------------------------------------------------------

export interface AuthenticationActivityDto {
  userId?: string
  email?: string
  apiKeyId?: string
  apiKeyComment?: string
  ip?: string
  userAgent?: string
  success: boolean
  error?: string
  dateTime: string
  source?: string
}

export interface ApiKeyDto {
  id: string
  userId: string
  key: string
  comment: string
  createdDate: string
  lastModifiedDate: string
}

export interface ApiKeyRequestDto {
  comment: string
}

export interface PasswordUpdateDto {
  password: string
}

export interface ChangePasswordDto {
  oldPassword: string
  newPassword: string
}

export interface UserUpdateDto {
  roles?: string[]
  sharedAllLibraries?: boolean
  sharedLibrariesIds?: string[]
  labelsAllow?: string[]
  labelsExclude?: string[]
}

export interface UserCreationDto {
  email: string
  password: string
  roles: string[]
}

// ---------------------------------------------------------------------------
// User client settings
// ---------------------------------------------------------------------------

export type RecommendedViewSection =
  | 'KEEP_READING'
  | 'ON_DECK'
  | 'RECENTLY_RELEASED_BOOKS'
  | 'RECENTLY_ADDED_BOOKS'
  | 'RECENTLY_ADDED_SERIES'
  | 'RECENTLY_UPDATED_SERIES'
  | 'RECENTLY_READ_BOOKS'

export interface RecommendedViewConfig {
  sections: { section: RecommendedViewSection }[]
}

export const RECOMMENDED_DEFAULT: RecommendedViewConfig = {
  sections: [
    { section: 'KEEP_READING' },
    { section: 'ON_DECK' },
    { section: 'RECENTLY_RELEASED_BOOKS' },
    { section: 'RECENTLY_ADDED_BOOKS' },
    { section: 'RECENTLY_ADDED_SERIES' },
    { section: 'RECENTLY_UPDATED_SERIES' },
    { section: 'RECENTLY_READ_BOOKS' },
  ],
}

export const CLIENT_SETTING = {
  POSTER_STRETCH: 'webui.poster.stretch',
  POSTER_BLUR_UNREAD: 'webui.poster.blur_unread',
  RECOMMENDED: 'webui.recommended',
  SERIES_GROUPS: 'webui.series_groups',
  OAUTH2_HIDE_LOGIN: 'webui.oauth2.hide_login',
  OAUTH2_AUTO_LOGIN: 'webui.oauth2.auto_login',
} as const

// ---------------------------------------------------------------------------
// Server settings, tasks, metrics and history
// ---------------------------------------------------------------------------

export type ThumbnailSize = 'DEFAULT' | 'MEDIUM' | 'LARGE' | 'XLARGE'

export interface SettingMultiSourceDto<T> {
  configurationSource?: T | null
  databaseSource?: T | null
  effectiveValue?: T | null
}

export interface SettingsDto {
  deleteEmptyCollections: boolean
  deleteEmptyReadLists: boolean
  rememberMeDurationDays: number
  thumbnailSize: ThumbnailSize
  taskPoolSize: number
  serverPort: SettingMultiSourceDto<number | null>
  serverContextPath: SettingMultiSourceDto<string | null>
  koboProxy: boolean
  koboPort: number | null
  kepubifyPath: SettingMultiSourceDto<string | null>
}

export interface SettingsUpdateDto {
  deleteEmptyCollections?: boolean
  deleteEmptyReadLists?: boolean
  rememberMeDurationDays?: number
  thumbnailSize?: ThumbnailSize
  taskPoolSize?: number
}

export interface TaskQueueStatusDto {
  count: number
  countByType: Record<string, number>
}

export interface MetricMeasurementDto {
  statistic: string
  value: number
}

export interface MetricTagDto {
  tag: string
  values: string[]
}

export interface MetricSnapshotDto {
  sampledAt?: string
  ageSeconds: number
  stale: boolean
  available: boolean
  error?: string
}

export interface MetricDto {
  name: string
  description?: string
  baseUnit?: string
  measurements: MetricMeasurementDto[]
  availableTags?: MetricTagDto[]
  snapshot?: MetricSnapshotDto
}

export interface HistoricalEventDto {
  id: string
  type: string
  timestamp: string
  bookId?: string
  bookTitle?: string
  seriesId?: string
  seriesTitle?: string
  properties: Record<string, string>
}

// ---------------------------------------------------------------------------
// Import, transient books and filesystem
// ---------------------------------------------------------------------------

export interface TransientBookDto {
  id: string
  name: string
  url: string
  fileLastModified: string
  sizeBytes: number
  size: string
  status: MediaStatus
  mediaType: string
  pages: PageDto[]
  files: string[]
  comment: string
  number?: number
  seriesId?: string
}

export interface DirectoryPathDto {
  type: 'directory' | 'file' | string
  name: string
  path: string
}

export interface DirectoryListingDto {
  parent?: string
  directories: DirectoryPathDto[]
  files: DirectoryPathDto[]
}

export interface ReadListRequestBookDto {
  series: string[]
  number: string
}

export interface ReadListRequestBookMatchSeriesDto {
  seriesId: string
  title: string
  releaseDate?: string | null
}

export interface ReadListRequestBookMatchBookDto {
  bookId: string
  number: string
  title: string
}

export interface ReadListRequestBookMatchDto {
  series: ReadListRequestBookMatchSeriesDto
  books: ReadListRequestBookMatchBookDto[]
}

export interface ReadListRequestBookMatchesDto {
  request: ReadListRequestBookDto
  matches: ReadListRequestBookMatchDto[]
}

export interface ReadListRequestMatchDto {
  readListMatch: { name: string; errorCode?: string }
  requests: ReadListRequestBookMatchesDto[]
  errorCode?: string
}
