package dto

import (
	"fmt"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

// TransientBookDTO 临时书籍 DTO
// 匹配 Kotlin: TransientBookDto
type TransientBookDTO struct {
	ID               string    `json:"id"`
	Name             string    `json:"name"`
	URL              string    `json:"url"`
	FileLastModified UTCTime   `json:"fileLastModified"`
	SizeBytes        int64     `json:"sizeBytes"`
	Size             string    `json:"size"` // 格式化的文件大小，如 "1.5 MB"
	Status           string    `json:"status"`
	MediaType        string    `json:"mediaType"`
	Pages            []PageDTO `json:"pages"`
	Files            []string  `json:"files"`
	Comment          string    `json:"comment"`
	Number           *float64  `json:"number,omitempty"`
	SeriesID         *string   `json:"seriesId,omitempty"`
}

// ScanRequestDTO 扫描请求 DTO
// 匹配 Kotlin: ScanRequestDto
type ScanRequestDTO struct {
	Path string `json:"path" binding:"required"`
}

// FontFamilyDTO 字体家族 DTO
type FontFamilyDTO struct {
	Name   string `json:"name"`
	Family string `json:"family"`
}

// ComicRackListMatchDTO ComicRack 阅读列表匹配 DTO
type ComicRackListMatchDTO struct {
	RequestId string             `json:"requestId"`
	Requests  []ComicRackListDTO `json:"requests"`
}

// ComicRackListDTO ComicRack 列表项 DTO
type ComicRackListDTO struct {
	Name  string             `json:"name"`
	Books []ComicRackBookDTO `json:"books"`
}

// ComicRackBookDTO ComicRack 书籍 DTO
type ComicRackBookDTO struct {
	Series string `json:"series"`
	Number string `json:"number"`
	Volume string `json:"volume,omitempty"`
	Year   int    `json:"year,omitempty"`
}

// BookImportDTO 书籍导入请求 DTO
type BookImportDTO struct {
	SourceFile      string `json:"sourceFile"`
	SeriesId        string `json:"seriesId"`
	UpgradeBookId   string `json:"upgradeBookId,omitempty"`
	DestinationName string `json:"destinationName,omitempty"`
	CopyMode        string `json:"copyMode"` // COPY, MOVE, HARDLINK
}

// BookMetadataBatchUpdateDTO 批量更新书籍元数据 DTO
type BookMetadataBatchUpdateDTO struct {
	BookIds  []string              `json:"bookIds" binding:"required"`
	Metadata BookMetadataUpdateDTO `json:"metadata" binding:"required"`
}

// BookMetadataUpdateDTO 书籍元数据更新 DTO
type BookMetadataUpdateDTO struct {
	Title           *string   `json:"title,omitempty"`
	TitleLock       *bool     `json:"titleLock,omitempty"`
	Summary         *string   `json:"summary,omitempty"`
	SummaryLock     *bool     `json:"summaryLock,omitempty"`
	Number          *string   `json:"number,omitempty"`
	NumberLock      *bool     `json:"numberLock,omitempty"`
	NumberSort      *float64  `json:"numberSort,omitempty"`
	NumberSortLock  *bool     `json:"numberSortLock,omitempty"`
	ReleaseDate     *string   `json:"releaseDate,omitempty"`
	ReleaseDateLock *bool     `json:"releaseDateLock,omitempty"`
	Authors         []Author  `json:"authors,omitempty"`
	AuthorsLock     *bool     `json:"authorsLock,omitempty"`
	Tags            []string  `json:"tags,omitempty"`
	TagsLock        *bool     `json:"tagsLock,omitempty"`
	ISBN            *string   `json:"isbn,omitempty"`
	ISBNLock        *bool     `json:"isbnLock,omitempty"`
	Links           []LinkDTO `json:"links,omitempty"`
	LinksLock       *bool     `json:"linksLock,omitempty"`
}

// Author 作者
type Author struct {
	Name string `json:"name"`
	Role string `json:"role"`
}

// LinkDTO 链接
type LinkDTO struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}

// ToPatch 转换为 BookMetadataPatch（用于批量 PATCH）
func (r *BookMetadataUpdateDTO) ToPatch() *model.BookMetadataPatch {
	patch := &model.BookMetadataPatch{
		Title:           r.Title,
		TitleLock:       r.TitleLock,
		Summary:         r.Summary,
		SummaryLock:     r.SummaryLock,
		Number:          r.Number,
		NumberLock:      r.NumberLock,
		NumberSort:      r.NumberSort,
		NumberSortLock:  r.NumberSortLock,
		ReleaseDateLock: r.ReleaseDateLock,
		AuthorsLock:     r.AuthorsLock,
		Tags:            r.Tags,
		TagsLock:        r.TagsLock,
		ISBN:            r.ISBN,
		ISBNLock:        r.ISBNLock,
		LinksLock:       r.LinksLock,
	}

	if r.ReleaseDate != nil {
		if releaseDate, err := time.Parse(time.RFC3339, *r.ReleaseDate); err == nil {
			patch.ReleaseDate = &releaseDate
		}
	}

	if r.Authors != nil {
		patch.Authors = make([]model.Author, len(r.Authors))
		for i, author := range r.Authors {
			patch.Authors[i] = model.Author{
				Name: author.Name,
				Role: author.Role,
			}
		}
	}

	if r.Links != nil {
		patch.Links = make([]model.WebLink, len(r.Links))
		for i, link := range r.Links {
			patch.Links[i] = model.WebLink{
				Label: link.Label,
				URL:   link.URL,
			}
		}
	}

	return patch
}

// BookThumbnailBatchUpdateDTO 批量更新书籍缩略图 DTO
type BookThumbnailBatchUpdateDTO struct {
	BookIds       []string `json:"bookIds" binding:"required"`
	ThumbnailType string   `json:"thumbnailType"` // GENERATED, SIDECAR
}

// ============================================================
// TransientBook 转换函数
// ============================================================

// ToTransientBookDTO 将 TransientBook 模型转换为 DTO
func ToTransientBookDTO(tb *model.TransientBook, fileLastModified time.Time) TransientBookDTO {
	dto := TransientBookDTO{
		ID:               tb.ID,
		Name:             tb.Name,
		URL:              tb.URL,
		FileLastModified: ToUTCTime(fileLastModified),
		SizeBytes:        tb.FileSize,
		Size:             formatBytes(tb.FileSize),
		Status:           "READY", // 默认状态
		MediaType:        tb.MediaType,
		Pages:            make([]PageDTO, 0, len(tb.Pages)),
		Files:            []string{},
		Comment:          "",
	}

	// 转换页面信息
	for i, page := range tb.Pages {
		pageDTO := PageDTO{
			Number:    i + 1,
			FileName:  page.FileName,
			MediaType: page.MediaType,
		}
		if page.Width > 0 {
			w := page.Width
			pageDTO.Width = &w
		}
		if page.Height > 0 {
			h := page.Height
			pageDTO.Height = &h
		}
		if page.FileSize > 0 {
			size := page.FileSize
			pageDTO.SizeBytes = &size
		}
		pageDTO.Size = formatBytes(page.FileSize)
		dto.Pages = append(dto.Pages, pageDTO)
	}

	// 设置元数据
	if tb.Metadata != nil {
		if tb.Metadata.Number != "" {
			// 尝试解析 number
			var num float64
			if _, err := fmt.Sscanf(tb.Metadata.Number, "%f", &num); err == nil {
				dto.Number = &num
			}
		}
		// SeriesID 需要从 Metadata 中获取（如果有的话）
		// 注意：当前 TransientMetadata 没有 SeriesID 字段，需要从分析结果中获取
	}

	return dto
}

// formatBytes 格式化字节大小
// 匹配 Kotlin: BinaryByteUnit.format(sizeBytes)
func formatBytes(bytes int64) string {
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}
	div, exp := int64(unit), 0
	for n := bytes / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	units := []string{"KiB", "MiB", "GiB", "TiB", "PiB"}
	if exp >= len(units) {
		exp = len(units) - 1
	}
	return fmt.Sprintf("%.1f %s", float64(bytes)/float64(div), units[exp])
}
