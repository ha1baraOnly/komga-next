package dto

import (
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

// ============================================================
// Thumbnail DTOs
// ============================================================

// ThumbnailDTO 缩略图通用 DTO
type ThumbnailDTO struct {
	ID        string `json:"id"`
	Type      string `json:"type"`
	Selected  bool   `json:"selected"`
	MediaType string `json:"mediaType,omitempty"`
	FileSize  int64  `json:"fileSize,omitempty"`
}

// ThumbnailSeriesDTO 系列缩略图 DTO
type ThumbnailSeriesDTO struct {
	ID        string `json:"id"`
	SeriesID  string `json:"seriesId"`
	Type      string `json:"type"`
	Selected  bool   `json:"selected"`
	MediaType string `json:"mediaType"`
	FileSize  int64  `json:"fileSize"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
}

// ToThumbnailSeriesDTO 转换
func ToThumbnailSeriesDTO(t *model.ThumbnailSeries) ThumbnailSeriesDTO {
	return ThumbnailSeriesDTO{
		ID: t.ID, SeriesID: t.SeriesID, Type: string(t.Type), Selected: t.Selected,
		MediaType: t.MediaType, FileSize: t.FileSize, Width: t.Dimension.Width, Height: t.Dimension.Height,
	}
}

// ThumbnailBookDTO 书籍缩略图 DTO
type ThumbnailBookDTO struct {
	ID        string `json:"id"`
	BookID    string `json:"bookId"`
	Type      string `json:"type"`
	Selected  bool   `json:"selected"`
	MediaType string `json:"mediaType"`
	FileSize  int64  `json:"fileSize"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
}

// ToThumbnailBookDTO 转换
func ToThumbnailBookDTO(t *model.ThumbnailBook) ThumbnailBookDTO {
	return ThumbnailBookDTO{
		ID: t.ID, BookID: t.BookID, Type: string(t.Type), Selected: t.Selected,
		MediaType: t.MediaType, FileSize: t.FileSize, Width: t.Dimension.Width, Height: t.Dimension.Height,
	}
}

// ThumbnailCollectionDTO 合集缩略图 DTO
type ThumbnailCollectionDTO struct {
	ID           string `json:"id"`
	CollectionID string `json:"collectionId"`
	Type         string `json:"type"`
	Selected     bool   `json:"selected"`
	MediaType    string `json:"mediaType"`
	FileSize     int64  `json:"fileSize"`
	Width        int    `json:"width"`
	Height       int    `json:"height"`
}

// ToThumbnailCollectionDTO 转换
func ToThumbnailCollectionDTO(t *model.ThumbnailCollection) ThumbnailCollectionDTO {
	return ThumbnailCollectionDTO{
		ID: t.ID, CollectionID: t.CollectionID, Type: string(t.Type), Selected: t.Selected,
		MediaType: t.MediaType, FileSize: t.FileSize, Width: t.Dimension.Width, Height: t.Dimension.Height,
	}
}

// ThumbnailReadListDTO 阅读列表缩略图 DTO
type ThumbnailReadListDTO struct {
	ID         string `json:"id"`
	ReadListID string `json:"readListId"`
	Type       string `json:"type"`
	Selected   bool   `json:"selected"`
	MediaType  string `json:"mediaType"`
	FileSize   int64  `json:"fileSize"`
	Width      int    `json:"width"`
	Height     int    `json:"height"`
}

// ToThumbnailReadListDTO 转换
func ToThumbnailReadListDTO(t *model.ThumbnailReadList) ThumbnailReadListDTO {
	return ThumbnailReadListDTO{
		ID: t.ID, ReadListID: t.ReadListID, Type: string(t.Type), Selected: t.Selected,
		MediaType: t.MediaType, FileSize: t.FileSize, Width: t.Dimension.Width, Height: t.Dimension.Height,
	}
}
