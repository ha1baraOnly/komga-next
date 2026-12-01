package archive

import (
	"context"
	"io"
	"os"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/nwaples/rardecode/v2"
)

// GetEntryStream 获取指定条目的流式读取器
func (a *RarArchiver) GetEntryStream(ctx context.Context, entryName string) (io.ReadCloser, error) {
	// 如果索引已构建，使用索引加速查找
	a.mu.RLock()
	targetIndex, hasIndex := a.entryIndex[entryName]
	a.mu.RUnlock()

	r, err := rardecode.OpenReader(a.path)
	if err != nil {
		return nil, err
	}

	currentIndex := 0
	for {
		select {
		case <-ctx.Done():
			r.Close()
			return nil, ctx.Err()
		default:
		}

		header, err := r.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			r.Close()
			return nil, err
		}
		if header.IsDir {
			continue
		}

		// 如果有索引且当前位置小于目标位置，跳过
		if hasIndex && currentIndex < targetIndex {
			currentIndex++
			continue
		}

		if header.Name == entryName {
			// 返回包装的ReadCloser，确保关闭时也关闭reader
			return &rarStreamReader{
				Reader: r,
				closer: r,
			}, nil
		}

		currentIndex++

		// 如果有索引且已经超过目标位置，说明文件不存在
		if hasIndex && currentIndex > targetIndex {
			break
		}
	}

	r.Close()
	return nil, os.ErrNotExist
}

// rarStreamReader 包装RAR读取器，确保正确关闭
type rarStreamReader struct {
	io.Reader
	closer io.Closer
}

func (r *rarStreamReader) Close() error {
	return r.closer.Close()
}

// FillImageDimensions 单遍顺序流解码图片尺寸,直接回填到 pages 元素中。
// RAR 不支持低开销随机访问(逐条目打开需要从头扫描,整体 O(n²)),
// 因此按归档顺序流式经过每个条目时仅解码头部;
// 读取部分条目后由 rardecode 丢弃剩余部分并前进。
// 固实压缩包的最坏成本约为完整解压一遍,属于一次性后台开销。
func (a *RarArchiver) FillImageDimensions(ctx context.Context, pages []model.MediaPage) {
	targets := make(map[string]int, len(pages))
	for i := range pages {
		if pages[i].Width <= 0 || pages[i].Height <= 0 {
			targets[pages[i].FileName] = i
		}
	}
	if len(targets) == 0 {
		return
	}

	r, err := rardecode.OpenReader(a.path)
	if err != nil {
		return
	}
	defer r.Close()

	for {
		if ctx.Err() != nil {
			return
		}
		header, err := r.Next()
		if err == io.EOF {
			return
		}
		if err != nil {
			return
		}
		if header.IsDir {
			continue
		}
		index, want := targets[header.Name]
		if !want {
			continue
		}
		width, height, ok := DecodeImageDimensions(r)
		if ok {
			pages[index].Width = width
			pages[index].Height = height
		}
		delete(targets, header.Name)
		if len(targets) == 0 {
			return
		}
	}
}

var _ ImageDimensionFiller = (*RarArchiver)(nil)
