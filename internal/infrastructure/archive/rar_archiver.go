package archive

import (
	"context"
	"io"
	"os"
	"sort"
	"sync"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/nwaples/rardecode/v2"
)

// RarArchiver RAR 格式的 Archiver 实现
type RarArchiver struct {
	path       string
	pages      []model.MediaPage
	entryIndex map[string]int // 文件名到索引位置的映射
	mu         sync.RWMutex
}

// NewRarArchiver 创建 RAR Archiver
func NewRarArchiver(path string) (*RarArchiver, error) {
	return &RarArchiver{path: path}, nil
}

// ListImages 列出所有图片文件
func (a *RarArchiver) ListImages(ctx context.Context) ([]model.MediaPage, error) {
	a.mu.RLock()
	if a.pages != nil {
		pages := a.pages
		a.mu.RUnlock()
		return pages, nil
	}
	a.mu.RUnlock()

	a.mu.Lock()
	defer a.mu.Unlock()

	// 双重检查，防止并发重复构建
	if a.pages != nil {
		return a.pages, nil
	}

	r, err := rardecode.OpenReader(a.path)
	if err != nil {
		return nil, err
	}
	defer r.Close()

	var pages []model.MediaPage
	entryIndex := make(map[string]int)
	index := 0

	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}

		header, err := r.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}

		if header.IsDir {
			continue
		}

		// 记录所有非目录条目的索引位置（不仅仅是图片）。
		// GetEntry* uses the same non-directory index to avoid directory offset drift.
		entryIndex[header.Name] = index
		index++

		mediaType := model.MediaTypeFromExtension(header.Name)
		if mediaType.IsImage() {
			pages = append(pages, model.MediaPage{
				FileName:  header.Name,
				MediaType: string(mediaType),
				FileSize:  header.UnPackedSize,
			})
		}
	}

	sort.SliceStable(pages, func(i, j int) bool {
		return NaturalSort(pages[i].FileName, pages[j].FileName)
	})

	a.pages = pages
	a.entryIndex = entryIndex
	return pages, nil
}

// GetEntryContent 获取指定条目的内容
func (a *RarArchiver) GetEntryContent(ctx context.Context, entryName string) ([]byte, error) {
	// 如果索引已构建，使用索引加速查找
	a.mu.RLock()
	targetIndex, hasIndex := a.entryIndex[entryName]
	a.mu.RUnlock()

	r, err := rardecode.OpenReader(a.path)
	if err != nil {
		return nil, err
	}
	defer r.Close()

	currentIndex := 0
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}

		header, err := r.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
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
			return io.ReadAll(r)
		}

		currentIndex++

		// 如果有索引且已经超过目标位置，说明文件不存在
		if hasIndex && currentIndex > targetIndex {
			break
		}
	}

	return nil, os.ErrNotExist
}

// Close 关闭归档读取器
func (a *RarArchiver) Close() error {
	return nil
}
