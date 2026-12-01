package kobo

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNewKepubConverter(t *testing.T) {
	converter := NewKepubConverter("/usr/bin/kepubify")
	if converter == nil {
		t.Fatal("Expected non-nil converter")
	}
}

func TestKepubConverter_IsEPUB(t *testing.T) {
	converter := NewKepubConverter("")

	tests := []struct {
		path     string
		expected bool
	}{
		{"/path/to/book.epub", true},
		{"/path/to/book.EPUB", true},
		{"/path/to/book.pdf", false},
		{"/path/to/book.kepub.epub", true}, // still ends with .epub
	}

	for _, tt := range tests {
		result := converter.IsEPUB(tt.path)
		if result != tt.expected {
			t.Errorf("IsEPUB(%s) = %v, expected %v", tt.path, result, tt.expected)
		}
	}
}

func TestKepubConverter_IsKEPUB(t *testing.T) {
	converter := NewKepubConverter("")

	tests := []struct {
		path     string
		expected bool
	}{
		{"/path/to/book.kepub.epub", true},
		{"/path/to/book.KEPUB.EPUB", true},
		{"/path/to/book.epub", false},
	}

	for _, tt := range tests {
		result := converter.IsKEPUB(tt.path)
		if result != tt.expected {
			t.Errorf("IsKEPUB(%s) = %v, expected %v", tt.path, result, tt.expected)
		}
	}
}

func TestKepubConverter_NeedsConversion(t *testing.T) {
	converter := NewKepubConverter("")

	tests := []struct {
		path     string
		expected bool
	}{
		{"/path/to/book.epub", true},
		{"/path/to/book.kepub.epub", false},
		{"/path/to/book.pdf", false},
	}

	for _, tt := range tests {
		result := converter.NeedsConversion(tt.path)
		if result != tt.expected {
			t.Errorf("NeedsConversion(%s) = %v, expected %v", tt.path, result, tt.expected)
		}
	}
}

func TestKepubConverter_GetExpectedOutputPath(t *testing.T) {
	converter := NewKepubConverter("")

	outputPath := converter.GetExpectedOutputPath("/books/mybook.epub", "/output")
	expected := filepath.Join("/output", "mybook.kepub.epub")

	if outputPath != expected {
		t.Errorf("Expected %s, got %s", expected, outputPath)
	}
}

func TestKepubConverter_Convert_NoKepubify(t *testing.T) {
	converter := NewKepubConverter("") // 没有 kepubify
	tmpDir := t.TempDir()

	// 创建测试 EPUB
	epubPath := filepath.Join(tmpDir, "test.epub")
	if err := os.WriteFile(epubPath, []byte("fake epub content"), 0644); err != nil {
		t.Fatal(err)
	}

	outputDir := filepath.Join(tmpDir, "output")
	result, err := converter.Convert(epubPath, outputDir)

	if err != nil {
		t.Fatalf("Convert failed: %v", err)
	}
	if !result.Success {
		t.Errorf("Expected success, got error: %v", result.Error)
	}

	// 检查输出文件
	if _, err := os.Stat(result.OutputPath); os.IsNotExist(err) {
		t.Error("Output file should exist")
	}
}

func TestKepubConverter_Convert_NotFound(t *testing.T) {
	converter := NewKepubConverter("")

	result, err := converter.Convert("/nonexistent/file.epub", "/output")

	if err == nil {
		t.Error("Expected error for nonexistent file")
	}
	if result.Success {
		t.Error("Should not succeed")
	}
}
