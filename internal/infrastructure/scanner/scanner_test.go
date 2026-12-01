package scanner

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewScanner(t *testing.T) {
	s := NewScanner()
	assert.NotNil(t, s)
	assert.NotEmpty(t, s.supportedExtensions)
}

func TestSupportedExtensionsForOptions(t *testing.T) {
	tests := []struct {
		name     string
		options  ScanOptions
		contains []string
		excludes []string
	}{
		{
			name:     "cbx only",
			options:  ScanOptions{ScanCbx: true},
			contains: []string{".cbz", ".zip", ".cbr", ".rar", ".7z", ".cb7"},
			excludes: []string{".pdf", ".epub"},
		},
		{
			name:     "pdf only",
			options:  ScanOptions{ScanPdf: true},
			contains: []string{".pdf"},
			excludes: []string{".cbz", ".epub"},
		},
		{
			name:     "epub only",
			options:  ScanOptions{ScanEpub: true},
			contains: []string{".epub"},
			excludes: []string{".cbz", ".pdf"},
		},
		{
			name:     "all disabled",
			options:  ScanOptions{},
			contains: nil,
			excludes: []string{".cbz", ".pdf", ".epub"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			extensions := SupportedExtensionsForOptions(tt.options)
			for _, ext := range tt.contains {
				assert.Contains(t, extensions, ext)
			}
			for _, ext := range tt.excludes {
				assert.NotContains(t, extensions, ext)
			}
		})
	}
}

func TestScanner_WithExclusions(t *testing.T) {
	s := NewScanner()
	patterns := []string{".git", "node_modules", "*.tmp"}
	result := s.WithExclusions(patterns)
	assert.Equal(t, patterns, s.excludePatterns)
	assert.Equal(t, s, result)
}

func TestScanner_ScanDirectory(t *testing.T) {
	tmpDir := t.TempDir()

	testFiles := []struct {
		path    string
		content string
	}{
		{"book1.cbz", "fake cbz content"},
		{"book2.cbr", "fake cbr content"},
		{"manga/volume1.cbz", "fake manga content"},
		{"docs/readme.txt", "readme content"},
	}

	for _, tf := range testFiles {
		fullPath := filepath.Join(tmpDir, tf.path)
		require.NoError(t, os.MkdirAll(filepath.Dir(fullPath), 0755))
		require.NoError(t, os.WriteFile(fullPath, []byte(tf.content), 0644))
	}

	s := NewScanner()
	ctx := context.Background()

	files, err := s.ScanDirectory(ctx, tmpDir)
	assert.NoError(t, err)
	assert.NotEmpty(t, files)

	var supportedCount int
	for _, f := range files {
		if !f.IsDir && (filepath.Ext(f.Path) == ".cbz" || filepath.Ext(f.Path) == ".cbr") {
			supportedCount++
		}
	}
	assert.Equal(t, 3, supportedCount)
}

func TestScanner_ScanDirectory_WithExclusions(t *testing.T) {
	tmpDir := t.TempDir()

	testDirs := []string{"books", "excluded_dir", ".hidden"}
	for _, d := range testDirs {
		require.NoError(t, os.MkdirAll(filepath.Join(tmpDir, d), 0755))
	}

	require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "books", "book1.cbz"), []byte("content"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "excluded_dir", "book2.cbz"), []byte("content"), 0644))

	s := NewScanner().WithExclusions([]string{"excluded_dir"})
	ctx := context.Background()

	files, err := s.ScanDirectory(ctx, tmpDir)
	assert.NoError(t, err)

	for _, f := range files {
		assert.NotContains(t, f.Path, "excluded_dir")
	}
}

func TestScanner_ScanForSeries(t *testing.T) {
	tmpDir := t.TempDir()

	seriesDirs := []string{
		"Series A",
		"Series B",
		"Collection/Series C",
	}

	for _, d := range seriesDirs {
		fullPath := filepath.Join(tmpDir, d)
		require.NoError(t, os.MkdirAll(fullPath, 0755))
		require.NoError(t, os.WriteFile(filepath.Join(fullPath, "chapter01.cbz"), []byte("content"), 0644))
	}

	s := NewScanner()
	ctx := context.Background()

	folders, err := s.ScanForSeries(ctx, tmpDir)
	assert.NoError(t, err)
	assert.NotEmpty(t, folders)
}

func TestScanner_IsSupportedFile(t *testing.T) {
	s := NewScanner()

	tests := []struct {
		path     string
		expected bool
	}{
		{"book.cbz", true},
		{"book.cbr", true},
		{"book.zip", true},
		{"book.rar", true},
		{"book.epub", true},
		{"book.pdf", true},
		{"book.txt", false},
		{"book.jpg", false},
	}

	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			result := s.isSupportedFile(tt.path)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestScanner_IsSupportedFileWithScanOptions(t *testing.T) {
	s := NewScannerWithOptions(ScanOptions{ScanCbx: true})

	assert.True(t, s.isSupportedFile("book.cbz"))
	assert.False(t, s.isSupportedFile("book.pdf"))
	assert.False(t, s.isSupportedFile("book.epub"))
}

func TestScanner_ShouldExclude(t *testing.T) {
	s := NewScanner().WithExclusions([]string{".git", "node_modules", "@eaDir"})

	tests := []struct {
		path     string
		expected bool
	}{
		// shouldExclude checks the basename of the path
		{"/books/.git", true},
		{"/books/node_modules", true},
		{"/books/@eaDir", true},
		{"/books/manga", false},
		{"/books/.hidden", true}, // hidden directories are excluded by default
	}

	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			result := s.shouldExclude(tt.path)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestScanner_ScanForBooks(t *testing.T) {
	tmpDir := t.TempDir()

	seriesDir := filepath.Join(tmpDir, "Test Series")
	require.NoError(t, os.MkdirAll(seriesDir, 0755))

	testBooks := []string{"chapter01.cbz", "chapter02.cbz", "chapter03.cbr"}
	for _, book := range testBooks {
		require.NoError(t, os.WriteFile(filepath.Join(seriesDir, book), []byte("content"), 0644))
	}
	require.NoError(t, os.WriteFile(filepath.Join(seriesDir, "readme.txt"), []byte("readme"), 0644))

	s := NewScanner()
	ctx := context.Background()

	books, err := s.ScanForBooks(ctx, seriesDir)
	assert.NoError(t, err)
	assert.Len(t, books, 3)

	for _, book := range books {
		assert.False(t, book.IsDir)
		ext := filepath.Ext(book.Path)
		assert.True(t, ext == ".cbz" || ext == ".cbr")
	}
}
