package service

import (
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/metadata"
)

// LocalArtworkLifecycle 本地封面生命周期服务
// 用于刷新和管理本地封面
type LocalArtworkLifecycle struct {
	artworkProvider repository.ArtworkProvider
}

// NewLocalArtworkLifecycle 创建本地封面生命周期服务
func NewLocalArtworkLifecycle(artworkProvider repository.ArtworkProvider) *LocalArtworkLifecycle {
	return &LocalArtworkLifecycle{
		artworkProvider: artworkProvider,
	}
}

// ArtworkRefreshResult 封面刷新结果
type ArtworkRefreshResult struct {
	EntityID    string
	EntityType  string // "series" or "book"
	ArtworkPath string
	MediaType   string
	Found       bool
	Error       error
}

// RefreshSeriesArtwork 刷新系列封面
func (l *LocalArtworkLifecycle) RefreshSeriesArtwork(series model.Series) (*ArtworkRefreshResult, error) {
	result := &ArtworkRefreshResult{
		EntityID:   series.ID,
		EntityType: "series",
	}

	artwork, err := l.artworkProvider.FindSeriesArtwork(series.URL)
	if err != nil {
		result.Error = err
		return result, err
	}

	if artwork != nil {
		result.ArtworkPath = artwork.Path
		result.MediaType = artwork.MediaType
		result.Found = true
	}

	return result, nil
}

// RefreshBookArtwork 刷新书籍封面
func (l *LocalArtworkLifecycle) RefreshBookArtwork(book model.Book) (*ArtworkRefreshResult, error) {
	result := &ArtworkRefreshResult{
		EntityID:   book.ID,
		EntityType: "book",
	}

	artwork, err := l.artworkProvider.FindBookArtwork(book.URL)
	if err != nil {
		result.Error = err
		return result, err
	}

	if artwork != nil {
		result.ArtworkPath = artwork.Path
		result.MediaType = artwork.MediaType
		result.Found = true
	}

	return result, nil
}

func (l *LocalArtworkLifecycle) RefreshSeriesArtworkFromEntries(series model.Series, entries []fs.DirEntry) *ArtworkRefreshResult {
	dir := series.URL
	if series.OneShot {
		dir = filepath.Dir(dir)
	}
	artwork := metadata.NewLocalArtworkProvider().FindSeriesArtworkFromEntries(dir, entries)
	return artworkResult(series.ID, "series", artwork)
}

func (l *LocalArtworkLifecycle) RefreshBookArtworkFromEntries(book model.Book, entries []fs.DirEntry) *ArtworkRefreshResult {
	artwork := metadata.NewLocalArtworkProvider().FindBookArtworkFromEntries(book.URL, entries)
	return artworkResult(book.ID, "book", artwork)
}

func (l *LocalArtworkLifecycle) RefreshSeriesArtworkFromLookup(series model.Series, lookup *metadata.ArtworkLookup) *ArtworkRefreshResult {
	return artworkResult(series.ID, "series", lookup.FindSeriesArtwork())
}

func (l *LocalArtworkLifecycle) RefreshBookArtworkFromLookup(book model.Book, lookup *metadata.ArtworkLookup) *ArtworkRefreshResult {
	return artworkResult(book.ID, "book", lookup.FindBookArtwork(book.URL))
}

func artworkResult(id, entityType string, artwork *metadata.LocalArtwork) *ArtworkRefreshResult {
	result := &ArtworkRefreshResult{EntityID: id, EntityType: entityType}
	if artwork != nil {
		result.ArtworkPath, result.MediaType, result.Found = artwork.Path, artwork.MediaType, true
	}
	return result
}

// BatchRefreshSeriesArtwork 批量刷新系列封面
func (l *LocalArtworkLifecycle) BatchRefreshSeriesArtwork(seriesList []model.Series) []ArtworkRefreshResult {
	results := make([]ArtworkRefreshResult, len(seriesList))

	for i, series := range seriesList {
		result, _ := l.RefreshSeriesArtwork(series)
		results[i] = *result
	}

	return results
}

// BatchRefreshBookArtwork 批量刷新书籍封面
func (l *LocalArtworkLifecycle) BatchRefreshBookArtwork(books []model.Book) []ArtworkRefreshResult {
	results := make([]ArtworkRefreshResult, len(books))

	for i, book := range books {
		result, _ := l.RefreshBookArtwork(book)
		results[i] = *result
	}

	return results
}

// CreateSeriesThumbnail 从本地封面创建系列缩略图信息
func (l *LocalArtworkLifecycle) CreateSeriesThumbnail(series model.Series, artworkPath string, mediaTypes ...string) (*model.ThumbnailSeries, error) {
	// 获取文件信息
	info, err := os.Stat(artworkPath)
	if err != nil {
		return nil, err
	}

	mediaType := artworkMediaType(artworkPath, mediaTypes)

	thumbnail := &model.ThumbnailSeries{
		SeriesID:  series.ID,
		Type:      model.ThumbnailSeriesTypeSidecar,
		Selected:  true,
		MediaType: mediaType,
		FileSize:  info.Size(),
		URL:       &artworkPath,
	}

	return thumbnail, nil
}

// CreateBookThumbnail 从本地封面创建书籍缩略图信息
func (l *LocalArtworkLifecycle) CreateBookThumbnail(book model.Book, artworkPath string, mediaTypes ...string) (*model.ThumbnailBook, error) {
	info, err := os.Stat(artworkPath)
	if err != nil {
		return nil, err
	}

	mediaType := artworkMediaType(artworkPath, mediaTypes)

	thumbnail := &model.ThumbnailBook{
		BookID:    book.ID,
		Type:      model.ThumbnailBookTypeSidecar,
		Selected:  true,
		MediaType: mediaType,
		FileSize:  info.Size(),
		URL:       &artworkPath,
	}

	return thumbnail, nil
}

func artworkMediaType(path string, mediaTypes []string) string {
	if len(mediaTypes) > 0 && mediaTypes[0] != "" {
		return mediaTypes[0]
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png":
		return "image/png"
	case ".webp":
		return "image/webp"
	case ".gif":
		return "image/gif"
	case ".avif":
		return "image/avif"
	default:
		return "image/jpeg"
	}
}

// GetArtworkStats 获取封面统计信息
func (l *LocalArtworkLifecycle) GetArtworkStats(results []ArtworkRefreshResult) map[string]int {
	stats := map[string]int{
		"total":     len(results),
		"found":     0,
		"not_found": 0,
		"errors":    0,
	}

	for _, r := range results {
		if r.Error != nil {
			stats["errors"]++
		} else if r.Found {
			stats["found"]++
		} else {
			stats["not_found"]++
		}
	}

	return stats
}

// CopyArtworkToCache 将封面复制到缓存目录
func (l *LocalArtworkLifecycle) CopyArtworkToCache(artworkPath, cacheDir, entityID string) (string, error) {
	if err := os.MkdirAll(cacheDir, 0755); err != nil {
		return "", err
	}

	ext := filepath.Ext(artworkPath)
	destPath := filepath.Join(cacheDir, entityID+ext)

	src, err := os.Open(artworkPath)
	if err != nil {
		return "", err
	}
	defer src.Close()

	dst, err := os.Create(destPath)
	if err != nil {
		return "", err
	}
	defer dst.Close()

	if _, err := io.Copy(dst, src); err != nil {
		return "", err
	}

	return destPath, nil
}
