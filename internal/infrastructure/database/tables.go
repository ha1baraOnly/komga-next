package database

// 表名常量
const (
	TableApiKey                        = "user_api_key"
	TableAuthenticationActivity        = "authentication_activity"
	TableBook                          = "book"
	TableBookMetadata                  = "book_metadata"
	TableBookMetadataAggregation       = "book_metadata_aggregation"
	TableBookMetadataAggregationAuthor = "book_metadata_aggregation_author"
	TableBookMetadataAggregationTag    = "book_metadata_aggregation_tag"
	TableClientSettingsGlobal          = "client_settings_global"
	TableClientSettingsUser            = "client_settings_user"
	TableCollection                    = "collection"
	TableCollectionSeries              = "collection_series"
	TableHistoricalEvent               = "historical_event"
	TableLibrary                       = "library"
	TableMedia                         = "media"
	TableMediaExtensionEpub            = "media_extension_epub"
	TablePageHash                      = "page_hash"
	TablePageHashKnown                 = "page_hash_known"
	TablePageHashUnknown               = "page_hash_unknown"
	TablePageHashMatch                 = "page_hash_match"
	TableReadProgress                  = "read_progress"
	TableReadList                      = "readlist"
	TableReadListBook                  = "readlist_book"
	TableReadListRequest               = "readlist_request"
	TableSeries                        = "series"
	TableSeriesMetadata                = "series_metadata"
	TableServerSettings                = "server_settings"
	TableSidecarStored                 = "sidecar"
	TableScanSession                   = "scan_session"
	TableSyncPoint                     = "sync_point"
	TableSyncPointBook                 = "sync_point_book"
	TableSyncPointReadList             = "sync_point_readlist"
	TableSyncPointReadListBook         = "sync_point_readlist_book"
	TableTask                          = "task"
	TableThumbnailBook                 = "thumbnail_book"
	TableThumbnailCollection           = "thumbnail_collection"
	TableThumbnailReadList             = "thumbnail_readlist"
	TableThumbnailSeries               = "thumbnail_series"
	TableUser                          = "\"user\""
)

// ============================================================
// 通用列名常量
// ============================================================
const (
	ColID          = "id"
	ColCreatedAt   = "created_at"
	ColUpdatedAt   = "updated_at"
	ColDeletedDate = "deleted_date"
	ColSeriesID    = "series_id"
	ColLibraryID   = "library_id"
	ColBookID      = "book_id"
	ColUserID      = "user_id"
	ColName        = "name"
	ColURL         = "url"
	ColNumber      = "number"
	ColStatus      = "status"
	ColType        = "type"
)

// ============================================================
// Book 表列名
// ============================================================
const (
	ColBookFileLastModified      = "file_last_modified"
	ColBookFileSize              = "file_size"
	ColBookFileHash              = "file_hash"
	ColBookFileHashKoreader      = "file_hash_koreader"
	ColBookLastSeenScanID        = "last_seen_scan_id"
	ColBookFileDeleteStatus      = "file_delete_status"
	ColBookFileDeleteRequestedAt = "file_delete_requested_at"
	ColBookFileDeletedAt         = "file_deleted_at"
	ColBookFileDeleteError       = "file_delete_error"
	ColBookOneShot               = "one_shot"
)

// ============================================================
// BookMetadata 表列名
// ============================================================
const (
	ColBookMetadataTitle           = "title"
	ColBookMetadataNumberSort      = "number_sort"
	ColBookMetadataSummary         = "summary"
	ColBookMetadataReleaseDate     = "release_date"
	ColBookMetadataISBN            = "isbn"
	ColBookMetadataTitleLock       = "title_lock"
	ColBookMetadataNumberLock      = "number_lock"
	ColBookMetadataNumberSortLock  = "number_sort_lock"
	ColBookMetadataSummaryLock     = "summary_lock"
	ColBookMetadataReleaseDateLock = "release_date_lock"
	ColBookMetadataAuthorsLock     = "authors_lock"
	ColBookMetadataTagsLock        = "tags_lock"
	ColBookMetadataISBNLock        = "isbn_lock"
	ColBookMetadataLinksLock       = "links_lock"
)

// ============================================================
// Series 表列名
// ============================================================
const (
	ColSeriesFileLastModified = "file_last_modified"
	ColSeriesBookCount        = "book_count"
	ColSeriesOneShot          = "one_shot"
)

// ============================================================
// SeriesMetadata 表列名
// ============================================================
const (
	ColSeriesMetadataTitle            = "title"
	ColSeriesMetadataTitleSort        = "title_sort"
	ColSeriesMetadataStatus           = "status"
	ColSeriesMetadataReadingDirection = "reading_direction"
	ColSeriesMetadataSummary          = "summary"
	ColSeriesMetadataPublisher        = "publisher"
	ColSeriesMetadataAgeRating        = "age_rating"
	ColSeriesMetadataLanguage         = "language"
	ColSeriesMetadataTotalBookCount   = "total_book_count"
	// Lock 字段
	ColSeriesMetadataTitleLock            = "title_lock"
	ColSeriesMetadataTitleSortLock        = "title_sort_lock"
	ColSeriesMetadataStatusLock           = "status_lock"
	ColSeriesMetadataReadingDirectionLock = "reading_direction_lock"
	ColSeriesMetadataSummaryLock          = "summary_lock"
	ColSeriesMetadataPublisherLock        = "publisher_lock"
	ColSeriesMetadataAgeRatingLock        = "age_rating_lock"
	ColSeriesMetadataLanguageLock         = "language_lock"
	ColSeriesMetadataGenresLock           = "genres_lock"
	ColSeriesMetadataTagsLock             = "tags_lock"
	ColSeriesMetadataTotalBookCountLock   = "total_book_count_lock"
	ColSeriesMetadataSharingLabelsLock    = "sharing_labels_lock"
	ColSeriesMetadataLinksLock            = "links_lock"
	ColSeriesMetadataAlternateTitlesLock  = "alternate_titles_lock"
	// JSON 字段
	ColSeriesMetadataGenres          = "genres"
	ColSeriesMetadataTags            = "tags"
	ColSeriesMetadataSharingLabels   = "sharing_labels"
	ColSeriesMetadataLinks           = "links"
	ColSeriesMetadataAlternateTitles = "alternate_titles"
)

// ============================================================
// Media 表列名
// ============================================================
const (
	ColMediaMediaType            = "media_type"
	ColMediaPageCount            = "page_count"
	ColMediaComment              = "comment"
	ColMediaEpubDivinaCompatible = "epub_divina_compatible"
	ColMediaEpubIsKepub          = "epub_is_kepub"
	ColMediaPages                = "pages"
	ColMediaFiles                = "files"
)

// ============================================================
// Library 表列名
// ============================================================
const (
	ColLibraryRoot                           = "root"
	ColLibraryImportComicInfoBook            = "import_comic_info_book"
	ColLibraryImportComicInfoSeries          = "import_comic_info_series"
	ColLibraryImportComicInfoCollection      = "import_comic_info_collection"
	ColLibraryImportComicInfoReadList        = "import_comic_info_read_list"
	ColLibraryImportComicInfoSeriesAppendVol = "import_comic_info_series_append_volume"
	ColLibraryImportEpubBook                 = "import_epub_book"
	ColLibraryImportEpubSeries               = "import_epub_series"
	ColLibraryImportMylarSeries              = "import_mylar_series"
	ColLibraryImportLocalArtwork             = "import_local_artwork"
	ColLibraryImportBarcodeIsbn              = "import_barcode_isbn"
	ColLibraryScanForceModifiedTime          = "scan_force_modified_time"
	ColLibraryScanInterval                   = "scan_interval"
	ColLibraryScanOnStartup                  = "scan_on_startup"
	ColLibraryScanCbx                        = "scan_cbx"
	ColLibraryScanPdf                        = "scan_pdf"
	ColLibraryScanEpub                       = "scan_epub"
	ColLibraryScanDirectoryExclusions        = "scan_directory_exclusions"
	ColLibraryHashFiles                      = "hash_files"
	ColLibraryHashPages                      = "hash_pages"
	ColLibraryHashKoreader                   = "hash_koreader"
	ColLibraryHashType                       = "hash_type"
	ColLibraryRepairExtensions               = "repair_extensions"
	ColLibraryConvertToCbz                   = "convert_to_cbz"
	ColLibraryEmptyTrashAfterScan            = "empty_trash_after_scan"
	ColLibraryAnalyzeDimensions              = "analyze_dimensions"
	ColLibrarySeriesCover                    = "series_cover"
	ColLibraryOneshotsDirectory              = "oneshots_directory"
	ColLibraryUnavailableDate                = "unavailable_date"
)

// ============================================================
// User 表列名
// ============================================================
const (
	ColUserEmail              = "email"
	ColUserPassword           = "password"
	ColUserRoles              = "roles"
	ColUserSharedAllLibraries = "shared_all_libraries"
	ColUserSharedLibraryIDs   = "shared_library_ids"
	ColUserAgeRestriction     = "age_restriction"
	ColUserLabelsAllow        = "labels_allow"
	ColUserLabelsExclude      = "labels_exclude"
)

// ============================================================
// ReadProgress 表列名
// ============================================================
const (
	ColReadProgressPage       = "page"
	ColReadProgressCompleted  = "completed"
	ColReadProgressReadDate   = "read_date"
	ColReadProgressDeviceID   = "device_id"
	ColReadProgressDeviceName = "device_name"
	ColReadProgressLocator    = "locator"
)

// ============================================================
// ReadList 表列名
// ============================================================
const (
	ColReadListSummary  = "summary"
	ColReadListOrdered  = "ordered"
	ColReadListFiltered = "filtered"
	ColReadListBookIDs  = "book_ids"
)

// ============================================================
// ReadListBook 表列名
// ============================================================
const (
	ColReadListBookReadListID = "read_list_id"
)

// ============================================================
// Collection 表列名
// ============================================================
const (
	ColCollectionOrdered   = "ordered"
	ColCollectionFiltered  = "filtered"
	ColCollectionSeriesIDs = "series_ids"
)

// ============================================================
// Thumbnail 通用列名
// ============================================================
const (
	ColThumbnailThumbnail = "thumbnail"
	ColThumbnailSelected  = "selected"
	ColThumbnailMediaType = "media_type"
	ColThumbnailFileSize  = "file_size"
	ColThumbnailDimension = "dimension"
)

// ============================================================
// BookMetadataAggregation 表列名
// ============================================================
const (
	ColBookMetadataAggregationReleaseDate   = "release_date"
	ColBookMetadataAggregationSummary       = "summary"
	ColBookMetadataAggregationSummaryNumber = "summary_number"
)

// ============================================================
// BookMetadataAggregationAuthor 表列名
// ============================================================
const (
	ColBookMetadataAggregationAuthorName = "name"
	ColBookMetadataAggregationAuthorRole = "role"
)

// ============================================================
// BookMetadataAggregationTag 表列名
// ============================================================
const (
	ColBookMetadataAggregationTagTag = "tag"
)

// ============================================================
// ApiKey 表列名
// ============================================================
const (
	ColApiKeyKey              = "key"
	ColApiKeyComment          = "comment"
	ColApiKeyLastModifiedDate = "last_modified_date"
)

// ============================================================
// ServerSettings 表列名
// ============================================================
const (
	ColServerSettingsKey   = "key"
	ColServerSettingsValue = "value"
)

// ============================================================
// ClientSettings 表列名
// ============================================================
const (
	ColClientSettingsKey               = "key"
	ColClientSettingsValue             = "value"
	ColClientSettingsAllowUnauthorized = "allow_unauthorized"
)
