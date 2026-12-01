package metadata

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/ha1baraOnly/komga-next/internal/infrastructure/sidecar"
)

// 支持的封面文件名（按优先级排序）
var coverFileNames = []string{
	"cover",
	"poster",
	"default",
	"folder",
}

// 支持的封面扩展名（按优先级排序）
var coverExtensions = []string{
	".jpg",
	".jpeg",
	".png",
	".webp",
	".gif",
	".avif",
}

// LocalArtwork 本地封面信息
type LocalArtwork struct {
	Path      string // 文件路径
	FileName  string // 文件名
	MediaType string // MIME 类型
}

// LocalArtworkProvider 本地封面发现器
type LocalArtworkProvider struct{}

type ArtworkLookup struct {
	provider *LocalArtworkProvider
	dir      string
	names    map[string]struct{}
}

// FromEntries builds one candidate index for all artwork in a scanned directory.
func (p *LocalArtworkProvider) FromEntries(dir string, entries []fs.DirEntry) *ArtworkLookup {
	return &ArtworkLookup{provider: p, dir: dir, names: artworkEntryNames(entries)}
}

// NewLocalArtworkProvider 创建本地封面发现器
func NewLocalArtworkProvider() *LocalArtworkProvider {
	return &LocalArtworkProvider{}
}

// FindBookArtwork 查找书籍封面
// 在书籍文件所在目录中查找与书籍名称匹配的封面
func (p *LocalArtworkProvider) FindBookArtwork(bookPath string) (*LocalArtwork, error) {
	entries, err := os.ReadDir(filepath.Dir(bookPath))
	if err != nil {
		return nil, err
	}
	return p.FindBookArtworkFromEntries(bookPath, entries), nil
}

// FindSeriesArtwork 查找系列封面
// 在系列目录中查找标准封面文件名
func (p *LocalArtworkProvider) FindSeriesArtwork(seriesDir string) (*LocalArtwork, error) {
	entries, err := os.ReadDir(seriesDir)
	if err != nil {
		return nil, err
	}
	return p.FindSeriesArtworkFromEntries(seriesDir, entries), nil
}

func (p *LocalArtworkProvider) FindBookArtworkFromEntries(bookPath string, entries []fs.DirEntry) *LocalArtwork {
	return p.FromEntries(filepath.Dir(bookPath), entries).FindBookArtwork(bookPath)
}

func (l *ArtworkLookup) FindBookArtwork(bookPath string) *LocalArtwork {
	bookName := strings.TrimSuffix(filepath.Base(bookPath), filepath.Ext(bookPath))
	return l.provider.findArtworkByName(l.dir, bookName, l.names)
}

func (p *LocalArtworkProvider) FindSeriesArtworkFromEntries(seriesDir string, entries []fs.DirEntry) *LocalArtwork {
	return p.FromEntries(seriesDir, entries).FindSeriesArtwork()
}

func (l *ArtworkLookup) FindSeriesArtwork() *LocalArtwork {
	for _, name := range coverFileNames {
		artwork := l.provider.findArtworkByName(l.dir, name, l.names)
		if artwork != nil {
			return artwork
		}
	}
	return nil
}

func artworkEntryNames(entries []fs.DirEntry) map[string]struct{} {
	names := make(map[string]struct{}, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			names[entry.Name()] = struct{}{}
		}
	}
	return names
}

// FindAllArtwork 查找目录中所有可能的封面
func (p *LocalArtworkProvider) FindAllArtwork(dir string) ([]*LocalArtwork, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}

	var artworks []*LocalArtwork
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}

		name := entry.Name()
		ext := strings.ToLower(filepath.Ext(name))
		if p.isSupportedExtension(ext) {
			baseName := strings.TrimSuffix(name, ext)
			if p.isCoverFileName(baseName) {
				artworks = append(artworks, &LocalArtwork{
					Path:      filepath.Join(dir, name),
					FileName:  name,
					MediaType: p.extensionToMediaType(ext),
				})
			}
		}
	}

	return artworks, nil
}

// findArtworkByName 按名称查找封面
func (p *LocalArtworkProvider) findArtworkByName(dir, name string, names map[string]struct{}) *LocalArtwork {
	for _, ext := range coverExtensions {
		// 尝试不同的大小写组合
		candidates := []string{
			name + ext,
			name + strings.ToUpper(ext),
			strings.ToLower(name) + ext,
			strings.ToUpper(name) + ext,
		}

		for _, candidate := range candidates {
			if _, found := names[candidate]; found {
				return &LocalArtwork{
					Path:      filepath.Join(dir, candidate),
					FileName:  candidate,
					MediaType: p.extensionToMediaType(ext),
				}
			}
		}
	}

	return nil
}

// isSupportedExtension 检查是否为支持的扩展名
func (p *LocalArtworkProvider) isSupportedExtension(ext string) bool {
	for _, supported := range coverExtensions {
		if ext == supported {
			return true
		}
	}
	return false
}

// isCoverFileName 检查是否为封面文件名
func (p *LocalArtworkProvider) isCoverFileName(name string) bool {
	lowerName := strings.ToLower(name)
	for _, coverName := range coverFileNames {
		if lowerName == coverName {
			return true
		}
	}
	return false
}

// extensionToMediaType 扩展名转 MIME 类型
func (p *LocalArtworkProvider) extensionToMediaType(ext string) string {
	switch strings.ToLower(ext) {
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".png":
		return "image/png"
	case ".webp":
		return "image/webp"
	case ".gif":
		return "image/gif"
	case ".avif":
		return "image/avif"
	default:
		return "application/octet-stream"
	}
}

// ============ SidecarBookConsumer 接口实现 ============

// GetSidecarBookType 返回边车文件类型
func (p *LocalArtworkProvider) GetSidecarBookType() sidecar.SidecarType {
	return sidecar.SidecarTypeArtwork
}

// GetSidecarBookPrefilter 返回用于预过滤边车文件的正则表达式
func (p *LocalArtworkProvider) GetSidecarBookPrefilter() []*regexp.Regexp {
	var patterns []*regexp.Regexp
	for _, ext := range coverExtensions {
		// 匹配 bookname.ext 或 bookname-1.ext 格式
		pattern := regexp.MustCompile(`(?i).*(-\d+)?` + regexp.QuoteMeta(ext) + `$`)
		patterns = append(patterns, pattern)
	}
	return patterns
}

// IsSidecarBookMatch 检查边车文件是否与书籍匹配
func (p *LocalArtworkProvider) IsSidecarBookMatch(basename, sidecarFile string) bool {
	// 移除边车文件的扩展名
	sidecarBasename := strings.TrimSuffix(sidecarFile, filepath.Ext(sidecarFile))

	// 构建匹配正则：书籍基本名称后跟可选的 -数字
	pattern := regexp.MustCompile(`(?i)^` + regexp.QuoteMeta(basename) + `(-\d+)?$`)
	return pattern.MatchString(sidecarBasename)
}

// ============ SidecarSeriesConsumer 接口实现 ============

// GetSidecarSeriesType 返回边车文件类型
func (p *LocalArtworkProvider) GetSidecarSeriesType() sidecar.SidecarType {
	return sidecar.SidecarTypeArtwork
}

// GetSidecarSeriesFilenames 返回系列边车文件名列表
func (p *LocalArtworkProvider) GetSidecarSeriesFilenames() []string {
	var filenames []string
	// 添加 "series" 到 coverFileNames
	allNames := append([]string{"series"}, coverFileNames...)
	for _, name := range allNames {
		for _, ext := range coverExtensions {
			filenames = append(filenames, name+ext)
		}
	}
	return filenames
}

// 编译时接口检查
var _ sidecar.SidecarBookConsumer = (*LocalArtworkProvider)(nil)
var _ sidecar.SidecarSeriesConsumer = (*LocalArtworkProvider)(nil)
