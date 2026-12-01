package service

import (
	"archive/zip"
	"bytes"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewBookConverter(t *testing.T) {
	converter := NewBookConverter()
	if converter == nil {
		t.Fatal("Expected non-nil converter")
	}
	if converter.rarExtractor == nil {
		t.Error("Expected non-nil rarExtractor")
	}
	if converter.zipExtractor == nil {
		t.Error("Expected non-nil zipExtractor")
	}
}

func TestBookConverter_DetectFileType(t *testing.T) {
	converter := NewBookConverter()

	tests := []struct {
		header   []byte
		expected string
	}{
		{[]byte{0x50, 0x4B, 0x03, 0x04}, "zip"},
		{[]byte{0x52, 0x61, 0x72, 0x21}, "rar"},
		{[]byte{0x25, 0x50, 0x44, 0x46}, "pdf"},
		{[]byte{0x00, 0x00, 0x00, 0x00}, "unknown"},
		{[]byte{}, "unknown"},
	}

	for _, tt := range tests {
		result := converter.detectFileType(tt.header)
		if result != tt.expected {
			t.Errorf("detectFileType(%v) = %s, expected %s", tt.header, result, tt.expected)
		}
	}
}

func TestBookConverter_TypeToExtension(t *testing.T) {
	converter := NewBookConverter()

	tests := []struct {
		fileType string
		expected string
	}{
		{"zip", ".cbz"},
		{"rar", ".cbr"},
		{"pdf", ".pdf"},
		{"unknown", ""},
	}

	for _, tt := range tests {
		result := converter.typeToExtension(tt.fileType)
		if result != tt.expected {
			t.Errorf("typeToExtension(%s) = %s, expected %s", tt.fileType, result, tt.expected)
		}
	}
}

func TestBookConverter_IsSupportedFormat(t *testing.T) {
	converter := NewBookConverter()

	tests := []struct {
		path     string
		expected bool
	}{
		{"/path/to/file.cbr", true},
		{"/path/to/file.CBR", true},
		{"/path/to/file.rar", true},
		{"/path/to/file.cbz", false},
		{"/path/to/file.pdf", false},
		{"/path/to/file.epub", false},
	}

	for _, tt := range tests {
		result := converter.IsSupportedFormat(tt.path)
		if result != tt.expected {
			t.Errorf("IsSupportedFormat(%s) = %v, expected %v", tt.path, result, tt.expected)
		}
	}
}

func TestBookConverter_RepairExtension(t *testing.T) {
	converter := NewBookConverter()
	tmpDir := t.TempDir()

	// 创建一个 ZIP 文件但命名为 .cbr
	wrongExtFile := filepath.Join(tmpDir, "test.cbr")
	zipContent := []byte{0x50, 0x4B, 0x03, 0x04, 0x00, 0x00, 0x00, 0x00}
	if err := os.WriteFile(wrongExtFile, zipContent, 0644); err != nil {
		t.Fatal(err)
	}

	newPath, err := converter.RepairExtension(wrongExtFile)
	if err != nil {
		t.Fatalf("RepairExtension failed: %v", err)
	}

	// 应该建议 .cbz 扩展名
	if filepath.Ext(newPath) != ".cbz" {
		t.Errorf("Expected .cbz extension, got %s", filepath.Ext(newPath))
	}
}

func TestBookConverter_RepairExtension_CorrectExt(t *testing.T) {
	converter := NewBookConverter()
	tmpDir := t.TempDir()

	// 创建一个正确扩展名的 ZIP 文件
	correctFile := filepath.Join(tmpDir, "test.cbz")
	zipContent := []byte{0x50, 0x4B, 0x03, 0x04, 0x00, 0x00, 0x00, 0x00}
	if err := os.WriteFile(correctFile, zipContent, 0644); err != nil {
		t.Fatal(err)
	}

	newPath, err := converter.RepairExtension(correctFile)
	if err != nil {
		t.Fatalf("RepairExtension failed: %v", err)
	}

	// 应该返回原始路径
	if newPath != correctFile {
		t.Errorf("Expected original path, got %s", newPath)
	}
}

func TestBookConverter_RepairExtension_NonexistentFile(t *testing.T) {
	converter := NewBookConverter()

	_, err := converter.RepairExtension("/nonexistent/file.cbr")
	if err == nil {
		t.Error("Expected error for nonexistent file")
	}
}

func TestBookConverter_CreateZipFromDir(t *testing.T) {
	converter := NewBookConverter()
	tmpDir := t.TempDir()

	// 创建测试目录和文件
	srcDir := filepath.Join(tmpDir, "src")
	if err := os.MkdirAll(srcDir, 0755); err != nil {
		t.Fatal(err)
	}

	// 创建测试文件
	testFile := filepath.Join(srcDir, "test.txt")
	if err := os.WriteFile(testFile, []byte("test content"), 0644); err != nil {
		t.Fatal(err)
	}

	// 创建 ZIP
	outputPath := filepath.Join(tmpDir, "output.zip")
	err := converter.createZipFromDir(srcDir, outputPath)
	if err != nil {
		t.Fatalf("createZipFromDir failed: %v", err)
	}

	// 验证 ZIP 文件存在
	if _, err := os.Stat(outputPath); os.IsNotExist(err) {
		t.Error("Output ZIP file should exist")
	}
}

func TestBookConverter_ConvertToZipPreservesSourceAliases(t *testing.T) {
	data, err := hex.DecodeString("377abcaf271c0004935437a10a000000000000005a0000000000000075a79b65010005776f726c640a000104060001090a00070b010001212101000c0600080a01a86138dd00000501190c000000000000000000000000111500680065006c006c006f002e007400780074000000140a01000074ac32c07cdc01150601002080a4810000")
	require.NoError(t, err)
	for _, link := range []struct {
		name   string
		create func(string, string) error
	}{
		{name: "hardlink", create: os.Link},
		{name: "symlink", create: os.Symlink},
	} {
		t.Run(link.name, func(t *testing.T) {
			dir := t.TempDir()
			source := filepath.Join(dir, "book.7z")
			output := filepath.Join(dir, "book.cbz")
			require.NoError(t, os.WriteFile(source, data, 0o644))
			require.NoError(t, link.create(source, output))
			result, err := NewBookConverter().ConvertToZip(source, dir)
			assert.Error(t, err)
			assert.False(t, result.Success)
			retained, err := os.ReadFile(source)
			require.NoError(t, err)
			assert.Equal(t, data, retained)
		})
	}
}

func TestBookConverter_CreateZipFromDirPropagatesFinalWriteError(t *testing.T) {
	if _, err := os.Stat("/dev/full"); err != nil {
		t.Skip("/dev/full is not available")
	}
	// An empty ZIP first writes to the buffered destination during Close.
	err := NewBookConverter().createZipFromDir(t.TempDir(), "/dev/full")
	assert.Error(t, err)
}

type conversionZipOutput struct {
	bytes.Buffer
	writeErr error
	closeErr error
	events   []string
}

func (o *conversionZipOutput) Write(data []byte) (int, error) {
	o.events = append(o.events, "write")
	if o.writeErr != nil {
		return 0, o.writeErr
	}
	return o.Buffer.Write(data)
}

func (o *conversionZipOutput) Close() error {
	o.events = append(o.events, "close")
	return o.closeErr
}

func TestBookConverter_WriteZipFromDirCloseErrors(t *testing.T) {
	writeErr := errors.New("final write failed")
	closeErr := errors.New("file close failed")
	for _, tc := range []struct {
		name          string
		writeErr      error
		closeErr      error
		missingSource bool
	}{
		{name: "zip_close", writeErr: writeErr},
		{name: "file_close", closeErr: closeErr},
		{name: "both_closes", writeErr: writeErr, closeErr: closeErr},
		{name: "walk_and_closes", missingSource: true, writeErr: writeErr, closeErr: closeErr},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := t.TempDir()
			if tc.missingSource {
				source = filepath.Join(source, "missing")
			}
			output := &conversionZipOutput{writeErr: tc.writeErr, closeErr: tc.closeErr}
			err := writeZipFromDir(source, output)
			if tc.writeErr != nil {
				assert.ErrorIs(t, err, tc.writeErr)
			}
			if tc.closeErr != nil {
				assert.ErrorIs(t, err, tc.closeErr)
			}
			if tc.missingSource {
				assert.ErrorIs(t, err, os.ErrNotExist)
			}
			assert.Equal(t, []string{"write", "close"}, output.events)
		})
	}
}

func TestBookConverter_WriteZipFromDirFinalizesReadableOutput(t *testing.T) {
	source := t.TempDir()
	data := []byte("original contents")
	require.NoError(t, os.WriteFile(filepath.Join(source, "page.jpg"), data, 0o644))
	output := &conversionZipOutput{}
	require.NoError(t, writeZipFromDir(source, output))
	reader, err := zip.NewReader(bytes.NewReader(output.Bytes()), int64(output.Len()))
	require.NoError(t, err)
	require.Len(t, reader.File, 1)
	entry, err := reader.File[0].Open()
	require.NoError(t, err)
	retained, err := io.ReadAll(entry)
	require.NoError(t, err)
	require.NoError(t, entry.Close())
	assert.Equal(t, data, retained)
	assert.Equal(t, []string{"write", "close"}, output.events)
}
