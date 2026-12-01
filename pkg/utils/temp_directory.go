package utils

import (
	"fmt"
	"os"
	"path/filepath"
)

// TempDirectoryError 临时目录检查错误
type TempDirectoryError struct {
	Path    string
	Message string
	Cause   error
}

func (e *TempDirectoryError) Error() string {
	if e.Cause != nil {
		return fmt.Sprintf("%s: %s (%v)", e.Message, e.Path, e.Cause)
	}
	return fmt.Sprintf("%s: %s", e.Message, e.Path)
}

func (e *TempDirectoryError) Unwrap() error {
	return e.Cause
}

// CheckTempDirectory 检查临时目录是否存在且可写
// 如果目录不存在，会尝试创建它
// 如果无法创建或不可写，会返回错误
func CheckTempDirectory() error {
	return CheckTempDirectoryPath(os.TempDir())
}

// CheckTempDirectoryPath 检查指定的临时目录路径
// 如果目录不存在，会尝试创建它
// 如果无法创建或不可写，会返回错误
func CheckTempDirectoryPath(tmpDir string) error {
	if tmpDir == "" {
		return &TempDirectoryError{
			Path:    "",
			Message: "temp directory path is not defined",
		}
	}

	// 检查目录是否存在
	info, err := os.Stat(tmpDir)
	if os.IsNotExist(err) {
		// 目录不存在，尝试创建
		if err := os.MkdirAll(tmpDir, 0755); err != nil {
			return &TempDirectoryError{
				Path:    tmpDir,
				Message: "could not create missing temp directory",
				Cause:   err,
			}
		}
		// 重新获取文件信息
		info, err = os.Stat(tmpDir)
		if err != nil {
			return &TempDirectoryError{
				Path:    tmpDir,
				Message: "could not stat temp directory after creation",
				Cause:   err,
			}
		}
	} else if err != nil {
		return &TempDirectoryError{
			Path:    tmpDir,
			Message: "could not access temp directory",
			Cause:   err,
		}
	}

	// 检查是否是目录
	if !info.IsDir() {
		return &TempDirectoryError{
			Path:    tmpDir,
			Message: "temp directory path is not a directory",
		}
	}

	// 检查是否可写
	if err := checkWritable(tmpDir); err != nil {
		return &TempDirectoryError{
			Path:    tmpDir,
			Message: "temp directory is not writable",
			Cause:   err,
		}
	}

	return nil
}

// checkWritable 通过创建临时文件来检查目录是否可写
func checkWritable(dir string) error {
	testFile := filepath.Join(dir, ".komga-temp-check")
	f, err := os.Create(testFile)
	if err != nil {
		return err
	}
	f.Close()
	return os.Remove(testFile)
}

// GetTempDir 获取临时目录路径，确保其存在且可写
// 如果检查失败会返回错误
func GetTempDir() (string, error) {
	tmpDir := os.TempDir()
	if err := CheckTempDirectoryPath(tmpDir); err != nil {
		return "", err
	}
	return tmpDir, nil
}

// GetOrCreateTempSubdir 在临时目录下创建指定名称的子目录
// 如果子目录已存在则直接返回其路径
func GetOrCreateTempSubdir(name string) (string, error) {
	tmpDir, err := GetTempDir()
	if err != nil {
		return "", err
	}

	subDir := filepath.Join(tmpDir, name)
	if err := os.MkdirAll(subDir, 0755); err != nil {
		return "", &TempDirectoryError{
			Path:    subDir,
			Message: "could not create temp subdirectory",
			Cause:   err,
		}
	}

	return subDir, nil
}

// CreateTempFile 在临时目录下创建临时文件
func CreateTempFile(pattern string) (*os.File, error) {
	tmpDir, err := GetTempDir()
	if err != nil {
		return nil, err
	}
	return os.CreateTemp(tmpDir, pattern)
}

// CreateTempDir 在临时目录下创建临时子目录
func CreateTempDir(pattern string) (string, error) {
	tmpDir, err := GetTempDir()
	if err != nil {
		return "", err
	}
	return os.MkdirTemp(tmpDir, pattern)
}
