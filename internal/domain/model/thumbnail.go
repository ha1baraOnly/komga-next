package model

import (
	"time"
)

// ThumbnailType 缩略图类型
type ThumbnailType string

const (
	ThumbnailTypeGenerated    ThumbnailType = "GENERATED"
	ThumbnailTypeSidecar      ThumbnailType = "SIDECAR"
	ThumbnailTypeUserUploaded ThumbnailType = "USER_UPLOADED"
)

// ThumbnailBookType 书籍缩略图类型 (与原版对应)
type ThumbnailBookType string

const (
	ThumbnailBookTypeGenerated    ThumbnailBookType = "GENERATED"
	ThumbnailBookTypeSidecar      ThumbnailBookType = "SIDECAR"
	ThumbnailBookTypeUserUploaded ThumbnailBookType = "USER_UPLOADED"
)

// ThumbnailSeriesType 系列缩略图类型 (原版没有GENERATED)
type ThumbnailSeriesType string

const (
	ThumbnailSeriesTypeSidecar      ThumbnailSeriesType = "SIDECAR"
	ThumbnailSeriesTypeUserUploaded ThumbnailSeriesType = "USER_UPLOADED"
)

// ThumbnailCollectionType 合集缩略图类型 (原版只有USER_UPLOADED)
type ThumbnailCollectionType string

const (
	ThumbnailCollectionTypeUserUploaded ThumbnailCollectionType = "USER_UPLOADED"
)

// ThumbnailReadListType 阅读列表缩略图类型 (原版只有USER_UPLOADED)
type ThumbnailReadListType string

const (
	ThumbnailReadListTypeUserUploaded ThumbnailReadListType = "USER_UPLOADED"
)

// ThumbnailBook 书籍缩略图
type ThumbnailBook struct {
	ID        string            `json:"id" db:"id"`
	BookID    string            `json:"bookId" db:"book_id"`
	Thumbnail []byte            `json:"-" db:"thumbnail"`
	URL       *string           `json:"url,omitempty" db:"url"`
	Selected  bool              `json:"selected" db:"selected"`
	Type      ThumbnailBookType `json:"type" db:"type"`
	MediaType string            `json:"mediaType" db:"media_type"`
	FileSize  int64             `json:"fileSize" db:"file_size"`
	Dimension Dimension         `json:"dimension" db:"dimension"`

	// 时间戳
	CreatedAt time.Time `json:"createdAt" db:"created_at"`
	UpdatedAt time.Time `json:"updatedAt" db:"updated_at"`
}

// ThumbnailSeries 系列缩略图
type ThumbnailSeries struct {
	ID        string              `json:"id" db:"id"`
	SeriesID  string              `json:"seriesId" db:"series_id"`
	Thumbnail []byte              `json:"-" db:"thumbnail"`
	URL       *string             `json:"url,omitempty" db:"url"`
	Selected  bool                `json:"selected" db:"selected"`
	Type      ThumbnailSeriesType `json:"type" db:"type"`
	MediaType string              `json:"mediaType" db:"media_type"`
	FileSize  int64               `json:"fileSize" db:"file_size"`
	Dimension Dimension           `json:"dimension" db:"dimension"`

	// 时间戳
	CreatedAt time.Time `json:"createdAt" db:"created_at"`
	UpdatedAt time.Time `json:"updatedAt" db:"updated_at"`
}

// ThumbnailCollection 合集缩略图
type ThumbnailCollection struct {
	ID           string                  `json:"id" db:"id"`
	CollectionID string                  `json:"collectionId" db:"collection_id"`
	Thumbnail    []byte                  `json:"-" db:"thumbnail"`
	URL          *string                 `json:"url,omitempty" db:"url"`
	Selected     bool                    `json:"selected" db:"selected"`
	Type         ThumbnailCollectionType `json:"type" db:"type"`
	MediaType    string                  `json:"mediaType" db:"media_type"`
	FileSize     int64                   `json:"fileSize" db:"file_size"`
	Dimension    Dimension               `json:"dimension" db:"dimension"`

	// 时间戳
	CreatedAt time.Time `json:"createdAt" db:"created_at"`
	UpdatedAt time.Time `json:"updatedAt" db:"updated_at"`
}

// ThumbnailReadList 阅读列表缩略图
type ThumbnailReadList struct {
	ID         string                `json:"id" db:"id"`
	ReadListID string                `json:"readListId" db:"readlist_id"`
	Thumbnail  []byte                `json:"-" db:"thumbnail"`
	URL        *string               `json:"url,omitempty" db:"url"`
	Selected   bool                  `json:"selected" db:"selected"`
	Type       ThumbnailReadListType `json:"type" db:"type"`
	MediaType  string                `json:"mediaType" db:"media_type"`
	FileSize   int64                 `json:"fileSize" db:"file_size"`
	Dimension  Dimension             `json:"dimension" db:"dimension"`

	// 时间戳
	CreatedAt time.Time `json:"createdAt" db:"created_at"`
	UpdatedAt time.Time `json:"updatedAt" db:"updated_at"`
}
