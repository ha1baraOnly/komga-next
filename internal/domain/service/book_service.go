package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/app/events"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	analyzer "github.com/ha1baraOnly/komga-next/internal/infrastructure/media"
	"github.com/ha1baraOnly/komga-next/pkg/utils"
)

// BookService 书籍服务接口
type BookService interface {
	// FindByID 根据 ID 查找书籍
	FindByID(ctx context.Context, id string) (*model.Book, error)

	// FindBySeriesID 根据系列 ID 查找书籍
	FindBySeriesID(ctx context.Context, seriesID string, page, size int) ([]*model.Book, int64, error)

	// FindAllBySeriesID 根据系列 ID 查找所有书籍
	FindAllBySeriesID(ctx context.Context, seriesID string) ([]*model.Book, error)

	// FindAllByLibraryID 根据图书馆 ID 查找所有书籍
	FindAllByLibraryID(ctx context.Context, libraryID string) ([]*model.Book, error)

	// Search 搜索书籍
	Search(ctx context.Context, query model.SearchQuery, pageable model.Pageable) ([]*model.Book, int64, error)

	// Update 更新书籍信息
	Update(ctx context.Context, book *model.Book) error

	// Delete 删除书籍
	Delete(ctx context.Context, id string) error

	// UpdateMetadata 更新书籍元数据
	UpdateMetadata(ctx context.Context, bookID string, metadata *model.BookMetadata) error

	// PatchMetadata 使用 patch 语义更新书籍元数据
	PatchMetadata(ctx context.Context, bookID string, patch *model.BookMetadataPatch) error

	// GetMetadata 获取书籍元数据
	GetMetadata(ctx context.Context, bookID string) (*model.BookMetadata, error)

	// GetMedia 获取书籍媒体信息
	GetMedia(ctx context.Context, bookID string) (*model.Media, error)

	// Analyze 分析书籍
	Analyze(ctx context.Context, bookID string) error

	// RefreshMetadata 刷新书籍元数据
	RefreshMetadata(ctx context.Context, bookID string) error

	// GetPageContent 获取书籍页面内容
	GetPageContent(ctx context.Context, bookID string, pageIndex int) ([]byte, string, error)

	// GetPageImageContent 获取书籍页面图片内容（用于 convert=jpeg/png）
	GetPageImageContent(ctx context.Context, bookID string, pageIndex int, format string) ([]byte, string, error)

	// GetPageStream 获取书籍页面流式内容
	GetPageStream(ctx context.Context, bookID string, pageIndex int) (io.ReadCloser, string, int64, error)

	// GetResourceContent 获取书籍资源内容（用于 EPUB 等格式）
	GetResourceContent(ctx context.Context, bookID string, resourcePath string) ([]byte, string, error)

	// DeleteBookFiles 删除书籍文件和记录
	DeleteBookFiles(ctx context.Context, bookID string) error

	// RequestFileDeletion 记录用户物理删除请求并排队后台任务
	RequestFileDeletion(ctx context.Context, bookID string) error

	// RequeuePendingFileDeletions 为未完成的物理删除记录补建后台任务
	RequeuePendingFileDeletions(ctx context.Context) (int, error)

	// SoftDeleteForFileDeletion 软删除书籍并发布事件（用于删除文件流程）
	// 该方法在 API 层调用，确保立即触发 SSE 事件
	SoftDeleteForFileDeletion(ctx context.Context, bookID string) error

	// DeleteBySeriesID 删除系列下的所有书籍
	DeleteBySeriesID(ctx context.Context, seriesID string) error

	// DeleteFilesBySeriesID 删除系列下的所有书籍文件（及软删除书籍）
	DeleteFilesBySeriesID(ctx context.Context, seriesID string) error
}

// BookServiceImpl 书籍服务实现
type BookServiceImpl struct {
	bookRepo     repository.BookRepository
	libraryRepo  repository.LibraryRepository
	metadataRepo repository.BookMetadataRepository
	mediaRepo    repository.MediaRepository
	taskRepo     repository.TaskRepository
	analyzer     *analyzer.BookAnalyzer
	eventBus     *events.EventBus
}

// NewBookService 创建书籍服务实例
func NewBookService(
	bookRepo repository.BookRepository,
	metadataRepo repository.BookMetadataRepository,
	mediaRepo repository.MediaRepository,
	analyzer *analyzer.BookAnalyzer,
	eventBus *events.EventBus,
	libraryRepo repository.LibraryRepository,
) BookService {
	return &BookServiceImpl{
		bookRepo:     bookRepo,
		libraryRepo:  libraryRepo,
		metadataRepo: metadataRepo,
		mediaRepo:    mediaRepo,
		analyzer:     analyzer,
		eventBus:     eventBus,
	}
}

// NewBookServiceWithTaskRepo 创建书籍服务实例（带任务仓库）
func NewBookServiceWithTaskRepo(
	bookRepo repository.BookRepository,
	metadataRepo repository.BookMetadataRepository,
	mediaRepo repository.MediaRepository,
	taskRepo repository.TaskRepository,
	analyzer *analyzer.BookAnalyzer,
	eventBus *events.EventBus,
	libraryRepo repository.LibraryRepository,
) BookService {
	return &BookServiceImpl{
		bookRepo:     bookRepo,
		libraryRepo:  libraryRepo,
		metadataRepo: metadataRepo,
		mediaRepo:    mediaRepo,
		taskRepo:     taskRepo,
		analyzer:     analyzer,
		eventBus:     eventBus,
	}
}

func (s *BookServiceImpl) FindByID(ctx context.Context, id string) (*model.Book, error) {
	book, err := s.bookRepo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}

	// 加载元数据和媒体信息
	metadata, metadataErr := s.metadataRepo.FindByBookID(ctx, id)
	if metadataErr != nil {
		log.Printf("[WARN] BookService.FindByID metadata degraded, bookID=%s err=%v", id, metadataErr)
	}
	media, mediaErr := s.mediaRepo.FindByBookID(ctx, id)
	if mediaErr != nil {
		log.Printf("[WARN] BookService.FindByID media degraded, bookID=%s err=%v", id, mediaErr)
	}

	book.Metadata = metadata
	book.Media = media

	return book, nil
}

func (s *BookServiceImpl) FindBySeriesID(ctx context.Context, seriesID string, page, size int) ([]*model.Book, int64, error) {
	return s.bookRepo.FindBySeriesID(ctx, seriesID, page, size)
}

func (s *BookServiceImpl) FindAllBySeriesID(ctx context.Context, seriesID string) ([]*model.Book, error) {
	return s.bookRepo.FindAllBySeriesID(ctx, seriesID)
}

func (s *BookServiceImpl) FindAllByLibraryID(ctx context.Context, libraryID string) ([]*model.Book, error) {
	return s.bookRepo.FindAllByLibraryIDNoPaging(ctx, libraryID)
}

func (s *BookServiceImpl) Search(ctx context.Context, query model.SearchQuery, pageable model.Pageable) ([]*model.Book, int64, error) {
	books, total, err := s.bookRepo.Search(ctx, query, pageable)
	if err != nil {
		return nil, 0, err
	}

	// 批量加载 Media 和 Metadata 数据
	if len(books) > 0 {
		bookIDs := make([]string, len(books))
		for i, book := range books {
			bookIDs[i] = book.ID
		}

		// 批量查询 Media
		medias, _ := s.mediaRepo.FindAllByBookIDs(ctx, bookIDs)
		mediaMap := make(map[string]*model.Media)
		for _, m := range medias {
			mediaMap[m.BookID] = m
		}

		// 批量查询 Metadata
		metadatas, _ := s.metadataRepo.FindAllByBookIDs(ctx, bookIDs)
		metadataMap := make(map[string]*model.BookMetadata)
		for _, m := range metadatas {
			metadataMap[m.BookID] = m
		}

		log.Printf("[DEBUG] BookService.Search: loaded %d metadatas for %d books", len(metadatas), len(bookIDs))
		for _, m := range metadatas {
			log.Printf("[DEBUG] BookService.Search: Metadata BookID=%s, NumberSort=%f", m.BookID, m.NumberSort)
		}

		// 关联数据到书籍
		for _, book := range books {
			book.Media = mediaMap[book.ID]
			book.Metadata = metadataMap[book.ID]
		}
	}

	return books, total, nil
}

func (s *BookServiceImpl) Update(ctx context.Context, book *model.Book) error {
	if book == nil {
		return model.ErrBookNotFound
	}

	// REFACTOR: Use Upsert instead of Update
	if err := s.bookRepo.Upsert(ctx, book); err != nil {
		return err
	}

	if s.eventBus != nil {
		s.eventBus.Publish(ctx, model.BookUpdatedEvent(book))
	}
	return nil
}

func (s *BookServiceImpl) Delete(ctx context.Context, id string) error {
	book, err := s.bookRepo.FindByID(ctx, id)
	if err != nil {
		return err
	}
	if book == nil {
		return model.ErrBookNotFound
	}

	err = s.bookRepo.SoftDelete(ctx, id)
	if err != nil {
		return err
	}

	if s.eventBus != nil {
		s.eventBus.Publish(ctx, model.BookDeletedEvent(book))
	}
	return nil
}

const deleteBookTaskUniquePrefix = "DELETE_BOOK_"

func deleteBookTaskUniqueID(bookID string) string {
	return deleteBookTaskUniquePrefix + bookID
}

func newDeleteBookTask(bookID string) *model.Task {
	return &model.Task{
		Type:     model.TaskTypeDeleteBook,
		UniqueID: deleteBookTaskUniqueID(bookID),
		Priority: model.TaskPriorityHighValue,
		Status:   model.TaskStatusPending,
		Data: map[string]interface{}{
			"bookId": bookID,
		},
	}
}

func (s *BookServiceImpl) RequestFileDeletion(ctx context.Context, id string) error {
	book, err := s.bookRepo.FindByID(ctx, id)
	if err != nil {
		return err
	}
	if book == nil {
		return model.ErrBookNotFound
	}

	if err := s.markFileDeletionRequested(ctx, book); err != nil {
		return err
	}

	if _, err := s.enqueueDeleteBookTask(ctx, id, nil); err != nil {
		log.Printf("Failed to create delete book task for %s: %v", id, err)
	}
	return nil
}

// SoftDeleteForFileDeletion 软删除书籍并发布事件（用于删除文件流程）
// 该方法在 API 层调用，确保立即触发 SSE 事件让前端刷新
func (s *BookServiceImpl) SoftDeleteForFileDeletion(ctx context.Context, id string) error {
	book, err := s.bookRepo.FindByID(ctx, id)
	if err != nil {
		return err
	}
	if book == nil {
		return model.ErrBookNotFound
	}

	return s.markFileDeletionRequested(ctx, book)
}

func (s *BookServiceImpl) markFileDeletionRequested(ctx context.Context, book *model.Book) error {
	now := time.Now().UTC()
	if err := s.bookRepo.MarkFileDeletionRequested(ctx, book.ID, now); err != nil {
		return err
	}

	book.DeletedDate = &now
	book.FileDeleteStatus = model.BookFileDeleteStatusPending
	book.FileDeleteRequestedAt = &now
	book.FileDeletedAt = nil
	book.FileDeleteError = ""

	if s.eventBus != nil {
		s.eventBus.Publish(ctx, model.BookUpdatedEvent(book))
	}
	log.Printf("Book file deletion requested and event published: %s", book.ID)
	return nil
}

// DeleteBookFiles 删除书籍物理文件（后台任务调用）
// 注意：调用此方法前，书籍应该已经被软删除
func (s *BookServiceImpl) DeleteBookFiles(ctx context.Context, id string) error {
	// 注意：使用 FindByIDIncludingDeleted 或直接查询包含已删除的记录
	// 因为书籍在 API 层已经被软删除了
	book, err := s.bookRepo.FindByID(ctx, id)
	if err != nil {
		if errors.Is(err, model.ErrBookNotFound) {
			log.Printf("Book not found: %s, skipping file deletion", id)
			return nil
		}
		return err
	}
	if book == nil {
		// 书籍可能已经被软删除，尝试直接根据 ID 获取 URL
		// 这种情况下跳过，因为没有物理文件路径
		log.Printf("Book not found (may be soft-deleted): %s, skipping file deletion", id)
		return nil
	}
	if book.FileDeleteStatus == model.BookFileDeleteStatusCompleted {
		return nil
	}

	path, err := s.resolveSafeDeletePathForBook(ctx, book)
	if err != nil {
		log.Printf("Unsafe book delete path for %s: %v", id, err)
		s.markFileDeletionFailedBestEffort(ctx, book, err)
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		log.Printf("Failed to delete book file: %s, error: %v", path, err)
		s.markFileDeletionFailedBestEffort(ctx, book, err)
		return err
	} else if err == nil {
		log.Printf("Deleted book file: %s", path)
	}

	if shouldPersistFileDeleteState(book) {
		if err := s.bookRepo.MarkFileDeletionCompleted(ctx, id, time.Now().UTC()); err != nil {
			return fmt.Errorf("mark book file deletion completed: %w", err)
		}
	}
	return nil
}

func shouldPersistFileDeleteState(book *model.Book) bool {
	return book != nil && (book.FileDeleteStatus != model.BookFileDeleteStatusNone || book.DeletedDate != nil)
}

func (s *BookServiceImpl) markFileDeletionFailedBestEffort(ctx context.Context, book *model.Book, cause error) {
	if !shouldPersistFileDeleteState(book) {
		return
	}
	message := truncateFileDeleteError(cause.Error())
	if err := s.bookRepo.MarkFileDeletionFailed(ctx, book.ID, message); err != nil {
		log.Printf("Failed to mark book file deletion failed for %s: %v", book.ID, err)
	}
}

func truncateFileDeleteError(message string) string {
	const maxLen = 2000
	if len(message) <= maxLen {
		return message
	}
	return message[:maxLen]
}

func (s *BookServiceImpl) RequeuePendingFileDeletions(ctx context.Context) (int, error) {
	if s.taskRepo == nil {
		return 0, nil
	}

	bookIDs, err := s.bookRepo.FindIDsForPendingFileDeletion(ctx)
	if err != nil {
		return 0, fmt.Errorf("find pending book file deletions: %w", err)
	}
	if len(bookIDs) == 0 {
		return 0, nil
	}

	activeUniqueIDs, err := s.activeDeleteBookTaskUniqueIDs(ctx)
	if err != nil {
		return 0, err
	}

	created := 0
	for _, bookID := range bookIDs {
		createdTask, err := s.enqueueDeleteBookTask(ctx, bookID, activeUniqueIDs)
		if err != nil {
			return created, err
		}
		if createdTask {
			created++
		}
	}
	return created, nil
}

func (s *BookServiceImpl) enqueueDeleteBookTask(ctx context.Context, bookID string, activeUniqueIDs map[string]struct{}) (bool, error) {
	if s.taskRepo == nil {
		return false, nil
	}
	uniqueID := deleteBookTaskUniqueID(bookID)
	if activeUniqueIDs == nil {
		var err error
		activeUniqueIDs, err = s.activeDeleteBookTaskUniqueIDs(ctx)
		if err != nil {
			return false, err
		}
	}
	if _, exists := activeUniqueIDs[uniqueID]; exists {
		return false, nil
	}
	if err := s.taskRepo.Create(ctx, newDeleteBookTask(bookID)); err != nil {
		return false, err
	}
	activeUniqueIDs[uniqueID] = struct{}{}
	return true, nil
}

func (s *BookServiceImpl) activeDeleteBookTaskUniqueIDs(ctx context.Context) (map[string]struct{}, error) {
	active := make(map[string]struct{})
	for _, status := range []model.TaskStatus{model.TaskStatusPending, model.TaskStatusRunning} {
		tasks, err := s.taskRepo.FindByStatus(ctx, status)
		if err != nil {
			return nil, fmt.Errorf("find %s tasks for delete book dedupe: %w", status, err)
		}
		for _, task := range tasks {
			if task != nil && task.Type == model.TaskTypeDeleteBook && task.UniqueID != "" {
				active[task.UniqueID] = struct{}{}
			}
		}
	}
	return active, nil
}

func (s *BookServiceImpl) resolveSafeDeletePathForBook(ctx context.Context, book *model.Book) (string, error) {
	if book == nil {
		return "", fmt.Errorf("book is nil")
	}
	if s.libraryRepo == nil {
		return "", fmt.Errorf("library repository not available for delete path validation")
	}
	if book.LibraryID == "" {
		return "", fmt.Errorf("book %s has empty library ID", book.ID)
	}

	library, err := s.libraryRepo.FindByID(ctx, book.LibraryID)
	if err != nil {
		return "", fmt.Errorf("load library %s for delete path validation: %w", book.LibraryID, err)
	}
	if library == nil {
		return "", fmt.Errorf("library %s not found for delete path validation", book.LibraryID)
	}

	libraryRoot, err := utils.NormalizeLocalPath(library.Root)
	if err != nil {
		return "", fmt.Errorf("normalize library root %q: %w", library.Root, err)
	}
	if libraryRoot == "" {
		return "", fmt.Errorf("library %s root is empty", book.LibraryID)
	}

	path, err := utils.ValidateDeletePath(book.URL, libraryRoot)
	if err != nil {
		return "", fmt.Errorf("validate delete path for book %s: %w", book.ID, err)
	}
	return path, nil
}

func (s *BookServiceImpl) DeleteBySeriesID(ctx context.Context, seriesID string) error {
	// 查找系列下的所有书籍
	// 使用 FindAllIDsBySeriesID 会更高效，但 repository.BookRepo 可能没有这个方法？
	// 检查 BookRepository 接口... CountBySeriesID 有，FindAllIDsBySeriesID...
	// 我在 view_file 输出中看到了 `FindAllIDsBySeriesID` 在第 190 行 (repository.go, interface definition patch)

	ids, err := s.bookRepo.FindAllIDsBySeriesID(ctx, seriesID)
	if err != nil {
		return err
	}

	// 逐个删除 - 保持此实现因为 Delete 需要：
	// 1. 执行软删除（SoftDelete）而非硬删除
	// 2. 为每本书发布 BookDeletedEvent 事件
	// Repository 层的 DeleteByIDs 是硬删除且不发布事件，不适用于此场景
	for _, id := range ids {
		if err := s.Delete(ctx, id); err != nil {
			return err
		}
	}
	return nil
}

func (s *BookServiceImpl) DeleteFilesBySeriesID(ctx context.Context, seriesID string) error {
	ids, err := s.bookRepo.FindAllIDsBySeriesID(ctx, seriesID)
	if err != nil {
		return err
	}

	for _, id := range ids {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := s.DeleteBookFiles(ctx, id); err != nil {
			log.Printf("Failed to delete book file for id %s: %v", id, err)
		}
	}
	return nil
}

func (s *BookServiceImpl) UpdateMetadata(ctx context.Context, bookID string, patch *model.BookMetadata) error {
	_, err := s.bookRepo.FindByID(ctx, bookID)
	if err != nil {
		return err
	}

	existing, err := s.metadataRepo.FindByBookID(ctx, bookID)
	if err != nil {
		return err
	}

	if existing == nil {
		// 如果不存在，直接创建
		patch.BookID = bookID
		// REFACTOR: Use Upsert
		return s.metadataRepo.Upsert(ctx, patch)
	}

	// Patch 现有数据 - 只更新非零值字段
	existing.Patch(patch)

	// REFACTOR: Use Upsert
	if err := s.metadataRepo.Upsert(ctx, existing); err != nil {
		return err
	}

	if s.eventBus != nil {
		if book, err := s.bookRepo.FindByID(ctx, bookID); err == nil && book != nil {
			s.eventBus.Publish(ctx, model.BookUpdatedEvent(book))
			s.eventBus.Publish(ctx, model.BookMetadataUpdatedEvent(book))
		}
	}

	return nil
}

// PatchMetadata 使用 patch 语义更新书籍元数据
func (s *BookServiceImpl) PatchMetadata(ctx context.Context, bookID string, patch *model.BookMetadataPatch) error {
	_, err := s.bookRepo.FindByID(ctx, bookID)
	if err != nil {
		return err
	}

	existing, err := s.metadataRepo.FindByBookID(ctx, bookID)
	if err != nil {
		return err
	}

	log.Printf("[DEBUG] PatchMetadata: BookID=%s, patch.NumberSort=%v", bookID, patch.NumberSort)

	if existing == nil {
		// 如果不存在，创建一个新的并应用 patch
		existing = &model.BookMetadata{
			BookID: bookID,
		}
		patch.Apply(existing)
		log.Printf("[DEBUG] PatchMetadata: Creating new metadata, NumberSort=%f", existing.NumberSort)
		// REFACTOR: Use Upsert
		return s.metadataRepo.Upsert(ctx, existing)
	}

	log.Printf("[DEBUG] PatchMetadata: Before Apply, existing.NumberSort=%f", existing.NumberSort)
	// 应用 patch 到现有数据
	patch.Apply(existing)
	log.Printf("[DEBUG] PatchMetadata: After Apply, existing.NumberSort=%f", existing.NumberSort)

	// REFACTOR: Use Upsert
	err = s.metadataRepo.Upsert(ctx, existing)
	if err != nil {
		log.Printf("[DEBUG] PatchMetadata: Update error: %v", err)
		return err
	}

	if s.eventBus != nil {
		if book, err := s.bookRepo.FindByID(ctx, bookID); err == nil && book != nil {
			s.eventBus.Publish(ctx, model.BookUpdatedEvent(book))
			s.eventBus.Publish(ctx, model.BookMetadataUpdatedEvent(book))
		}
	}

	return nil
}

func (s *BookServiceImpl) GetMetadata(ctx context.Context, bookID string) (*model.BookMetadata, error) {
	return s.metadataRepo.FindByBookID(ctx, bookID)
}

func (s *BookServiceImpl) GetMedia(ctx context.Context, bookID string) (*model.Media, error) {
	return s.mediaRepo.FindByBookID(ctx, bookID)
}

func (s *BookServiceImpl) Analyze(ctx context.Context, bookID string) error {
	if s.taskRepo == nil {
		return nil
	}

	// 检查书籍是否存在
	book, err := s.bookRepo.FindByID(ctx, bookID)
	if err != nil {
		return err
	}
	if book == nil {
		return model.ErrBookNotFound
	}

	// 创建分析任务
	task := &model.Task{
		Type:     model.TaskTypeAnalyzeBook,
		Priority: model.TaskPriorityHighValue,
		Data:     map[string]interface{}{"bookId": bookID},
		Status:   model.TaskStatusPending,
	}

	return s.taskRepo.Create(ctx, task)
}

func (s *BookServiceImpl) RefreshMetadata(ctx context.Context, bookID string) error {
	if s.taskRepo == nil {
		return nil
	}

	// 检查书籍是否存在
	book, err := s.bookRepo.FindByID(ctx, bookID)
	if err != nil {
		return err
	}
	if book == nil {
		return model.ErrBookNotFound
	}

	// 创建刷新元数据任务
	task := &model.Task{
		Type:     model.TaskTypeRefreshBookMetadata,
		Priority: model.TaskPriorityHighValue,
		Data:     map[string]interface{}{"bookId": bookID},
		Status:   model.TaskStatusPending,
	}

	return s.taskRepo.Create(ctx, task)
}

func (s *BookServiceImpl) GetPageContent(ctx context.Context, bookID string, pageIndex int) ([]byte, string, error) {
	// 获取书籍
	book, err := s.bookRepo.FindByID(ctx, bookID)
	if err != nil {
		return nil, "", err
	}
	if book == nil {
		return nil, "", model.ErrBookNotFound
	}

	// 获取媒体信息
	media, err := s.mediaRepo.FindByBookID(ctx, bookID)
	if err != nil {
		return nil, "", fmt.Errorf("load media for page content: %w", err)
	}
	if media == nil {
		return nil, "", model.ErrMediaNotFound
	}

	// 检查页面索引是否有效
	if pageIndex < 0 || pageIndex >= media.PageCount {
		return nil, "", model.ErrResourceNotFound
	}

	return s.analyzer.GetPageContent(ctx, book.URL, pageIndex, media.Pages)
}

func (s *BookServiceImpl) GetPageImageContent(ctx context.Context, bookID string, pageIndex int, format string) ([]byte, string, error) {
	// 获取书籍
	book, err := s.bookRepo.FindByID(ctx, bookID)
	if err != nil {
		return nil, "", err
	}
	if book == nil {
		return nil, "", model.ErrBookNotFound
	}

	// 获取媒体信息
	media, err := s.mediaRepo.FindByBookID(ctx, bookID)
	if err != nil {
		return nil, "", fmt.Errorf("load media for page image content: %w", err)
	}
	if media == nil {
		return nil, "", model.ErrMediaNotFound
	}

	// 检查页面索引是否有效
	if pageIndex < 0 || pageIndex >= media.PageCount {
		return nil, "", model.ErrResourceNotFound
	}

	if strings.EqualFold(media.MediaType, string(model.MediaTypePDF)) {
		return s.analyzer.GetPDFPageImageContent(ctx, book.URL, pageIndex, format)
	}

	return s.analyzer.GetPageContent(ctx, book.URL, pageIndex, media.Pages)
}

func (s *BookServiceImpl) GetPageStream(ctx context.Context, bookID string, pageIndex int) (io.ReadCloser, string, int64, error) {
	// 获取书籍
	book, err := s.bookRepo.FindByID(ctx, bookID)
	if err != nil {
		return nil, "", 0, err
	}
	if book == nil {
		return nil, "", 0, model.ErrBookNotFound
	}

	// 获取媒体信息
	media, err := s.mediaRepo.FindByBookID(ctx, bookID)
	if err != nil {
		return nil, "", 0, fmt.Errorf("load media for page stream: %w", err)
	}
	if media == nil {
		return nil, "", 0, model.ErrMediaNotFound
	}

	// 检查页面索引是否有效
	if pageIndex < 0 || pageIndex >= media.PageCount {
		return nil, "", 0, model.ErrResourceNotFound
	}

	stream, mediaType, err := s.analyzer.GetPageStream(ctx, book.URL, pageIndex, media.Pages)
	if err != nil {
		return nil, "", 0, err
	}

	return stream, mediaType, media.Pages[pageIndex].FileSize, nil
}

func (s *BookServiceImpl) GetResourceContent(ctx context.Context, bookID string, resourcePath string) ([]byte, string, error) {
	// 获取书籍
	book, err := s.bookRepo.FindByID(ctx, bookID)
	if err != nil {
		return nil, "", err
	}
	if book == nil {
		return nil, "", model.ErrBookNotFound
	}

	// 获取媒体信息
	media, err := s.mediaRepo.FindByBookID(ctx, bookID)
	if err != nil {
		return nil, "", fmt.Errorf("load media for resource content: %w", err)
	}
	if media == nil {
		return nil, "", model.ErrMediaNotFound
	}

	requestPath := normalizeResourcePath(resourcePath)
	if requestPath == "" {
		return nil, "", model.ErrResourceNotFound
	}
	requestDecodedPath := requestPath
	if decoded, err := url.PathUnescape(requestPath); err == nil {
		requestDecodedPath = normalizeResourcePath(decoded)
	}

	// 查找资源文件（精确匹配 -> 兼容后缀匹配）
	matchedResource := matchMediaResourceFile(media.Files, requestPath, requestDecodedPath)

	if matchedResource == nil {
		return nil, "", model.ErrResourceNotFound
	}

	content, detectedMediaType, err := s.analyzer.GetFileContent(book.URL, matchedResource.FileName)
	if err != nil {
		return nil, "", err
	}

	mediaType := resolveResourceMediaType(detectedMediaType, matchedResource.MediaType, matchedResource.FileName)
	return content, mediaType, nil
}

func matchMediaResourceFile(files model.MediaFiles, requestPaths ...string) *model.MediaFile {
	targets := normalizeResourceCandidates(requestPaths...)
	if len(targets) == 0 {
		return nil
	}

	// 1) exact match
	for i := range files {
		candidate := &files[i]
		if fileMatchesAnyResourcePath(candidate.FileName, targets, false) {
			return candidate
		}
	}

	// 2) suffix match (for TOC href lacking OPF base path); require uniqueness
	var suffixMatch *model.MediaFile
	for i := range files {
		candidate := &files[i]
		if !fileMatchesAnyResourcePath(candidate.FileName, targets, true) {
			continue
		}
		if suffixMatch != nil && suffixMatch.FileName != candidate.FileName {
			return nil
		}
		suffixMatch = candidate
	}
	return suffixMatch
}

func fileMatchesAnyResourcePath(fileName string, targets []string, allowSuffix bool) bool {
	candidates := normalizeResourceCandidates(fileName)
	for _, candidate := range candidates {
		for _, target := range targets {
			if candidate == target {
				return true
			}
			if allowSuffix && hasResourcePathSuffix(candidate, target) {
				return true
			}
		}
	}
	return false
}

func normalizeResourceCandidates(paths ...string) []string {
	if len(paths) == 0 {
		return nil
	}

	result := make([]string, 0, len(paths)*2)
	seen := make(map[string]struct{}, len(paths)*2)
	for _, p := range paths {
		normalized := normalizeResourcePath(p)
		if normalized == "" {
			continue
		}
		if _, ok := seen[normalized]; !ok {
			seen[normalized] = struct{}{}
			result = append(result, normalized)
		}
		if decoded, err := url.PathUnescape(normalized); err == nil {
			decodedNormalized := normalizeResourcePath(decoded)
			if decodedNormalized != "" {
				if _, ok := seen[decodedNormalized]; !ok {
					seen[decodedNormalized] = struct{}{}
					result = append(result, decodedNormalized)
				}
			}
		}
	}
	return result
}

func hasResourcePathSuffix(fullPath, target string) bool {
	if fullPath == target {
		return true
	}
	return strings.HasSuffix(fullPath, "/"+target)
}

func normalizeResourcePath(rawPath string) string {
	trimmed := strings.TrimSpace(rawPath)
	if trimmed == "" {
		return ""
	}

	if parsed, err := url.Parse(trimmed); err == nil && parsed.Path != "" {
		trimmed = parsed.Path
	}
	if idx := strings.Index(trimmed, "#"); idx >= 0 {
		trimmed = trimmed[:idx]
	}
	if idx := strings.Index(trimmed, "?"); idx >= 0 {
		trimmed = trimmed[:idx]
	}
	trimmed = strings.ReplaceAll(trimmed, "\\", "/")
	trimmed = strings.TrimPrefix(trimmed, "/")

	clean := strings.TrimPrefix(path.Clean("/"+trimmed), "/")
	if clean == "" || clean == "." {
		return ""
	}
	return clean
}

func resolveResourceMediaType(detected, declared, resourcePath string) string {
	if mediaType := strings.TrimSpace(detected); mediaType != "" {
		return mediaType
	}
	if mediaType := strings.TrimSpace(declared); mediaType != "" {
		return mediaType
	}

	ext := strings.ToLower(filepath.Ext(resourcePath))
	switch ext {
	case ".xhtml", ".xht":
		return "application/xhtml+xml"
	case ".html", ".htm":
		return "text/html"
	case ".css":
		return "text/css"
	case ".js", ".mjs":
		return "text/javascript"
	case ".ncx":
		return "application/x-dtbncx+xml"
	case ".opf":
		return "application/oebps-package+xml"
	case ".svg":
		return "image/svg+xml"
	}

	guessed := strings.TrimSpace(mime.TypeByExtension(ext))
	if guessed == "" {
		return ""
	}
	if idx := strings.Index(guessed, ";"); idx >= 0 {
		return strings.TrimSpace(guessed[:idx])
	}
	return guessed
}
