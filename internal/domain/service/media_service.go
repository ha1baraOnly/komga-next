package service

import (
	"context"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/app/events"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	hashinfra "github.com/ha1baraOnly/komga-next/internal/infrastructure/hash"
	analyzer "github.com/ha1baraOnly/komga-next/internal/infrastructure/media"
)

// MediaService 媒体服务接口
type MediaService interface {
	// AnalyzeBook 分析书籍
	AnalyzeBook(ctx context.Context, bookID string) error

	// FindByLibraryIDAndStatus finds media by library and statuses.
	// Used by maintenance tasks that need to select books based on analysis status.
	FindByLibraryIDAndStatus(ctx context.Context, libraryID string, statuses []model.MediaStatus) ([]*model.Media, error)

	// GetMedia 获取书籍媒体信息
	GetMedia(ctx context.Context, bookID string) (*model.Media, error)

	// RefreshMedia 刷新书籍媒体信息
	RefreshMedia(ctx context.Context, bookID string) error

	// HashBookPages 计算并持久化书籍页面哈希
	HashBookPages(ctx context.Context, bookID string) error

	// EnsurePageDimensions 懒惰回填缺失的图片页尺寸。
	// 非阻塞:命中后立即返回,后台单飞执行一次完整分析(幂等),
	// 每本书每进程最多触发一次,避免对无法解码的格式(如 AVIF)重复开销。
	EnsurePageDimensions(ctx context.Context, bookID string)
}

// MediaServiceImpl 媒体服务实现
type MediaServiceImpl struct {
	bookRepo         repository.BookRepository
	mediaRepo        repository.MediaRepository
	bookMetadataRepo repository.BookMetadataRepository
	analyzer         *analyzer.BookAnalyzer
	eventBus         *events.EventBus
	// dimensionBackfillOnce 记录已触发过尺寸回填的书籍,进程内去重
	dimensionBackfillOnce sync.Map
}

// NewMediaService 创建媒体服务
func NewMediaService(
	bookRepo repository.BookRepository,
	mediaRepo repository.MediaRepository,
	bookMetadataRepo repository.BookMetadataRepository,
	analyzer *analyzer.BookAnalyzer,
	eventBus *events.EventBus,
) MediaService {
	return &MediaServiceImpl{
		bookRepo:         bookRepo,
		mediaRepo:        mediaRepo,
		eventBus:         eventBus,
		bookMetadataRepo: bookMetadataRepo,
		analyzer:         analyzer,
	}
}

func (s *MediaServiceImpl) AnalyzeBook(ctx context.Context, bookID string) error {
	book, err := s.bookRepo.FindByID(ctx, bookID)
	if err != nil {
		return err
	}

	// 分析书籍
	log.Printf("Analyzing book file: %s", book.URL)
	result, err := s.analyzer.Analyze(ctx, book.URL)
	if err != nil {
		log.Printf("Analysis failed for %s: %v", book.URL, err)
		return err
	}

	// Log analysis result with appropriate level based on status
	if result.Status == model.MediaStatusError {
		log.Printf("Analysis error for %s: Status=%s, Comment=%s",
			book.URL, result.Status, result.Comment)
	} else {
		log.Printf("Analysis result for %s: Status=%s, MediaType=%s, Pages=%d",
			book.URL, result.Status, result.MediaType, result.PageCount)
	}

	// 构建媒体信息并使用 Upsert
	media := &model.Media{
		BookID:               bookID,
		Status:               result.Status,
		MediaType:            result.MediaType,
		PageCount:            result.PageCount,
		Pages:                result.Pages,
		Files:                result.Files,
		Extension:            result.Extension,
		Comment:              result.Comment,
		EpubDivinaCompatible: result.EpubDivina,
		EpubIsKepub:          result.EpubIsKepub,
	}

	log.Printf("Upserting media record for book %s (Status: %s)", bookID, result.Status)
	if err := s.mediaRepo.Upsert(ctx, media); err != nil {
		return err
	}

	// 仅补齐缺失的元数据，保留既有人工字段和锁。
	meta := &model.BookMetadata{
		BookID:     book.ID,
		Title:      book.Name,
		Number:     fmt.Sprintf("%.0f", book.Number),
		NumberSort: book.Number,
	}
	if err := s.bookMetadataRepo.EnsureDefaults(ctx, meta); err != nil {
		return fmt.Errorf("ensure metadata defaults for book %s: %w", book.ID, err)
	}

	return nil
}

func (s *MediaServiceImpl) GetMedia(ctx context.Context, bookID string) (*model.Media, error) {
	return s.mediaRepo.FindByBookID(ctx, bookID)
}

func (s *MediaServiceImpl) FindByLibraryIDAndStatus(
	ctx context.Context,
	libraryID string,
	statuses []model.MediaStatus,
) ([]*model.Media, error) {
	return s.mediaRepo.FindByLibraryIDAndStatus(ctx, libraryID, statuses)
}

func (s *MediaServiceImpl) RefreshMedia(ctx context.Context, bookID string) error {
	// 删除现有媒体信息
	s.mediaRepo.Delete(ctx, bookID)

	// 重新分析
	return s.AnalyzeBook(ctx, bookID)
}

func (s *MediaServiceImpl) HashBookPages(ctx context.Context, bookID string) error {
	book, err := s.bookRepo.FindByID(ctx, bookID)
	if err != nil {
		return fmt.Errorf("load book for page hash: %w", err)
	}
	if book == nil {
		return model.ErrBookNotFound
	}

	media, err := s.mediaRepo.FindByBookID(ctx, bookID)
	if err != nil {
		return fmt.Errorf("load media for page hash: %w", err)
	}
	if media == nil {
		return model.ErrMediaNotFound
	}

	if len(media.Pages) == 0 {
		return nil
	}

	hasher := hashinfra.NewHasher(hashinfra.HashTypeSHA256)
	updated := false
	for i := range media.Pages {
		if strings.TrimSpace(media.Pages[i].FileHash) != "" {
			continue
		}

		content, _, err := s.analyzer.GetPageContent(ctx, book.URL, i, media.Pages)
		if err != nil {
			return fmt.Errorf("load page content for page hash (book=%s page=%d): %w", bookID, i, err)
		}

		media.Pages[i].FileHash = hasher.HashBytes(content)
		updated = true
	}

	if !updated {
		return nil
	}

	if err := s.mediaRepo.Upsert(ctx, media); err != nil {
		return fmt.Errorf("persist page hashes (book=%s): %w", bookID, err)
	}
	return nil
}

// EnsurePageDimensions 实现 MediaService 接口的懒惰尺寸回填。
// 分析在后台 goroutine 中进行,使用独立于请求生命周期的 context;
// AnalyzeBook 是幂等的完整重分析,尺寸提取由分析器在压缩包条目上完成。
func (s *MediaServiceImpl) EnsurePageDimensions(ctx context.Context, bookID string) {
	if bookID == "" {
		return
	}
	if _, loaded := s.dimensionBackfillOnce.LoadOrStore(bookID, struct{}{}); loaded {
		return
	}
	go func() {
		backfillCtx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		if err := s.AnalyzeBook(backfillCtx, bookID); err != nil {
			log.Printf("[WARN] lazy page-dimension backfill failed for book %s: %v", bookID, err)
			return
		}
		log.Printf("Lazy page-dimension backfill completed for book %s", bookID)
		// 发布 BookUpdated 事件,经 SSE 推送后前端自动失效并重新拉取页面数据,
		// 让首次打开的阅读会话也能在分析完成后拿到尺寸,无需手动刷新。
		// 事件使用独立 context:Publish 为异步投递,backfillCtx 在 goroutine 退出时即取消。
		if s.eventBus != nil {
			if book, err := s.bookRepo.FindByID(backfillCtx, bookID); err == nil {
				s.eventBus.Publish(context.Background(), model.BookUpdatedEvent(book))
			}
		}
	}()
}
