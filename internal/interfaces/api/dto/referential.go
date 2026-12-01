package dto

import (
	"bytes"
	"encoding/json"
	"fmt"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

// GroupCountDTO 分组计数 DTO - 匹配 Kotlin GroupCountDto
type GroupCountDTO struct {
	Group string `json:"group"`
	Count int    `json:"count"`
}

// AuthorDTO 作者 DTO - 已在 content.go 定义

// TachiyomiReadProgressDTO Tachiyomi 阅读进度 DTO
type TachiyomiReadProgressDTO struct {
	BooksCount              int `json:"booksCount"`
	BooksReadCount          int `json:"booksReadCount"`
	BooksUnreadCount        int `json:"booksUnreadCount"`
	BooksInProgressCount    int `json:"booksInProgressCount"`
	LastReadContinuousIndex int `json:"lastReadContinuousIndex"`
}

// TachiyomiReadProgressV2DTO Tachiyomi V2 阅读进度 DTO
type TachiyomiReadProgressV2DTO struct {
	BooksCount                   int     `json:"booksCount"`
	BooksReadCount               int     `json:"booksReadCount"`
	BooksUnreadCount             int     `json:"booksUnreadCount"`
	BooksInProgressCount         int     `json:"booksInProgressCount"`
	LastReadContinuousNumberSort float32 `json:"lastReadContinuousNumberSort"`
	MaxNumberSort                float32 `json:"maxNumberSort"`
}

// TachiyomiReadProgressUpdateDTO Tachiyomi V1 阅读进度更新 DTO (用于 ReadList)
type TachiyomiReadProgressUpdateDTO struct {
	LastBookRead int `json:"lastBookRead" binding:"gte=0"`
}

// TachiyomiReadProgressUpdateV2DTO Tachiyomi V2 阅读进度更新 DTO (用于 Series)
type TachiyomiReadProgressUpdateV2DTO struct {
	LastBookNumberSortRead float32 `json:"lastBookNumberSortRead"`
}

// HistoricalEventDTO 历史事件 DTO
type HistoricalEventDTO struct {
	ID         string            `json:"id"`
	Type       string            `json:"type"`
	Timestamp  time.Time         `json:"timestamp"`
	BookID     *string           `json:"bookId"`
	SeriesID   *string           `json:"seriesId"`
	Properties map[string]string `json:"properties"`
}

// SettingMultiSourceDTO 多源设置 DTO
type SettingMultiSourceDTO[T any] struct {
	ConfigurationSource T `json:"configurationSource"`
	DatabaseSource      T `json:"databaseSource"`
	EffectiveValue      T `json:"effectiveValue"`
}

// ThumbnailSizeDTO 缩略图尺寸 DTO - 匹配 Kotlin ThumbnailSizeDto 枚举
type ThumbnailSizeDTO string

const (
	ThumbnailSizeDefault ThumbnailSizeDTO = "DEFAULT"
	ThumbnailSizeMedium  ThumbnailSizeDTO = "MEDIUM"
	ThumbnailSizeLarge   ThumbnailSizeDTO = "LARGE"
	ThumbnailSizeXLarge  ThumbnailSizeDTO = "XLARGE"
)

// SettingsDTO 服务器设置 DTO - 匹配 Kotlin SettingsDto
// 上游 @JsonInclude(NON_NULL)：非管理员公共子集只包含 maxUploadFileSizeBytes，
// 因此全部字段使用指针 + omitempty，未赋值字段不出现在响应中。
type SettingsDTO struct {
	DeleteEmptyCollections *bool                           `json:"deleteEmptyCollections,omitempty"`
	DeleteEmptyReadLists   *bool                           `json:"deleteEmptyReadLists,omitempty"`
	RememberMeDurationDays *int64                          `json:"rememberMeDurationDays,omitempty"`
	ThumbnailSize          *ThumbnailSizeDTO               `json:"thumbnailSize,omitempty"`
	TaskPoolSize           *int                            `json:"taskPoolSize,omitempty"`
	ServerPort             *SettingMultiSourceDTO[*int]    `json:"serverPort,omitempty"`
	ServerContextPath      *SettingMultiSourceDTO[*string] `json:"serverContextPath,omitempty"`
	KoboProxy              *bool                           `json:"koboProxy,omitempty"`
	KoboPort               *int                            `json:"koboPort,omitempty"`
	KepubifyPath           *SettingMultiSourceDTO[*string] `json:"kepubifyPath,omitempty"`
	MaxUploadFileSizeBytes *int64                          `json:"maxUploadFileSizeBytes,omitempty"`
}

// SettingsUpdateDTO 设置更新请求 DTO
// serverPort 可落库（重启后生效）；serverContextPath、koboProxy、koboPort、
// kepubifyPath、renewRememberMeKey 当前不支持，仅在服务端记录日志并文档明示。
type SettingsUpdateDTO struct {
	DeleteEmptyCollections *bool   `json:"deleteEmptyCollections"`
	DeleteEmptyReadLists   *bool   `json:"deleteEmptyReadLists"`
	RememberMeDurationDays *int64  `json:"rememberMeDurationDays"`
	ThumbnailSize          *string `json:"thumbnailSize"`
	TaskPoolSize           *int    `json:"taskPoolSize"`
	ServerPort             *int    `json:"serverPort"`
	RenewRememberMeKey     *bool   `json:"renewRememberMeKey"`
	ServerContextPath      *string `json:"serverContextPath"`
	KoboProxy              *bool   `json:"koboProxy"`
	KoboPort               *int    `json:"koboPort"`
	KepubifyPath           *string `json:"kepubifyPath"`
}

// TaskQueueDTO 任务队列 DTO (用于 /api/v1/tasks)
type TaskQueueDTO struct {
	Count       int64            `json:"count"`
	CountByType map[string]int64 `json:"countByType"`
}

// ActuatorInfoDTO 服务器信息 DTO
type ActuatorInfoDTO struct {
	Git   ActuatorGitDTO   `json:"git"`
	Build ActuatorBuildDTO `json:"build"`
}

// ActuatorGitDTO Git 信息
type ActuatorGitDTO struct {
	Branch string `json:"branch"`
	Commit struct {
		ID   string `json:"id"`
		Time string `json:"time"`
	} `json:"commit"`
}

// ActuatorBuildDTO 构建信息
type ActuatorBuildDTO struct {
	Artifact string `json:"artifact"`
	Name     string `json:"name"`
	Version  string `json:"version"`
	Time     string `json:"time"`
}

// ClientSettingDTO 客户端设置 DTO
type ClientSettingDTO struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// AnnouncementDTO 公告 DTO
type AnnouncementDTO struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Body    string `json:"body"`
	URL     string `json:"url,omitempty"`
	Dismiss bool   `json:"dismiss"`
}

// ReleaseDTO 发布信息 DTO
type ReleaseDTO struct {
	Version   string    `json:"version"`
	URL       string    `json:"url"`
	Published time.Time `json:"published"`
	Body      string    `json:"body"`
	IsNewer   bool      `json:"isNewer"`
}

// FileSystemEntryDTO 文件系统条目 DTO
type FileSystemEntryDTO struct {
	Type string `json:"type"`
	Name string `json:"name"`
	Path string `json:"path"`
}

// OAuth2ProviderDTO OAuth2 提供商 DTO
type OAuth2ProviderDTO struct {
	Name           string `json:"name"`
	RegistrationID string `json:"registrationId"`
}

// R2ProgressionDTO R2 格式阅读进度 DTO
type R2ProgressionDTO struct {
	ReaderProgressConditionDTO
	Modified time.Time     `json:"modified"`
	Device   R2DeviceDTO   `json:"device"`
	Locator  *R2LocatorDTO `json:"locator"`
}

// R2DeviceDTO R2 设备 DTO
type R2DeviceDTO struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// R2LocatorDTO R2 定位器 DTO
type R2LocatorDTO struct {
	HREF      string          `json:"href"`
	Type      string          `json:"type,omitempty"`
	Title     string          `json:"title,omitempty"`
	Locations *R2LocationsDTO `json:"locations,omitempty"`
	Text      *R2TextDTO      `json:"text,omitempty"`
}

// R2FragmentDTO Readium fragment, accepts either a single string or a string array.
type R2FragmentDTO []string

// UnmarshalJSON accepts both:
// - "fragment": "epubcfi(...)"
// - "fragment": ["epubcfi(...)", "..."]
func (f *R2FragmentDTO) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		*f = nil
		return nil
	}

	var single string
	if err := json.Unmarshal(trimmed, &single); err == nil {
		*f = R2FragmentDTO{single}
		return nil
	}

	var list []string
	if err := json.Unmarshal(trimmed, &list); err == nil {
		*f = R2FragmentDTO(list)
		return nil
	}

	return fmt.Errorf("invalid fragment value, expected string or []string")
}

// R2LocationsDTO R2 位置 DTO
type R2LocationsDTO struct {
	Fragment         R2FragmentDTO `json:"fragment,omitempty"`
	Position         *int          `json:"position,omitempty"`
	Progression      *float64      `json:"progression,omitempty"`
	TotalProgression *float64      `json:"totalProgression,omitempty"`
}

// R2TextDTO R2 文本 DTO
type R2TextDTO struct {
	After     *string `json:"after,omitempty"`
	Before    *string `json:"before,omitempty"`
	Highlight *string `json:"highlight,omitempty"`
}

func ToR2ProgressionDTO(progress *model.ReadProgress) *R2ProgressionDTO {
	if progress == nil {
		return nil
	}
	result := &R2ProgressionDTO{
		Modified: progress.ReadDate,
		Device:   R2DeviceDTO{ID: progress.DeviceID, Name: progress.DeviceName},
	}
	if progress.Locator == nil {
		return result
	}
	locator := progress.Locator
	result.Locator = &R2LocatorDTO{HREF: locator.Href, Type: locator.Type, Title: locator.Title}
	if locator.Locations != nil {
		result.Locator.Locations = &R2LocationsDTO{
			Position: locator.Locations.Position, Progression: locator.Locations.Progression,
			TotalProgression: locator.Locations.TotalProgression,
			Fragment:         append(R2FragmentDTO(nil), locator.Locations.Fragments...),
		}
	}
	if locator.Text != nil {
		before, highlight, after := locator.Text.Before, locator.Text.Highlight, locator.Text.After
		result.Locator.Text = &R2TextDTO{Before: &before, Highlight: &highlight, After: &after}
	}
	return result
}

// R2PositionsDTO R2 位置列表 DTO (用于 EPUB 位置)
type R2PositionsDTO struct {
	Total     int             `json:"total"`
	Positions []R2PositionDTO `json:"positions"`
}

// R2PositionDTO R2 单个位置 DTO
type R2PositionDTO struct {
	HREF      string          `json:"href"`
	Type      string          `json:"type,omitempty"`
	Title     string          `json:"title,omitempty"`
	Locations *R2LocationsDTO `json:"locations,omitempty"`
}
