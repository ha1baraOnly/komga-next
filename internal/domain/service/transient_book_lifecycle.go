package service

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/media"
)

var (
	ErrTransientBookNotFound = errors.New("transient book not found")
	ErrTransientPageNotFound = errors.New("transient book page not found")
)

// TransientBookLifecycle 临时书籍生命周期服务
// 匹配 Kotlin: TransientBookLifecycle
// 用于预览和分析未导入的书籍
type TransientBookLifecycle struct {
	transientBookRepo repository.TransientBookRepository
	libraryRepo       repository.LibraryRepository
	bookAnalyzer      *media.BookAnalyzer
	metadataExtractor *media.MetadataExtractor
	analysisMu        sync.Mutex
	analysisFlights   map[string]*transientAnalysisFlight
}

type transientAnalysisFlight struct {
	done chan struct{}
	err  error
}

type TransientBookLifecycleOption func(*TransientBookLifecycle)

func WithTransientBookAnalyzer(analyzer *media.BookAnalyzer) TransientBookLifecycleOption {
	return func(lifecycle *TransientBookLifecycle) {
		if analyzer != nil {
			lifecycle.bookAnalyzer = analyzer
		}
	}
}

// NewTransientBookLifecycle 创建临时书籍生命周期服务
func NewTransientBookLifecycle(
	transientBookRepo repository.TransientBookRepository,
	libraryRepo repository.LibraryRepository,
	options ...TransientBookLifecycleOption,
) *TransientBookLifecycle {
	lifecycle := &TransientBookLifecycle{
		transientBookRepo: transientBookRepo,
		libraryRepo:       libraryRepo,
		bookAnalyzer:      media.NewBookAnalyzer(),
		metadataExtractor: media.NewMetadataExtractor(),
	}
	for _, option := range options {
		option(lifecycle)
	}
	return lifecycle
}

// ScanAndPersist 扫描文件夹并持久化临时书籍
// 匹配 Kotlin: fun scanAndPersist(filePath: String): List<TransientBook>
func (t *TransientBookLifecycle) ScanAndPersist(ctx context.Context, filePath string) ([]*model.TransientBook, func(), error) {
	folderToScan := filepath.Clean(filePath)

	// 检查路径是否在现有图书馆中
	libraries, err := t.libraryRepo.FindAll(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to find libraries: %w", err)
	}

	for _, library := range libraries {
		libraryPath := filepath.Clean(library.Root)
		// 检查扫描路径是否是图书馆路径的子路径
		if strings.HasPrefix(folderToScan, libraryPath) {
			return nil, nil, fmt.Errorf("cannot scan folder that is part of an existing library (ERR_1017)")
		}
	}

	// 扫描文件夹获取书籍文件
	books, err := t.scanFolder(folderToScan)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to scan folder: %w", err)
	}

	canonical, release, err := t.transientBookRepo.AdmitBatch(ctx, books)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to save transient books: %w", err)
	}

	return canonical, release, nil
}

// scanFolder 扫描文件夹获取书籍文件
func (t *TransientBookLifecycle) scanFolder(folderPath string) ([]*model.TransientBook, error) {
	var books []*model.TransientBook

	// 递归扫描文件夹
	err := filepath.Walk(folderPath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		// 跳过目录
		if info.IsDir() {
			return nil
		}

		// 检查是否为支持的格式
		ext := strings.ToLower(filepath.Ext(path))
		if !t.isSupportedFormat(ext) {
			return nil
		}

		// 创建临时书籍
		book := &model.TransientBook{
			Name:      strings.TrimSuffix(filepath.Base(path), ext),
			URL:       path,
			FileSize:  info.Size(),
			MediaType: t.getMediaType(ext),
			Pages:     []model.MediaPage{},
			Metadata:  nil,
		}

		books = append(books, book)
		return nil
	})

	if err != nil {
		return nil, err
	}

	return books, nil
}

// AnalyzeAndPersist 分析临时书籍并持久化
// 匹配 Kotlin: fun analyzeAndPersist(transientBook: TransientBook): TransientBook
func (t *TransientBookLifecycle) AnalyzeAndPersist(ctx context.Context, id string) (repository.TransientBookLease, error) {
	t.analysisMu.Lock()
	if t.analysisFlights == nil {
		t.analysisFlights = make(map[string]*transientAnalysisFlight)
	}
	if flight := t.analysisFlights[id]; flight != nil {
		t.analysisMu.Unlock()
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-flight.done:
			if flight.err != nil {
				return nil, flight.err
			}
			lease, err := t.transientBookRepo.BorrowByID(ctx, id)
			if err != nil {
				return nil, err
			}
			if lease == nil {
				return nil, ErrTransientBookNotFound
			}
			return lease, nil
		}
	}
	flight := &transientAnalysisFlight{done: make(chan struct{})}
	t.analysisFlights[id] = flight
	t.analysisMu.Unlock()

	updated, err := t.analyzeAndPersist(ctx, id)
	t.analysisMu.Lock()
	flight.err = err
	delete(t.analysisFlights, id)
	close(flight.done)
	t.analysisMu.Unlock()
	return updated, err
}

func (t *TransientBookLifecycle) analyzeAndPersist(ctx context.Context, id string) (repository.TransientBookLease, error) {
	lease, err := t.transientBookRepo.BorrowByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to find transient book: %w", err)
	}
	if lease == nil {
		return nil, ErrTransientBookNotFound
	}
	defer lease.Release()
	if err := lease.ValidateFile(ctx); err != nil {
		return nil, err
	}
	transientBook := lease.Book()

	// 使用 BookAnalyzer 分析书籍
	result, err := t.bookAnalyzer.Analyze(ctx, transientBook.URL)
	if err != nil {
		return nil, fmt.Errorf("failed to analyze book: %w", err)
	}

	// 检查分析状态
	if result.Status != model.MediaStatusReady {
		return nil, fmt.Errorf("book analysis failed: %s", result.Comment)
	}

	// 更新临时书籍信息
	transientBook.Pages = result.Pages
	transientBook.MediaType = result.MediaType

	// 提取元数据
	metadata, err := t.metadataExtractor.ExtractMetadata(transientBook.URL)
	if err != nil {
		// 元数据提取失败不影响整体流程，只记录错误
		fmt.Printf("Warning: failed to extract metadata: %v\n", err)
	} else if metadata != nil {
		transientBook.Metadata = metadata
	}

	if err := lease.ValidateFile(ctx); err != nil {
		return nil, err
	}
	updated, err := t.transientBookRepo.ReplaceIfCurrent(ctx, lease, transientBook)
	if err != nil {
		return nil, fmt.Errorf("failed to save transient book: %w", err)
	}

	return updated, nil
}

// GetBookLastModified 获取临时书籍源文件修改时间（轻量借用，供 304 前置判断）。
func (t *TransientBookLifecycle) GetBookLastModified(ctx context.Context, id string) (time.Time, error) {
	lease, err := t.transientBookRepo.BorrowByID(ctx, id)
	if err != nil {
		return time.Time{}, fmt.Errorf("failed to find transient book: %w", err)
	}
	if lease == nil {
		return time.Time{}, ErrTransientBookNotFound
	}
	defer lease.Release()
	if err := lease.ValidateFile(ctx); err != nil {
		return time.Time{}, err
	}

	lastModified, err := t.GetFileLastModified(lease.Book().URL)
	if err != nil {
		return time.Time{}, fmt.Errorf("failed to stat transient book file: %w", err)
	}
	return lastModified, nil
}

// GetBookPage 获取书籍页面
// 匹配 Kotlin: fun getBookPage(transientBook: TransientBook, number: Int): TypedBytes
// 额外返回源文件修改时间，供 HTTP 层实现私有 Last-Modified/304 条件缓存。
func (t *TransientBookLifecycle) GetBookPage(ctx context.Context, id string, pageNumber int) ([]byte, string, time.Time, error) {
	lease, err := t.transientBookRepo.BorrowByID(ctx, id)
	if err != nil {
		return nil, "", time.Time{}, fmt.Errorf("failed to find transient book: %w", err)
	}
	if lease == nil {
		return nil, "", time.Time{}, ErrTransientBookNotFound
	}
	defer lease.Release()
	if err := lease.ValidateFile(ctx); err != nil {
		return nil, "", time.Time{}, err
	}
	transientBook := lease.Book()

	// 检查页面是否存在 (pageNumber 从 1 开始，数组索引从 0 开始)
	pageIndex := pageNumber - 1
	if pageIndex < 0 || pageIndex >= len(transientBook.Pages) {
		return nil, "", time.Time{}, ErrTransientPageNotFound
	}

	// 使用 BookAnalyzer 获取页面内容
	content, mediaType, err := t.bookAnalyzer.GetPageContent(ctx, transientBook.URL, pageIndex, transientBook.Pages)
	if err != nil {
		return nil, "", time.Time{}, fmt.Errorf("failed to get page content: %w", err)
	}
	if err := lease.ValidateFile(ctx); err != nil {
		return nil, "", time.Time{}, err
	}

	lastModified, err := t.GetFileLastModified(transientBook.URL)
	if err != nil {
		lastModified = time.Time{}
	}

	return content, mediaType, lastModified, nil
}

// isSupportedFormat 检查是否为支持的格式
func (t *TransientBookLifecycle) isSupportedFormat(ext string) bool {
	supported := []string{".cbz", ".cbr", ".zip", ".rar", ".pdf", ".epub", ".cb7", ".cbt"}
	for _, s := range supported {
		if ext == s {
			return true
		}
	}
	return false
}

// getMediaType 根据扩展名获取媒体类型
func (t *TransientBookLifecycle) getMediaType(ext string) string {
	switch ext {
	case ".cbz", ".zip":
		return "application/zip"
	case ".cbr", ".rar":
		return "application/x-rar-compressed"
	case ".cb7":
		return "application/x-7z-compressed"
	case ".cbt":
		return "application/x-tar"
	case ".pdf":
		return "application/pdf"
	case ".epub":
		return "application/epub+zip"
	default:
		return "application/octet-stream"
	}
}

// GetFileLastModified 获取文件最后修改时间
func (t *TransientBookLifecycle) GetFileLastModified(filePath string) (time.Time, error) {
	info, err := os.Stat(filePath)
	if err != nil {
		return time.Time{}, err
	}
	return info.ModTime(), nil
}
