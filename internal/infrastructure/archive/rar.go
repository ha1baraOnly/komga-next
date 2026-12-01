package archive

import (
	"io"
	"os"
	"path/filepath"
	"sort"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/nwaples/rardecode/v2"
)

// RarExtractor RAR 解压器 (支持 RAR4 和 RAR5)
type RarExtractor struct{}

// NewRarExtractor 创建 RAR 解压器
func NewRarExtractor() *RarExtractor {
	return &RarExtractor{}
}

// Extract 解压 RAR 文件到目标目录
func (e *RarExtractor) Extract(rarPath, destDir string) error {
	r, err := rardecode.OpenReader(rarPath)
	if err != nil {
		return err
	}
	defer r.Close()

	for {
		header, err := r.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}

		// 跳过目录
		if header.IsDir {
			continue
		}

		destPath := filepath.Join(destDir, header.Name)

		// 确保目录存在
		if err := os.MkdirAll(filepath.Dir(destPath), 0755); err != nil {
			return err
		}

		// 解压文件
		if err := e.extractFile(r, destPath); err != nil {
			return err
		}
	}

	return nil
}

func (e *RarExtractor) extractFile(r *rardecode.ReadCloser, destPath string) error {
	outFile, err := os.Create(destPath)
	if err != nil {
		return err
	}
	defer outFile.Close()

	_, err = io.Copy(outFile, r)
	return err
}

// ListFiles 列出 RAR 文件中的所有文件
func (e *RarExtractor) ListFiles(rarPath string) ([]string, error) {
	r, err := rardecode.OpenReader(rarPath)
	if err != nil {
		return nil, err
	}
	defer r.Close()

	var files []string
	for {
		header, err := r.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}

		if !header.IsDir {
			files = append(files, header.Name)
		}
	}

	return files, nil
}

// GetFileContent 获取 RAR 中特定文件的内容
func (e *RarExtractor) GetFileContent(rarPath, fileName string) ([]byte, error) {
	r, err := rardecode.OpenReader(rarPath)
	if err != nil {
		return nil, err
	}
	defer r.Close()

	for {
		header, err := r.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}

		if header.Name == fileName {
			return io.ReadAll(r)
		}
	}

	return nil, os.ErrNotExist
}

// GetSortedPages 获取排序后的页面列表
func (e *RarExtractor) GetSortedPages(rarPath string) ([]model.MediaPage, error) {
	r, err := rardecode.OpenReader(rarPath)
	if err != nil {
		return nil, err
	}
	defer r.Close()

	var pages []model.MediaPage
	for {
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

		mediaType := model.MediaTypeFromExtension(header.Name)
		if mediaType.IsImage() {
			pages = append(pages, model.MediaPage{
				FileName:  header.Name,
				MediaType: string(mediaType),
				FileSize:  header.UnPackedSize,
			})
		}
	}

	// 自然排序
	sort.SliceStable(pages, func(i, j int) bool {
		return NaturalSort(pages[i].FileName, pages[j].FileName)
	})

	return pages, nil
}
