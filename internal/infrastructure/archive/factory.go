package archive

import (
	"fmt"
	"path/filepath"
	"strings"
)

// NewArchiver 根据文件扩展名创建对应的 Archiver
func NewArchiver(path string) (Archiver, error) {
	ext := strings.ToLower(filepath.Ext(path))

	switch ext {
	case ".zip", ".cbz", ".epub":
		return NewZipArchiver(path)
	case ".rar", ".cbr":
		return NewRarArchiver(path)
	case ".7z", ".cb7":
		return NewSevenZipArchiver(path)
	default:
		return nil, fmt.Errorf("unsupported archive format: %s", ext)
	}
}
