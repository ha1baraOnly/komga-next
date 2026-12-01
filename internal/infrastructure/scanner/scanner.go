package scanner

import (
	"context"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/pkg/utils"
)

// normalizeModTimeForDB 将文件系统时间戳规范化到秒级（UTC）。
// 目的：降低时间精度带来的抖动，避免文件未变化却因亚秒差异被判定为变化。
func normalizeModTimeForDB(t time.Time) time.Time {
	if t.IsZero() {
		return t
	}
	return t.UTC().Truncate(time.Second)
}

// FileInfo 文件信息
type FileInfo struct {
	Path      string
	Name      string
	Size      int64
	ModTime   time.Time
	IsDir     bool
	MediaType model.MediaType
}

// Scanner 文件扫描器
type Scanner struct {
	supportedExtensions []string
	excludePatterns     []string
	readDir             func(string) ([]fs.DirEntry, error)
}

// DirectorySnapshot retains names from the same enumeration used to discover books.
type DirectorySnapshot struct {
	Path    string
	Entries []fs.DirEntry
	Books   []FileInfo
}

type ScanResult struct {
	Directories  map[string]*DirectorySnapshot
	Books        []FileInfo
	VisitedFiles int64
}

// ScanOptions controls which library media families are considered books.
type ScanOptions struct {
	ScanCbx  bool
	ScanPdf  bool
	ScanEpub bool
}

// NewScanner 创建扫描器
func NewScanner() *Scanner {
	return NewScannerWithOptions(ScanOptions{
		ScanCbx:  true,
		ScanPdf:  true,
		ScanEpub: true,
	})
}

// NewScannerWithOptions 创建带扫描格式选项的扫描器
func NewScannerWithOptions(options ScanOptions) *Scanner {
	return &Scanner{
		supportedExtensions: SupportedExtensionsForOptions(options),
		excludePatterns:     []string{},
	}
}

// WithExclusions 设置排除规则
func (s *Scanner) WithExclusions(patterns []string) *Scanner {
	s.excludePatterns = patterns
	return s
}

// SupportedExtensionsForOptions 根据 library scan flags 生成支持扩展名集合。
func SupportedExtensionsForOptions(options ScanOptions) []string {
	var extensions []string
	if options.ScanCbx {
		extensions = append(extensions, model.SupportedArchiveExtensions...)
	}
	if options.ScanPdf {
		extensions = append(extensions, ".pdf")
	}
	if options.ScanEpub {
		extensions = append(extensions, ".epub")
	}
	return extensions
}

// ScanDirectory 扫描目录
func (s *Scanner) ScanDirectory(ctx context.Context, root string) ([]FileInfo, error) {
	result, err := s.ScanWithSnapshots(ctx, root)
	if err != nil {
		return nil, err
	}
	files := append([]FileInfo(nil), result.Books...)
	for path := range result.Directories {
		files = append(files, FileInfo{Path: path, Name: filepath.Base(path), IsDir: true})
	}
	return files, nil
}

func newScanResult() *ScanResult {
	return &ScanResult{Directories: make(map[string]*DirectorySnapshot)}
}

// ScanWithSnapshots recursively enumerates each included directory once.
func (s *Scanner) ScanWithSnapshots(ctx context.Context, root string) (*ScanResult, error) {
	root, err := normalizeScanPath(root)
	if err != nil {
		return nil, err
	}
	result := newScanResult()
	log.Printf("Scanner walking root: %s", root)
	if err := s.walkDirectory(ctx, root, result); err != nil {
		return nil, err
	}
	return result, nil
}

func (s *Scanner) walkDirectory(ctx context.Context, path string, result *ScanResult) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if s.shouldExclude(path) {
		return nil
	}
	snapshot, err := s.readDirectory(ctx, path, "")
	if err != nil {
		return err
	}
	result.add(snapshot)
	for _, entry := range snapshot.Entries {
		if entry.IsDir() {
			if err := s.walkDirectory(ctx, filepath.Join(path, entry.Name()), result); err != nil {
				return err
			}
		}
	}
	return nil
}

// ScanScope scans direct directory members, or exactly one oneshot file.
// Reading the parent of a missing oneshot proves the scope was accessible.
func (s *Scanner) ScanScope(ctx context.Context, root, target string, oneShot bool) (*ScanResult, error) {
	root, err := normalizeScanPath(root)
	if err != nil {
		return nil, err
	}
	target, err = normalizeScanPath(target)
	if err != nil {
		return nil, err
	}
	if !pathWithinRoot(root, target) {
		return nil, fmt.Errorf("scan target is outside library root")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	result := newScanResult()
	if !s.IncludesPath(root, target) {
		return result, nil
	}
	dir, fileName := target, ""
	if oneShot {
		dir, fileName = filepath.Dir(target), filepath.Base(target)
	}
	snapshot, err := s.readDirectory(ctx, dir, fileName)
	if err != nil {
		return nil, err
	}
	result.add(snapshot)
	return result, nil
}

func (r *ScanResult) add(snapshot *DirectorySnapshot) {
	r.Directories[snapshot.Path] = snapshot
	r.Books = append(r.Books, snapshot.Books...)
	for _, entry := range snapshot.Entries {
		if !entry.IsDir() {
			r.VisitedFiles++
		}
	}
}

func (s *Scanner) readDirectory(ctx context.Context, path, onlyFile string) (*DirectorySnapshot, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	readDir := s.readDir
	if readDir == nil {
		readDir = os.ReadDir
	}
	entries, err := readDir(path)
	if err != nil {
		return nil, fmt.Errorf("read scan directory %s: %w", path, err)
	}
	snapshot := &DirectorySnapshot{Path: path, Entries: entries}
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if entry.IsDir() || (onlyFile != "" && entry.Name() != onlyFile) {
			continue
		}
		bookPath := filepath.Join(path, entry.Name())
		if s.shouldExclude(bookPath) || !s.isSupportedFile(bookPath) {
			continue
		}
		book, err := scannedFileInfo(bookPath, entry)
		if err != nil {
			return nil, err
		}
		snapshot.Books = append(snapshot.Books, book)
	}
	return snapshot, nil
}

func scannedFileInfo(path string, entry fs.DirEntry) (FileInfo, error) {
	info, err := entry.Info()
	if err != nil {
		return FileInfo{}, fmt.Errorf("read scanned file information %s: %w", path, err)
	}
	return FileInfo{
		Path: path, Name: entry.Name(), Size: info.Size(),
		ModTime: normalizeModTimeForDB(info.ModTime()), MediaType: model.MediaTypeFromExtension(path),
	}, nil
}

func normalizeScanPath(path string) (string, error) {
	path, err := utils.NormalizeLocalPath(path)
	if err != nil {
		return "", fmt.Errorf("invalid scan path: %w", err)
	}
	if path == "" {
		return "", fmt.Errorf("invalid scan path: %w", utils.ErrEmptyPath)
	}
	return path, nil
}

func pathWithinRoot(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// IncludesPath applies the same exclusions to every ancestor within the library.
func (s *Scanner) IncludesPath(root, path string) bool {
	root, rootErr := normalizeScanPath(root)
	path, pathErr := normalizeScanPath(path)
	if rootErr != nil || pathErr != nil || !pathWithinRoot(root, path) {
		return false
	}
	for {
		if s.shouldExclude(path) {
			return false
		}
		if path == root {
			return true
		}
		path = filepath.Dir(path)
	}
}

// ScanForBooks 扫描书籍文件
func (s *Scanner) ScanForBooks(ctx context.Context, root string) ([]FileInfo, error) {
	files, err := s.ScanDirectory(ctx, root)
	if err != nil {
		return nil, err
	}

	// 过滤只保留文件
	var books []FileInfo
	for _, f := range files {
		if !f.IsDir {
			books = append(books, f)
		}
	}

	return books, nil
}

// ScanForSeries 扫描系列目录
func (s *Scanner) ScanForSeries(ctx context.Context, root string) ([]FileInfo, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}

	var series []FileInfo
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if entry.IsDir() {
			path := filepath.Join(root, entry.Name())

			// 检查排除规则
			if s.shouldExclude(path) {
				continue
			}

			info, err := entry.Info()
			if err != nil {
				return nil, fmt.Errorf("read scanned series information %s: %w", path, err)
			}

			series = append(series, FileInfo{
				Path:    path,
				Name:    entry.Name(),
				ModTime: normalizeModTimeForDB(info.ModTime()),
				IsDir:   true,
			})
		}
	}

	return series, nil
}

// shouldExclude 检查是否应该排除
func (s *Scanner) shouldExclude(path string) bool {
	name := filepath.Base(path)

	// 隐藏文件
	if strings.HasPrefix(name, ".") {
		return true
	}

	// 排除规则
	for _, pattern := range s.excludePatterns {
		matched, _ := filepath.Match(pattern, name)
		if matched {
			return true
		}
	}

	return false
}

// isSupportedFile 检查是否为支持的文件类型
func (s *Scanner) isSupportedFile(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	for _, supported := range s.supportedExtensions {
		if ext == supported {
			return true
		}
	}
	return false
}

// DetectOneShots 检测单篇作品
func (s *Scanner) DetectOneShots(root string, oneshotsDir string) ([]string, error) {
	if oneshotsDir == "" {
		return nil, nil
	}

	oneshotsPath := filepath.Join(root, oneshotsDir)
	if _, err := os.Stat(oneshotsPath); os.IsNotExist(err) {
		return nil, nil
	}

	entries, err := os.ReadDir(oneshotsPath)
	if err != nil {
		return nil, err
	}

	var oneshots []string
	for _, entry := range entries {
		if !entry.IsDir() && s.isSupportedFile(entry.Name()) {
			oneshots = append(oneshots, filepath.Join(oneshotsPath, entry.Name()))
		}
	}

	return oneshots, nil
}
