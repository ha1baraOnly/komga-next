package model

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
)

// R2Locator Readium2 定位器 (EPUB 阅读位置)
type R2Locator struct {
	Href      string              `json:"href"`
	Type      string              `json:"type"`
	Title     string              `json:"title,omitempty"`
	Locations *R2LocatorLocations `json:"locations,omitempty"`
	Text      *R2LocatorText      `json:"text,omitempty"`
	KoboSpan  string              `json:"koboSpan,omitempty"` // Komga specific, mapping R2Locator to koboSpan
}

// Value implements driver.Valuer
func (l R2Locator) Value() (driver.Value, error) {
	return json.Marshal(l)
}

// Scan implements sql.Scanner
func (l *R2Locator) Scan(value interface{}) error {
	if value == nil {
		return nil
	}
	b, ok := value.([]byte)
	if !ok {
		return errors.New("type assertion to []byte failed")
	}
	return json.Unmarshal(b, &l)
}

// R2Locators Readium2 定位器列表
type R2Locators []R2Locator

// Value implements driver.Valuer
func (l R2Locators) Value() (driver.Value, error) {
	if l == nil {
		return json.Marshal([]R2Locator{})
	}
	return json.Marshal(l)
}

// Scan implements sql.Scanner
func (l *R2Locators) Scan(value interface{}) error {
	if value == nil {
		*l = []R2Locator{}
		return nil
	}
	b, ok := value.([]byte)
	if !ok {
		return errors.New("type assertion to []byte failed")
	}
	return json.Unmarshal(b, &l)
}

// R2LocatorLocations 位置信息
type R2LocatorLocations struct {
	Fragments        StringSlice `json:"fragments,omitempty"`
	Position         *int        `json:"position,omitempty"`
	Progression      *float64    `json:"progression,omitempty"`      // 0-1
	TotalProgression *float64    `json:"totalProgression,omitempty"` // 0-1
}

// R2LocatorText 文本上下文
type R2LocatorText struct {
	Before    string `json:"before,omitempty"`
	Highlight string `json:"highlight,omitempty"`
	After     string `json:"after,omitempty"`
}

// R2Progression Readium2 阅读进度
type R2Progression struct {
	Modified string     `json:"modified"`
	Device   *R2Device  `json:"device,omitempty"`
	Locator  *R2Locator `json:"locator"`
}

// R2Device 设备信息
type R2Device struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// TransientBook 临时书籍 (预览未导入的书籍)
type TransientBook struct {
	ID        string             `json:"id"`
	Name      string             `json:"name"`
	URL       string             `json:"url"`
	FileSize  int64              `json:"fileSize"`
	MediaType string             `json:"mediaType"`
	Pages     []MediaPage        `json:"pages,omitempty"`
	Metadata  *TransientMetadata `json:"metadata,omitempty"`
}

// TransientMetadata 临时元数据
type TransientMetadata struct {
	Title       string   `json:"title,omitempty"`
	Summary     string   `json:"summary,omitempty"`
	Number      string   `json:"number,omitempty"`
	Authors     []Author `json:"authors,omitempty"`
	Tags        []string `json:"tags,omitempty"`
	Publisher   string   `json:"publisher,omitempty"`
	ReleaseDate string   `json:"releaseDate,omitempty"`
	ISBN        string   `json:"isbn,omitempty"`
}

// EpubTocEntry EPUB 目录条目
type EpubTocEntry struct {
	Title    string         `json:"title"`
	Href     string         `json:"href"`
	Children EpubTocEntries `json:"children,omitempty"`
}

// EpubTocEntries EPUB 目录条目列表
type EpubTocEntries []EpubTocEntry

// Value implements driver.Valuer
func (e EpubTocEntries) Value() (driver.Value, error) {
	if e == nil {
		return json.Marshal([]EpubTocEntry{})
	}
	return json.Marshal(e)
}

// Scan implements sql.Scanner
func (e *EpubTocEntries) Scan(value interface{}) error {
	if value == nil {
		*e = []EpubTocEntry{}
		return nil
	}
	b, ok := value.([]byte)
	if !ok {
		return errors.New("type assertion to []byte failed")
	}
	return json.Unmarshal(b, &e)
}

// MylarSeriesMetadata Mylar 系列元数据 (series.json)
type MylarSeriesMetadata struct {
	Type        string `json:"type"`
	Name        string `json:"name"`
	DescURL     string `json:"descriptionURL,omitempty"`
	Description string `json:"description,omitempty"`
	Status      string `json:"status,omitempty"`
	Year        int    `json:"year,omitempty"`
	Volume      *int   `json:"volume,omitempty"`
	ComicImage  string `json:"comicImage,omitempty"`
	Publisher   string `json:"publisher,omitempty"`
	Booktype    string `json:"bookType,omitempty"`
	AgeRating   string `json:"ageRating,omitempty"`
	ComicID     int    `json:"comicID,omitempty"`
	TotalIssues int    `json:"totalIssues,omitempty"`
}

// KoreaderProgress KOReader 阅读进度
type KoreaderProgress struct {
	Document string `json:"document"`
	Progress string `json:"progress"`
	Device   string `json:"device,omitempty"`
	DeviceID string `json:"device_id,omitempty"`
}
