package storage

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
)

// FilesystemThumbnailStorage 文件系统缩略图存储实现
type FilesystemThumbnailStorage struct {
	baseDir string
}

// NewFilesystemThumbnailStorage 创建文件系统缩略图存储
func NewFilesystemThumbnailStorage(baseDir string) repository.ThumbnailStorage {
	return &FilesystemThumbnailStorage{baseDir: baseDir}
}

func (s *FilesystemThumbnailStorage) Save(entityType, id string, data []byte, mediaType string) (string, error) {
	if !thumbnailPathSegment(entityType) || !thumbnailPathSegment(id) {
		return "", fmt.Errorf("invalid thumbnail storage identity")
	}
	if _, err := s.root(); err != nil {
		return "", err
	}
	path, err := filepath.Abs(s.getPath(entityType, id, mediaType))
	if err != nil {
		return "", err
	}
	dir := filepath.Dir(path)
	if !s.Owns(entityType, id, path, mediaType) {
		return "", fmt.Errorf("unsafe thumbnail storage path")
	}

	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", err
	}

	if !s.Owns(entityType, id, path, mediaType) {
		return "", fmt.Errorf("unsafe thumbnail storage path")
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		return "", err
	}
	_, writeErr := file.Write(data)
	closeErr := file.Close()
	if writeErr != nil || closeErr != nil {
		_ = os.Remove(path)
		if writeErr != nil {
			return "", writeErr
		}
		return "", closeErr
	}

	return path, nil
}

func (s *FilesystemThumbnailStorage) Load(path string) ([]byte, error) {
	return os.ReadFile(path)
}

// Replace atomically writes data at the canonical path for the identity, even
// when the target already exists. The write goes to a temporary sibling first
// and is renamed over the target so readers never observe partial content.
func (s *FilesystemThumbnailStorage) Replace(entityType, id string, data []byte, mediaType string) (string, error) {
	if !thumbnailPathSegment(entityType) || !thumbnailPathSegment(id) {
		return "", fmt.Errorf("invalid thumbnail storage identity")
	}
	if _, err := s.root(); err != nil {
		return "", err
	}
	path, err := filepath.Abs(s.getPath(entityType, id, mediaType))
	if err != nil {
		return "", err
	}
	dir := filepath.Dir(path)
	if !s.Owns(entityType, id, path, mediaType) {
		return "", fmt.Errorf("unsafe thumbnail storage path")
	}

	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", err
	}

	if !s.Owns(entityType, id, path, mediaType) {
		return "", fmt.Errorf("unsafe thumbnail storage path")
	}
	temp, err := os.CreateTemp(dir, "."+id+".tmp-*")
	if err != nil {
		return "", err
	}
	tempPath := temp.Name()
	_, writeErr := temp.Write(data)
	closeErr := temp.Close()
	if writeErr != nil || closeErr != nil {
		_ = os.Remove(tempPath)
		if writeErr != nil {
			return "", writeErr
		}
		return "", closeErr
	}
	if err := os.Chmod(tempPath, 0644); err != nil {
		_ = os.Remove(tempPath)
		return "", err
	}
	if err := os.Rename(tempPath, path); err != nil {
		_ = os.Remove(tempPath)
		return "", err
	}
	return path, nil
}

func (s *FilesystemThumbnailStorage) Delete(path string) error {
	err := os.Remove(path)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

func thumbnailPathSegment(value string) bool {
	return value != "" && value != "." && value != ".." && !strings.ContainsAny(value, `/\`)
}

// Owns rejects shared legacy names, mismatched kinds/IDs and symlink paths.
func (s *FilesystemThumbnailStorage) Owns(entityType, id, path, mediaType string) bool {
	if !thumbnailPathSegment(entityType) || !thumbnailPathSegment(id) {
		return false
	}
	expected, err := filepath.Abs(s.getPath(entityType, id, mediaType))
	if err != nil {
		return false
	}
	actual, err := filepath.Abs(path)
	if err != nil || actual != expected || path != actual {
		return false
	}
	if _, err := s.root(); err != nil {
		return false
	}
	symlink, err := thumbnailPathHasSymlink(expected)
	return err == nil && !symlink
}

func (s *FilesystemThumbnailStorage) root() (string, error) {
	if strings.TrimSpace(s.baseDir) == "" {
		return "", fmt.Errorf("thumbnail storage root is empty")
	}
	root, err := filepath.Abs(s.baseDir)
	if err != nil {
		return "", err
	}
	if root == string(filepath.Separator) {
		return "", fmt.Errorf("thumbnail storage root is unsafe")
	}
	info, err := os.Stat(root)
	if err != nil && !os.IsNotExist(err) {
		return "", fmt.Errorf("inspect thumbnail storage root: %w", err)
	}
	if err == nil && !info.IsDir() {
		return "", fmt.Errorf("thumbnail storage root is not a directory")
	}
	return root, nil
}

func thumbnailPathHasSymlink(path string) (bool, error) {
	for current := path; ; current = filepath.Dir(current) {
		info, err := os.Lstat(current)
		if err != nil && !os.IsNotExist(err) {
			return false, err
		}
		if err == nil && info.Mode()&os.ModeSymlink != 0 {
			return true, nil
		}
		if current == filepath.Dir(current) {
			return false, nil
		}
	}
}

func thumbnailPathWithin(root, path string) bool {
	relative, err := filepath.Rel(root, path)
	return err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
}

func resolveThumbnailRoot(path string) (string, error) {
	resolved, err := filepath.EvalSymlinks(path)
	if err == nil || !os.IsNotExist(err) {
		return resolved, err
	}
	info, statErr := os.Lstat(path)
	if statErr != nil && !os.IsNotExist(statErr) {
		return "", statErr
	}
	if statErr == nil && info.Mode()&os.ModeSymlink != 0 {
		return "", err
	}
	parent := filepath.Dir(path)
	if parent == path {
		return "", err
	}
	resolvedParent, err := resolveThumbnailRoot(parent)
	if err != nil {
		return "", err
	}
	return filepath.Join(resolvedParent, filepath.Base(path)), nil
}

// IsManaged also quarantines traversal and symlink paths: they must not be
// treated as trusted sidecar sources merely because Owns rejects them.
func (s *FilesystemThumbnailStorage) IsManaged(path string) (bool, error) {
	root, err := s.root()
	if err != nil {
		return false, err
	}
	if path == "" {
		return false, fmt.Errorf("thumbnail path is empty")
	}
	for _, component := range strings.Split(path, string(filepath.Separator)) {
		if component == ".." {
			return true, nil
		}
	}
	actual, err := filepath.Abs(path)
	if err != nil {
		return false, err
	}
	if thumbnailPathWithin(root, actual) {
		return true, nil
	}
	return s.classifyOutsidePath(root, actual)
}

func (s *FilesystemThumbnailStorage) classifyOutsidePath(root, path string) (bool, error) {
	resolvedRoot, err := resolveThumbnailRoot(root)
	if err != nil {
		return false, fmt.Errorf("resolve thumbnail storage root: %w", err)
	}
	symlink, err := thumbnailPathHasSymlink(path)
	if err != nil {
		return false, fmt.Errorf("classify thumbnail path: %w", err)
	}
	if symlink || thumbnailPathWithin(resolvedRoot, path) {
		return true, nil
	}
	info, err := os.Stat(path)
	if err != nil {
		return false, fmt.Errorf("inspect sidecar source: %w", err)
	}
	return !info.Mode().IsRegular(), nil
}

func (s *FilesystemThumbnailStorage) Exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func (s *FilesystemThumbnailStorage) getPath(entityType, id, mediaType string) string {
	ext := ".jpg"
	switch mediaType {
	case "image/png":
		ext = ".png"
	case "image/webp":
		ext = ".webp"
	case "image/gif":
		ext = ".gif"
	}
	// 分片：前2位/前4位/完整ID
	// 为了健壮性，短 ID 场景下回退为可用的最短前缀，避免切片越界 panic
	prefix2 := id
	if len(prefix2) > 2 {
		prefix2 = prefix2[:2]
	}
	prefix4 := id
	if len(prefix4) > 4 {
		prefix4 = prefix4[:4]
	}
	return filepath.Join(s.baseDir, entityType, prefix2, prefix4, id+ext)
}

// GetBaseDir 获取基础目录
func (s *FilesystemThumbnailStorage) GetBaseDir() string {
	return s.baseDir
}
