package model

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// BookMetadata 书籍元数据
type BookMetadata struct {
	BookID      string     `json:"bookId" db:"book_id"`
	Title       string     `json:"title" db:"title"`
	Number      string     `json:"number" db:"number"`
	NumberSort  float64    `json:"numberSort" db:"number_sort"`
	Summary     string     `json:"summary" db:"summary"`
	ReleaseDate *time.Time `json:"releaseDate,omitempty" db:"release_date"`
	ISBN        string     `json:"isbn" db:"isbn"`

	// Lock 字段
	TitleLock       bool `json:"titleLock" db:"title_lock"`
	NumberLock      bool `json:"numberLock" db:"number_lock"`
	NumberSortLock  bool `json:"numberSortLock" db:"number_sort_lock"`
	SummaryLock     bool `json:"summaryLock" db:"summary_lock"`
	ReleaseDateLock bool `json:"releaseDateLock" db:"release_date_lock"`
	AuthorsLock     bool `json:"authorsLock" db:"authors_lock"`
	TagsLock        bool `json:"tagsLock" db:"tags_lock"`
	ISBNLock        bool `json:"isbnLock" db:"isbn_lock"`
	LinksLock       bool `json:"linksLock" db:"links_lock"`

	// JSON 字段
	Authors Authors     `json:"authors"`
	Tags    StringSlice `json:"tags"`
	Links   WebLinks    `json:"links"`

	// 时间戳
	CreatedAt time.Time `json:"createdAt" db:"created_at"`
	UpdatedAt time.Time `json:"updatedAt" db:"updated_at"`
}

func applyNonEmptyString(src string, dst *string) {
	if src != "" {
		*dst = src
	}
}

func applyTrueBool(src bool, dst *bool) {
	if src {
		*dst = true
	}
}

func applyNonZeroFloat64(src float64, dst *float64) {
	if src != 0 {
		*dst = src
	}
}

func applyTimeIfPresent(src *time.Time, dst **time.Time) {
	if src != nil {
		*dst = src
	}
}

func applyAuthorsIfPresent(src Authors, dst *Authors) {
	if src != nil {
		*dst = src
	}
}

func applyTagsIfPresent(src StringSlice, dst *StringSlice) {
	if src != nil {
		*dst = src
	}
}

func applyLinksIfPresent(src WebLinks, dst *WebLinks) {
	if src != nil {
		*dst = src
	}
}

func applyStringPtr(src *string, dst *string) {
	if src != nil {
		*dst = *src
	}
}

func applyBoolPtr(src *bool, dst *bool) {
	if src != nil {
		*dst = *src
	}
}

func applyFloat64Ptr(src *float64, dst *float64) {
	if src != nil {
		*dst = *src
	}
}

func applyAuthorsSliceIfPresent(src []Author, dst *Authors) {
	if src != nil {
		*dst = src
	}
}

func applyTagsSliceIfPresent(src []string, dst *StringSlice) {
	if src != nil {
		*dst = src
	}
}

func applyLinksSliceIfPresent(src []WebLink, dst *WebLinks) {
	if src != nil {
		*dst = src
	}
}

// Patch 使用传入的 patch 对象更新当前对象（只更新非零值）
func (m *BookMetadata) Patch(patch *BookMetadata) {
	applyNonEmptyString(patch.Title, &m.Title)
	applyTrueBool(patch.TitleLock, &m.TitleLock)
	applyNonEmptyString(patch.Summary, &m.Summary)
	applyTrueBool(patch.SummaryLock, &m.SummaryLock)
	applyNonEmptyString(patch.Number, &m.Number)
	applyTrueBool(patch.NumberLock, &m.NumberLock)
	applyNonZeroFloat64(patch.NumberSort, &m.NumberSort)
	applyTrueBool(patch.NumberSortLock, &m.NumberSortLock)
	applyTimeIfPresent(patch.ReleaseDate, &m.ReleaseDate)
	applyTrueBool(patch.ReleaseDateLock, &m.ReleaseDateLock)
	applyAuthorsIfPresent(patch.Authors, &m.Authors)
	applyTrueBool(patch.AuthorsLock, &m.AuthorsLock)
	applyTagsIfPresent(patch.Tags, &m.Tags)
	applyTrueBool(patch.TagsLock, &m.TagsLock)
	applyNonEmptyString(patch.ISBN, &m.ISBN)
	applyTrueBool(patch.ISBNLock, &m.ISBNLock)
	applyLinksIfPresent(patch.Links, &m.Links)
	applyTrueBool(patch.LinksLock, &m.LinksLock)
}

// BookMetadataPatch 书籍元数据 Patch 操作
// 使用指针字段来区分"未提供"和"空值/false"
type BookMetadataPatch struct {
	Title           *string
	TitleLock       *bool
	Summary         *string
	SummaryLock     *bool
	Number          *string
	NumberLock      *bool
	NumberSort      *float64
	NumberSortLock  *bool
	ReleaseDate     *time.Time
	ReleaseDateLock *bool
	Authors         []Author
	AuthorsLock     *bool
	Tags            []string
	TagsLock        *bool
	ISBN            *string
	ISBNLock        *bool
	Links           []WebLink
	LinksLock       *bool
}

// Apply 应用 patch 到现有元数据
func (p *BookMetadataPatch) Apply(existing *BookMetadata) {
	applyStringPtr(p.Title, &existing.Title)
	applyBoolPtr(p.TitleLock, &existing.TitleLock)
	applyStringPtr(p.Summary, &existing.Summary)
	applyBoolPtr(p.SummaryLock, &existing.SummaryLock)
	applyStringPtr(p.Number, &existing.Number)
	applyBoolPtr(p.NumberLock, &existing.NumberLock)
	applyFloat64Ptr(p.NumberSort, &existing.NumberSort)
	applyBoolPtr(p.NumberSortLock, &existing.NumberSortLock)
	applyTimeIfPresent(p.ReleaseDate, &existing.ReleaseDate)
	applyBoolPtr(p.ReleaseDateLock, &existing.ReleaseDateLock)
	applyAuthorsSliceIfPresent(p.Authors, &existing.Authors)
	applyBoolPtr(p.AuthorsLock, &existing.AuthorsLock)
	applyTagsSliceIfPresent(p.Tags, &existing.Tags)
	applyBoolPtr(p.TagsLock, &existing.TagsLock)
	applyStringPtr(p.ISBN, &existing.ISBN)
	applyBoolPtr(p.ISBNLock, &existing.ISBNLock)
	applyLinksSliceIfPresent(p.Links, &existing.Links)
	applyBoolPtr(p.LinksLock, &existing.LinksLock)
}

// Author 作者
type Author struct {
	Name string `json:"name"`
	Role string `json:"role"`
}

// Authors 作者列表
type Authors []Author

// Value implements driver.Valuer
func (a Authors) Value() (driver.Value, error) {
	if a == nil {
		return json.Marshal([]Author{})
	}
	return json.Marshal(a)
}

// Scan implements sql.Scanner
func (a *Authors) Scan(value interface{}) error {
	if value == nil {
		*a = []Author{}
		return nil
	}
	b, ok := value.([]byte)
	if !ok {
		return errors.New("type assertion to []byte failed")
	}
	return json.Unmarshal(b, &a)
}

// NewAuthor 创建作者（会规范化 name 和 role）
func NewAuthor(name, role string) Author {
	return Author{
		Name: strings.TrimSpace(name),
		Role: strings.ToLower(strings.TrimSpace(role)),
	}
}

// WebLink 网页链接
type WebLink struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}

// WebLinks 网页链接列表
type WebLinks []WebLink

// Value implements driver.Valuer
func (l WebLinks) Value() (driver.Value, error) {
	if l == nil {
		return json.Marshal([]WebLink{})
	}
	return json.Marshal(l)
}

// Scan implements sql.Scanner
func (l *WebLinks) Scan(value interface{}) error {
	if value == nil {
		*l = []WebLink{}
		return nil
	}
	b, ok := value.([]byte)
	if !ok {
		return errors.New("type assertion to []byte failed")
	}
	return json.Unmarshal(b, &l)
}
