package dto

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
)

// ============================================================
// Book DTOs
// ============================================================

// BookDTO 书籍 DTO - 完全匹配原版 Kotlin BookDto
type BookDTO struct {
	ID               string           `json:"id"`
	SeriesID         string           `json:"seriesId"`
	SeriesTitle      string           `json:"seriesTitle"`
	LibraryID        string           `json:"libraryId"`
	Name             string           `json:"name"`
	URL              string           `json:"url"`
	Number           int              `json:"number"`
	Created          UTCTime          `json:"created"`
	LastModified     UTCTime          `json:"lastModified"`
	FileLastModified UTCTime          `json:"fileLastModified"`
	SizeBytes        int64            `json:"sizeBytes"`
	Size             string           `json:"size"`
	Media            MediaDTO         `json:"media"`
	Metadata         BookMetadataDTO  `json:"metadata"`
	ReadProgress     *ReadProgressDTO `json:"readProgress"`
	Deleted          bool             `json:"deleted"`
	FileHash         string           `json:"fileHash"`
	Oneshot          bool             `json:"oneshot"`
}

// RestrictUrl 限制 URL 显示（非管理员只显示文件名）
// 匹配 Java: fun BookDto.restrictUrl(restrict: Boolean) = if (restrict) copy(url = FilenameUtils.getName(url)) else this
func (b BookDTO) RestrictUrl(restrict bool) BookDTO {
	if restrict {
		b.URL = getFileName(b.URL)
	}
	return b
}

// BookMetadataDTO 书籍元数据 DTO - 完全匹配原版
type BookMetadataDTO struct {
	Title           string       `json:"title"`
	TitleLock       bool         `json:"titleLock"`
	Summary         string       `json:"summary"`
	SummaryLock     bool         `json:"summaryLock"`
	Number          string       `json:"number"`
	NumberLock      bool         `json:"numberLock"`
	NumberSort      FloatNumber  `json:"numberSort"`
	NumberSortLock  bool         `json:"numberSortLock"`
	ReleaseDate     *string      `json:"releaseDate"`
	ReleaseDateLock bool         `json:"releaseDateLock"`
	Authors         []AuthorDTO  `json:"authors"`
	AuthorsLock     bool         `json:"authorsLock"`
	Tags            []string     `json:"tags"`
	TagsLock        bool         `json:"tagsLock"`
	ISBN            string       `json:"isbn"`
	ISBNLock        bool         `json:"isbnLock"`
	Links           []WebLinkDTO `json:"links"`
	LinksLock       bool         `json:"linksLock"`
	Created         UTCTime      `json:"created"`
	LastModified    UTCTime      `json:"lastModified"`
}

// BookMetaDTO 别名保持兼容
type BookMetaDTO = BookMetadataDTO

// AuthorDTO 作者 DTO
type AuthorDTO struct {
	Name string `json:"name"`
	Role string `json:"role"`
}

// WebLinkDTO Web 链接 DTO
type WebLinkDTO struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}

// MediaDTO 媒体 DTO - 完全匹配原版
type MediaDTO struct {
	Status               string `json:"status"`
	MediaType            string `json:"mediaType"`
	PagesCount           int    `json:"pagesCount"`
	Comment              string `json:"comment"`
	EpubDivinaCompatible bool   `json:"epubDivinaCompatible"`
	EpubIsKepub          bool   `json:"epubIsKepub"`
	MediaProfile         string `json:"mediaProfile"`
}

// PageDTO 书籍页面 DTO - 完全匹配原版 Kotlin PageDto
type PageDTO struct {
	Number    int    `json:"number"`
	FileName  string `json:"fileName"`
	MediaType string `json:"mediaType"`
	Width     *int   `json:"width"`     // 可空，匹配 Java Int?
	Height    *int   `json:"height"`    // 可空，匹配 Java Int?
	SizeBytes *int64 `json:"sizeBytes"` // 可空，匹配 Java Long?
	Size      string `json:"size"`      // 格式化大小，如 "1.2 MiB"
}

// ============================================================
// Book 转换函数
// ============================================================

// ToBookDTO 转换为书籍 DTO
func ToBookDTO(book *model.Book) BookDTO {
	dto := BookDTO{
		ID:               book.ID,
		SeriesID:         book.SeriesID,
		LibraryID:        book.LibraryID,
		Name:             book.Name,
		URL:              book.URL,
		Number:           int(book.Number),
		Created:          UTCTime(book.CreatedAt),
		LastModified:     UTCTime(book.UpdatedAt),
		FileLastModified: UTCTime(book.FileLastModified),
		SizeBytes:        book.FileSize,
		Size:             formatFileSize(book.FileSize),
		Deleted:          book.DeletedDate != nil,
		FileHash:         book.FileHash,
		Oneshot:          book.OneShot,
	}

	// 填充 Media
	if book.Media != nil {
		dto.Media = ToMediaDTO(book.Media)
	} else {
		dto.Media = MediaDTO{
			Status:     string(model.MediaStatusUnknown),
			PagesCount: 0,
		}
	}

	// 填充 Metadata
	if book.Metadata != nil {
		dto.Metadata = ToBookMetadataDTO(book.Metadata)
	} else {
		dto.Metadata = BookMetadataDTO{
			Title:        book.Name,
			NumberSort:   FloatNumber(book.Number),
			Authors:      []AuthorDTO{},
			Tags:         []string{},
			Links:        []WebLinkDTO{},
			Created:      UTCTime(book.CreatedAt),
			LastModified: UTCTime(book.UpdatedAt),
		}
	}

	return dto
}

// ToBookMetadataDTO 转换为书籍元数据 DTO
func ToBookMetadataDTO(m *model.BookMetadata) BookMetadataDTO {
	if m == nil {
		return BookMetadataDTO{
			Authors: []AuthorDTO{},
			Tags:    []string{},
			Links:   []WebLinkDTO{},
		}
	}

	authors := make([]AuthorDTO, len(m.Authors))
	for i, a := range m.Authors {
		authors[i] = AuthorDTO{Name: a.Name, Role: a.Role}
	}

	links := make([]WebLinkDTO, len(m.Links))
	for i, l := range m.Links {
		links[i] = WebLinkDTO{Label: l.Label, URL: l.URL}
	}

	tags := m.Tags
	if tags == nil {
		tags = []string{}
	}

	return BookMetadataDTO{
		Title:           m.Title,
		TitleLock:       m.TitleLock,
		Summary:         m.Summary,
		SummaryLock:     m.SummaryLock,
		Number:          m.Number,
		NumberLock:      m.NumberLock,
		NumberSort:      FloatNumber(m.NumberSort),
		NumberSortLock:  m.NumberSortLock,
		ReleaseDate:     formatDatePtr(m.ReleaseDate),
		ReleaseDateLock: m.ReleaseDateLock,
		Authors:         authors,
		AuthorsLock:     m.AuthorsLock,
		Tags:            tags,
		TagsLock:        m.TagsLock,
		ISBN:            m.ISBN,
		ISBNLock:        m.ISBNLock,
		Links:           links,
		LinksLock:       m.LinksLock,
		Created:         UTCTime(m.CreatedAt),
		LastModified:    UTCTime(m.UpdatedAt),
	}
}

// ToMediaDTO 转换为媒体 DTO
func ToMediaDTO(m *model.Media) MediaDTO {
	if m == nil {
		return MediaDTO{
			Status:     string(model.MediaStatusUnknown),
			PagesCount: 0,
		}
	}
	profile := ""
	switch m.MediaType {
	case "application/zip",
		"application/vnd.comicbook+zip",
		"application/x-rar-compressed",
		"application/vnd.comicbook+rar",
		"application/x-7z-compressed",
		"application/x-cb7-compressed":
		profile = "DIVINA"
	case "application/epub+zip":
		profile = "EPUB"
	case "application/pdf":
		profile = "PDF"
	}

	return MediaDTO{
		Status:               string(m.Status),
		MediaType:            m.MediaType,
		PagesCount:           m.PageCount,
		Comment:              m.Comment,
		EpubDivinaCompatible: m.EpubDivinaCompatible,
		EpubIsKepub:          m.EpubIsKepub,
		MediaProfile:         profile,
	}
}

// ToBookDTOList 转换为书籍 DTO 列表
func ToBookDTOList(books []*model.Book) []BookDTO {
	result := make([]BookDTO, len(books))
	for i, b := range books {
		result[i] = ToBookDTO(b)
	}
	return result
}

// ToPageDTO 转换为页面 DTO
func ToPageDTO(page model.MediaPage, pageNumber int) PageDTO {
	var width, height *int
	if page.Width > 0 {
		width = &page.Width
	}
	if page.Height > 0 {
		height = &page.Height
	}
	var sizeBytes *int64
	if page.FileSize > 0 {
		sizeBytes = &page.FileSize
	}
	return PageDTO{
		Number:    pageNumber,
		FileName:  page.FileName,
		MediaType: page.MediaType,
		Width:     width,
		Height:    height,
		SizeBytes: sizeBytes,
		Size:      formatFileSize(page.FileSize),
	}
}

// ToPageDTOList 转换为页面 DTO 列表
func ToPageDTOList(pages []model.MediaPage) []PageDTO {
	result := make([]PageDTO, len(pages))
	for i, p := range pages {
		result[i] = ToPageDTO(p, i+1) // 页码从1开始
	}
	return result
}

// ============================================================
// Repository Book 转换
// ============================================================

// repoBookDTOToAPIBookDTO 核心转换函数：将仓库层 BookDTO 转换为 API BookDTO
func repoBookDTOToAPIBookDTO(b *repository.BookDTO) BookDTO {
	if b == nil {
		return BookDTO{}
	}

	// 确保 tags 不为 nil
	tags := b.Tags
	if tags == nil {
		tags = []string{}
	}

	created := parseTimeUTC(b.CreatedAt)
	lastModified := parseTimeUTC(b.UpdatedAt)
	fileLastModified := parseTimeUTC(b.FileLastModified)

	// 转换阅读进度
	var readProgress *ReadProgressDTO
	if b.ReadProgress != nil {
		readProgress = &ReadProgressDTO{
			Page:       b.ReadProgress.Page,
			Completed:  b.ReadProgress.Completed,
			DeviceID:   b.ReadProgress.DeviceID,
			DeviceName: b.ReadProgress.DeviceName,
		}
		if b.ReadProgress.ReadDate != "" {
			if t, err := time.Parse(time.RFC3339, b.ReadProgress.ReadDate); err == nil {
				readProgress.ReadDate = UTCTime(t)
			}
		}
		if b.ReadProgress.CreatedAt != "" {
			if t, err := time.Parse(time.RFC3339, b.ReadProgress.CreatedAt); err == nil {
				readProgress.Created = UTCTime(t)
			}
		}
		if b.ReadProgress.LastModifiedAt != "" {
			if t, err := time.Parse(time.RFC3339, b.ReadProgress.LastModifiedAt); err == nil {
				readProgress.LastModified = UTCTime(t)
			}
		}
	}

	// 计算 MediaProfile
	mediaProfile := ""
	switch b.MediaType {
	case "application/zip", "application/vnd.comicbook+zip",
		"application/x-rar-compressed", "application/vnd.comicbook+rar",
		"application/x-7z-compressed", "application/x-cb7-compressed":
		mediaProfile = "DIVINA"
	case "application/epub+zip":
		mediaProfile = "EPUB"
	case "application/pdf":
		mediaProfile = "PDF"
	}

	return BookDTO{
		ID:               b.ID,
		SeriesID:         b.SeriesID,
		SeriesTitle:      b.SeriesTitle,
		LibraryID:        b.LibraryID,
		Name:             b.Name,
		URL:              b.URL,
		Number:           int(b.Number),
		Created:          created,
		LastModified:     lastModified,
		FileLastModified: fileLastModified,
		SizeBytes:        b.FileSize,
		Size:             formatFileSize(b.FileSize),
		Deleted:          b.Deleted,
		Oneshot:          b.OneShot,
		FileHash:         b.FileHash,
		Media: MediaDTO{
			Status:               b.MediaStatus,
			MediaType:            b.MediaType,
			PagesCount:           b.PageCount,
			Comment:              b.MediaComment,
			EpubDivinaCompatible: b.EpubDivinaCompatible,
			EpubIsKepub:          b.EpubIsKepub,
			MediaProfile:         mediaProfile,
		},
		Metadata: BookMetadataDTO{
			Title:           b.Title,
			TitleLock:       false,
			Summary:         b.Summary,
			SummaryLock:     false,
			Number:          fmt.Sprintf("%g", b.Number),
			NumberLock:      false,
			NumberSort:      FloatNumber(b.NumberSort),
			NumberSortLock:  false,
			ReleaseDate:     stringPtr(b.ReleaseDate),
			ReleaseDateLock: false,
			Authors:         ToAuthorDTOList(b.Authors),
			AuthorsLock:     false,
			Tags:            tags,
			TagsLock:        false,
			ISBN:            b.ISBN,
			ISBNLock:        false,
			Links:           []WebLinkDTO{},
			LinksLock:       false,
			Created:         created,
			LastModified:    lastModified,
		},
		ReadProgress: readProgress,
	}
}

// RepositoryBookDTOToResponse 将仓库层 BookDTO 转换为响应 BookDTO
func RepositoryBookDTOToResponse(dto *repository.BookDTO) BookDTO {
	return repoBookDTOToAPIBookDTO(dto)
}

// ToBookDTOListFromRepository 将仓库 BookDTO 列表转换为 API BookDTO 列表
func ToBookDTOListFromRepository(books []repository.BookDTO) []BookDTO {
	dtos := make([]BookDTO, len(books))
	for i := range books {
		dtos[i] = repoBookDTOToAPIBookDTO(&books[i])
	}
	return dtos
}

// ToAuthorDTOList 转换作者列表
func ToAuthorDTOList(authors []repository.Author) []AuthorDTO {
	dtos := make([]AuthorDTO, len(authors))
	for i, a := range authors {
		dtos[i] = AuthorDTO{
			Name: a.Name,
			Role: a.Role,
		}
	}
	return dtos
}

// ============================================================
// Book 更新请求
// ============================================================

// UpdateBookMetadataRequest 更新书籍元数据请求
type UpdateBookMetadataRequest struct {
	Title           *string      `json:"title,omitempty"`
	TitleLock       *bool        `json:"titleLock,omitempty"`
	Summary         *string      `json:"summary,omitempty"`
	SummaryLock     *bool        `json:"summaryLock,omitempty"`
	Number          *string      `json:"number,omitempty"`
	NumberLock      *bool        `json:"numberLock,omitempty"`
	NumberSort      *json.Number `json:"numberSort,omitempty"`
	NumberSortLock  *bool        `json:"numberSortLock,omitempty"`
	ReleaseDate     *string      `json:"releaseDate,omitempty"`
	ReleaseDateLock *bool        `json:"releaseDateLock,omitempty"`
	Authors         []AuthorDTO  `json:"authors,omitempty"`
	AuthorsLock     *bool        `json:"authorsLock,omitempty"`
	Tags            []string     `json:"tags,omitempty"`
	TagsLock        *bool        `json:"tagsLock,omitempty"`
	ISBN            *string      `json:"isbn,omitempty"`
	ISBNLock        *bool        `json:"isbnLock,omitempty"`
	Links           []WebLinkDTO `json:"links,omitempty"`
	LinksLock       *bool        `json:"linksLock,omitempty"`
}

func assignStringValue(src *string, dst *string) {
	if src != nil {
		*dst = *src
	}
}

func assignBoolValue(src *bool, dst *bool) {
	if src != nil {
		*dst = *src
	}
}

func parseJSONNumber(src *json.Number) *float64 {
	if src == nil {
		return nil
	}
	value, err := src.Float64()
	if err != nil {
		return nil
	}
	return &value
}

func toModelAuthors(authors []AuthorDTO) []model.Author {
	if authors == nil {
		return nil
	}
	result := make([]model.Author, len(authors))
	for i, author := range authors {
		result[i] = model.Author{
			Name: author.Name,
			Role: author.Role,
		}
	}
	return result
}

func toModelLinks(links []WebLinkDTO) []model.WebLink {
	if links == nil {
		return nil
	}
	result := make([]model.WebLink, len(links))
	for i, link := range links {
		result[i] = model.WebLink{
			Label: link.Label,
			URL:   link.URL,
		}
	}
	return result
}

// ToModel 转换为 BookMetadata model
func (r *UpdateBookMetadataRequest) ToModel() *model.BookMetadata {
	m := &model.BookMetadata{}

	assignStringValue(r.Title, &m.Title)
	assignBoolValue(r.TitleLock, &m.TitleLock)
	assignStringValue(r.Summary, &m.Summary)
	assignBoolValue(r.SummaryLock, &m.SummaryLock)
	assignStringValue(r.Number, &m.Number)
	assignBoolValue(r.NumberLock, &m.NumberLock)
	if value := parseJSONNumber(r.NumberSort); value != nil {
		m.NumberSort = *value
	}
	assignBoolValue(r.NumberSortLock, &m.NumberSortLock)
	m.ReleaseDate = parseDate(r.ReleaseDate)
	assignBoolValue(r.ReleaseDateLock, &m.ReleaseDateLock)
	m.Authors = toModelAuthors(r.Authors)
	assignBoolValue(r.AuthorsLock, &m.AuthorsLock)
	m.Tags = r.Tags
	assignBoolValue(r.TagsLock, &m.TagsLock)
	assignStringValue(r.ISBN, &m.ISBN)
	assignBoolValue(r.ISBNLock, &m.ISBNLock)
	m.Links = toModelLinks(r.Links)
	assignBoolValue(r.LinksLock, &m.LinksLock)

	return m
}

// ToPatch 转换为 BookMetadataPatch 以支持正确的 PATCH 语义
func (r *UpdateBookMetadataRequest) ToPatch() *model.BookMetadataPatch {
	return &model.BookMetadataPatch{
		Title:           r.Title,
		TitleLock:       r.TitleLock,
		Summary:         r.Summary,
		SummaryLock:     r.SummaryLock,
		Number:          r.Number,
		NumberLock:      r.NumberLock,
		NumberSort:      parseJSONNumber(r.NumberSort),
		NumberSortLock:  r.NumberSortLock,
		ReleaseDate:     parseDate(r.ReleaseDate),
		ReleaseDateLock: r.ReleaseDateLock,
		Authors:         toModelAuthors(r.Authors),
		AuthorsLock:     r.AuthorsLock,
		Tags:            r.Tags,
		TagsLock:        r.TagsLock,
		ISBN:            r.ISBN,
		ISBNLock:        r.ISBNLock,
		Links:           toModelLinks(r.Links),
		LinksLock:       r.LinksLock,
	}
}
