package archive

import (
	"archive/zip"
	"io"
	"os"
	"path/filepath"
	"sort"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

// ZipExtractor ZIP 解压器
type ZipExtractor struct{}

// NewZipExtractor 创建 ZIP 解压器
func NewZipExtractor() *ZipExtractor {
	return &ZipExtractor{}
}

// decodeName 使用统一的编码处理函数
// 已废弃：使用 DecodeName 替代
func decodeName(f *zip.File) string {
	return DecodeName(f)
}

// Extract 解压 ZIP 文件
func (e *ZipExtractor) Extract(zipPath, destDir string) error {
	reader, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer reader.Close()

	for _, file := range reader.File {
		if file.FileInfo().IsDir() {
			continue
		}

		destPath := filepath.Join(destDir, decodeName(file))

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

func (e *ZipExtractor) extractFile(file *zip.File, destPath string) error {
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

// ListFiles 列出 ZIP 文件中的所有文件
func (e *ZipExtractor) ListFiles(zipPath string) ([]string, error) {
	reader, err := zip.OpenReader(zipPath)
	if err != nil {
		return nil, err
	}
	defer reader.Close()

	var files []string
	for _, file := range reader.File {
		if !file.FileInfo().IsDir() {
			files = append(files, decodeName(file))
		}
	}

	return files, nil
}

// GetFileContent 获取 ZIP 中特定文件的内容
func (e *ZipExtractor) GetFileContent(zipPath, fileName string) ([]byte, error) {
	reader, err := zip.OpenReader(zipPath)
	if err != nil {
		return nil, err
	}
	defer reader.Close()

	for _, file := range reader.File {
		if decodeName(file) == fileName {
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
func (e *ZipExtractor) GetSortedPages(zipPath string) ([]model.MediaPage, error) {
	reader, err := zip.OpenReader(zipPath)
	if err != nil {
		return nil, err
	}
	defer reader.Close()

	var pages []model.MediaPage
	for _, file := range reader.File {
		if file.FileInfo().IsDir() {
			continue
		}

		decodedName := decodeName(file)
		mediaType := model.MediaTypeFromExtension(decodedName)
		if mediaType.IsImage() {
			pages = append(pages, model.MediaPage{
				FileName:  decodedName,
				MediaType: string(mediaType),
				FileSize:  int64(file.UncompressedSize64),
			})
		}
	}

	// 自然排序
	sort.SliceStable(pages, func(i, j int) bool {
		return NaturalSort(pages[i].FileName, pages[j].FileName)
	})

	return pages, nil
}

// CreateZip 创建 ZIP 文件
func CreateZip(zipPath string, files map[string][]byte) error {
	outFile, err := os.Create(zipPath)
	if err != nil {
		return err
	}
	defer outFile.Close()

	writer := zip.NewWriter(outFile)
	defer writer.Close()

	for name, content := range files {
		w, err := writer.Create(name)
		if err != nil {
			return err
		}
		if _, err := w.Write(content); err != nil {
			return err
		}
	}

	return nil
}

// AddToZip 向 ZIP 添加文件
func AddToZip(zipPath, fileName string, content []byte) error {
	// 读取现有 ZIP
	existingFiles := make(map[string][]byte)

	if _, err := os.Stat(zipPath); err == nil {
		reader, err := zip.OpenReader(zipPath)
		if err != nil {
			return err
		}

		for _, file := range reader.File {
			rc, err := file.Open()
			if err != nil {
				reader.Close()
				return err
			}
			data, err := io.ReadAll(rc)
			rc.Close()
			if err != nil {
				reader.Close()
				return err
			}
			existingFiles[file.Name] = data
		}
		reader.Close()
	}

	// 添加新文件
	existingFiles[fileName] = content

	// 重新创建 ZIP
	return CreateZip(zipPath, existingFiles)
}
