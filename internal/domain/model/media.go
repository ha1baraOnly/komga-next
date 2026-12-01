package model

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"time"
)

// MediaStatus 媒体状态枚举
type MediaStatus string

const (
	MediaStatusUnknown     MediaStatus = "UNKNOWN"
	MediaStatusReady       MediaStatus = "READY"
	MediaStatusUnsupported MediaStatus = "UNSUPPORTED"
	MediaStatusError       MediaStatus = "ERROR"
	MediaStatusOutdated    MediaStatus = "OUTDATED"
)

// Media 媒体信息
type Media struct {
	BookID               string      `json:"bookId" db:"book_id"`
	Status               MediaStatus `json:"status" db:"status"`
	MediaType            string      `json:"mediaType" db:"media_type"`
	PageCount            int         `json:"pageCount" db:"page_count"`
	Comment              string      `json:"comment" db:"comment"`
	EpubDivinaCompatible bool        `json:"epubDivinaCompatible" db:"epub_divina_compatible"`
	EpubIsKepub          bool        `json:"epubIsKepub" db:"epub_is_kepub"`

	// JSON 字段
	Pages MediaPages `json:"pages" db:"pages"`
	Files MediaFiles `json:"files" db:"files"`

	// Extension (EPUB specific)
	Extension *MediaExtensionEpub `json:"extension,omitempty"`

	// 时间戳
	CreatedAt time.Time `json:"createdAt" db:"created_at"`
	UpdatedAt time.Time `json:"updatedAt" db:"updated_at"`
}

// MediaPages 媒体页面列表
type MediaPages []MediaPage

// Value implements driver.Valuer
func (p MediaPages) Value() (driver.Value, error) {
	if p == nil {
		return json.Marshal([]MediaPage{})
	}
	return json.Marshal(p)
}

// Scan implements sql.Scanner
func (p *MediaPages) Scan(value interface{}) error {
	if value == nil {
		*p = []MediaPage{}
		return nil
	}
	b, ok := value.([]byte)
	if !ok {
		return errors.New("type assertion to []byte failed")
	}
	return json.Unmarshal(b, &p)
}

// MediaFiles 媒体文件列表
type MediaFiles []MediaFile

// Value implements driver.Valuer
func (f MediaFiles) Value() (driver.Value, error) {
	if f == nil {
		return json.Marshal([]MediaFile{})
	}
	return json.Marshal(f)
}

// Scan implements sql.Scanner
func (f *MediaFiles) Scan(value interface{}) error {
	if value == nil {
		*f = []MediaFile{}
		return nil
	}
	b, ok := value.([]byte)
	if !ok {
		return errors.New("type assertion to []byte failed")
	}
	return json.Unmarshal(b, &f)
}

// MediaPage 媒体页面
type MediaPage struct {
	FileName  string `json:"fileName"`
	MediaType string `json:"mediaType"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
	FileSize  int64  `json:"fileSize"`
	FileHash  string `json:"fileHash,omitempty"`
}

// MediaFile 媒体文件（容器内文件）
type MediaFile struct {
	FileName  string `json:"fileName"`
	MediaType string `json:"mediaType"`
	FileSize  int64  `json:"fileSize"`
	SubType   string `json:"subType,omitempty"`
}

const (
	MediaFileSubTypeEpubPage  = "EPUB_PAGE"
	MediaFileSubTypeEpubAsset = "EPUB_ASSET"
)

// Dimension 尺寸
type Dimension struct {
	Width  int `json:"width"`
	Height int `json:"height"`
}

// Value implements driver.Valuer
func (d Dimension) Value() (driver.Value, error) {
	return json.Marshal(d)
}

// Scan implements sql.Scanner
func (d *Dimension) Scan(value interface{}) error {
	if value == nil {
		d.Width, d.Height = 0, 0
		return nil
	}
	b, ok := value.([]byte)
	if !ok {
		return errors.New("type assertion to []byte failed")
	}
	return json.Unmarshal(b, &d)
}

// MediaExtension 媒体扩展接口
type MediaExtension interface {
	isMediaExtension()
}

// MediaExtensionEpub EPUB媒体扩展信息
type MediaExtensionEpub struct {
	BookID        string         `json:"bookId" db:"book_id"`
	TOC           EpubTocEntries `json:"toc" db:"toc"`
	Landmarks     EpubTocEntries `json:"landmarks" db:"landmarks"`
	PageList      EpubTocEntries `json:"pageList" db:"page_list"`
	IsFixedLayout bool           `json:"isFixedLayout" db:"is_fixed_layout"`
	Positions     R2Locators     `json:"positions" db:"positions"`
}

// Value implements driver.Valuer
func (e MediaExtensionEpub) Value() (driver.Value, error) {
	return json.Marshal(e)
}

// Scan implements sql.Scanner
func (e *MediaExtensionEpub) Scan(value interface{}) error {
	if value == nil {
		return nil
	}
	b, ok := value.([]byte)
	if !ok {
		return errors.New("type assertion to []byte failed")
	}
	return json.Unmarshal(b, &e)
}

// isMediaExtension 实现 MediaExtension 接口
func (MediaExtensionEpub) isMediaExtension() {}
