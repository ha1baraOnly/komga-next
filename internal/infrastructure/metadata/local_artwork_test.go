package metadata

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLocalArtworkProvider_FindSeriesArtwork(t *testing.T) {
	provider := NewLocalArtworkProvider()

	// 创建临时目录
	tmpDir := t.TempDir()

	// 测试：无封面文件
	artwork, err := provider.FindSeriesArtwork(tmpDir)
	if err != nil {
		t.Fatalf("FindSeriesArtwork failed: %v", err)
	}
	if artwork != nil {
		t.Error("Expected nil when no artwork found")
	}

	// 创建 cover.jpg
	coverPath := filepath.Join(tmpDir, "cover.jpg")
	if err := os.WriteFile(coverPath, []byte("fake image"), 0644); err != nil {
		t.Fatal(err)
	}

	// 测试：找到 cover.jpg
	artwork, err = provider.FindSeriesArtwork(tmpDir)
	if err != nil {
		t.Fatalf("FindSeriesArtwork failed: %v", err)
	}
	if artwork == nil {
		t.Fatal("Expected to find artwork")
	}
	if artwork.FileName != "cover.jpg" {
		t.Errorf("Expected cover.jpg, got %s", artwork.FileName)
	}
	if artwork.MediaType != "image/jpeg" {
		t.Errorf("Expected image/jpeg, got %s", artwork.MediaType)
	}
}

func TestLocalArtworkProvider_FindBookArtwork(t *testing.T) {
	provider := NewLocalArtworkProvider()

	// 创建临时目录
	tmpDir := t.TempDir()
	bookPath := filepath.Join(tmpDir, "MyBook.cbz")

	// 测试：无封面文件
	artwork, err := provider.FindBookArtwork(bookPath)
	if err != nil {
		t.Fatalf("FindBookArtwork failed: %v", err)
	}
	if artwork != nil {
		t.Error("Expected nil when no artwork found")
	}

	// 创建与书籍同名的封面
	coverPath := filepath.Join(tmpDir, "MyBook.jpg")
	if err := os.WriteFile(coverPath, []byte("fake image"), 0644); err != nil {
		t.Fatal(err)
	}

	// 测试：找到封面
	artwork, err = provider.FindBookArtwork(bookPath)
	if err != nil {
		t.Fatalf("FindBookArtwork failed: %v", err)
	}
	if artwork == nil {
		t.Fatal("Expected to find artwork")
	}
	if artwork.FileName != "MyBook.jpg" {
		t.Errorf("Expected MyBook.jpg, got %s", artwork.FileName)
	}
}

func TestLocalArtworkProvider_FindAllArtwork(t *testing.T) {
	provider := NewLocalArtworkProvider()

	// 创建临时目录
	tmpDir := t.TempDir()

	// 创建多个封面文件
	files := []string{"cover.jpg", "poster.png", "folder.webp", "random.txt"}
	for _, f := range files {
		if err := os.WriteFile(filepath.Join(tmpDir, f), []byte("data"), 0644); err != nil {
			t.Fatal(err)
		}
	}

	// 查找所有封面
	artworks, err := provider.FindAllArtwork(tmpDir)
	if err != nil {
		t.Fatalf("FindAllArtwork failed: %v", err)
	}

	// 应该找到 3 个封面（排除 random.txt）
	if len(artworks) != 3 {
		t.Errorf("Expected 3 artworks, got %d", len(artworks))
	}
}

func TestLocalArtworkProvider_ExtensionToMediaType(t *testing.T) {
	provider := NewLocalArtworkProvider()

	tests := []struct {
		ext      string
		expected string
	}{
		{".jpg", "image/jpeg"},
		{".jpeg", "image/jpeg"},
		{".png", "image/png"},
		{".webp", "image/webp"},
		{".gif", "image/gif"},
		{".avif", "image/avif"},
		{".unknown", "application/octet-stream"},
	}

	for _, tt := range tests {
		result := provider.extensionToMediaType(tt.ext)
		if result != tt.expected {
			t.Errorf("extensionToMediaType(%s) = %s, expected %s", tt.ext, result, tt.expected)
		}
	}
}

func TestLocalArtworkProvider_NonexistentDirectory(t *testing.T) {
	provider := NewLocalArtworkProvider()

	// 测试不存在的目录
	_, err := provider.FindAllArtwork("/nonexistent/directory")
	if err == nil {
		t.Error("Expected error for nonexistent directory")
	}
}

// ============ Sidecar Interface Tests ============

func TestLocalArtworkProvider_GetSidecarBookType(t *testing.T) {
	provider := NewLocalArtworkProvider()

	sidecarType := provider.GetSidecarBookType()
	if sidecarType != "ARTWORK" {
		t.Errorf("Expected ARTWORK, got %s", sidecarType)
	}
}

func TestLocalArtworkProvider_GetSidecarBookPrefilter(t *testing.T) {
	provider := NewLocalArtworkProvider()

	patterns := provider.GetSidecarBookPrefilter()
	if len(patterns) == 0 {
		t.Error("Expected at least one prefilter pattern")
	}

	// 验证模式可以匹配预期的文件
	testCases := []struct {
		filename    string
		shouldMatch bool
	}{
		{"book1.jpg", true},
		{"book1-1.jpg", true},
		{"book1.png", true},
		{"book1.webp", true},
		{"book1.txt", false},
		{"book1.cbz", false},
	}

	for _, tc := range testCases {
		matched := false
		for _, pattern := range patterns {
			if pattern.MatchString(tc.filename) {
				matched = true
				break
			}
		}
		if matched != tc.shouldMatch {
			t.Errorf("Pattern match for %s: expected %v, got %v", tc.filename, tc.shouldMatch, matched)
		}
	}
}

func TestLocalArtworkProvider_IsSidecarBookMatch(t *testing.T) {
	provider := NewLocalArtworkProvider()

	testCases := []struct {
		basename    string
		sidecar     string
		shouldMatch bool
	}{
		{"book1", "book1.jpg", true},
		{"book1", "book1-1.jpg", true},
		{"book1", "book1-2.png", true},
		{"book1", "BOOK1.jpg", true}, // 忽略大小写
		{"book1", "book2.jpg", false},
		{"book1", "book10.jpg", false},
		{"MyBook", "MyBook.webp", true},
		{"MyBook", "mybook.webp", true},
		{"MyBook", "MyBook-99.gif", true},
	}

	for _, tc := range testCases {
		result := provider.IsSidecarBookMatch(tc.basename, tc.sidecar)
		if result != tc.shouldMatch {
			t.Errorf("IsSidecarBookMatch(%s, %s): expected %v, got %v", tc.basename, tc.sidecar, tc.shouldMatch, result)
		}
	}
}

func TestLocalArtworkProvider_GetSidecarSeriesType(t *testing.T) {
	provider := NewLocalArtworkProvider()

	sidecarType := provider.GetSidecarSeriesType()
	if sidecarType != "ARTWORK" {
		t.Errorf("Expected ARTWORK, got %s", sidecarType)
	}
}

func TestLocalArtworkProvider_GetSidecarSeriesFilenames(t *testing.T) {
	provider := NewLocalArtworkProvider()

	filenames := provider.GetSidecarSeriesFilenames()
	if len(filenames) == 0 {
		t.Error("Expected at least one series filename")
	}

	// 验证必须包含的文件名
	requiredFiles := []string{"cover.jpg", "poster.png", "folder.webp", "series.jpg"}

	for _, required := range requiredFiles {
		found := false
		for _, filename := range filenames {
			if filename == required {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("Expected %s to be in series filenames", required)
		}
	}
}
