package archive

import (
	"io"
	"os"
	"path/filepath"
	"sort"

	"github.com/bodgit/sevenzip"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

// SevenZipExtractor 7z 解压器
type SevenZipExtractor struct{}

// NewSevenZipExtractor 创建 7z 解压器
func NewSevenZipExtractor() *SevenZipExtractor {
	return &SevenZipExtractor{}
}

// Extract 解压 7z 文件
func (e *SevenZipExtractor) Extract(archivePath, destDir string) error {
	reader, err := sevenzip.OpenReader(archivePath)
	if err != nil {
		return err
	}
	defer reader.Close()

	for _, file := range reader.File {
		if file.FileInfo().IsDir() {
			continue
		}

		destPath := filepath.Join(destDir, file.Name)

		// 确保目录存在
		if err := os.MkdirAll(filepath.Dir(destPath), 0755); err != nil {
			return err
		}

		// 解压文件
		if err := e.extractFile(file, destPath); err != nil {
			return err
		}
	}

	return nil
}

func (e *SevenZipExtractor) extractFile(file *sevenzip.File, destPath string) error {
	rc, err := file.Open()
	if err != nil {
		return err
	}
	defer rc.Close()

	outFile, err := os.Create(destPath)
	if err != nil {
		return err
	}
	defer outFile.Close()

	_, err = io.Copy(outFile, rc)
	return err
}

// ListFiles 列出 7z 文件中的所有文件
func (e *SevenZipExtractor) ListFiles(archivePath string) ([]string, error) {
	reader, err := sevenzip.OpenReader(archivePath)
	if err != nil {
		return nil, err
	}
	defer reader.Close()

	var files []string
	for _, file := range reader.File {
		if !file.FileInfo().IsDir() {
			files = append(files, file.Name)
		}
	}

	return files, nil
}

// GetFileContent 获取 7z 中特定文件的内容
func (e *SevenZipExtractor) GetFileContent(archivePath, fileName string) ([]byte, error) {
	reader, err := sevenzip.OpenReader(archivePath)
	if err != nil {
		return nil, err
	}
	defer reader.Close()

	for _, file := range reader.File {
		if file.Name == fileName {
			rc, err := file.Open()
			if err != nil {
				return nil, err
			}
			defer rc.Close()

			return io.ReadAll(rc)
		}
	}

	return nil, os.ErrNotExist
}

// GetSortedPages 获取排序后的页面列表
func (e *SevenZipExtractor) GetSortedPages(archivePath string) ([]model.MediaPage, error) {
	reader, err := sevenzip.OpenReader(archivePath)
	if err != nil {
		return nil, err
	}
	defer reader.Close()

	var pages []model.MediaPage
	for _, file := range reader.File {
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

	// 自然排序
	sort.SliceStable(pages, func(i, j int) bool {
		return NaturalSort(pages[i].FileName, pages[j].FileName)
	})

	return pages, nil
}
