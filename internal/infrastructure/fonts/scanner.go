package fonts

import (
	"os"
	"path/filepath"
	"strings"
)

// FontInfo 字体信息
type FontInfo struct {
	Family   string
	Filename string
	Path     string
}

// Scanner 字体扫描器
type Scanner struct {
	fontDir string
}

// NewScanner 创建字体扫描器
func NewScanner(fontDir string) *Scanner {
	return &Scanner{fontDir: fontDir}
}

// Scan 扫描字体目录（Komga 兼容模式：子目录名为字体家族）
func (s *Scanner) Scan() (map[string][]FontInfo, error) {
	fonts := make(map[string][]FontInfo)
	supportedExts := []string{".woff", ".woff2", ".ttf", ".otf"}

	entries, err := os.ReadDir(s.fontDir)
	if err != nil {
		return nil, err
	}

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		family := entry.Name()
		familyPath := filepath.Join(s.fontDir, family)

		files, err := os.ReadDir(familyPath)
		if err != nil {
			continue
		}

		for _, file := range files {
			if file.IsDir() {
				continue
			}

			ext := strings.ToLower(filepath.Ext(file.Name()))
			if !contains(supportedExts, ext) {
				continue
			}

			fonts[family] = append(fonts[family], FontInfo{
				Family:   family,
				Filename: file.Name(),
				Path:     filepath.Join(familyPath, file.Name()),
			})
		}
	}

	return fonts, nil
}

func contains(slice []string, item string) bool {
	for _, s := range slice {
		if s == item {
			return true
		}
	}
	return false
}
