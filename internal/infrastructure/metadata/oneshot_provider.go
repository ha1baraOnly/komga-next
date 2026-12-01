package metadata

import (
	"context"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

// MetadataPatchTarget 元数据补丁目标
type MetadataPatchTarget string

const (
	// MetadataPatchTargetSeries 系列元数据
	MetadataPatchTargetSeries MetadataPatchTarget = "SERIES"
	// MetadataPatchTargetBook 书籍元数据
	MetadataPatchTargetBook MetadataPatchTarget = "BOOK"
)

// OneShotSeriesMetadataPatch 单册系列元数据补丁
// 用于从书籍元数据生成系列元数据
type OneShotSeriesMetadataPatch struct {
	Title          *string
	TitleSort      *string
	Status         *model.SeriesStatus
	Summary        *string
	TotalBookCount *int
}

// BookIDFinder 书籍 ID 查找函数类型
type BookIDFinder func(ctx context.Context, seriesID string) ([]string, error)

// BookMetadataFinder 书籍元数据查找函数类型
type BookMetadataFinder func(ctx context.Context, bookID string) (*model.BookMetadata, error)

// OneShotSeriesProvider 单册系列元数据提供者
// 为单册系列从书籍元数据中生成系列元数据
type OneShotSeriesProvider struct {
	findBookIDs      BookIDFinder
	findBookMetadata BookMetadataFinder
}

// NewOneShotSeriesProvider 创建单册系列元数据提供者
func NewOneShotSeriesProvider(
	findBookIDs BookIDFinder,
	findBookMetadata BookMetadataFinder,
) *OneShotSeriesProvider {
	return &OneShotSeriesProvider{
		findBookIDs:      findBookIDs,
		findBookMetadata: findBookMetadata,
	}
}

// GetSeriesMetadata 从单册系列的书籍元数据中获取系列元数据
// 如果系列不是单册，返回 nil
func (p *OneShotSeriesProvider) GetSeriesMetadata(ctx context.Context, series *model.Series) *OneShotSeriesMetadataPatch {
	if series == nil || !series.OneShot {
		return nil
	}

	// 获取该系列下的第一本书（单册系列应该只有一本书）
	bookIDs, err := p.findBookIDs(ctx, series.ID)
	if err != nil || len(bookIDs) == 0 {
		return nil
	}

	// 获取书籍元数据
	bookMetadata, err := p.findBookMetadata(ctx, bookIDs[0])
	if err != nil || bookMetadata == nil {
		return nil
	}

	// 创建系列元数据补丁
	return p.createPatchFromBookMetadata(bookMetadata)
}

// createPatchFromBookMetadata 从书籍元数据创建系列元数据补丁
func (p *OneShotSeriesProvider) createPatchFromBookMetadata(bookMeta *model.BookMetadata) *OneShotSeriesMetadataPatch {
	title := bookMeta.Title
	status := model.SeriesStatusEnded
	totalBookCount := 1

	return &OneShotSeriesMetadataPatch{
		Title:          &title,
		TitleSort:      &title,
		Status:         &status,
		Summary:        &bookMeta.Summary,
		TotalBookCount: &totalBookCount,
	}
}

// ShouldLibraryHandlePatch 检查该库是否应该处理此补丁
// 单册系列提供者总是处理 SERIES 类型的补丁
func (p *OneShotSeriesProvider) ShouldLibraryHandlePatch(library *model.Library, target MetadataPatchTarget) bool {
	return target == MetadataPatchTargetSeries
}

// SeriesMetadataProvider 系列元数据提供者接口
type SeriesMetadataProvider interface {
	// GetSeriesMetadata 获取系列元数据补丁
	GetSeriesMetadata(ctx context.Context, series *model.Series) *OneShotSeriesMetadataPatch

	// ShouldLibraryHandlePatch 检查该库是否应该处理此补丁
	ShouldLibraryHandlePatch(library *model.Library, target MetadataPatchTarget) bool
}
