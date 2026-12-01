package utils

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCheckTempDirectory(t *testing.T) {
	// 检查系统临时目录应该成功
	err := CheckTempDirectory()
	if err != nil {
		t.Errorf("CheckTempDirectory() failed: %v", err)
	}
}

func TestCheckTempDirectoryPath(t *testing.T) {
	t.Run("existing writable directory", func(t *testing.T) {
		// 使用已存在的临时目录
		tmpDir := t.TempDir()
		err := CheckTempDirectoryPath(tmpDir)
		if err != nil {
			t.Errorf("CheckTempDirectoryPath(%s) failed: %v", tmpDir, err)
		}
	})

	t.Run("non-existent directory is created", func(t *testing.T) {
		tmpDir := t.TempDir()
		newDir := filepath.Join(tmpDir, "new-subdir", "nested")

		err := CheckTempDirectoryPath(newDir)
		if err != nil {
			t.Errorf("CheckTempDirectoryPath(%s) failed: %v", newDir, err)
		}

		// 验证目录已创建
		info, err := os.Stat(newDir)
		if err != nil {
			t.Errorf("Directory should exist after check: %v", err)
		}
		if !info.IsDir() {
			t.Error("Created path should be a directory")
		}
	})

	t.Run("empty path returns error", func(t *testing.T) {
		err := CheckTempDirectoryPath("")
		if err == nil {
			t.Error("Expected error for empty path")
		}
		tempErr, ok := err.(*TempDirectoryError)
		if !ok {
			t.Errorf("Expected TempDirectoryError, got %T", err)
		} else if tempErr.Message != "temp directory path is not defined" {
			t.Errorf("Expected 'temp directory path is not defined', got %s", tempErr.Message)
		}
	})

	t.Run("file path returns error", func(t *testing.T) {
		tmpDir := t.TempDir()
		filePath := filepath.Join(tmpDir, "test-file")

		// 创建一个文件
		f, err := os.Create(filePath)
		if err != nil {
			t.Fatal(err)
		}
		f.Close()

		err = CheckTempDirectoryPath(filePath)
		if err == nil {
			t.Error("Expected error for file path")
		}
		tempErr, ok := err.(*TempDirectoryError)
		if !ok {
			t.Errorf("Expected TempDirectoryError, got %T", err)
		} else if tempErr.Message != "temp directory path is not a directory" {
			t.Errorf("Expected 'temp directory path is not a directory', got %s", tempErr.Message)
		}
	})
}

func TestTempDirectoryError(t *testing.T) {
	t.Run("error with cause", func(t *testing.T) {
		cause := os.ErrPermission
		err := &TempDirectoryError{
			Path:    "/some/path",
			Message: "test message",
			Cause:   cause,
		}
		expected := "test message: /some/path (permission denied)"
		if err.Error() != expected {
			t.Errorf("Expected %q, got %q", expected, err.Error())
		}
		if err.Unwrap() != cause {
			t.Error("Unwrap should return the cause")
		}
	})

	t.Run("error without cause", func(t *testing.T) {
		err := &TempDirectoryError{
			Path:    "/some/path",
			Message: "test message",
		}
		expected := "test message: /some/path"
		if err.Error() != expected {
			t.Errorf("Expected %q, got %q", expected, err.Error())
		}
		if err.Unwrap() != nil {
			t.Error("Unwrap should return nil")
		}
	})
}

func TestGetTempDir(t *testing.T) {
	tmpDir, err := GetTempDir()
	if err != nil {
		t.Errorf("GetTempDir() failed: %v", err)
	}
	if tmpDir == "" {
		t.Error("GetTempDir() should return non-empty path")
	}

	// 验证目录存在
	info, err := os.Stat(tmpDir)
	if err != nil {
		t.Errorf("Temp directory should exist: %v", err)
	}
	if !info.IsDir() {
		t.Error("Should be a directory")
	}
}

func TestGetOrCreateTempSubdir(t *testing.T) {
	subDir, err := GetOrCreateTempSubdir("komga-test-subdir")
	if err != nil {
		t.Errorf("GetOrCreateTempSubdir() failed: %v", err)
	}

	// 验证目录存在
	info, err := os.Stat(subDir)
	if err != nil {
		t.Errorf("Subdirectory should exist: %v", err)
	}
	if !info.IsDir() {
		t.Error("Should be a directory")
	}

	// 再次调用应该成功
	subDir2, err := GetOrCreateTempSubdir("komga-test-subdir")
	if err != nil {
		t.Errorf("Second call to GetOrCreateTempSubdir() failed: %v", err)
	}
	if subDir != subDir2 {
		t.Errorf("Expected same path, got %s vs %s", subDir, subDir2)
	}

	// 清理
	os.RemoveAll(subDir)
}

func TestCreateTempFile(t *testing.T) {
	f, err := CreateTempFile("komga-test-*.tmp")
	if err != nil {
		t.Errorf("CreateTempFile() failed: %v", err)
	}
	defer os.Remove(f.Name())
	defer f.Close()

	// 验证文件存在
	info, err := os.Stat(f.Name())
	if err != nil {
		t.Errorf("Temp file should exist: %v", err)
	}
	if info.IsDir() {
		t.Error("Should be a file, not a directory")
	}
}

func TestCreateTempDir(t *testing.T) {
	dir, err := CreateTempDir("komga-test-*")
	if err != nil {
		t.Errorf("CreateTempDir() failed: %v", err)
	}
	defer os.RemoveAll(dir)

	// 验证目录存在
	info, err := os.Stat(dir)
	if err != nil {
		t.Errorf("Temp directory should exist: %v", err)
	}
	if !info.IsDir() {
		t.Error("Should be a directory")
	}
}

func TestCheckWritable(t *testing.T) {
	t.Run("writable directory", func(t *testing.T) {
		tmpDir := t.TempDir()
		err := checkWritable(tmpDir)
		if err != nil {
			t.Errorf("checkWritable() failed for writable dir: %v", err)
		}
	})

	t.Run("non-existent directory", func(t *testing.T) {
		err := checkWritable("/non-existent-directory-12345")
		if err == nil {
			t.Error("Expected error for non-existent directory")
		}
	})
}
