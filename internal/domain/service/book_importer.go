package service

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/pkg/utils"
)

// CopyMode 复制模式
type CopyMode string

const (
	CopyModeCopy     CopyMode = "COPY"
	CopyModeMove     CopyMode = "MOVE"
	CopyModeHardlink CopyMode = "HARDLINK"
)

// BookImporter 书籍导入服务
type BookImporter struct{}

// NewBookImporter 创建书籍导入器
func NewBookImporter() *BookImporter {
	return &BookImporter{}
}

// ImportResult 导入结果
type ImportResult struct {
	BookID     string
	SourcePath string
	DestPath   string
	CopyMode   CopyMode
	Success    bool
	Error      error
}

// ImportBook 导入单本书籍
func (i *BookImporter) ImportBook(sourcePath string, destDir string, mode CopyMode) (*ImportResult, error) {
	result := &ImportResult{
		SourcePath: sourcePath,
		CopyMode:   mode,
	}

	// 确保目标目录存在
	if err := os.MkdirAll(destDir, 0755); err != nil {
		result.Error = fmt.Errorf("failed to create dest dir: %w", err)
		return result, result.Error
	}

	// 计算目标路径
	baseName := filepath.Base(sourcePath)
	destPath := filepath.Join(destDir, baseName)
	result.DestPath = destPath

	// 检查源文件是否存在
	if _, err := os.Stat(sourcePath); os.IsNotExist(err) {
		result.Error = fmt.Errorf("source file not found: %s", sourcePath)
		return result, result.Error
	}

	// 根据模式执行不同操作
	var err error
	switch mode {
	case CopyModeCopy:
		err = i.copyFile(sourcePath, destPath)
	case CopyModeMove:
		err = os.Rename(sourcePath, destPath)
		if err != nil {
			// 如果跨分区移动失败，尝试复制后删除
			err = i.copyFile(sourcePath, destPath)
			if err == nil {
				os.Remove(sourcePath)
			}
		}
	case CopyModeHardlink:
		err = os.Link(sourcePath, destPath)
		if err != nil {
			// 硬链接失败，回退到复制
			err = i.copyFile(sourcePath, destPath)
		}
	default:
		err = fmt.Errorf("unknown copy mode: %s", mode)
	}

	if err != nil {
		result.Error = err
		return result, err
	}

	// 生成 Book ID
	result.BookID = utils.GenerateTSID().String()
	result.Success = true

	return result, nil
}

// copyFile 复制文件
func (i *BookImporter) copyFile(src, dst string) error {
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
	if err != nil {
		return err
	}

	// 复制文件权限
	info, err := os.Stat(src)
	if err != nil {
		return nil // 权限复制失败不是关键错误
	}
	return os.Chmod(dst, info.Mode())
}

// BatchImport 批量导入书籍
func (i *BookImporter) BatchImport(sourcePaths []string, destDir string, mode CopyMode) []ImportResult {
	results := make([]ImportResult, len(sourcePaths))

	for idx, path := range sourcePaths {
		result, _ := i.ImportBook(path, destDir, mode)
		results[idx] = *result
	}

	return results
}

// ImportToSeries 导入书籍到指定系列
func (i *BookImporter) ImportToSeries(sourcePath string, series model.Series, mode CopyMode) (*ImportResult, error) {
	return i.ImportBook(sourcePath, series.URL, mode)
}

// UpgradeBookID 升级书籍 ID (用于重新导入)
func (i *BookImporter) UpgradeBookID(book model.Book) string {
	return utils.GenerateTSID().String()
}

// ValidateImportPath 验证导入路径
func (i *BookImporter) ValidateImportPath(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("file not found: %s", path)
		}
		return err
	}

	if info.IsDir() {
		return fmt.Errorf("path is a directory, expected file: %s", path)
	}

	// 检查扩展名
	ext := filepath.Ext(path)
	validExts := []string{".cbz", ".cbr", ".zip", ".rar", ".pdf", ".epub"}
	for _, valid := range validExts {
		if ext == valid {
			return nil
		}
	}

	return fmt.Errorf("unsupported file format: %s", ext)
}

// GetImportStats 获取导入统计
func (i *BookImporter) GetImportStats(results []ImportResult) map[string]int {
	stats := map[string]int{
		"total":    len(results),
		"success":  0,
		"failed":   0,
		"copied":   0,
		"moved":    0,
		"hardlink": 0,
	}

	for _, r := range results {
		if r.Success {
			stats["success"]++
			switch r.CopyMode {
			case CopyModeCopy:
				stats["copied"]++
			case CopyModeMove:
				stats["moved"]++
			case CopyModeHardlink:
				stats["hardlink"]++
			}
		} else {
			stats["failed"]++
		}
	}

	return stats
}

// CleanupFailedImport 清理失败的导入
func (i *BookImporter) CleanupFailedImport(result ImportResult) error {
	if result.Success || result.DestPath == "" {
		return nil
	}

	// 删除可能创建的不完整文件
	if _, err := os.Stat(result.DestPath); err == nil {
		return os.Remove(result.DestPath)
	}

	return nil
}
