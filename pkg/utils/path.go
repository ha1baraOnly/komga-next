package utils

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
)

var (
	ErrEmptyPath             = errors.New("path is empty")
	ErrPathNotAbsolute       = errors.New("path is not absolute")
	ErrUnsupportedPathScheme = errors.New("unsupported path scheme")
	ErrUnsafeDeletePath      = errors.New("unsafe delete path")
)

// NormalizeLocalPath validates and normalizes plain filesystem paths into absolute local paths.
//
// Empty input returns an empty string without error.
func NormalizeLocalPath(input string) (string, error) {
	raw := strings.TrimSpace(input)
	if raw == "" {
		return "", nil
	}
	if idx := strings.Index(raw, ":"); idx > 0 {
		// On Linux absolute path must start with '/'; reject URI-like values such as file://...
		if strings.Contains(raw, "://") || strings.EqualFold(raw[:idx], "file") {
			return "", fmt.Errorf("%w: %s", ErrUnsupportedPathScheme, raw[:idx])
		}
	}

	cleaned := filepath.Clean(raw)
	if cleaned == "." || cleaned == "" {
		return "", ErrEmptyPath
	}
	if !filepath.IsAbs(cleaned) {
		return "", fmt.Errorf("%w: %s", ErrPathNotAbsolute, raw)
	}

	abs, err := filepath.Abs(cleaned)
	if err != nil {
		return "", fmt.Errorf("resolve absolute path: %w", err)
	}
	return abs, nil
}

func IsFilesystemRoot(path string) bool {
	if strings.TrimSpace(path) == "" {
		return false
	}

	cleaned := filepath.Clean(path)
	if cleaned == string(filepath.Separator) {
		return true
	}

	volume := filepath.VolumeName(cleaned)
	return volume != "" && cleaned == volume+string(filepath.Separator)
}

// ValidateDeletePath validates delete target path under the given library root.
//
// The returned path is normalized absolute path safe for delete operations.
func ValidateDeletePath(targetPath string, libraryRoot string) (string, error) {
	normalizedTarget, err := NormalizeLocalPath(targetPath)
	if err != nil {
		return "", fmt.Errorf("%w: invalid target path %q: %v", ErrUnsafeDeletePath, targetPath, err)
	}
	if normalizedTarget == "" {
		return "", fmt.Errorf("%w: empty target path", ErrUnsafeDeletePath)
	}
	if IsFilesystemRoot(normalizedTarget) {
		return "", fmt.Errorf("%w: refusing to delete filesystem root %q", ErrUnsafeDeletePath, normalizedTarget)
	}

	normalizedRoot, err := NormalizeLocalPath(libraryRoot)
	if err != nil {
		return "", fmt.Errorf("%w: invalid library root %q: %v", ErrUnsafeDeletePath, libraryRoot, err)
	}
	if normalizedRoot == "" {
		return "", fmt.Errorf("%w: empty library root", ErrUnsafeDeletePath)
	}
	if IsFilesystemRoot(normalizedRoot) {
		return "", fmt.Errorf("%w: library root cannot be filesystem root %q", ErrUnsafeDeletePath, normalizedRoot)
	}

	if normalizedTarget == normalizedRoot {
		return "", fmt.Errorf("%w: refusing to delete library root %q", ErrUnsafeDeletePath, normalizedTarget)
	}

	rel, err := filepath.Rel(normalizedRoot, normalizedTarget)
	if err != nil {
		return "", fmt.Errorf("%w: compare path %q with root %q: %v", ErrUnsafeDeletePath, normalizedTarget, normalizedRoot, err)
	}
	if rel == "" || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("%w: target %q is outside library root %q", ErrUnsafeDeletePath, normalizedTarget, normalizedRoot)
	}

	return normalizedTarget, nil
}
