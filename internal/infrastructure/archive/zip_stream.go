package archive

import (
	"context"
	"io"
	"os"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

// GetEntryStream 获取指定条目的流式读取器
func (a *ZipArchiver) GetEntryStream(ctx context.Context, entryName string) (io.ReadCloser, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	default:
	}

	file, ok := a.getEntry(entryName)
	if !ok {
		return nil, os.ErrNotExist
	}

	stream, err := file.Open()
	if err != nil {
		return nil, err
	}
	return wrapEntryStream(stream, a.contentVersion, file.Name, int64(file.UncompressedSize64)), nil
}

// FillImageDimensions 逐条目随机访问解码图片尺寸,直接回填到 pages 元素中。
// ZIP 具备中央目录随机访问能力,单条成本仅为解压头部几十到几百字节。
func (a *ZipArchiver) FillImageDimensions(ctx context.Context, pages []model.MediaPage) {
	for i := range pages {
		if ctx.Err() != nil {
			return
		}
		if pages[i].Width > 0 && pages[i].Height > 0 {
			continue
		}
		stream, err := a.GetEntryStream(ctx, pages[i].FileName)
		if err != nil {
			continue
		}
		width, height, ok := DecodeImageDimensions(stream)
		_ = stream.Close()
		if ok {
			pages[i].Width = width
			pages[i].Height = height
		}
	}
}

var _ ImageDimensionFiller = (*ZipArchiver)(nil)
