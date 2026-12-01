package service

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

// BookPageEditor 书籍页面编辑服务
// 用于删除书籍中匹配哈希的页面
type BookPageEditor struct{}

// NewBookPageEditor 创建页面编辑器
func NewBookPageEditor() *BookPageEditor {
	return &BookPageEditor{}
}

// PageEditResult 页面编辑结果
type PageEditResult struct {
	BookID         string
	OriginalPath   string
	ModifiedPath   string
	RemovedPages   []string
	RemovedCount   int
	RemainingCount int
	Success        bool
	Error          error
}

// RemovePages 从 ZIP/CBZ 书籍中删除指定页面
func (e *BookPageEditor) RemovePages(bookPath string, pagesToRemove []string) (*PageEditResult, error) {
	result := &PageEditResult{
		OriginalPath: bookPath,
	}

	// 创建页面名称集合用于快速查找
	removeSet := make(map[string]bool)
	for _, page := range pagesToRemove {
		removeSet[page] = true
	}

	// 打开源 ZIP
	reader, err := zip.OpenReader(bookPath)
	if err != nil {
		result.Error = fmt.Errorf("failed to open ZIP: %w", err)
		return result, result.Error
	}
	defer reader.Close()

	// 创建临时文件
	tmpFile, err := os.CreateTemp("", "book-edit-*.zip")
	if err != nil {
		result.Error = fmt.Errorf("failed to create temp file: %w", err)
		return result, result.Error
	}
	tmpPath := tmpFile.Name()
	defer func() {
		tmpFile.Close()
		if !result.Success {
			os.Remove(tmpPath)
		}
	}()

	// 创建新 ZIP
	writer := zip.NewWriter(tmpFile)

	for _, file := range reader.File {
		// 检查是否需要删除
		if removeSet[file.Name] {
			result.RemovedPages = append(result.RemovedPages, file.Name)
			result.RemovedCount++
			continue
		}

		// 复制到新 ZIP
		if err := e.copyZipFile(writer, file); err != nil {
			result.Error = fmt.Errorf("failed to copy file: %w", err)
			return result, result.Error
		}
		result.RemainingCount++
	}

	// 关闭写入器
	if err := writer.Close(); err != nil {
		result.Error = fmt.Errorf("failed to close ZIP writer: %w", err)
		return result, result.Error
	}
	tmpFile.Close()

	// 替换原文件
	if err := os.Rename(tmpPath, bookPath); err != nil {
		// 尝试复制后删除
		if err := e.copyFile(tmpPath, bookPath); err != nil {
			result.Error = fmt.Errorf("failed to replace original file: %w", err)
			return result, result.Error
		}
		os.Remove(tmpPath)
	}

	result.ModifiedPath = bookPath
	result.Success = true
	return result, nil
}

// RemoveHashedPages 删除匹配指定哈希的页面
func (e *BookPageEditor) RemoveHashedPages(book model.Book, hashesToRemove map[string]bool) (*PageEditResult, error) {
	if book.Media == nil || len(book.Media.Pages) == 0 {
		return &PageEditResult{
			BookID:  book.ID,
			Success: true,
		}, nil
	}

	// 收集要删除的页面文件名
	var pagesToRemove []string
	for _, page := range book.Media.Pages {
		if page.FileHash != "" && hashesToRemove[page.FileHash] {
			pagesToRemove = append(pagesToRemove, page.FileName)
		}
	}

	if len(pagesToRemove) == 0 {
		return &PageEditResult{
			BookID:         book.ID,
			OriginalPath:   book.URL,
			RemainingCount: len(book.Media.Pages),
			Success:        true,
		}, nil
	}

	result, err := e.RemovePages(book.URL, pagesToRemove)
	if result != nil {
		result.BookID = book.ID
	}
	return result, err
}

// copyZipFile 复制 ZIP 文件条目
func (e *BookPageEditor) copyZipFile(writer *zip.Writer, file *zip.File) error {
	header, err := zip.FileInfoHeader(file.FileInfo())
	if err != nil {
		return err
	}
	header.Name = file.Name
	header.Method = file.Method

	w, err := writer.CreateHeader(header)
	if err != nil {
		return err
	}

	r, err := file.Open()
	if err != nil {
		return err
	}
	defer r.Close()

	_, err = io.Copy(w, r)
	return err
}

// copyFile 复制文件
func (e *BookPageEditor) copyFile(src, dst string) error {
	source, err := os.Open(src)
	if err != nil {
		return err
	}
	defer source.Close()

	dest, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer dest.Close()

	_, err = io.Copy(dest, source)
	return err
}

// GetRemovablePagesCount 获取可删除页面数量
func (e *BookPageEditor) GetRemovablePagesCount(book model.Book, hashes map[string]bool) int {
	if book.Media == nil {
		return 0
	}

	count := 0
	for _, page := range book.Media.Pages {
		if page.FileHash != "" && hashes[page.FileHash] {
			count++
		}
	}
	return count
}

// ValidateZipIntegrity 验证 ZIP 完整性
func (e *BookPageEditor) ValidateZipIntegrity(zipPath string) error {
	reader, err := zip.OpenReader(zipPath)
	if err != nil {
		return fmt.Errorf("failed to open ZIP: %w", err)
	}
	defer reader.Close()

	for _, file := range reader.File {
		rc, err := file.Open()
		if err != nil {
			return fmt.Errorf("failed to open file %s: %w", file.Name, err)
		}
		// 读取内容验证
		_, err = io.Copy(io.Discard, rc)
		rc.Close()
		if err != nil {
			return fmt.Errorf("corrupt file %s: %w", file.Name, err)
		}
	}

	return nil
}

// CreateBackup 创建书籍备份
func (e *BookPageEditor) CreateBackup(bookPath string) (string, error) {
	dir := filepath.Dir(bookPath)
	base := filepath.Base(bookPath)
	ext := filepath.Ext(base)
	name := base[:len(base)-len(ext)]

	backupPath := filepath.Join(dir, name+".backup"+ext)

	if err := e.copyFile(bookPath, backupPath); err != nil {
		return "", err
	}

	return backupPath, nil
}
