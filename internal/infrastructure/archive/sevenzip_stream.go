package archive

import (
	"context"
	"errors"
	"io"
	"os"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

// GetEntryStream 获取指定条目的流式读取器
func (a *SevenZipArchiver) GetEntryStream(ctx context.Context, entryName string) (io.ReadCloser, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	for _, f := range a.reader.File {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if f.Name == entryName {
			rc, err := f.Open()
			if err != nil {
				return nil, err
			}
			if err = ctx.Err(); err != nil {
				return nil, errors.Join(err, rc.Close())
			}
			return wrapEntryStream(rc, a.contentVersion, f.Name, int64(f.UncompressedSize)), nil
		}
	}

	return nil, os.ErrNotExist
}

// FillImageDimensions 逐条目解码图片尺寸,直接回填到 pages 元素中。
// 固实压缩包中打开靠后条目需要解压前序数据,最坏成本较高;
// cb7 在实践中稀有,且分析/回填均为一次性后台成本,故接受。
func (a *SevenZipArchiver) FillImageDimensions(ctx context.Context, pages []model.MediaPage) {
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

var _ ImageDimensionFiller = (*SevenZipArchiver)(nil)
