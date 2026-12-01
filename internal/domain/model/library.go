package model

import (
	"database/sql/driver"
	"errors"
	"time"
)

// ScanInterval 扫描间隔枚举
type ScanInterval string

const (
	ScanIntervalDisabled ScanInterval = "DISABLED"
	ScanIntervalHourly   ScanInterval = "HOURLY"
	ScanIntervalEvery6H  ScanInterval = "EVERY_6H"
	ScanIntervalEvery12H ScanInterval = "EVERY_12H"
	ScanIntervalDaily    ScanInterval = "DAILY"
	ScanIntervalWeekly   ScanInterval = "WEEKLY"
)

// SeriesCover 系列封面选择枚举
type SeriesCover string

const (
	SeriesCoverFirst            SeriesCover = "FIRST"
	SeriesCoverFirstUnreadFirst SeriesCover = "FIRST_UNREAD_OR_FIRST"
	SeriesCoverFirstUnreadLast  SeriesCover = "FIRST_UNREAD_OR_LAST"
	SeriesCoverLast             SeriesCover = "LAST"
)

// HashType 哈希类型枚举
type HashType string

const (
	HashTypeMD5    HashType = "MD5"
	HashTypeSHA256 HashType = "SHA256"
)

// Value implements driver.Valuer
func (s ScanInterval) Value() (driver.Value, error) {
	return string(s), nil
}

// Scan implements sql.Scanner
func (s *ScanInterval) Scan(value interface{}) error {
	if value == nil {
		*s = ""
		return nil
	}
	switch v := value.(type) {
	case []byte:
		*s = ScanInterval(v)
	case string:
		*s = ScanInterval(v)
	default:
		return errors.New("invalid type for ScanInterval")
	}
	return nil
}

// Value implements driver.Valuer
func (s SeriesCover) Value() (driver.Value, error) {
	return string(s), nil
}

// Scan implements sql.Scanner
func (s *SeriesCover) Scan(value interface{}) error {
	if value == nil {
		*s = ""
		return nil
	}
	switch v := value.(type) {
	case []byte:
		*s = SeriesCover(v)
	case string:
		*s = SeriesCover(v)
	default:
		return errors.New("invalid type for SeriesCover")
	}
	return nil
}

// Value implements driver.Valuer
func (h HashType) Value() (driver.Value, error) {
	return string(h), nil
}

// Scan implements sql.Scanner
func (h *HashType) Scan(value interface{}) error {
	if value == nil {
		*h = ""
		return nil
	}
	switch v := value.(type) {
	case []byte:
		*h = HashType(v)
	case string:
		*h = HashType(v)
	default:
		return errors.New("invalid type for HashType")
	}
	return nil
}

// Library 图书馆实体
type Library struct {
	ID   string `json:"id" db:"id"`
	Name string `json:"name" db:"name"`
	Root string `json:"root" db:"root"`

	// 扫描选项
	ImportComicInfoBook               *bool `json:"importComicInfoBook,omitempty" db:"import_comic_info_book"`
	ImportComicInfoSeries             *bool `json:"importComicInfoSeries,omitempty" db:"import_comic_info_series"`
	ImportComicInfoCollection         *bool `json:"importComicInfoCollection,omitempty" db:"import_comic_info_collection"`
	ImportComicInfoReadList           *bool `json:"importComicInfoReadList,omitempty" db:"import_comic_info_read_list"`
	ImportComicInfoSeriesAppendVolume *bool `json:"importComicInfoSeriesAppendVolume,omitempty" db:"import_comic_info_series_append_volume"`
	ImportEpubBook                    *bool `json:"importEpubBook,omitempty" db:"import_epub_book"`
	ImportEpubSeries                  *bool `json:"importEpubSeries,omitempty" db:"import_epub_series"`
	ImportMylarSeries                 *bool `json:"importMylarSeries,omitempty" db:"import_mylar_series"`
	ImportLocalArtwork                *bool `json:"importLocalArtwork,omitempty" db:"import_local_artwork"`
	ImportBarcodeIsbn                 *bool `json:"importBarcodeIsbn,omitempty" db:"import_barcode_isbn"`

	// 扫描配置
	ScanForceModifiedTime *bool         `json:"scanForceModifiedTime,omitempty" db:"scan_force_modified_time"`
	ScanInterval          *ScanInterval `json:"scanInterval,omitempty" db:"scan_interval"`
	ScanOnStartup         *bool         `json:"scanOnStartup,omitempty" db:"scan_on_startup"`
	ScanCbx               *bool         `json:"scanCbx,omitempty" db:"scan_cbx"`
	ScanPdf               *bool         `json:"scanPdf,omitempty" db:"scan_pdf"`
	ScanEpub              *bool         `json:"scanEpub,omitempty" db:"scan_epub"`

	// 排除规则
	ScanDirectoryExclusions StringSlice `json:"scanDirectoryExclusions" db:"scan_directory_exclusions"`

	// 哈希选项
	HashFiles    *bool     `json:"hashFiles,omitempty" db:"hash_files"`
	HashPages    *bool     `json:"hashPages,omitempty" db:"hash_pages"`
	HashKoreader *bool     `json:"hashKoreader,omitempty" db:"hash_koreader"`
	HashType     *HashType `json:"hashType,omitempty" db:"hash_type"`

	// 转换选项
	RepairExtensions    *bool `json:"repairExtensions,omitempty" db:"repair_extensions"`
	ConvertToCbz        *bool `json:"convertToCbz,omitempty" db:"convert_to_cbz"`
	EmptyTrashAfterScan *bool `json:"emptyTrashAfterScan,omitempty" db:"empty_trash_after_scan"`

	// 分析选项
	AnalyzeDimensions *bool `json:"analyzeDimensions,omitempty" db:"analyze_dimensions"`

	// 显示选项
	SeriesCover       *SeriesCover `json:"seriesCover,omitempty" db:"series_cover"`
	OneshotsDirectory *string      `json:"oneshotsDirectory" db:"oneshots_directory"`

	// 状态时间
	UnavailableDate *time.Time `json:"unavailableDate,omitempty" db:"unavailable_date"`

	// 时间戳
	CreatedAt time.Time `json:"createdAt" db:"created_at"`
	UpdatedAt time.Time `json:"updatedAt" db:"updated_at"`
}

// Validate 验证 Library
func (l *Library) Validate() error {
	if l.Name == "" {
		return ErrLibraryNameRequired
	}
	if l.Root == "" {
		return ErrLibraryRootRequired
	}
	return nil
}

// Path 获取库本地路径（必须是绝对路径）
func (l *Library) Path() string {
	return l.Root
}
