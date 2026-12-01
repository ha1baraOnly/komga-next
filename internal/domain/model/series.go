package model

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"time"

	"strings"

	"github.com/ha1baraOnly/komga-next/pkg/utils"
	"github.com/ha1baraOnly/komga-next/pkg/validation"
)

// SeriesStatus 系列状态枚举
type SeriesStatus string

const (
	SeriesStatusOngoing   SeriesStatus = "ONGOING"
	SeriesStatusEnded     SeriesStatus = "ENDED"
	SeriesStatusAbandoned SeriesStatus = "ABANDONED"
	SeriesStatusHiatus    SeriesStatus = "HIATUS"
)

// ReadingDirection 阅读方向枚举
type ReadingDirection string

const (
	ReadingDirectionLeftToRight ReadingDirection = "LEFT_TO_RIGHT"
	ReadingDirectionRightToLeft ReadingDirection = "RIGHT_TO_LEFT"
	ReadingDirectionVertical    ReadingDirection = "VERTICAL"
	ReadingDirectionWebtoon     ReadingDirection = "WEBTOON"
)

// Series 系列实体
type Series struct {
	ID               string     `json:"id" db:"id"`
	LibraryID        string     `json:"libraryId" db:"library_id"`
	Name             string     `json:"name" db:"name"`
	URL              string     `json:"url" db:"url"`
	FileLastModified time.Time  `json:"fileLastModified" db:"file_last_modified"`
	BookCount        int        `json:"bookCount" db:"book_count"`
	DeletedDate      *time.Time `json:"deletedDate,omitempty" db:"deleted_date"`
	OneShot          bool       `json:"oneShot" db:"one_shot"`

	// 关联
	Library  *Library        `json:"library,omitempty"`
	Metadata *SeriesMetadata `json:"metadata,omitempty"`
	Books    []Book          `json:"books,omitempty"`

	// 时间戳
	CreatedAt time.Time `json:"createdAt" db:"created_at"`
	UpdatedAt time.Time `json:"updatedAt" db:"updated_at"`
}

// Path 获取系列本地路径（必须是绝对路径）
func (s *Series) Path() string {
	return s.URL
}

// SeriesMetadata 系列元数据
type SeriesMetadata struct {
	SeriesID         string           `json:"seriesId" db:"series_id"`
	Title            string           `json:"title" db:"title"`
	TitleSort        string           `json:"titleSort" db:"title_sort"`
	Status           SeriesStatus     `json:"status" db:"status"`
	ReadingDirection ReadingDirection `json:"readingDirection" db:"reading_direction"`
	Summary          string           `json:"summary" db:"summary"`
	Publisher        string           `json:"publisher" db:"publisher"`
	AgeRating        *int             `json:"ageRating,omitempty" db:"age_rating"`
	Language         string           `json:"language" db:"language"`
	TotalBookCount   *int             `json:"totalBookCount,omitempty" db:"total_book_count"`

	// Lock 字段
	TitleLock            bool `json:"titleLock" db:"title_lock"`
	TitleSortLock        bool `json:"titleSortLock" db:"title_sort_lock"`
	StatusLock           bool `json:"statusLock" db:"status_lock"`
	ReadingDirectionLock bool `json:"readingDirectionLock" db:"reading_direction_lock"`
	SummaryLock          bool `json:"summaryLock" db:"summary_lock"`
	PublisherLock        bool `json:"publisherLock" db:"publisher_lock"`
	AgeRatingLock        bool `json:"ageRatingLock" db:"age_rating_lock"`
	LanguageLock         bool `json:"languageLock" db:"language_lock"`
	GenresLock           bool `json:"genresLock" db:"genres_lock"`
	TagsLock             bool `json:"tagsLock" db:"tags_lock"`
	TotalBookCountLock   bool `json:"totalBookCountLock" db:"total_book_count_lock"`
	SharingLabelsLock    bool `json:"sharingLabelsLock" db:"sharing_labels_lock"`
	LinksLock            bool `json:"linksLock" db:"links_lock"`
	AlternateTitlesLock  bool `json:"alternateTitlesLock" db:"alternate_titles_lock"`

	// JSON 字段
	Genres          StringSlice     `json:"genres" db:"genres"`
	Tags            StringSlice     `json:"tags" db:"tags"`
	SharingLabels   StringSlice     `json:"sharingLabels" db:"sharing_labels"`
	Links           WebLinks        `json:"links" db:"links"`
	AlternateTitles AlternateTitles `json:"alternateTitles" db:"alternate_titles"`

	// 时间戳
	CreatedAt time.Time `json:"createdAt" db:"created_at"`
	UpdatedAt time.Time `json:"updatedAt" db:"updated_at"`
}

// Sanitize 净化数据
func (m *SeriesMetadata) Sanitize() {
	m.Title = strings.TrimSpace(m.Title)
	m.TitleSort = strings.TrimSpace(m.TitleSort)
	m.Summary = strings.TrimSpace(m.Summary)
	m.Publisher = strings.TrimSpace(m.Publisher)
	m.Language = validation.NormalizeBCP47(strings.TrimSpace(m.Language))

	m.Genres = utils.Unique(utils.Filter(utils.Map(m.Genres, utils.LowerNotBlank), utils.IsNotBlank))
	m.Tags = utils.Unique(utils.Filter(utils.Map(m.Tags, utils.LowerNotBlank), utils.IsNotBlank))
	m.SharingLabels = utils.Unique(utils.Filter(utils.Map(m.SharingLabels, utils.LowerNotBlank), utils.IsNotBlank))
}

// AlternateTitle 备选标题
type AlternateTitle struct {
	Label string `json:"label"`
	Title string `json:"title"`
}

// AlternateTitles 备选标题列表
type AlternateTitles []AlternateTitle

// Value implements driver.Valuer
func (t AlternateTitles) Value() (driver.Value, error) {
	if t == nil {
		return json.Marshal([]AlternateTitle{})
	}
	return json.Marshal(t)
}

// Scan implements sql.Scanner
func (t *AlternateTitles) Scan(value interface{}) error {
	if value == nil {
		*t = []AlternateTitle{}
		return nil
	}
	b, ok := value.([]byte)
	if !ok {
		return errors.New("type assertion to []byte failed")
	}
	return json.Unmarshal(b, &t)
}

// BookMetadataAggregation 书籍元数据聚合（系列级别）
// 用于存储从该系列所有书籍中聚合的元数据
type BookMetadataAggregation struct {
	SeriesID      string     `json:"seriesId" db:"series_id"`
	ReleaseDate   *time.Time `json:"releaseDate,omitempty" db:"release_date"`
	Summary       string     `json:"summary" db:"summary"`
	SummaryNumber string     `json:"summaryNumber" db:"summary_number"`

	// 关联数据（存储在单独的表中）
	Authors Authors     `json:"authors"`
	Tags    StringSlice `json:"tags"`

	// 时间戳
	CreatedAt time.Time `json:"createdAt" db:"created_at"`
	UpdatedAt time.Time `json:"updatedAt" db:"updated_at"`
}

// BookMetadataAggregationAuthor 书籍元数据聚合作者（关联表）
type BookMetadataAggregationAuthor struct {
	SeriesID string `json:"seriesId" db:"series_id"`
	Name     string `json:"name" db:"name"`
	Role     string `json:"role" db:"role"`
}

// BookMetadataAggregationTag 书籍元数据聚合标签（关联表）
type BookMetadataAggregationTag struct {
	SeriesID string `json:"seriesId" db:"series_id"`
	Tag      string `json:"tag" db:"tag"`
}
