package dto

import (
	"encoding/json"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
)

// ============================================================
// Series DTOs
// ============================================================

// SeriesDTO 系列 DTO - 完全匹配原版 Kotlin SeriesDto
type SeriesDTO struct {
	ID                   string                     `json:"id"`
	LibraryID            string                     `json:"libraryId"`
	Name                 string                     `json:"name"`
	URL                  string                     `json:"url"`
	Created              UTCTime                    `json:"created"`
	LastModified         UTCTime                    `json:"lastModified"`
	FileLastModified     UTCTime                    `json:"fileLastModified"`
	BooksCount           int                        `json:"booksCount"`
	BooksReadCount       int                        `json:"booksReadCount"`
	BooksUnreadCount     int                        `json:"booksUnreadCount"`
	BooksInProgressCount int                        `json:"booksInProgressCount"`
	Metadata             SeriesMetadataDTO          `json:"metadata"`
	BooksMetadata        BookMetadataAggregationDTO `json:"booksMetadata"`
	Deleted              bool                       `json:"deleted"`
	Oneshot              bool                       `json:"oneshot"`
}

// RestrictUrl 限制 URL 显示（非管理员隐藏 URL）
// 匹配 Java: fun SeriesDto.restrictUrl(restrict: Boolean) = if (restrict) copy(url = "") else this
func (s SeriesDTO) RestrictUrl(restrict bool) SeriesDTO {
	if restrict {
		s.URL = ""
	}
	return s
}

// SeriesMetadataDTO 系列元数据 DTO - 完全匹配原版
type SeriesMetadataDTO struct {
	Status               string              `json:"status"`
	StatusLock           bool                `json:"statusLock"`
	Title                string              `json:"title"`
	TitleLock            bool                `json:"titleLock"`
	TitleSort            string              `json:"titleSort"`
	TitleSortLock        bool                `json:"titleSortLock"`
	Summary              string              `json:"summary"`
	SummaryLock          bool                `json:"summaryLock"`
	ReadingDirection     string              `json:"readingDirection"`
	ReadingDirectionLock bool                `json:"readingDirectionLock"`
	Publisher            string              `json:"publisher"`
	PublisherLock        bool                `json:"publisherLock"`
	AgeRating            *int                `json:"ageRating"`
	AgeRatingLock        bool                `json:"ageRatingLock"`
	Language             string              `json:"language"`
	LanguageLock         bool                `json:"languageLock"`
	Genres               []string            `json:"genres"`
	GenresLock           bool                `json:"genresLock"`
	Tags                 []string            `json:"tags"`
	TagsLock             bool                `json:"tagsLock"`
	TotalBookCount       *int                `json:"totalBookCount"`
	TotalBookCountLock   bool                `json:"totalBookCountLock"`
	SharingLabels        []string            `json:"sharingLabels"`
	SharingLabelsLock    bool                `json:"sharingLabelsLock"`
	Links                []WebLinkDTO        `json:"links"`
	LinksLock            bool                `json:"linksLock"`
	AlternateTitles      []AlternateTitleDTO `json:"alternateTitles"`
	AlternateTitlesLock  bool                `json:"alternateTitlesLock"`
	Created              UTCTime             `json:"created"`
	LastModified         UTCTime             `json:"lastModified"`
}

// BookMetadataAggregationDTO 书籍元数据聚合 DTO
type BookMetadataAggregationDTO struct {
	Authors       []AuthorDTO `json:"authors"`
	Tags          []string    `json:"tags"`
	ReleaseDate   *string     `json:"releaseDate"`
	Summary       string      `json:"summary"`
	SummaryNumber string      `json:"summaryNumber"`
	Created       UTCTime     `json:"created"`
	LastModified  UTCTime     `json:"lastModified"`
}

// AlternateTitleDTO 备用标题 DTO
type AlternateTitleDTO struct {
	Label string `json:"label"`
	Title string `json:"title"`
}

// SeriesMetaDTO 系列元数据简化 DTO (保留兼容性)
type SeriesMetaDTO = SeriesMetadataDTO

// ============================================================
// Series 转换函数
// ============================================================

// ToSeriesDTO 转换为系列 DTO
func ToSeriesDTO(series *model.Series) SeriesDTO {
	dto := SeriesDTO{
		ID:               series.ID,
		LibraryID:        series.LibraryID,
		Name:             series.Name,
		URL:              series.URL,
		Created:          UTCTime(series.CreatedAt),
		LastModified:     UTCTime(series.UpdatedAt),
		FileLastModified: UTCTime(series.FileLastModified),
		BooksCount:       series.BookCount,
		// 阅读进度需要用户上下文（userID），此函数不具备该上下文
		// 需要阅读进度时，应使用 SeriesDtoRepository.FindByIDOrNull 等方法
		// 它们通过 addReadProgressSelect 实现了完整的阅读进度计算
		BooksReadCount:       0,
		BooksUnreadCount:     series.BookCount,
		BooksInProgressCount: 0,
		Deleted:              series.DeletedDate != nil,
		Oneshot:              series.OneShot,
	}

	// 如果 series.Metadata 存在，使用它
	if series.Metadata != nil {
		dto.Metadata = ToSeriesMetadataDTO(series.Metadata)
	} else {
		// 填充默认元数据
		dto.Metadata = SeriesMetadataDTO{
			Status:          string(model.SeriesStatusOngoing),
			Title:           series.Name,
			TitleSort:       series.Name,
			Genres:          []string{},
			Tags:            []string{},
			SharingLabels:   []string{},
			Links:           []WebLinkDTO{},
			AlternateTitles: []AlternateTitleDTO{},
			Created:         UTCTime(series.CreatedAt),
			LastModified:    UTCTime(series.UpdatedAt),
		}
	}

	dto.BooksMetadata = BookMetadataAggregationDTO{
		Authors:      []AuthorDTO{},
		Tags:         []string{},
		Created:      UTCTime(series.CreatedAt),
		LastModified: UTCTime(series.UpdatedAt),
	}

	return dto
}

// ToSeriesDTOWithMetadata 转换为系列 DTO (包含元数据)
func ToSeriesDTOWithMetadata(series *model.Series, metadata *model.SeriesMetadata) SeriesDTO {
	dto := ToSeriesDTO(series)

	if metadata != nil {
		dto.Metadata = SeriesMetadataDTO{
			Status:               string(metadata.Status),
			StatusLock:           metadata.StatusLock,
			Title:                metadata.Title,
			TitleLock:            metadata.TitleLock,
			TitleSort:            metadata.TitleSort,
			TitleSortLock:        metadata.TitleSortLock,
			Summary:              metadata.Summary,
			SummaryLock:          metadata.SummaryLock,
			ReadingDirection:     string(metadata.ReadingDirection),
			ReadingDirectionLock: metadata.ReadingDirectionLock,
			Publisher:            metadata.Publisher,
			PublisherLock:        metadata.PublisherLock,
			AgeRating:            metadata.AgeRating,
			AgeRatingLock:        metadata.AgeRatingLock,
			Language:             metadata.Language,
			LanguageLock:         metadata.LanguageLock,
			Genres:               metadata.Genres,
			GenresLock:           metadata.GenresLock,
			Tags:                 metadata.Tags,
			TagsLock:             metadata.TagsLock,
			TotalBookCount:       metadata.TotalBookCount,
			TotalBookCountLock:   metadata.TotalBookCountLock,
			SharingLabels:        metadata.SharingLabels,
			SharingLabelsLock:    metadata.SharingLabelsLock,
			Links:                []WebLinkDTO{},
			LinksLock:            metadata.LinksLock,
			AlternateTitles:      []AlternateTitleDTO{},
			AlternateTitlesLock:  metadata.AlternateTitlesLock,
			Created:              UTCTime(metadata.CreatedAt),
			LastModified:         UTCTime(metadata.UpdatedAt),
		}

		// 确保 slices 不为 nil
		if dto.Metadata.Genres == nil {
			dto.Metadata.Genres = []string{}
		}
		if dto.Metadata.Tags == nil {
			dto.Metadata.Tags = []string{}
		}
		if dto.Metadata.SharingLabels == nil {
			dto.Metadata.SharingLabels = []string{}
		}
	}

	return dto
}

// ToSeriesDTOList 转换为系列 DTO 列表
func ToSeriesDTOList(seriesList []*model.Series) []SeriesDTO {
	result := make([]SeriesDTO, len(seriesList))
	for i, s := range seriesList {
		result[i] = ToSeriesDTO(s)
	}
	return result
}

// ToSeriesDTOListFromRepository 将仓库 SeriesDTO 列表转换为 API SeriesDTO 列表
func ToSeriesDTOListFromRepository(series []repository.SeriesDTO) []SeriesDTO {
	dtos := make([]SeriesDTO, len(series))
	for i := range series {
		dtos[i] = ToSeriesDTOFromRepo(&series[i])
	}
	return dtos
}

// ToSeriesDTOFromRepo 从仓库 SeriesDTO 转换为 API SeriesDTO
func ToSeriesDTOFromRepo(repoDTO *repository.SeriesDTO) SeriesDTO {
	created, _ := time.Parse(time.RFC3339, repoDTO.CreatedAt)
	updated, _ := time.Parse(time.RFC3339, repoDTO.UpdatedAt)
	fileLastModified, _ := time.Parse(time.RFC3339, repoDTO.FileLastModified)
	metaCreated, _ := time.Parse(time.RFC3339, repoDTO.MetadataCreatedAt)
	metaUpdated, _ := time.Parse(time.RFC3339, repoDTO.MetadataUpdatedAt)
	booksMetaCreated, err := time.Parse(time.RFC3339, repoDTO.BooksMetadataCreatedAt)
	if err != nil || booksMetaCreated.IsZero() {
		booksMetaCreated = created
	}

	booksMetaUpdated, err := time.Parse(time.RFC3339, repoDTO.BooksMetadataUpdatedAt)
	if err != nil || booksMetaUpdated.IsZero() {
		booksMetaUpdated = updated
	}

	// 确保 slices 不为 nil
	genres := repoDTO.Genres
	if genres == nil {
		genres = []string{}
	}
	tags := repoDTO.Tags
	if tags == nil {
		tags = []string{}
	}
	sharingLabels := repoDTO.SharingLabels
	if sharingLabels == nil {
		sharingLabels = []string{}
	}
	booksMetaTags := repoDTO.BooksMetadataTags
	if booksMetaTags == nil {
		booksMetaTags = []string{}
	}

	// 转换 authors
	var authors []AuthorDTO
	for _, a := range repoDTO.BooksMetadataAuthors {
		authors = append(authors, AuthorDTO{Name: a.Name, Role: a.Role})
	}
	if authors == nil {
		authors = []AuthorDTO{}
	}

	return SeriesDTO{
		ID:                   repoDTO.ID,
		LibraryID:            repoDTO.LibraryID,
		Name:                 repoDTO.Name,
		URL:                  repoDTO.URL,
		Created:              UTCTime(created),
		LastModified:         UTCTime(updated),
		FileLastModified:     UTCTime(fileLastModified),
		BooksCount:           repoDTO.BookCount,
		BooksReadCount:       repoDTO.BooksReadCount,
		BooksUnreadCount:     repoDTO.BooksUnreadCount,
		BooksInProgressCount: repoDTO.BooksInProgressCount,
		Deleted:              repoDTO.Deleted,
		Oneshot:              repoDTO.OneShot,
		Metadata: SeriesMetadataDTO{
			Status:               repoDTO.Status,
			StatusLock:           repoDTO.StatusLock,
			Title:                repoDTO.Title,
			TitleLock:            repoDTO.TitleLock,
			TitleSort:            repoDTO.TitleSort,
			TitleSortLock:        repoDTO.TitleSortLock,
			Summary:              repoDTO.Summary,
			SummaryLock:          repoDTO.SummaryLock,
			ReadingDirection:     repoDTO.ReadingDirection,
			ReadingDirectionLock: repoDTO.ReadingDirectionLock,
			Publisher:            repoDTO.Publisher,
			PublisherLock:        repoDTO.PublisherLock,
			AgeRating:            repoDTO.AgeRating,
			AgeRatingLock:        repoDTO.AgeRatingLock,
			Language:             repoDTO.Language,
			LanguageLock:         repoDTO.LanguageLock,
			Genres:               genres,
			GenresLock:           repoDTO.GenresLock,
			Tags:                 tags,
			TagsLock:             repoDTO.TagsLock,
			TotalBookCount:       repoDTO.TotalBookCount,
			TotalBookCountLock:   repoDTO.TotalBookCountLock,
			SharingLabels:        sharingLabels,
			SharingLabelsLock:    repoDTO.SharingLabelsLock,
			Links:                []WebLinkDTO{},
			LinksLock:            repoDTO.LinksLock,
			AlternateTitles:      []AlternateTitleDTO{},
			AlternateTitlesLock:  repoDTO.AlternateTitlesLock,
			Created:              UTCTime(metaCreated),
			LastModified:         UTCTime(metaUpdated),
		},
		BooksMetadata: BookMetadataAggregationDTO{
			Authors:       authors,
			Tags:          booksMetaTags,
			ReleaseDate:   nilIfEmpty(repoDTO.BooksMetadataReleaseDate),
			Summary:       repoDTO.BooksMetadataSummary,
			SummaryNumber: repoDTO.BooksMetadataSummaryNumber,
			Created:       UTCTime(booksMetaCreated),
			LastModified:  UTCTime(booksMetaUpdated),
		},
	}
}

// ToSeriesMetadataDTO 转换 SeriesMetadata 为 DTO
func ToSeriesMetadataDTO(m *model.SeriesMetadata) SeriesMetadataDTO {
	if m == nil {
		return SeriesMetadataDTO{
			Genres:          []string{},
			Tags:            []string{},
			SharingLabels:   []string{},
			Links:           []WebLinkDTO{},
			AlternateTitles: []AlternateTitleDTO{},
		}
	}

	genres := m.Genres
	if genres == nil {
		genres = []string{}
	}
	tags := m.Tags
	if tags == nil {
		tags = []string{}
	}
	sharingLabels := m.SharingLabels
	if sharingLabels == nil {
		sharingLabels = []string{}
	}

	return SeriesMetadataDTO{
		Status:               string(m.Status),
		StatusLock:           m.StatusLock,
		Title:                m.Title,
		TitleLock:            m.TitleLock,
		TitleSort:            m.TitleSort,
		TitleSortLock:        m.TitleSortLock,
		Summary:              m.Summary,
		SummaryLock:          m.SummaryLock,
		ReadingDirection:     string(m.ReadingDirection),
		ReadingDirectionLock: m.ReadingDirectionLock,
		Publisher:            m.Publisher,
		PublisherLock:        m.PublisherLock,
		AgeRating:            m.AgeRating,
		AgeRatingLock:        m.AgeRatingLock,
		Language:             m.Language,
		LanguageLock:         m.LanguageLock,
		Genres:               genres,
		GenresLock:           m.GenresLock,
		Tags:                 tags,
		TagsLock:             m.TagsLock,
		TotalBookCount:       m.TotalBookCount,
		TotalBookCountLock:   m.TotalBookCountLock,
		SharingLabels:        sharingLabels,
		SharingLabelsLock:    m.SharingLabelsLock,
		Links:                []WebLinkDTO{},
		LinksLock:            m.LinksLock,
		AlternateTitles:      []AlternateTitleDTO{},
		AlternateTitlesLock:  m.AlternateTitlesLock,
		Created:              UTCTime(m.CreatedAt),
		LastModified:         UTCTime(m.UpdatedAt),
	}
}

// ============================================================
// Series 更新请求
// ============================================================

// UpdateSeriesMetadataRequest 更新系列元数据请求。
// delta 语义：缺失字段保持原值（上游 komga SeriesMetadataUpdateDto 范式）。
// 值字段与锁字段相互独立——可以只翻锁不改值，也可以只改值（配合自动/手动加锁）。
type UpdateSeriesMetadataRequest struct {
	Status               *string             `json:"status,omitempty"`
	StatusLock           *bool               `json:"statusLock,omitempty"`
	Title                *string             `json:"title,omitempty"`
	TitleLock            *bool               `json:"titleLock,omitempty"`
	TitleSort            *string             `json:"titleSort,omitempty"`
	TitleSortLock        *bool               `json:"titleSortLock,omitempty"`
	Summary              *string             `json:"summary,omitempty"`
	SummaryLock          *bool               `json:"summaryLock,omitempty"`
	ReadingDirection     *string             `json:"readingDirection,omitempty"`
	ReadingDirectionLock *bool               `json:"readingDirectionLock,omitempty"`
	Publisher            *string             `json:"publisher,omitempty"`
	PublisherLock        *bool               `json:"publisherLock,omitempty"`
	AgeRating            *int                `json:"ageRating,omitempty"`
	AgeRatingLock        *bool               `json:"ageRatingLock,omitempty"`
	Language             *string             `json:"language,omitempty"`
	LanguageLock         *bool               `json:"languageLock,omitempty"`
	Genres               []string            `json:"genres,omitempty"`
	GenresLock           *bool               `json:"genresLock,omitempty"`
	Tags                 []string            `json:"tags,omitempty"`
	TagsLock             *bool               `json:"tagsLock,omitempty"`
	TotalBookCount       *int                `json:"totalBookCount,omitempty"`
	TotalBookCountLock   *bool               `json:"totalBookCountLock,omitempty"`
	SharingLabels        []string            `json:"sharingLabels,omitempty"`
	SharingLabelsLock    *bool               `json:"sharingLabelsLock,omitempty"`
	Links                []WebLinkDTO        `json:"links,omitempty"`
	LinksLock            *bool               `json:"linksLock,omitempty"`
	AlternateTitles      []AlternateTitleDTO `json:"alternateTitles,omitempty"`
	AlternateTitlesLock  *bool               `json:"alternateTitlesLock,omitempty"`

	// setFields 记录 JSON 中出现过的键（含显式 null），用于 nullable 字段的清除语义。
	setFields map[string]bool
}

// UnmarshalJSON 除常规解码外记录键存在性——ageRating/totalBookCount 的
// 显式 null 表示清除，与键缺失（保持原值）语义不同。
func (r *UpdateSeriesMetadataRequest) UnmarshalJSON(data []byte) error {
	type alias UpdateSeriesMetadataRequest
	var decoded alias
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	*r = UpdateSeriesMetadataRequest(decoded)
	r.setFields = make(map[string]bool, len(raw))
	for key := range raw {
		r.setFields[key] = true
	}
	return nil
}

// IsSet 报告 JSON 请求中是否出现过该键（无论值是否为 null）。
func (r *UpdateSeriesMetadataRequest) IsSet(field string) bool {
	return r.setFields[field]
}

// ToUpdate 转换为领域 delta 更新。
func (r *UpdateSeriesMetadataRequest) ToUpdate() *model.SeriesMetadataUpdate {
	update := &model.SeriesMetadataUpdate{
		StatusLock:           r.StatusLock,
		TitleLock:            r.TitleLock,
		TitleSortLock:        r.TitleSortLock,
		SummaryLock:          r.SummaryLock,
		ReadingDirectionLock: r.ReadingDirectionLock,
		PublisherLock:        r.PublisherLock,
		AgeRatingLock:        r.AgeRatingLock,
		LanguageLock:         r.LanguageLock,
		GenresLock:           r.GenresLock,
		TagsLock:             r.TagsLock,
		TotalBookCountLock:   r.TotalBookCountLock,
		SharingLabelsLock:    r.SharingLabelsLock,
		LinksLock:            r.LinksLock,
		AlternateTitlesLock:  r.AlternateTitlesLock,
	}
	if r.Status != nil {
		status := model.SeriesStatus(*r.Status)
		update.Status = &status
	}
	update.Title = r.Title
	update.TitleSort = r.TitleSort
	update.Summary = r.Summary
	if r.ReadingDirection != nil {
		direction := model.ReadingDirection(*r.ReadingDirection)
		update.ReadingDirection = &direction
	}
	update.Publisher = r.Publisher
	update.Language = r.Language
	// nullable 数值：键存在但值为 null 表示清除；键缺失则两者皆 nil 不动原值
	if r.IsSet("ageRating") {
		if r.AgeRating == nil {
			update.ClearAgeRating = true
		} else {
			update.AgeRating = r.AgeRating
		}
	}
	if r.IsSet("totalBookCount") {
		if r.TotalBookCount == nil {
			update.ClearTotalBookCount = true
		} else {
			update.TotalBookCount = r.TotalBookCount
		}
	}
	// 切片字段：nil（缺失/显式 null）不动原值，非 nil（含空数组）替换
	update.Genres = r.Genres
	update.Tags = r.Tags
	update.SharingLabels = r.SharingLabels
	if r.Links != nil {
		links := make([]model.WebLink, len(r.Links))
		for i, link := range r.Links {
			links[i] = model.WebLink{Label: link.Label, URL: link.URL}
		}
		update.Links = links
	}
	if r.AlternateTitles != nil {
		titles := make([]model.AlternateTitle, len(r.AlternateTitles))
		for i, title := range r.AlternateTitles {
			titles[i] = model.AlternateTitle{Label: title.Label, Title: title.Title}
		}
		update.AlternateTitles = titles
	}
	return update
}
