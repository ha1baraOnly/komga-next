package archive

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRarExtractor_ListFiles(t *testing.T) {
	extractor := NewRarExtractor()

	// 测试无效文件路径
	_, err := extractor.ListFiles("/nonexistent/file.rar")
	if err == nil {
		t.Error("Expected error for nonexistent file")
	}
}

func TestRarExtractor_GetFileContent(t *testing.T) {
	extractor := NewRarExtractor()

	// 测试无效文件路径
	_, err := extractor.GetFileContent("/nonexistent/file.rar", "test.jpg")
	if err == nil {
		t.Error("Expected error for nonexistent file")
	}
}

func TestRarExtractor_Extract(t *testing.T) {
	extractor := NewRarExtractor()

	// 测试无效文件路径
	tmpDir := t.TempDir()
	err := extractor.Extract("/nonexistent/file.rar", tmpDir)
	if err == nil {
		t.Error("Expected error for nonexistent file")
	}
}

func TestRarExtractor_GetSortedPages(t *testing.T) {
	extractor := NewRarExtractor()

	// 测试无效文件路径
	_, err := extractor.GetSortedPages("/nonexistent/file.rar")
	if err == nil {
		t.Error("Expected error for nonexistent file")
	}
}

// TestRarExtractor_WithRealFile 使用真实 RAR 文件进行测试
func TestRarExtractor_WithRealFile(t *testing.T) {
	rarFile := resolveArchiveFixturePath(t, "rar4.rar")

	extractor := NewRarExtractor()

	// 测试 ListFiles
	files, err := extractor.ListFiles(rarFile)
	if err != nil {
		t.Fatalf("ListFiles failed: %v", err)
	}
	t.Logf("Found %d files in RAR", len(files))
	for _, f := range files {
		t.Logf("  - %s", f)
	}

	// 测试 GetSortedPages
	pages, err := extractor.GetSortedPages(rarFile)
	if err != nil {
		t.Fatalf("GetSortedPages failed: %v", err)
	}
	t.Logf("Found %d pages in RAR", len(pages))
	for _, p := range pages {
		t.Logf("  - %s (%s, %d bytes)", p.FileName, p.MediaType, p.FileSize)
	}

	// 测试 Extract
	tmpDir := t.TempDir()
	err = extractor.Extract(rarFile, tmpDir)
	if err != nil {
		t.Fatalf("Extract failed: %v", err)
	}

	// 验证文件已解压
	for _, f := range files {
		extractedPath := filepath.Join(tmpDir, f)
		if _, err := os.Stat(extractedPath); os.IsNotExist(err) {
			t.Errorf("Expected file %s to be extracted", f)
		}
	}
}
