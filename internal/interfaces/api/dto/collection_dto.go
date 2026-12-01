package dto

import (
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

// ============================================================
// Collection DTOs
// ============================================================

// CollectionDTO 合集 DTO - 完全匹配原版
type CollectionDTO struct {
	ID               string   `json:"id"`
	Name             string   `json:"name"`
	Ordered          bool     `json:"ordered"`
	SeriesIDs        []string `json:"seriesIds"`
	CreatedDate      UTCTime  `json:"createdDate"`
	LastModifiedDate UTCTime  `json:"lastModifiedDate"`
	Filtered         bool     `json:"filtered"`
}

// ReadListDTO 阅读列表 DTO - 完全匹配原版
type ReadListDTO struct {
	ID               string   `json:"id"`
	Name             string   `json:"name"`
	Summary          string   `json:"summary"`
	Ordered          bool     `json:"ordered"`
	BookIDs          []string `json:"bookIds"`
	CreatedDate      UTCTime  `json:"createdDate"`
	LastModifiedDate UTCTime  `json:"lastModifiedDate"`
	Filtered         bool     `json:"filtered"`
}

// ============================================================
// Collection 请求
// ============================================================

// CreateCollectionRequest 创建合集请求
type CreateCollectionRequest struct {
	Name      string   `json:"name" binding:"required"`
	Ordered   bool     `json:"ordered"`
	SeriesIDs []string `json:"seriesIds"`
}

// UpdateCollectionRequest 更新合集请求
type UpdateCollectionRequest struct {
	Name      *string  `json:"name,omitempty"`
	Ordered   *bool    `json:"ordered,omitempty"`
	SeriesIDs []string `json:"seriesIds,omitempty"`
}

// ============================================================
// Collection 转换函数
// ============================================================

// ToCollectionDTO 转换为合集 DTO
func ToCollectionDTO(collection *model.SeriesCollection) CollectionDTO {
	seriesIDs := collection.SeriesIDs
	if seriesIDs == nil {
		seriesIDs = []string{}
	}
	return CollectionDTO{
		ID:               collection.ID,
		Name:             collection.Name,
		Ordered:          collection.Ordered,
		SeriesIDs:        seriesIDs,
		CreatedDate:      UTCTime(collection.CreatedAt),
		LastModifiedDate: UTCTime(collection.UpdatedAt),
		Filtered:         collection.Filtered,
	}
}

// ToCollectionDTOList 转换为合集 DTO 列表
func ToCollectionDTOList(collections []*model.SeriesCollection) []CollectionDTO {
	result := make([]CollectionDTO, len(collections))
	for i, c := range collections {
		result[i] = ToCollectionDTO(c)
	}
	return result
}

// ToReadListDTO 转换为阅读列表 DTO
func ToReadListDTO(readList *model.ReadList) ReadListDTO {
	return ReadListDTO{
		ID:               readList.ID,
		Name:             readList.Name,
		Summary:          readList.Summary,
		Ordered:          readList.Ordered,
		BookIDs:          readList.BookIDs,
		CreatedDate:      UTCTime(readList.CreatedAt),
		LastModifiedDate: UTCTime(readList.UpdatedAt),
		Filtered:         readList.Filtered,
	}
}

// ToReadListDTOList 转换为阅读列表 DTO 列表
func ToReadListDTOList(readLists []*model.ReadList) []ReadListDTO {
	result := make([]ReadListDTO, len(readLists))
	for i, rl := range readLists {
		result[i] = ToReadListDTO(rl)
	}
	return result
}
