package archive

import (
	"context"
	"errors"
	"io"
	"sort"
	"sync"

	"github.com/bodgit/sevenzip"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

// SevenZipArchiver 7z 格式的 Archiver 实现
type SevenZipArchiver struct {
	reader         *sevenzip.Reader
	closer         io.Closer
	pages          []model.MediaPage
	pagesMu        sync.Mutex
	closeOnce      sync.Once
	closeErr       error
	contentVersion string
}

// NewSevenZipArchiver 创建 7z Archiver
func NewSevenZipArchiver(path string) (*SevenZipArchiver, error) {
	reader, err := sevenzip.OpenReader(path)
	if err != nil {
		return nil, err
	}

	return &SevenZipArchiver{
		reader: &reader.Reader,
		closer: reader,
	}, nil
}

// ListImages 列出所有图片文件
func (a *SevenZipArchiver) ListImages(ctx context.Context) ([]model.MediaPage, error) {
	a.pagesMu.Lock()
	defer a.pagesMu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if a.pages != nil {
		return a.pages, nil
	}

	pages := make([]model.MediaPage, 0)
	for _, file := range a.reader.File {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}

		if file.FileInfo().IsDir() {
			continue
		}

		mediaType := model.MediaTypeFromExtension(file.Name)
		if mediaType.IsImage() {
			pages = append(pages, model.MediaPage{
				FileName:  file.Name,
				MediaType: string(mediaType),
				FileSize:  int64(file.UncompressedSize),
			})
		}
	}

	sort.SliceStable(pages, func(i, j int) bool {
		return NaturalSort(pages[i].FileName, pages[j].FileName)
	})

	a.pages = pages
	return pages, nil
}

// GetEntryContent 获取指定条目的内容
func (a *SevenZipArchiver) GetEntryContent(ctx context.Context, entryName string) ([]byte, error) {
	rc, err := a.GetEntryStream(ctx, entryName)
	if err != nil {
		return nil, err
	}
	data, readErr := io.ReadAll(rc)
	return data, errors.Join(readErr, rc.Close())
}

// Close 关闭归档读取器
func (a *SevenZipArchiver) Close() error {
	a.closeOnce.Do(func() { a.closeErr = a.closer.Close() })
	return a.closeErr
}

// ContentVersion identifies an opened source generation, without reading entries.
// An empty version means this reader cannot provide a pinned source identity.
func (a *SevenZipArchiver) ContentVersion() string { return a.contentVersion }
