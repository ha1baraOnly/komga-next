package archive

import (
	"context"
	"io"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

// ImageDimensionFiller 可选接口:支持为图片页回填尺寸的 Archiver。
// 各格式按自身访问模型实现(ZIP 随机访问、RAR 单遍顺序流),
// 缺失或无法解码的条目保持零值,与上游 komga 分析行为对齐。
type ImageDimensionFiller interface {
	// FillImageDimensions 解码图片头部尺寸并直接回填到 pages 元素中
	FillImageDimensions(ctx context.Context, pages []model.MediaPage)
}

// Archiver 统一的归档文件接口
type Archiver interface {
	// ListImages 列出归档中的所有图片文件（已排序）
	ListImages(ctx context.Context) ([]model.MediaPage, error)

	// GetEntryContent 获取指定条目的内容
	GetEntryContent(ctx context.Context, entryName string) ([]byte, error)

	// GetEntryStream 获取指定条目的流式读取器
	GetEntryStream(ctx context.Context, entryName string) (io.ReadCloser, error)

	// Close 关闭归档读取器
	Close() error
}
