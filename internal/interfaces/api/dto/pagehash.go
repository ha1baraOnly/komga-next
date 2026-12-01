package dto

import (
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

// PageHashAction 页面哈希操作类型
type PageHashAction string

const (
	PageHashActionDeleteAuto   PageHashAction = "DELETE_AUTO"
	PageHashActionDeleteManual PageHashAction = "DELETE_MANUAL"
	PageHashActionIgnore       PageHashAction = "IGNORE"
)

// PageHashCreationDTO 页面哈希创建请求 DTO - 匹配 Kotlin PageHashCreationDto
type PageHashCreationDTO struct {
	Hash   string         `json:"hash" binding:"required"`
	Size   *int64         `json:"size,omitempty"`
	Action PageHashAction `json:"action" binding:"required"`
}

// PageHashKnownDTO 已知页面哈希 DTO - 匹配 Kotlin PageHashKnownDto
type PageHashKnownDTO struct {
	Hash         string         `json:"hash"`
	Size         *int64         `json:"size,omitempty"`
	Action       PageHashAction `json:"action"`
	DeleteCount  int            `json:"deleteCount"`
	MatchCount   int            `json:"matchCount"`
	Created      time.Time      `json:"created"`
	LastModified time.Time      `json:"lastModified"`
}

// PageHashUnknownDTO 未知页面哈希 DTO - 匹配 Kotlin PageHashUnknownDto
type PageHashUnknownDTO struct {
	Hash       string `json:"hash"`
	Size       *int64 `json:"size,omitempty"`
	MatchCount int    `json:"matchCount"`
}

// PageHashMatchDTO 页面哈希匹配 DTO - 匹配 Kotlin PageHashMatchDto
type PageHashMatchDTO struct {
	BookID     string `json:"bookId"`
	URL        string `json:"url"`
	PageNumber int    `json:"pageNumber"`
	FileName   string `json:"fileName"`
	FileSize   int64  `json:"fileSize"`
	MediaType  string `json:"mediaType"`
}

// PageHashThumbnailsOnlyDTO 仅同步缩略图页面哈希 DTO
type PageHashThumbnailsOnlyDTO struct {
	ThumbnailsOnly bool `json:"thumbnailsOnly"`
}

// ToPageHashKnownDTO 将 model.PageHashKnown 转换为 DTO
func ToPageHashKnownDTO(m *model.PageHashKnown) PageHashKnownDTO {
	lastModified := m.CreatedAt
	if m.LastModified != nil {
		lastModified = *m.LastModified
	}
	return PageHashKnownDTO{
		Hash:         m.Hash,
		Size:         m.Size,
		Action:       PageHashAction(m.Action),
		DeleteCount:  m.DeleteCount,
		MatchCount:   m.MatchCount,
		Created:      m.CreatedAt,
		LastModified: lastModified,
	}
}

// ToPageHashKnownDTOList 批量转换为 PageHashKnownDTO 列表
func ToPageHashKnownDTOList(items []*model.PageHashKnown) []PageHashKnownDTO {
	result := make([]PageHashKnownDTO, len(items))
	for i, item := range items {
		result[i] = ToPageHashKnownDTO(item)
	}
	return result
}

// ToPageHashUnknownDTO 将 model.PageHashUnknown 转换为 DTO
func ToPageHashUnknownDTO(m *model.PageHashUnknown) PageHashUnknownDTO {
	size := m.Size
	return PageHashUnknownDTO{
		Hash:       m.Hash,
		Size:       &size,
		MatchCount: m.MatchCount,
	}
}

// ToPageHashUnknownDTOList 批量转换为 PageHashUnknownDTO 列表
func ToPageHashUnknownDTOList(items []*model.PageHashUnknown) []PageHashUnknownDTO {
	result := make([]PageHashUnknownDTO, len(items))
	for i, item := range items {
		result[i] = ToPageHashUnknownDTO(item)
	}
	return result
}

// ToPageHashMatchDTO 将 model.PageHashMatch 转换为 DTO
func ToPageHashMatchDTO(m *model.PageHashMatch) PageHashMatchDTO {
	return PageHashMatchDTO{
		BookID:     m.BookID,
		URL:        m.PageURL,
		PageNumber: m.PageNumber,
		FileName:   m.FileName,
		FileSize:   m.FileSize,
		MediaType:  m.MediaType,
	}
}

// ToPageHashMatchDTOList 批量转换为 PageHashMatchDTO 列表
func ToPageHashMatchDTOList(items []*model.PageHashMatch) []PageHashMatchDTO {
	result := make([]PageHashMatchDTO, len(items))
	for i, item := range items {
		result[i] = ToPageHashMatchDTO(item)
	}
	return result
}

// ToPageHashCreationModel 将 DTO 转换为创建用的 model
func ToPageHashCreationModel(dto *PageHashCreationDTO) *model.PageHashKnown {
	return &model.PageHashKnown{
		Hash:   dto.Hash,
		Size:   dto.Size,
		Action: model.PageHashAction(dto.Action),
	}
}
