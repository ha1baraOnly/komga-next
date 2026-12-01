package media

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/archive"
)

// BookAnalyzer 书籍分析器
type BookAnalyzer struct {
	pdfExtractor                   *PDFExtractor
	archiverPool                   *archive.ArchiverPool
	epubDivinaLetterCountThreshold int
}

const DefaultEpubDivinaLetterCountThreshold = 15

type BookAnalyzerOption func(*BookAnalyzer)

func WithEpubDivinaLetterCountThreshold(threshold int) BookAnalyzerOption {
	return func(analyzer *BookAnalyzer) {
		analyzer.epubDivinaLetterCountThreshold = threshold
	}
}

// NewBookAnalyzer 创建分析器
func NewBookAnalyzer(options ...BookAnalyzerOption) *BookAnalyzer {
	return NewBookAnalyzerWithPool(nil, options...)
}

// NewBookAnalyzerWithPool 创建带句柄池的分析器
func NewBookAnalyzerWithPool(pool *archive.ArchiverPool, options ...BookAnalyzerOption) *BookAnalyzer {
	analyzer := &BookAnalyzer{
		pdfExtractor:                   NewPDFExtractor(nil),
		archiverPool:                   pool,
		epubDivinaLetterCountThreshold: DefaultEpubDivinaLetterCountThreshold,
	}
	for _, option := range options {
		option(analyzer)
	}
	return analyzer
}

// AnalysisResult 分析结果
type AnalysisResult struct {
	MediaType   string
	PageCount   int
	Pages       []model.MediaPage
	Files       []model.MediaFile
	Extension   *model.MediaExtensionEpub
	Status      model.MediaStatus
	Comment     string
	EpubDivina  bool
	EpubIsKepub bool
}

// Analyze 分析书籍
func (a *BookAnalyzer) Analyze(ctx context.Context, path string) (*AnalysisResult, error) {
	// Check if file exists before attempting to analyze
	if _, err := os.Stat(path); err != nil {
		if os.IsNotExist(err) {
			// File not found - return ERROR status with ERR_1018 (matching Komga behavior)
			return &AnalysisResult{
				Status:  model.MediaStatusError,
				Comment: model.ErrCodeFileNotFound,
			}, nil
		}
		// Other stat errors (permission denied, etc.)
		return &AnalysisResult{
			Status:  model.MediaStatusError,
			Comment: "Failed to access file: " + err.Error(),
		}, nil
	}

	ext := strings.ToLower(filepath.Ext(path))

	switch ext {
	case ".zip", ".cbz":
		return a.analyzeZip(ctx, path)
	case ".rar", ".cbr":
		return a.analyzeRar(ctx, path)
	case ".epub":
		return a.analyzeEpub(ctx, path)
	case ".pdf":
		return a.analyzePDF(ctx, path)
	case ".7z", ".cb7":
		return a.analyzeSevenZip(ctx, path)
	default:
		return &AnalysisResult{
			Status:  model.MediaStatusUnsupported,
			Comment: "Unsupported file type: " + ext,
		}, nil
	}
}

// analyzeZip 分析 ZIP/CBZ 文件
func (a *BookAnalyzer) analyzeZip(ctx context.Context, path string) (*AnalysisResult, error) {
	archiver, err := archive.NewZipArchiver(path)
	if err != nil {
		return &AnalysisResult{
			Status:  model.MediaStatusError,
			Comment: "Failed to open archive: " + err.Error(),
		}, nil
	}
	defer archiver.Close()

	pages, err := archiver.ListImages(ctx)
	if err != nil {
		return &AnalysisResult{
			Status:  model.MediaStatusError,
			Comment: "Failed to list images: " + err.Error(),
		}, nil
	}

	archiver.FillImageDimensions(ctx, pages)

	if len(pages) == 0 {
		return &AnalysisResult{
			Status:  model.MediaStatusError,
			Comment: "No images found in archive",
		}, nil
	}

	archiveMediaType := model.MediaTypeFromExtension(path)
	if archiveMediaType == "" {
		archiveMediaType = model.MediaTypeZIP
	}

	return &AnalysisResult{
		MediaType:  string(archiveMediaType),
		PageCount:  len(pages),
		Pages:      pages,
		Status:     model.MediaStatusReady,
		EpubDivina: true,
	}, nil
}

// analyzeRar 分析 RAR/CBR 文件
func (a *BookAnalyzer) analyzeRar(ctx context.Context, path string) (*AnalysisResult, error) {
	archiver, err := archive.NewRarArchiver(path)
	if err != nil {
		return &AnalysisResult{
			Status:  model.MediaStatusError,
			Comment: "Failed to open archive: " + err.Error(),
		}, nil
	}
	defer archiver.Close()

	pages, err := archiver.ListImages(ctx)
	if err != nil {
		return &AnalysisResult{
			Status:  model.MediaStatusError,
			Comment: "Failed to list images: " + err.Error(),
		}, nil
	}

	archiver.FillImageDimensions(ctx, pages)

	if len(pages) == 0 {
		return &AnalysisResult{
			Status:  model.MediaStatusError,
			Comment: "No images found in archive",
		}, nil
	}

	archiveMediaType := model.MediaTypeFromExtension(path)
	if archiveMediaType == "" {
		archiveMediaType = model.MediaTypeRAR
	}

	return &AnalysisResult{
		MediaType:  string(archiveMediaType),
		PageCount:  len(pages),
		Pages:      pages,
		Status:     model.MediaStatusReady,
		EpubDivina: true,
	}, nil
}

// analyzeEpub 分析 EPUB 文件
func (a *BookAnalyzer) analyzeEpub(ctx context.Context, path string) (*AnalysisResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if a.epubDivinaLetterCountThreshold < 0 {
		return nil, errors.New("EPUB text threshold must be nonnegative")
	}
	reader, err := zip.OpenReader(path)
	if err != nil {
		if reader != nil {
			err = errors.Join(err, reader.Close())
		}
		return &AnalysisResult{
			Status:  model.MediaStatusError,
			Comment: "Failed to open EPUB: " + err.Error(),
		}, nil
	}
	defer reader.Close()

	entries, err := indexEpubEntries(ctx, reader.File)
	if err != nil {
		return nil, err
	}
	pkg, packageErr := archive.ReadEpubPackage(ctx, entries)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	files, pages, hasContent, comment, err := buildEpubFilesAndPages(ctx, pkg, entries, a.epubDivinaLetterCountThreshold, packageErr)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !hasContent && len(pages) == 0 {
		if comment == "" {
			comment = "No content found in EPUB"
		}
		return &AnalysisResult{
			MediaType: string(model.MediaTypeEPUB),
			Files:     files,
			Status:    model.MediaStatusError,
			Comment:   comment,
		}, nil
	}

	pageCount := len(pages)
	if pageCount == 0 {
		pageCount = computeEpubPageCount(files, entries)
	}

	extension, isKepub, err := extractEpubExtension(ctx, pkg, entries, files, len(pages) > 0)
	if err != nil {
		return nil, err
	}

	return &AnalysisResult{
		MediaType:   string(model.MediaTypeEPUB),
		PageCount:   pageCount,
		Pages:       pages,
		Files:       files,
		Extension:   extension,
		Status:      model.MediaStatusReady,
		Comment:     comment,
		EpubDivina:  len(pages) > 0,
		EpubIsKepub: isKepub,
	}, nil
}

func extractEpubExtension(ctx context.Context, pkg *archive.EpubPackage, entries map[string]*zip.File, files []model.MediaFile, epubDivina bool) (*model.MediaExtensionEpub, bool, error) {
	// positions 仅依赖 spine 文件尺寸与 fixed-layout 标记，与 TOC 提取相互独立。
	var positions model.R2Locators
	isFixedLayout := false
	isKepub := false
	if pkg != nil {
		// 图片型 Divina EPUB 即使未显式声明 rendition:layout，也按 fixed-layout 处理。
		isFixedLayout = epubDivina || pkg.FixedLayout
		spanPositions, detectedKepub, err := extractNativeKoboSpanPositions(ctx, files, entries)
		if err != nil {
			return nil, false, err
		}
		isKepub = detectedKepub
		positions = computeEpubPositionsWithKoboSpans(files, isFixedLayout, spanPositions)
	}

	tocEntries, err := archive.ReadEpubToc(ctx, pkg, entries)
	if err != nil {
		return nil, false, err
	}
	toc := toModelEpubTocEntries(tocEntries)
	if len(toc) == 0 && len(positions) == 0 {
		return nil, isKepub, nil
	}
	return &model.MediaExtensionEpub{TOC: toc, IsFixedLayout: isFixedLayout, Positions: positions}, isKepub, nil
}

func toModelEpubTocEntries(entries []archive.TocEntry) model.EpubTocEntries {
	if len(entries) == 0 {
		return nil
	}

	result := make(model.EpubTocEntries, 0, len(entries))
	for _, entry := range entries {
		title := strings.TrimSpace(entry.Label)
		href := strings.TrimSpace(entry.Href)
		children := toModelEpubTocEntries(entry.Children)

		if title == "" && href == "" && len(children) == 0 {
			continue
		}
		if title == "" {
			title = href
		}

		result = append(result, model.EpubTocEntry{
			Title:    title,
			Href:     href,
			Children: children,
		})
	}
	return result
}

func computeEpubPageCount(files []model.MediaFile, entries map[string]*zip.File) int {
	total := 0
	for _, file := range files {
		if !isEpubPageFile(file) {
			continue
		}

		compressedSize := lookupEntryCompressedSize(entries, file.FileName)
		if compressedSize <= 0 {
			compressedSize = file.FileSize
		}

		if compressedSize <= 0 {
			total++
			continue
		}
		total += int(math.Ceil(float64(compressedSize) / 1024.0))
	}
	if total <= 0 {
		return 0
	}
	return total
}

func isEpubPageFile(file model.MediaFile) bool {
	if strings.EqualFold(file.SubType, model.MediaFileSubTypeEpubPage) {
		return true
	}
	if strings.EqualFold(file.SubType, model.MediaFileSubTypeEpubAsset) {
		return false
	}
	return isHTMLLikeMediaType(file.MediaType, file.FileName)
}

func isHTMLLikeMediaType(mediaType, fileName string) bool {
	switch strings.ToLower(strings.TrimSpace(mediaType)) {
	case "application/xhtml+xml", "text/html", "application/html":
		return true
	}
	ext := strings.ToLower(filepath.Ext(fileName))
	return ext == ".xhtml" || ext == ".html" || ext == ".htm"
}

func isImageLikeMediaType(mediaType, fileName string) bool {
	if mediaType = strings.ToLower(strings.TrimSpace(mediaType)); mediaType != "" {
		return strings.HasPrefix(mediaType, "image/")
	}
	return model.MediaTypeFromExtension(fileName).IsImage()
}

func lookupEntrySize(entries map[string]*zip.File, fileName string) int64 {
	if file, ok := entries[fileName]; ok {
		return int64(file.UncompressedSize64)
	}
	decoded, err := url.PathUnescape(fileName)
	if err == nil {
		if file, ok := entries[normalizeArchivePath(decoded)]; ok {
			return int64(file.UncompressedSize64)
		}
	}
	return 0
}

func lookupEntryCompressedSize(entries map[string]*zip.File, fileName string) int64 {
	if file, ok := entries[fileName]; ok {
		return int64(file.CompressedSize64)
	}
	decoded, err := url.PathUnescape(fileName)
	if err == nil {
		if file, ok := entries[normalizeArchivePath(decoded)]; ok {
			return int64(file.CompressedSize64)
		}
	}
	return 0
}

func normalizeArchivePath(name string) string {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return ""
	}
	trimmed = strings.TrimPrefix(trimmed, "/")
	clean := filepath.Clean(trimmed)
	if clean == "." {
		return ""
	}
	clean = strings.TrimPrefix(clean, "./")
	return filepath.ToSlash(clean)
}

// analyzePDF 分析 PDF 文件
func (a *BookAnalyzer) analyzePDF(ctx context.Context, path string) (*AnalysisResult, error) {
	// 使用 PDFExtractor 获取页面信息
	pdfPages, err := a.pdfExtractor.GetPages(ctx, path, true)
	if err != nil {
		return &AnalysisResult{
			Status:  model.MediaStatusError,
			Comment: "Failed to analyze PDF: " + err.Error(),
		}, nil
	}

	if len(pdfPages) == 0 {
		return &AnalysisResult{
			Status:  model.MediaStatusError,
			Comment: "PDF contains no pages",
		}, nil
	}

	// 转换为 MediaPage 格式
	// PDF 页面使用页码作为文件名（与 Kotlin 版本一致）
	pages := make([]model.MediaPage, len(pdfPages))
	for i, pdfPage := range pdfPages {
		pages[i] = model.MediaPage{
			FileName:  fmt.Sprintf("%d", pdfPage.Number),
			MediaType: "", // PDF 页面动态渲染时确定媒体类型
			FileSize:  0,  // PDF 页面大小需要渲染后才能确定
		}
		if pdfPage.Dimension != nil {
			pages[i].Width = pdfPage.Dimension.Width
			pages[i].Height = pdfPage.Dimension.Height
		}
	}

	return &AnalysisResult{
		MediaType: string(model.MediaTypePDF),
		PageCount: len(pages),
		Pages:     pages,
		Status:    model.MediaStatusReady,
	}, nil
}

// managedStream 包装底层 stream，在 Close 时执行资源释放。
type managedStream struct {
	io.ReadCloser
	onClose  func() error
	once     sync.Once
	closeErr error
}

// ContentVersion and ContentSize preserve metadata of the actual opened entry.
func (s *managedStream) ContentVersion() string {
	if entry, ok := s.ReadCloser.(interface{ ContentVersion() string }); ok {
		return entry.ContentVersion()
	}
	return ""
}

func (s *managedStream) ContentSize() int64 {
	if entry, ok := s.ReadCloser.(interface{ ContentSize() int64 }); ok {
		return entry.ContentSize()
	}
	return -1
}

func (s *managedStream) Close() error {
	s.once.Do(func() {
		s.closeErr = s.ReadCloser.Close()
		if s.onClose != nil {
			s.closeErr = errors.Join(s.closeErr, s.onClose())
		}
	})
	return s.closeErr
}

func (a *BookAnalyzer) getArchiver(ctx context.Context, bookPath string) (archive.Archiver, func() error, error) {
	select {
	case <-ctx.Done():
		return nil, nil, ctx.Err()
	default:
	}

	if a.archiverPool != nil {
		return a.archiverPool.Get(ctx, bookPath)
	}

	archiver, err := archive.NewArchiver(bookPath)
	if err != nil {
		return nil, nil, err
	}
	if err = ctx.Err(); err != nil {
		return nil, nil, errors.Join(err, archiver.Close())
	}
	return archiver, archiver.Close, nil
}

// GetPageContent 获取页面内容
func (a *BookAnalyzer) GetPageContent(ctx context.Context, bookPath string, pageIndex int, pages []model.MediaPage) (content []byte, mediaType string, err error) {
	if pageIndex < 0 || pageIndex >= len(pages) {
		return nil, "", os.ErrNotExist
	}
	if ctx == nil {
		ctx = context.Background()
	}

	page := pages[pageIndex]
	fileExt := strings.ToLower(filepath.Ext(bookPath))

	// PDF handling - 提取单页为 PDF
	if fileExt == ".pdf" {
		pageNumber := pageIndex + 1
		typedBytes, err := a.pdfExtractor.ExtractPageAsPDF(ctx, bookPath, pageNumber)
		if err != nil {
			return nil, "", fmt.Errorf("failed to extract PDF page: %w", err)
		}
		return typedBytes.Data, typedBytes.MediaType, nil
	}

	archiver, returnArchiver, err := a.getArchiver(ctx, bookPath)
	if err != nil {
		return nil, "", err
	}

	defer func() { err = errors.Join(err, returnArchiver()) }()

	content, err = archiver.GetEntryContent(ctx, page.FileName)
	if err != nil {
		return nil, "", err
	}

	return content, page.MediaType, nil
}

// GetPDFPageImageContent 渲染 PDF 页面为图片内容（jpeg/png）
func (a *BookAnalyzer) GetPDFPageImageContent(ctx context.Context, bookPath string, pageIndex int, format string) ([]byte, string, error) {
	if pageIndex < 0 {
		return nil, "", os.ErrNotExist
	}
	if ctx == nil {
		ctx = context.Background()
	}

	pageNumber := pageIndex + 1
	typedBytes, err := a.pdfExtractor.ExtractPageAsImage(ctx, bookPath, pageNumber, format)
	if err != nil {
		return nil, "", fmt.Errorf("failed to render PDF page as image: %w", err)
	}

	return typedBytes.Data, typedBytes.MediaType, nil
}

// GetPageStream 获取页面流式内容
func (a *BookAnalyzer) GetPageStream(ctx context.Context, bookPath string, pageIndex int, pages []model.MediaPage) (io.ReadCloser, string, error) {
	if pageIndex < 0 || pageIndex >= len(pages) {
		return nil, "", os.ErrNotExist
	}
	if ctx == nil {
		ctx = context.Background()
	}

	page := pages[pageIndex]
	fileExt := strings.ToLower(filepath.Ext(bookPath))

	// PDF不支持流式传输
	if fileExt == ".pdf" {
		return nil, "", fmt.Errorf("PDF does not support streaming")
	}

	archiver, returnArchiver, err := a.getArchiver(ctx, bookPath)
	if err != nil {
		return nil, "", err
	}

	stream, err := archiver.GetEntryStream(ctx, page.FileName)
	if err != nil {
		return nil, "", errors.Join(err, returnArchiver())
	}

	return &managedStream{
		ReadCloser: stream,
		onClose:    returnArchiver,
	}, page.MediaType, nil
}

// GetFileContent 获取文件内容
func (a *BookAnalyzer) GetFileContent(bookPath string, fileName string) ([]byte, string, error) {
	// 使用统一的 Archiver 接口处理归档文件
	archiver, err := archive.NewArchiver(bookPath)
	if err != nil {
		return nil, "", err
	}
	defer archiver.Close()

	content, err := archiver.GetEntryContent(context.Background(), fileName)
	if err != nil {
		return nil, "", err
	}

	mediaType := model.MediaTypeFromExtension(filepath.Base(fileName))
	return content, string(mediaType), nil
}

// analyzeSevenZip 分析 7z/CB7 文件
func (a *BookAnalyzer) analyzeSevenZip(ctx context.Context, path string) (*AnalysisResult, error) {
	archiver, err := archive.NewSevenZipArchiver(path)
	if err != nil {
		return &AnalysisResult{
			Status:  model.MediaStatusError,
			Comment: "Failed to open archive: " + err.Error(),
		}, nil
	}
	defer archiver.Close()

	pages, err := archiver.ListImages(ctx)
	if err != nil {
		return &AnalysisResult{
			Status:  model.MediaStatusError,
			Comment: "Failed to list images: " + err.Error(),
		}, nil
	}

	archiver.FillImageDimensions(ctx, pages)

	if len(pages) == 0 {
		return &AnalysisResult{
			Status:  model.MediaStatusError,
			Comment: "No images found in archive",
		}, nil
	}

	archiveMediaType := model.MediaTypeFromExtension(path)
	if archiveMediaType == "" {
		archiveMediaType = model.MediaType7Z
	}

	return &AnalysisResult{
		MediaType:  string(archiveMediaType),
		PageCount:  len(pages),
		Pages:      pages,
		Status:     model.MediaStatusReady,
		EpubDivina: true,
	}, nil
}
