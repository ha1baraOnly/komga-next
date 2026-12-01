package archive

import (
	"archive/zip"
	"context"
	"errors"
	"io"
	"os"
	"sort"
	"sync"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

// ZipArchiver ZIP 格式的 Archiver 实现
type ZipArchiver struct {
	reader         *zip.Reader
	closer         io.Closer
	pages          []model.MediaPage
	pagesMu        sync.Mutex
	closeOnce      sync.Once
	closeErr       error
	contentVersion string

	// 为流式和内容读取建立索引，避免每次线性扫描
	entryByDecodedName map[string]*zip.File
	entryByRawName     map[string]*zip.File
}

// NewZipArchiver 创建 ZIP Archiver
func NewZipArchiver(path string) (*ZipArchiver, error) {
	reader, err := zip.OpenReader(path)
	if err != nil {
		if reader != nil {
			err = errors.Join(err, reader.Close())
		}
		return nil, err
	}

	return newZipArchiver(&reader.Reader, reader), nil
}

func newZipArchiver(reader *zip.Reader, closer io.Closer) *ZipArchiver {
	a := &ZipArchiver{
		reader:             reader,
		closer:             closer,
		entryByDecodedName: make(map[string]*zip.File, len(reader.File)),
		entryByRawName:     make(map[string]*zip.File, len(reader.File)),
	}
	a.buildEntryIndex()

	return a
}

func (a *ZipArchiver) buildEntryIndex() {
	for _, file := range a.reader.File {
		if file == nil {
			continue
		}

		// 原始名（兼容历史数据）
		a.entryByRawName[file.Name] = file

		// 解码后的标准名（当前分析产出的 fileName）
		decodedName := DecodeName(file)
		a.entryByDecodedName[decodedName] = file
	}
}

func (a *ZipArchiver) getEntry(entryName string) (*zip.File, bool) {
	if file, ok := a.entryByDecodedName[entryName]; ok {
		return file, true
	}
	if file, ok := a.entryByRawName[entryName]; ok {
		return file, true
	}
	return nil, false
}

// ListImages 列出所有图片文件
func (a *ZipArchiver) ListImages(ctx context.Context) ([]model.MediaPage, error) {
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

		decodedName := DecodeName(file)
		mediaType := model.MediaTypeFromExtension(decodedName)

		if mediaType.IsImage() {
			pages = append(pages, model.MediaPage{
				FileName:  decodedName,
				MediaType: string(mediaType),
				FileSize:  int64(file.UncompressedSize64),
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
func (a *ZipArchiver) GetEntryContent(ctx context.Context, entryName string) ([]byte, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	default:
	}

	file, ok := a.getEntry(entryName)
	if !ok {
		return nil, os.ErrNotExist
	}

	rc, err := file.Open()
	if err != nil {
		return nil, err
	}
	data, readErr := io.ReadAll(rc)
	return data, errors.Join(readErr, rc.Close())
}

// Close 关闭归档读取器
func (a *ZipArchiver) Close() error {
	a.closeOnce.Do(func() { a.closeErr = a.closer.Close() })
	return a.closeErr
}

// ContentVersion identifies an opened source generation, without reading entries.
// An empty version means this reader cannot provide a pinned source identity.
func (a *ZipArchiver) ContentVersion() string { return a.contentVersion }
