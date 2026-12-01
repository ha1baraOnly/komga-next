package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"log"
	"os"
	"strings"
	"sync"

	"github.com/ha1baraOnly/komga-next/internal/app/events"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	analyzer "github.com/ha1baraOnly/komga-next/internal/infrastructure/media"

	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/webp"
)

// ThumbnailService 缩略图服务接口
type ThumbnailService interface {
	// GenerateBookThumbnail 生成书籍缩略图
	GenerateBookThumbnail(ctx context.Context, bookID string) error

	// GenerateSeriesThumbnail 生成系列缩略图
	GenerateSeriesThumbnail(ctx context.Context, seriesID string) error

	// GetBookThumbnail 获取书籍缩略图
	GetBookThumbnail(ctx context.Context, bookID string) ([]byte, string, error)

	// GetSeriesThumbnail 获取系列缩略图
	// userID 用于确定首个未读书籍（SeriesCover 策略）
	GetSeriesThumbnail(ctx context.Context, seriesID, userID string) ([]byte, string, error)

	// GetSeriesThumbnailByID 根据缩略图 ID 获取系列缩略图
	GetSeriesThumbnailByID(ctx context.Context, seriesID, thumbnailID string) ([]byte, string, error)

	// GetSeriesThumbnails 获取系列所有缩略图
	GetSeriesThumbnails(ctx context.Context, seriesID string) ([]*model.ThumbnailSeries, error)

	// DeleteSeriesThumbnail 删除系列缩略图
	DeleteSeriesThumbnail(ctx context.Context, seriesID, thumbnailID string) error

	DeleteSelectedSeriesThumbnail(ctx context.Context, seriesID string) error

	// GetBookThumbnailByID 根据缩略图 ID 获取书籍缩略图
	GetBookThumbnailByID(ctx context.Context, bookID, thumbnailID string) ([]byte, string, error)

	// GetBookThumbnails 获取书籍所有缩略图
	GetBookThumbnails(ctx context.Context, bookID string) ([]*model.ThumbnailBook, error)

	// DeleteBookThumbnail 删除书籍缩略图
	DeleteBookThumbnail(ctx context.Context, bookID, thumbnailID string) error

	// DeleteSelectedBookThumbnail 删除当前选中的书籍缩略图
	DeleteSelectedBookThumbnail(ctx context.Context, bookID string) error

	// GetCollectionThumbnail 获取合集缩略图
	GetCollectionThumbnail(ctx context.Context, visible *model.SeriesCollection, userID string) ([]byte, string, error)

	// GetReadListThumbnail 获取阅读列表缩略图
	GetReadListThumbnail(ctx context.Context, visible *model.ReadList) ([]byte, string, error)

	// AddSeriesThumbnail 添加用户上传的系列缩略图
	AddSeriesThumbnail(ctx context.Context, thumbnail *model.ThumbnailSeries, selected bool) (*model.ThumbnailSeries, error)

	// AddBookThumbnail 添加用户上传的书籍缩略图
	AddBookThumbnail(ctx context.Context, thumbnail *model.ThumbnailBook, selected bool) (*model.ThumbnailBook, error)

	// SetSeriesThumbnailSelected 设置选中的系列缩略图
	SetSeriesThumbnailSelected(ctx context.Context, seriesID, thumbnailID string) error

	// SetBookThumbnailSelected 设置选中的书籍缩略图
	SetBookThumbnailSelected(ctx context.Context, bookID, thumbnailID string) error

	// AddSeriesThumbnailSidecar 添加系列 Sidecar 缩略图
	AddSeriesThumbnailSidecar(ctx context.Context, thumbnail *model.ThumbnailSeries) error

	// AddBookThumbnailSidecar 添加书籍 Sidecar 缩略图
	AddBookThumbnailSidecar(ctx context.Context, thumbnail *model.ThumbnailBook) error

	// AddCollectionThumbnail 添加用户上传的合集缩略图
	AddCollectionThumbnail(ctx context.Context, thumbnail *model.ThumbnailCollection, selected bool) (*model.ThumbnailCollection, error)

	// GetCollectionThumbnails 获取合集所有缩略图
	GetCollectionThumbnails(ctx context.Context, collectionID string) ([]*model.ThumbnailCollection, error)

	// GetCollectionThumbnailByID 根据缩略图 ID 获取合集缩略图
	GetCollectionThumbnailByID(ctx context.Context, collectionID, thumbnailID string) ([]byte, string, error)

	// DeleteCollectionThumbnail 删除合集缩略图
	DeleteCollectionThumbnail(ctx context.Context, collectionID, thumbnailID string) error

	// DeleteSelectedCollectionThumbnail 删除当前选中的合集缩略图
	DeleteSelectedCollectionThumbnail(ctx context.Context, collectionID string) error

	// SetCollectionThumbnailSelected 设置选中的合集缩略图
	SetCollectionThumbnailSelected(ctx context.Context, collectionID, thumbnailID string) error

	// AddReadListThumbnail 添加用户上传的阅读列表缩略图
	AddReadListThumbnail(ctx context.Context, thumbnail *model.ThumbnailReadList, selected bool) (*model.ThumbnailReadList, error)

	// GetReadListThumbnails 获取阅读列表所有缩略图
	GetReadListThumbnails(ctx context.Context, readListID string) ([]*model.ThumbnailReadList, error)

	// GetReadListThumbnailByID 根据缩略图 ID 获取阅读列表缩略图
	GetReadListThumbnailByID(ctx context.Context, readListID, thumbnailID string) ([]byte, string, error)

	// DeleteReadListThumbnail 删除阅读列表缩略图
	DeleteReadListThumbnail(ctx context.Context, readListID, thumbnailID string) error

	// DeleteSelectedReadListThumbnail 删除当前选中的阅读列表缩略图
	DeleteSelectedReadListThumbnail(ctx context.Context, readListID string) error

	// SetReadListThumbnailSelected 设置选中的阅读列表缩略图
	SetReadListThumbnailSelected(ctx context.Context, readListID, thumbnailID string) error
}

// ThumbnailServiceImpl 缩略图服务实现
type ThumbnailServiceImpl struct {
	bookRepo                repository.BookRepository
	seriesRepo              repository.SeriesRepository
	libraryRepo             repository.LibraryRepository
	mediaRepo               repository.MediaRepository
	thumbnailRepo           repository.ThumbnailBookRepository
	thumbnailSeriesRepo     repository.ThumbnailSeriesRepository
	thumbnailCollectionRepo repository.ThumbnailCollectionRepository
	thumbnailReadListRepo   repository.ThumbnailReadListRepository
	collectionRepo          repository.CollectionRepository
	readListRepo            repository.ReadListRepository
	analyzer                thumbnailContentReader
	eventBus                *events.EventBus
	storage                 repository.ThumbnailStorage
	imageProcessor          ThumbnailImageProcessor
	thumbnailSize           func(context.Context) int
	generationMu            sync.Mutex
	generations             map[string]*thumbnailGeneration
	generationSlots         chan struct{}
}

// ThumbnailImageProcessor bounds supported raster images and preserves deferred formats.
type ThumbnailImageProcessor interface {
	GenerateThumbnailMaxEdge(ctx context.Context, data []byte, mediaType string, maxEdge int) ([]byte, string, error)
}

type thumbnailContentReader interface {
	GetPDFPageImageContent(context.Context, string, int, string) ([]byte, string, error)
	GetPageContent(context.Context, string, int, []model.MediaPage) ([]byte, string, error)
	GetFileContent(string, string) ([]byte, string, error)
}

const thumbnailGenerationConcurrency = 2

type thumbnailGeneration struct {
	done      chan struct{}
	data      []byte
	mediaType string
	err       error
	generated bool
}

type ThumbnailServiceOption func(*ThumbnailServiceImpl)

func WithThumbnailImageProcessor(processor ThumbnailImageProcessor) ThumbnailServiceOption {
	return func(s *ThumbnailServiceImpl) { s.imageProcessor = processor }
}

func WithThumbnailSizeProvider(provider func(context.Context) int) ThumbnailServiceOption {
	return func(s *ThumbnailServiceImpl) { s.thumbnailSize = provider }
}

func WithThumbnailLibraryRepository(repo repository.LibraryRepository) ThumbnailServiceOption {
	return func(s *ThumbnailServiceImpl) { s.libraryRepo = repo }
}

// NewThumbnailService 创建缩略图服务
func NewThumbnailService(
	bookRepo repository.BookRepository,
	seriesRepo repository.SeriesRepository,
	mediaRepo repository.MediaRepository,
	thumbnailRepo repository.ThumbnailBookRepository,
	analyzer *analyzer.BookAnalyzer,
	options ...ThumbnailServiceOption,
) ThumbnailService {
	return configureThumbnailService(&ThumbnailServiceImpl{
		bookRepo:      bookRepo,
		seriesRepo:    seriesRepo,
		mediaRepo:     mediaRepo,
		thumbnailRepo: thumbnailRepo,
		analyzer:      analyzer,
	}, options)
}

// NewThumbnailServiceWithSeriesRepo 创建缩略图服务（带系列缩略图仓库）
func NewThumbnailServiceWithSeriesRepo(
	bookRepo repository.BookRepository,
	seriesRepo repository.SeriesRepository,
	mediaRepo repository.MediaRepository,
	thumbnailRepo repository.ThumbnailBookRepository,
	thumbnailSeriesRepo repository.ThumbnailSeriesRepository,
	analyzer *analyzer.BookAnalyzer,
	options ...ThumbnailServiceOption,
) ThumbnailService {
	return configureThumbnailService(&ThumbnailServiceImpl{
		bookRepo:            bookRepo,
		seriesRepo:          seriesRepo,
		mediaRepo:           mediaRepo,
		thumbnailRepo:       thumbnailRepo,
		thumbnailSeriesRepo: thumbnailSeriesRepo,
		analyzer:            analyzer,
	}, options)
}

// NewThumbnailServiceFull 创建缩略图服务（完整版本，支持所有缩略图类型）
func NewThumbnailServiceFull(
	bookRepo repository.BookRepository,
	seriesRepo repository.SeriesRepository,
	mediaRepo repository.MediaRepository,
	thumbnailRepo repository.ThumbnailBookRepository,
	thumbnailSeriesRepo repository.ThumbnailSeriesRepository,
	thumbnailCollectionRepo repository.ThumbnailCollectionRepository,
	thumbnailReadListRepo repository.ThumbnailReadListRepository,
	collectionRepo repository.CollectionRepository,
	readListRepo repository.ReadListRepository,
	analyzer *analyzer.BookAnalyzer,
	options ...ThumbnailServiceOption,
) ThumbnailService {
	return configureThumbnailService(&ThumbnailServiceImpl{
		bookRepo:                bookRepo,
		seriesRepo:              seriesRepo,
		mediaRepo:               mediaRepo,
		thumbnailRepo:           thumbnailRepo,
		thumbnailSeriesRepo:     thumbnailSeriesRepo,
		thumbnailCollectionRepo: thumbnailCollectionRepo,
		thumbnailReadListRepo:   thumbnailReadListRepo,
		collectionRepo:          collectionRepo,
		readListRepo:            readListRepo,
		analyzer:                analyzer,
	}, options)
}

// NewThumbnailServiceWithEventBus 创建缩略图服务（带事件总线）
func NewThumbnailServiceWithEventBus(
	bookRepo repository.BookRepository,
	seriesRepo repository.SeriesRepository,
	mediaRepo repository.MediaRepository,
	thumbnailRepo repository.ThumbnailBookRepository,
	thumbnailSeriesRepo repository.ThumbnailSeriesRepository,
	thumbnailCollectionRepo repository.ThumbnailCollectionRepository,
	thumbnailReadListRepo repository.ThumbnailReadListRepository,
	collectionRepo repository.CollectionRepository,
	readListRepo repository.ReadListRepository,
	analyzer *analyzer.BookAnalyzer,
	eventBus *events.EventBus,
	options ...ThumbnailServiceOption,
) ThumbnailService {
	return configureThumbnailService(&ThumbnailServiceImpl{
		bookRepo:                bookRepo,
		seriesRepo:              seriesRepo,
		mediaRepo:               mediaRepo,
		thumbnailRepo:           thumbnailRepo,
		thumbnailSeriesRepo:     thumbnailSeriesRepo,
		thumbnailCollectionRepo: thumbnailCollectionRepo,
		thumbnailReadListRepo:   thumbnailReadListRepo,
		collectionRepo:          collectionRepo,
		readListRepo:            readListRepo,
		analyzer:                analyzer,
		eventBus:                eventBus,
	}, options)
}

// NewThumbnailServiceWithStorage 创建缩略图服务（带文件存储）
func NewThumbnailServiceWithStorage(
	bookRepo repository.BookRepository,
	seriesRepo repository.SeriesRepository,
	mediaRepo repository.MediaRepository,
	thumbnailRepo repository.ThumbnailBookRepository,
	thumbnailSeriesRepo repository.ThumbnailSeriesRepository,
	thumbnailCollectionRepo repository.ThumbnailCollectionRepository,
	thumbnailReadListRepo repository.ThumbnailReadListRepository,
	collectionRepo repository.CollectionRepository,
	readListRepo repository.ReadListRepository,
	analyzer *analyzer.BookAnalyzer,
	eventBus *events.EventBus,
	storage repository.ThumbnailStorage,
	options ...ThumbnailServiceOption,
) ThumbnailService {
	s := &ThumbnailServiceImpl{
		bookRepo:                bookRepo,
		seriesRepo:              seriesRepo,
		mediaRepo:               mediaRepo,
		thumbnailRepo:           thumbnailRepo,
		thumbnailSeriesRepo:     thumbnailSeriesRepo,
		thumbnailCollectionRepo: thumbnailCollectionRepo,
		thumbnailReadListRepo:   thumbnailReadListRepo,
		collectionRepo:          collectionRepo,
		readListRepo:            readListRepo,
		analyzer:                analyzer,
		eventBus:                eventBus,
		storage:                 storage,
	}
	return configureThumbnailService(s, options)
}

func configureThumbnailService(s *ThumbnailServiceImpl, options []ThumbnailServiceOption) ThumbnailService {
	if reader, ok := s.analyzer.(*analyzer.BookAnalyzer); ok && reader == nil {
		s.analyzer = nil
	}
	for _, option := range options {
		option(s)
	}
	return s
}

func (s *ThumbnailServiceImpl) GenerateBookThumbnail(ctx context.Context, bookID string) error {
	_, _, err := s.getOrGenerateBookThumbnail(ctx, bookID, true)
	return err
}

func (s *ThumbnailServiceImpl) GenerateSeriesThumbnail(ctx context.Context, seriesID string) error {
	if s.seriesRepo == nil || s.bookRepo == nil {
		return model.ErrServiceNotAvailable
	}
	series, err := s.seriesRepo.FindByID(ctx, seriesID)
	if err != nil {
		return err
	}

	// 获取第一本书
	books, _, err := s.bookRepo.FindBySeriesID(ctx, seriesID, 1, 1)
	if err != nil {
		return err
	}
	if series == nil || len(books) == 0 {
		return model.ErrBookNotFound
	}

	// 使用第一本书的封面作为系列封面
	_ = series
	return s.GenerateBookThumbnail(ctx, books[0].ID)
}

func (s *ThumbnailServiceImpl) GetBookThumbnail(ctx context.Context, bookID string) ([]byte, string, error) {
	data, mediaType, err := s.findCachedBookThumbnail(ctx, bookID)
	if err == nil {
		return data, mediaType, nil
	}
	if thumbnailOutcomeUnknown(err) || !errors.Is(err, model.ErrThumbnailNotFound) {
		return nil, "", err
	}
	content, mediaType, err := s.getOrGenerateBookThumbnail(ctx, bookID, false)
	if thumbnailOutcomeUnknown(err) {
		return nil, "", err
	}
	if errors.Is(err, model.ErrMediaNotFound) {
		return nil, "", model.ErrThumbnailNotFound
	}
	if err != nil {
		return nil, "", err
	}
	return content, mediaType, nil
}

func thumbnailOutcomeUnknown(err error) bool {
	var outcome interface{ TransactionOutcomeUnknown() bool }
	return errors.As(err, &outcome) && outcome.TransactionOutcomeUnknown()
}

func (s *ThumbnailServiceImpl) getOrGenerateBookThumbnail(ctx context.Context, bookID string, force bool) ([]byte, string, error) {
	for {
		if err := ctx.Err(); err != nil {
			return nil, "", err
		}
		flight, leader := s.bookThumbnailFlight(bookID)
		if leader {
			s.runBookThumbnailFlight(ctx, bookID, force, flight)
		} else {
			select {
			case <-ctx.Done():
				return nil, "", ctx.Err()
			case <-flight.done:
			}
		}
		if force && flight.err == nil && !flight.generated {
			continue
		}
		return flight.data, flight.mediaType, flight.err
	}
}

func (s *ThumbnailServiceImpl) bookThumbnailFlight(bookID string) (*thumbnailGeneration, bool) {
	s.generationMu.Lock()
	defer s.generationMu.Unlock()
	if flight := s.generations[bookID]; flight != nil {
		return flight, false
	}
	if s.generations == nil {
		s.generations = make(map[string]*thumbnailGeneration)
		s.generationSlots = make(chan struct{}, thumbnailGenerationConcurrency)
	}
	flight := &thumbnailGeneration{done: make(chan struct{})}
	s.generations[bookID] = flight
	return flight, true
}

func (s *ThumbnailServiceImpl) runBookThumbnailFlight(ctx context.Context, bookID string, force bool, flight *thumbnailGeneration) {
	defer func() {
		s.generationMu.Lock()
		delete(s.generations, bookID)
		close(flight.done)
		s.generationMu.Unlock()
	}()
	flight.data, flight.mediaType, flight.generated, flight.err = s.runBookThumbnailGeneration(ctx, bookID, force)
}

func (s *ThumbnailServiceImpl) runBookThumbnailGeneration(ctx context.Context, bookID string, force bool) ([]byte, string, bool, error) {
	select {
	case s.generationSlots <- struct{}{}:
		defer func() { <-s.generationSlots }()
	case <-ctx.Done():
		return nil, "", false, ctx.Err()
	}
	if err := ctx.Err(); err != nil {
		return nil, "", false, err
	}
	if !force {
		data, mediaType, err := s.findCachedBookThumbnail(ctx, bookID)
		if thumbnailOutcomeUnknown(err) || !errors.Is(err, model.ErrThumbnailNotFound) {
			return data, mediaType, false, err
		}
	}
	repo, ok := s.thumbnailRepo.(repository.ThumbnailBookOwnershipRepository)
	if !ok {
		return nil, "", false, model.ErrServiceNotAvailable
	}
	content, mediaType, dimension, err := s.generateBookThumbnailContent(ctx, bookID)
	if err != nil {
		return nil, "", true, err
	}
	if err := ctx.Err(); err != nil {
		return nil, "", true, err
	}
	if err := repo.ReplaceGenerated(ctx, &model.ThumbnailBook{
		BookID: bookID, Thumbnail: content, Type: model.ThumbnailBookTypeGenerated,
		Selected: true, MediaType: mediaType, FileSize: int64(len(content)), Dimension: dimension,
	}); err != nil {
		return nil, "", true, err
	}
	data, mediaType, err := s.findCachedBookThumbnail(ctx, bookID)
	return data, mediaType, true, err
}

func (s *ThumbnailServiceImpl) findCachedBookThumbnail(ctx context.Context, bookID string) ([]byte, string, error) {
	repo, ok := s.thumbnailRepo.(repository.ThumbnailBookOwnershipRepository)
	if !ok {
		return nil, "", model.ErrServiceNotAvailable
	}
	thumbnail, err := repo.FindSelectedByBookID(ctx, bookID)
	if err != nil {
		return nil, "", err
	}
	if thumbnail == nil || thumbnail.BookID != bookID {
		return nil, "", model.ErrThumbnailNotFound
	}
	return s.loadThumbnailData(ctx, repo, "books", thumbnail.ID, thumbnail.URL, thumbnail.Thumbnail, thumbnail.MediaType, thumbnail.Type == model.ThumbnailBookTypeSidecar)
}

func (s *ThumbnailServiceImpl) generateBookThumbnailContent(ctx context.Context, bookID string) ([]byte, string, model.Dimension, error) {
	if s.imageProcessor == nil {
		return nil, "", model.Dimension{}, model.ErrServiceNotAvailable
	}
	content, mediaType, err := s.readBookThumbnailContent(ctx, bookID)
	if err != nil {
		return nil, "", model.Dimension{}, err
	}
	size := 300
	if s.thumbnailSize != nil {
		if configured := s.thumbnailSize(ctx); configured > 0 {
			size = configured
		}
	}
	generated, generatedMediaType, err := s.imageProcessor.GenerateThumbnailMaxEdge(ctx, content, mediaType, size)
	if err != nil {
		return nil, "", model.Dimension{}, err
	}
	// Never persist generated content that violates the configured size limit;
	// deferred formats pass through unchanged without claiming compliance.
	dimension, err := validateGeneratedThumbnailDimension(generated, generatedMediaType, size)
	if err != nil {
		return nil, "", model.Dimension{}, err
	}
	return generated, generatedMediaType, dimension, nil
}

// validateGeneratedThumbnailDimension proves a decodable generated thumbnail
// satisfies the configured max edge and returns its real dimension. Deferred
// formats without a decoder keep a zero dimension and no compliance claim.
func validateGeneratedThumbnailDimension(data []byte, mediaType string, maxEdge int) (model.Dimension, error) {
	baseType, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(mediaType)), ";")
	switch baseType {
	case "image/avif", "image/heif", "image/heic", "image/jxl", "image/svg+xml":
		return model.Dimension{}, nil
	}
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return model.Dimension{}, fmt.Errorf("decode generated thumbnail dimensions: %w", err)
	}
	if largest := max(config.Width, config.Height); largest > maxEdge {
		return model.Dimension{}, fmt.Errorf("generated thumbnail %dx%d exceeds max edge %d", config.Width, config.Height, maxEdge)
	}
	return model.Dimension{Width: config.Width, Height: config.Height}, nil
}

func (s *ThumbnailServiceImpl) readBookThumbnailContent(ctx context.Context, bookID string) ([]byte, string, error) {
	if err := ctx.Err(); err != nil {
		return nil, "", err
	}
	if s.bookRepo == nil || s.mediaRepo == nil || s.analyzer == nil {
		return nil, "", model.ErrServiceNotAvailable
	}
	book, err := s.bookRepo.FindByID(ctx, bookID)
	if err != nil {
		return nil, "", err
	}
	if book == nil {
		return nil, "", model.ErrBookNotFound
	}
	if err := ctx.Err(); err != nil {
		return nil, "", err
	}

	media, err := s.mediaRepo.FindByBookID(ctx, bookID)
	if err != nil {
		return nil, "", err
	}
	if media == nil {
		return nil, "", model.ErrMediaNotFound
	}

	return s.readBookThumbnailSource(ctx, bookID, book, media)
}

func (s *ThumbnailServiceImpl) readBookThumbnailSource(ctx context.Context, bookID string, book *model.Book, media *model.Media) ([]byte, string, error) {
	strategies := []func(context.Context, string, *model.Book, *model.Media) ([]byte, string, bool, error){
		s.tryGeneratePDFThumbnail,
		s.tryGenerateMediaPageThumbnail,
		s.tryGenerateEPUBThumbnail,
	}
	failures := make([]error, 0, len(strategies))
	for _, read := range strategies {
		if err := ctx.Err(); err != nil {
			return nil, "", err
		}
		content, mediaType, ok, err := read(ctx, bookID, book, media)
		if cancelErr := ctx.Err(); cancelErr != nil {
			return nil, "", cancelErr
		}
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return nil, "", err
		}
		if ok {
			return content, mediaType, nil
		}
		failures = append(failures, err)
	}
	if err := errors.Join(failures...); err != nil {
		return nil, "", err
	}

	return nil, "", model.ErrMediaNotFound
}

func (s *ThumbnailServiceImpl) tryGeneratePDFThumbnail(
	ctx context.Context,
	bookID string,
	book *model.Book,
	media *model.Media,
) ([]byte, string, bool, error) {
	if !strings.EqualFold(media.MediaType, string(model.MediaTypePDF)) {
		return nil, "", false, nil
	}

	content, mediaType, renderErr := s.analyzer.GetPDFPageImageContent(ctx, book.URL, 0, "jpeg")
	if renderErr == nil && len(content) > 0 {
		if strings.TrimSpace(mediaType) == "" {
			mediaType = "image/jpeg"
		}
		return content, mediaType, true, nil
	}
	if renderErr != nil {
		log.Printf("[WARN] failed to render PDF thumbnail as image, fallback to legacy path, bookID=%s err=%v", bookID, renderErr)
		return nil, "", false, fmt.Errorf("render book thumbnail: %w", renderErr)
	}
	return nil, "", false, nil
}

func (s *ThumbnailServiceImpl) tryGenerateMediaPageThumbnail(
	ctx context.Context,
	bookID string,
	book *model.Book,
	media *model.Media,
) ([]byte, string, bool, error) {
	if len(media.Pages) == 0 {
		return nil, "", false, nil
	}

	content, mediaType, pageErr := s.analyzer.GetPageContent(ctx, book.URL, 0, media.Pages)
	if pageErr == nil && len(content) > 0 {
		resolvedMediaType := resolveThumbnailPageMediaType(mediaType, media.Pages[0].FileName)
		if isImageContentType(resolvedMediaType) {
			return content, resolvedMediaType, true, nil
		}
		log.Printf("[WARN] media page is not image, fallback to alternate thumbnail source, bookID=%s mediaType=%s fileName=%s", bookID, resolvedMediaType, media.Pages[0].FileName)
	}
	if pageErr != nil {
		log.Printf("[WARN] failed to generate thumbnail from media page, bookID=%s err=%v", bookID, pageErr)
		return nil, "", false, fmt.Errorf("read thumbnail page: %w", pageErr)
	}
	return nil, "", false, nil
}

func (s *ThumbnailServiceImpl) tryGenerateEPUBThumbnail(
	ctx context.Context,
	bookID string,
	book *model.Book,
	media *model.Media,
) ([]byte, string, bool, error) {
	if err := ctx.Err(); err != nil {
		return nil, "", false, err
	}
	if !strings.EqualFold(media.MediaType, string(model.MediaTypeEPUB)) {
		return nil, "", false, nil
	}
	fileName, declaredMediaType, ok := selectEPUBThumbnailResource(media.Files)
	if !ok {
		return nil, "", false, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, "", false, err
	}

	content, detectedMediaType, fileErr := s.analyzer.GetFileContent(book.URL, fileName)
	if err := ctx.Err(); err != nil {
		return nil, "", false, err
	}
	if fileErr == nil && len(content) > 0 {
		return content, resolveThumbnailMediaType(detectedMediaType, declaredMediaType, fileName), true, nil
	}
	if fileErr != nil {
		log.Printf("[WARN] failed to load EPUB thumbnail resource, bookID=%s resource=%s err=%v", bookID, fileName, fileErr)
		return nil, "", false, fmt.Errorf("read EPUB thumbnail resource: %w", fileErr)
	}
	return nil, "", false, nil
}

func selectEPUBThumbnailResource(files model.MediaFiles) (string, string, bool) {
	for _, file := range files {
		if !isImageMediaFile(file) {
			continue
		}
		if strings.Contains(strings.ToLower(file.FileName), "cover") {
			return file.FileName, file.MediaType, true
		}
	}

	for _, file := range files {
		if isImageMediaFile(file) {
			return file.FileName, file.MediaType, true
		}
	}

	return "", "", false
}

func isImageMediaFile(file model.MediaFile) bool {
	if isImageContentType(file.MediaType) {
		return true
	}
	return model.MediaTypeFromExtension(file.FileName).IsImage()
}

func isImageContentType(mediaType string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(mediaType)), "image/")
}

func resolveThumbnailPageMediaType(mediaType, fileName string) string {
	if mediaType := strings.TrimSpace(mediaType); mediaType != "" {
		return mediaType
	}
	if guessed := model.MediaTypeFromExtension(fileName); guessed != "" {
		return string(guessed)
	}
	return ""
}

func resolveThumbnailMediaType(detected, declared, fileName string) string {
	if mediaType := strings.TrimSpace(detected); mediaType != "" {
		return mediaType
	}
	if mediaType := strings.TrimSpace(declared); mediaType != "" {
		return mediaType
	}
	if guessed := model.MediaTypeFromExtension(fileName); guessed != "" {
		return string(guessed)
	}
	return "application/octet-stream"
}

// readSidecarFile 读取 Sidecar 文件内容
func (s *ThumbnailServiceImpl) readSidecarFile(filePath string) ([]byte, error) {
	return os.ReadFile(filePath)
}

func (s *ThumbnailServiceImpl) GetSeriesThumbnail(ctx context.Context, seriesID, userID string) ([]byte, string, error) {
	repo, ok := s.thumbnailSeriesRepo.(repository.ThumbnailSeriesOwnershipRepository)
	if !ok {
		return nil, "", model.ErrServiceNotAvailable
	}
	thumbnail, err := s.getSelectedSeriesThumbnail(ctx, seriesID)
	if err != nil {
		return nil, "", err
	}
	if thumbnail != nil && thumbnail.SeriesID == seriesID {
		data, mediaType, err := s.loadThumbnailData(ctx, repo, "series", thumbnail.ID, thumbnail.URL, thumbnail.Thumbnail, thumbnail.MediaType, thumbnail.Type == model.ThumbnailSeriesTypeSidecar)
		if err == nil {
			return data, mediaType, nil
		}
		if !errors.Is(err, model.ErrThumbnailNotFound) {
			return nil, "", err
		}
	}
	bookID, err := s.getBookIDForSeriesCover(ctx, seriesID, userID)
	if err != nil {
		return nil, "", err
	}
	if bookID == "" {
		return nil, "", model.ErrThumbnailNotFound
	}
	return s.GetBookThumbnail(ctx, bookID)
}

// getSelectedSeriesThumbnail 获取选中的系列缩略图（含 HouseKeeping）
func (s *ThumbnailServiceImpl) getSelectedSeriesThumbnail(ctx context.Context, seriesID string) (*model.ThumbnailSeries, error) {
	selected, err := s.thumbnailSeriesRepo.FindSelectedBySeriesID(ctx, seriesID)
	if err != nil {
		return nil, err
	}
	if selected != nil && selected.SeriesID != seriesID {
		return nil, model.ErrThumbnailNotFound
	}
	if selected != nil && selected.Type == model.ThumbnailSeriesTypeSidecar && selected.URL != nil {
		if _, err := os.Stat(*selected.URL); os.IsNotExist(err) {
			if err := s.thumbnailsHouseKeeping(ctx, seriesID); err != nil {
				return nil, err
			}
			return s.thumbnailSeriesRepo.FindSelectedBySeriesID(ctx, seriesID)
		}
	}
	return selected, nil
}

// thumbnailsHouseKeeping 清理无效的系列缩略图
func (s *ThumbnailServiceImpl) thumbnailsHouseKeeping(ctx context.Context, seriesID string) error {
	repo, ok := s.thumbnailSeriesRepo.(repository.ThumbnailSeriesOwnershipRepository)
	if !ok {
		return model.ErrServiceNotAvailable
	}
	thumbnails, err := repo.FindBySeriesID(ctx, seriesID)
	if err != nil {
		return err
	}
	for _, thumbnail := range thumbnails {
		if thumbnail.SeriesID != seriesID {
			return model.ErrThumbnailNotFound
		}
		if thumbnail.Type == model.ThumbnailSeriesTypeSidecar && thumbnail.URL != nil {
			if _, err := os.Stat(*thumbnail.URL); os.IsNotExist(err) {
				if _, err := repo.DeleteByIDAndSeriesID(ctx, seriesID, thumbnail.ID); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// getBookIDForSeriesCover 根据 Library.SeriesCover 策略获取书籍 ID
func (s *ThumbnailServiceImpl) getBookIDForSeriesCover(ctx context.Context, seriesID, userID string) (string, error) {
	if s.seriesRepo == nil || s.bookRepo == nil {
		return "", model.ErrServiceNotAvailable
	}
	// 获取系列所属的 Library
	series, err := s.seriesRepo.FindByID(ctx, seriesID)
	if err != nil {
		return "", err
	}
	if series == nil {
		return "", model.ErrSeriesNotFound
	}

	// 如果没有配置 libraryRepo，回退到默认策略（第一本书）
	if s.libraryRepo == nil {
		return s.bookRepo.FindFirstIDInSeries(ctx, seriesID)
	}

	library, err := s.libraryRepo.FindByID(ctx, series.LibraryID)
	if err != nil {
		return "", err
	}

	// 如果 SeriesCover 为 nil，使用默认策略
	if library == nil || library.SeriesCover == nil {
		return s.bookRepo.FindFirstIDInSeries(ctx, seriesID)
	}

	return s.findBookIDForSeriesCover(ctx, seriesID, userID, *library.SeriesCover)
}

func (s *ThumbnailServiceImpl) findBookIDForSeriesCover(ctx context.Context, seriesID, userID string, cover model.SeriesCover) (string, error) {
	switch cover {
	case model.SeriesCoverFirst:
		return s.bookRepo.FindFirstIDInSeries(ctx, seriesID)
	case model.SeriesCoverLast:
		return s.bookRepo.FindLastIDInSeries(ctx, seriesID)
	case model.SeriesCoverFirstUnreadFirst:
		id, err := s.bookRepo.FindFirstUnreadIDInSeries(ctx, seriesID, userID)
		if err != nil {
			return "", err
		}
		if id == "" {
			return s.bookRepo.FindFirstIDInSeries(ctx, seriesID)
		}
		return id, nil
	case model.SeriesCoverFirstUnreadLast:
		id, err := s.bookRepo.FindFirstUnreadIDInSeries(ctx, seriesID, userID)
		if err != nil {
			return "", err
		}
		if id == "" {
			return s.bookRepo.FindLastIDInSeries(ctx, seriesID)
		}
		return id, nil
	default:
		return s.bookRepo.FindFirstIDInSeries(ctx, seriesID)
	}
}

func (s *ThumbnailServiceImpl) GetSeriesThumbnailByID(ctx context.Context, seriesID, thumbnailID string) ([]byte, string, error) {
	repo, ok := s.thumbnailSeriesRepo.(repository.ThumbnailSeriesOwnershipRepository)
	if !ok {
		return nil, "", model.ErrServiceNotAvailable
	}
	thumbnail, err := repo.FindByIDAndSeriesID(ctx, seriesID, thumbnailID)
	if err != nil {
		return nil, "", err
	}
	if thumbnail == nil || thumbnail.SeriesID != seriesID {
		return nil, "", model.ErrThumbnailNotFound
	}
	return s.loadThumbnailData(ctx, repo, "series", thumbnail.ID, thumbnail.URL, thumbnail.Thumbnail, thumbnail.MediaType, thumbnail.Type == model.ThumbnailSeriesTypeSidecar)
}

func (s *ThumbnailServiceImpl) GetSeriesThumbnails(ctx context.Context, seriesID string) ([]*model.ThumbnailSeries, error) {
	repo, ok := s.thumbnailSeriesRepo.(repository.ThumbnailSeriesOwnershipRepository)
	if !ok {
		return nil, model.ErrServiceNotAvailable
	}
	return repo.FindBySeriesID(ctx, seriesID)
}

func (s *ThumbnailServiceImpl) DeleteSeriesThumbnail(ctx context.Context, seriesID, thumbnailID string) error {
	repo, ok := s.thumbnailSeriesRepo.(repository.ThumbnailSeriesOwnershipRepository)
	if !ok {
		return model.ErrServiceNotAvailable
	}
	thumbnail, err := repo.DeleteByIDAndSeriesID(ctx, seriesID, thumbnailID)
	if err != nil {
		return err
	}
	if s.eventBus != nil && thumbnail != nil {
		s.eventBus.Publish(ctx, model.ThumbnailSeriesDeletedEvent(thumbnail))
	}
	return nil
}

func (s *ThumbnailServiceImpl) GetBookThumbnailByID(ctx context.Context, bookID, thumbnailID string) ([]byte, string, error) {
	repo, ok := s.thumbnailRepo.(repository.ThumbnailBookOwnershipRepository)
	if !ok {
		return nil, "", model.ErrServiceNotAvailable
	}
	thumbnail, err := repo.FindByIDAndBookID(ctx, bookID, thumbnailID)
	if err != nil {
		return nil, "", err
	}
	if thumbnail == nil || thumbnail.BookID != bookID {
		return nil, "", model.ErrThumbnailNotFound
	}
	return s.loadThumbnailData(ctx, repo, "books", thumbnail.ID, thumbnail.URL, thumbnail.Thumbnail, thumbnail.MediaType, thumbnail.Type == model.ThumbnailBookTypeSidecar)
}

func (s *ThumbnailServiceImpl) GetBookThumbnails(ctx context.Context, bookID string) ([]*model.ThumbnailBook, error) {
	repo, ok := s.thumbnailRepo.(repository.ThumbnailBookOwnershipRepository)
	if !ok {
		return nil, model.ErrServiceNotAvailable
	}
	return repo.FindByBookID(ctx, bookID)
}

func (s *ThumbnailServiceImpl) loadThumbnailData(ctx context.Context, references repository.ThumbnailURLReferences, kind, id string, url *string, inline []byte, mediaType string, sidecar bool) ([]byte, string, error) {
	if len(inline) > 0 {
		return inline, mediaType, nil
	}
	if url == nil || *url == "" {
		return nil, "", model.ErrThumbnailNotFound
	}
	owned, ok := s.storage.(repository.ThumbnailStorageOwnership)
	if !ok {
		return nil, "", model.ErrServiceNotAvailable
	}
	if sidecar {
		managed, err := s.isManagedThumbnailPath(*url)
		if err != nil {
			return nil, "", err
		}
		if !managed {
			return s.loadSidecarThumbnail(*url, mediaType)
		}
	}
	return s.loadManagedThumbnailData(ctx, references, owned, kind, id, *url, mediaType)
}

func (s *ThumbnailServiceImpl) loadManagedThumbnailData(ctx context.Context, references repository.ThumbnailURLReferences, owned repository.ThumbnailStorageOwnership, kind, id, path, mediaType string) ([]byte, string, error) {
	if !owned.Owns(kind, id, path, mediaType) {
		return nil, "", model.ErrThumbnailNotFound
	}
	shared, err := references.HasOtherURLReference(ctx, path, id)
	if err != nil {
		return nil, "", err
	}
	if shared {
		return nil, "", model.ErrThumbnailNotFound
	}
	data, err := s.storage.Load(path)
	if os.IsNotExist(err) || (err == nil && len(data) == 0) {
		return nil, "", model.ErrThumbnailNotFound
	}
	if err != nil {
		return nil, "", fmt.Errorf("load thumbnail cache: %w", err)
	}
	return data, mediaType, nil
}

func (s *ThumbnailServiceImpl) isManagedThumbnailPath(path string) (bool, error) {
	classifier, ok := s.storage.(repository.ThumbnailStoragePathClassification)
	if !ok {
		return false, model.ErrServiceNotAvailable
	}
	managed, err := classifier.IsManaged(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, model.ErrThumbnailNotFound
	}
	if err != nil {
		return false, fmt.Errorf("classify thumbnail path: %w", err)
	}
	return managed, nil
}

func (s *ThumbnailServiceImpl) loadSidecarThumbnail(path, mediaType string) ([]byte, string, error) {
	data, err := s.readSidecarFile(path)
	if os.IsNotExist(err) || (err == nil && len(data) == 0) {
		return nil, "", model.ErrThumbnailNotFound
	}
	if err != nil {
		return nil, "", fmt.Errorf("read sidecar thumbnail: %w", err)
	}
	return data, mediaType, nil
}

func (s *ThumbnailServiceImpl) DeleteBookThumbnail(ctx context.Context, bookID, thumbnailID string) error {
	repo, ok := s.thumbnailRepo.(repository.ThumbnailBookOwnershipRepository)
	if !ok {
		return model.ErrServiceNotAvailable
	}
	thumbnail, err := repo.DeleteByIDAndBookID(ctx, bookID, thumbnailID)
	if err != nil {
		return err
	}
	if s.eventBus != nil && thumbnail != nil {
		s.publishBookThumbnailDeleted(ctx, thumbnail)
	}
	return nil
}

// DeleteSelectedBookThumbnail 删除当前选中的书籍缩略图
func (s *ThumbnailServiceImpl) DeleteSelectedBookThumbnail(ctx context.Context, bookID string) error {
	repo, ok := s.thumbnailRepo.(repository.ThumbnailBookOwnershipRepository)
	if !ok {
		return model.ErrServiceNotAvailable
	}
	thumbnail, err := repo.DeleteSelectedByBookID(ctx, bookID)
	if err != nil {
		return err
	}
	if s.eventBus != nil && thumbnail != nil {
		s.publishBookThumbnailDeleted(ctx, thumbnail)
	}
	return nil
}

func (s *ThumbnailServiceImpl) GetCollectionThumbnail(ctx context.Context, visible *model.SeriesCollection, userID string) ([]byte, string, error) {
	if visible == nil {
		return nil, "", model.ErrThumbnailNotFound
	}
	repo, ok := s.thumbnailCollectionRepo.(repository.ThumbnailCollectionOwnershipRepository)
	if !ok {
		return nil, "", model.ErrServiceNotAvailable
	}
	thumbnail, err := repo.FindSelectedByCollectionID(ctx, visible.ID)
	if err != nil {
		return nil, "", err
	}
	if thumbnail != nil && thumbnail.CollectionID == visible.ID {
		data, mediaType, err := s.loadThumbnailData(ctx, repo, "collections", thumbnail.ID, thumbnail.URL, thumbnail.Thumbnail, thumbnail.MediaType, false)
		if err == nil {
			return data, mediaType, nil
		}
		if !errors.Is(err, model.ErrThumbnailNotFound) {
			return nil, "", err
		}
	}
	if len(visible.SeriesIDs) == 0 {
		return nil, "", model.ErrThumbnailNotFound
	}
	return s.GetSeriesThumbnail(ctx, visible.SeriesIDs[0], userID)
}

func (s *ThumbnailServiceImpl) GetReadListThumbnail(ctx context.Context, visible *model.ReadList) ([]byte, string, error) {
	if visible == nil {
		return nil, "", model.ErrThumbnailNotFound
	}
	repo, ok := s.thumbnailReadListRepo.(repository.ThumbnailReadListOwnershipRepository)
	if !ok {
		return nil, "", model.ErrServiceNotAvailable
	}
	thumbnail, err := repo.FindSelectedByReadListID(ctx, visible.ID)
	if err != nil {
		return nil, "", err
	}
	if thumbnail != nil && thumbnail.ReadListID == visible.ID {
		data, mediaType, err := s.loadThumbnailData(ctx, repo, "readlists", thumbnail.ID, thumbnail.URL, thumbnail.Thumbnail, thumbnail.MediaType, false)
		if err == nil {
			return data, mediaType, nil
		}
		if !errors.Is(err, model.ErrThumbnailNotFound) {
			return nil, "", err
		}
	}
	if len(visible.BookIDs) == 0 {
		return nil, "", model.ErrThumbnailNotFound
	}
	return s.GetBookThumbnail(ctx, visible.BookIDs[0])
}

// AddSeriesThumbnail 添加用户上传的系列缩略图
func (s *ThumbnailServiceImpl) AddSeriesThumbnail(ctx context.Context, thumbnail *model.ThumbnailSeries, selected bool) (*model.ThumbnailSeries, error) {
	repo, ok := s.thumbnailSeriesRepo.(repository.ThumbnailSeriesOwnershipRepository)
	if !ok {
		return nil, model.ErrServiceNotAvailable
	}
	if thumbnail == nil {
		return nil, model.ErrThumbnailNotFound
	}
	thumbnail.Type = model.ThumbnailSeriesTypeUserUploaded
	thumbnail.Selected = selected
	if err := repo.Create(ctx, thumbnail); err != nil {
		return nil, err
	}
	if s.eventBus != nil {
		s.eventBus.Publish(ctx, model.ThumbnailSeriesAddedEvent(thumbnail))
	}
	return thumbnail, nil
}

// AddBookThumbnail 添加用户上传的书籍缩略图
func (s *ThumbnailServiceImpl) AddBookThumbnail(ctx context.Context, thumbnail *model.ThumbnailBook, selected bool) (*model.ThumbnailBook, error) {
	repo, ok := s.thumbnailRepo.(repository.ThumbnailBookOwnershipRepository)
	if !ok {
		return nil, model.ErrServiceNotAvailable
	}
	if thumbnail == nil {
		return nil, model.ErrThumbnailNotFound
	}
	thumbnail.Type = model.ThumbnailBookTypeUserUploaded
	thumbnail.Selected = selected
	if err := repo.Create(ctx, thumbnail); err != nil {
		return nil, err
	}
	if s.eventBus != nil {
		s.publishBookThumbnailAdded(ctx, thumbnail)
	}
	return thumbnail, nil
}

// SetSeriesThumbnailSelected 设置选中的系列缩略图
func (s *ThumbnailServiceImpl) SetSeriesThumbnailSelected(ctx context.Context, seriesID, thumbnailID string) error {
	repo, ok := s.thumbnailSeriesRepo.(repository.ThumbnailSeriesOwnershipRepository)
	if !ok {
		return model.ErrServiceNotAvailable
	}
	thumbnail, err := repo.FindByIDAndSeriesID(ctx, seriesID, thumbnailID)
	if err != nil {
		return err
	}
	if thumbnail == nil || thumbnail.SeriesID != seriesID {
		return model.ErrThumbnailNotFound
	}
	return repo.SetSelected(ctx, seriesID, thumbnailID)
}

// SetBookThumbnailSelected 设置选中的书籍缩略图
func (s *ThumbnailServiceImpl) SetBookThumbnailSelected(ctx context.Context, bookID, thumbnailID string) error {
	repo, ok := s.thumbnailRepo.(repository.ThumbnailBookOwnershipRepository)
	if !ok {
		return model.ErrServiceNotAvailable
	}
	thumbnail, err := repo.FindByIDAndBookID(ctx, bookID, thumbnailID)
	if err != nil {
		return err
	}
	if thumbnail == nil || thumbnail.BookID != bookID {
		return model.ErrThumbnailNotFound
	}
	return repo.SetSelected(ctx, bookID, thumbnailID)
}

// AddCollectionThumbnail 添加用户上传的合集缩略图
func (s *ThumbnailServiceImpl) AddCollectionThumbnail(ctx context.Context, thumbnail *model.ThumbnailCollection, selected bool) (*model.ThumbnailCollection, error) {
	repo, ok := s.thumbnailCollectionRepo.(repository.ThumbnailCollectionOwnershipRepository)
	if !ok {
		return nil, model.ErrServiceNotAvailable
	}
	if thumbnail == nil {
		return nil, model.ErrThumbnailNotFound
	}
	thumbnail.Type = model.ThumbnailCollectionTypeUserUploaded
	thumbnail.Selected = selected
	if err := repo.Create(ctx, thumbnail); err != nil {
		return nil, err
	}

	return thumbnail, nil
}

// GetCollectionThumbnails 获取合集所有缩略图
func (s *ThumbnailServiceImpl) GetCollectionThumbnails(ctx context.Context, collectionID string) ([]*model.ThumbnailCollection, error) {
	repo, ok := s.thumbnailCollectionRepo.(repository.ThumbnailCollectionOwnershipRepository)
	if !ok {
		return nil, model.ErrServiceNotAvailable
	}
	return repo.FindByCollectionID(ctx, collectionID)
}

// GetCollectionThumbnailByID 根据缩略图 ID 获取合集缩略图
func (s *ThumbnailServiceImpl) GetCollectionThumbnailByID(ctx context.Context, collectionID, thumbnailID string) ([]byte, string, error) {
	repo, ok := s.thumbnailCollectionRepo.(repository.ThumbnailCollectionOwnershipRepository)
	if !ok {
		return nil, "", model.ErrServiceNotAvailable
	}
	thumbnail, err := repo.FindByIDAndCollectionID(ctx, collectionID, thumbnailID)
	if err != nil {
		return nil, "", err
	}
	if thumbnail == nil || thumbnail.CollectionID != collectionID {
		return nil, "", model.ErrThumbnailNotFound
	}
	return s.loadThumbnailData(ctx, repo, "collections", thumbnail.ID, thumbnail.URL, thumbnail.Thumbnail, thumbnail.MediaType, false)
}

// DeleteCollectionThumbnail 删除合集缩略图
func (s *ThumbnailServiceImpl) DeleteCollectionThumbnail(ctx context.Context, collectionID, thumbnailID string) error {
	repo, ok := s.thumbnailCollectionRepo.(repository.ThumbnailCollectionOwnershipRepository)
	if !ok {
		return model.ErrServiceNotAvailable
	}
	_, err := repo.DeleteByIDAndCollectionID(ctx, collectionID, thumbnailID)
	if err != nil {
		return err
	}

	return nil
}

// DeleteSelectedCollectionThumbnail 删除当前选中的合集缩略图
func (s *ThumbnailServiceImpl) DeleteSelectedCollectionThumbnail(ctx context.Context, collectionID string) error {
	repo, ok := s.thumbnailCollectionRepo.(repository.ThumbnailCollectionOwnershipRepository)
	if !ok {
		return model.ErrServiceNotAvailable
	}
	_, err := repo.DeleteSelectedByCollectionID(ctx, collectionID)
	return err
}

// SetCollectionThumbnailSelected 设置选中的合集缩略图
func (s *ThumbnailServiceImpl) SetCollectionThumbnailSelected(ctx context.Context, collectionID, thumbnailID string) error {
	repo, ok := s.thumbnailCollectionRepo.(repository.ThumbnailCollectionOwnershipRepository)
	if !ok {
		return model.ErrServiceNotAvailable
	}
	thumbnail, err := repo.FindByIDAndCollectionID(ctx, collectionID, thumbnailID)
	if err != nil {
		return err
	}
	if thumbnail == nil || thumbnail.CollectionID != collectionID {
		return model.ErrThumbnailNotFound
	}
	return repo.SetSelected(ctx, collectionID, thumbnailID)
}

// AddReadListThumbnail 添加用户上传的阅读列表缩略图
func (s *ThumbnailServiceImpl) AddReadListThumbnail(ctx context.Context, thumbnail *model.ThumbnailReadList, selected bool) (*model.ThumbnailReadList, error) {
	repo, ok := s.thumbnailReadListRepo.(repository.ThumbnailReadListOwnershipRepository)
	if !ok {
		return nil, model.ErrServiceNotAvailable
	}
	if thumbnail == nil {
		return nil, model.ErrThumbnailNotFound
	}
	thumbnail.Type = model.ThumbnailReadListTypeUserUploaded
	thumbnail.Selected = selected
	if err := repo.Create(ctx, thumbnail); err != nil {
		return nil, err
	}

	return thumbnail, nil
}

// GetReadListThumbnails 获取阅读列表所有缩略图
func (s *ThumbnailServiceImpl) GetReadListThumbnails(ctx context.Context, readListID string) ([]*model.ThumbnailReadList, error) {
	repo, ok := s.thumbnailReadListRepo.(repository.ThumbnailReadListOwnershipRepository)
	if !ok {
		return nil, model.ErrServiceNotAvailable
	}
	return repo.FindByReadListID(ctx, readListID)
}

// GetReadListThumbnailByID 根据缩略图 ID 获取阅读列表缩略图
func (s *ThumbnailServiceImpl) GetReadListThumbnailByID(ctx context.Context, readListID, thumbnailID string) ([]byte, string, error) {
	repo, ok := s.thumbnailReadListRepo.(repository.ThumbnailReadListOwnershipRepository)
	if !ok {
		return nil, "", model.ErrServiceNotAvailable
	}
	thumbnail, err := repo.FindByIDAndReadListID(ctx, readListID, thumbnailID)
	if err != nil {
		return nil, "", err
	}
	if thumbnail == nil || thumbnail.ReadListID != readListID {
		return nil, "", model.ErrThumbnailNotFound
	}
	return s.loadThumbnailData(ctx, repo, "readlists", thumbnail.ID, thumbnail.URL, thumbnail.Thumbnail, thumbnail.MediaType, false)
}

// DeleteReadListThumbnail 删除阅读列表缩略图
func (s *ThumbnailServiceImpl) DeleteReadListThumbnail(ctx context.Context, readListID, thumbnailID string) error {
	repo, ok := s.thumbnailReadListRepo.(repository.ThumbnailReadListOwnershipRepository)
	if !ok {
		return model.ErrServiceNotAvailable
	}
	_, err := repo.DeleteByIDAndReadListID(ctx, readListID, thumbnailID)
	if err != nil {
		return err
	}

	return nil
}

// DeleteSelectedReadListThumbnail 删除当前选中的阅读列表缩略图
func (s *ThumbnailServiceImpl) DeleteSelectedReadListThumbnail(ctx context.Context, readListID string) error {
	repo, ok := s.thumbnailReadListRepo.(repository.ThumbnailReadListOwnershipRepository)
	if !ok {
		return model.ErrServiceNotAvailable
	}
	_, err := repo.DeleteSelectedByReadListID(ctx, readListID)
	return err
}

// SetReadListThumbnailSelected 设置选中的阅读列表缩略图
func (s *ThumbnailServiceImpl) SetReadListThumbnailSelected(ctx context.Context, readListID, thumbnailID string) error {
	repo, ok := s.thumbnailReadListRepo.(repository.ThumbnailReadListOwnershipRepository)
	if !ok {
		return model.ErrServiceNotAvailable
	}
	thumbnail, err := repo.FindByIDAndReadListID(ctx, readListID, thumbnailID)
	if err != nil {
		return err
	}
	if thumbnail == nil || thumbnail.ReadListID != readListID {
		return model.ErrThumbnailNotFound
	}
	return repo.SetSelected(ctx, readListID, thumbnailID)
}

// AddSeriesThumbnailSidecar 添加系列 Sidecar 缩略图
func (s *ThumbnailServiceImpl) AddSeriesThumbnailSidecar(ctx context.Context, thumbnail *model.ThumbnailSeries) error {
	repo, ok := s.thumbnailSeriesRepo.(repository.ThumbnailSeriesOwnershipRepository)
	if !ok {
		return model.ErrServiceNotAvailable
	}
	if thumbnail == nil {
		return model.ErrThumbnailNotFound
	}
	existing, err := repo.FindBySeriesID(ctx, thumbnail.SeriesID)
	if err != nil {
		return err
	}
	for _, item := range existing {
		if item.Type == model.ThumbnailSeriesTypeSidecar && item.URL != nil && thumbnail.URL != nil && *item.URL == *thumbnail.URL {
			return nil
		}
	}
	thumbnail.Type = model.ThumbnailSeriesTypeSidecar
	thumbnail.Selected = true
	return repo.Create(ctx, thumbnail)
}

// AddBookThumbnailSidecar 添加书籍 Sidecar 缩略图
func (s *ThumbnailServiceImpl) AddBookThumbnailSidecar(ctx context.Context, thumbnail *model.ThumbnailBook) error {
	repo, ok := s.thumbnailRepo.(repository.ThumbnailBookOwnershipRepository)
	if !ok {
		return model.ErrServiceNotAvailable
	}
	if thumbnail == nil {
		return model.ErrThumbnailNotFound
	}
	existing, err := repo.FindByBookID(ctx, thumbnail.BookID)
	if err != nil {
		return err
	}
	for _, item := range existing {
		if item.Type == model.ThumbnailBookTypeSidecar && item.URL != nil && thumbnail.URL != nil && *item.URL == *thumbnail.URL {
			return nil
		}
	}
	thumbnail.Type = model.ThumbnailBookTypeSidecar
	thumbnail.Selected = true
	return repo.Create(ctx, thumbnail)
}

func (s *ThumbnailServiceImpl) DeleteSelectedSeriesThumbnail(ctx context.Context, seriesID string) error {
	repo, ok := s.thumbnailSeriesRepo.(repository.ThumbnailSeriesOwnershipRepository)
	if !ok {
		return model.ErrServiceNotAvailable
	}
	thumbnail, err := repo.DeleteSelectedBySeriesID(ctx, seriesID)
	if err != nil {
		return err
	}
	if s.eventBus != nil && thumbnail != nil {
		s.eventBus.Publish(ctx, model.ThumbnailSeriesDeletedEvent(thumbnail))
	}
	return nil
}

func (s *ThumbnailServiceImpl) thumbnailBookSeriesID(ctx context.Context, bookID string) string {
	if s.bookRepo == nil {
		return ""
	}
	book, err := s.bookRepo.FindByID(ctx, bookID)
	if err != nil || book == nil {
		log.Printf("Thumbnail event series lookup failed; bookID=%s", bookID)
		return ""
	}
	return book.SeriesID
}

func (s *ThumbnailServiceImpl) publishBookThumbnailAdded(ctx context.Context, thumbnail *model.ThumbnailBook) {
	s.eventBus.Publish(ctx, model.ThumbnailBookAddedEvent(thumbnail, s.thumbnailBookSeriesID(ctx, thumbnail.BookID)))
}

func (s *ThumbnailServiceImpl) publishBookThumbnailDeleted(ctx context.Context, thumbnail *model.ThumbnailBook) {
	s.eventBus.Publish(ctx, model.ThumbnailBookDeletedEvent(thumbnail, s.thumbnailBookSeriesID(ctx, thumbnail.BookID)))
}
