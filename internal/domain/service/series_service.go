package service

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/app/events"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/pkg/utils"
)

// SeriesService 系列服务接口
type SeriesService interface {
	// FindByID 根据 ID 查找系列
	FindByID(ctx context.Context, id string) (*model.Series, error)

	// FindByIDs 根据 ID 列表查找系列（保持原始顺序）
	FindByIDs(ctx context.Context, ids []string) ([]*model.Series, error)

	// FindByLibraryID 根据图书馆 ID 查找系列
	FindByLibraryID(ctx context.Context, libraryID string, page, size int) ([]*model.Series, int64, error)
	// FindAllByLibraryID 根据图书馆 ID 查找所有系列
	FindAllByLibraryID(ctx context.Context, libraryID string) ([]*model.Series, error)

	// Search 搜索系列
	Search(ctx context.Context, query model.SearchQuery, pageable model.Pageable) ([]*model.Series, int64, error)

	// Delete 删除系列 (硬删除)
	Delete(ctx context.Context, id string) error

	// DeleteFiles 删除系列文件 (及软删除系列)
	DeleteFiles(ctx context.Context, id string) error

	// SoftDeleteForFileDeletion 软删除系列并发布事件（用于删除文件流程）
	SoftDeleteForFileDeletion(ctx context.Context, id string) error

	// UpdateMetadata 以 delta 语义更新系列元数据：fetch-merge-upsert，未提供字段保持原值
	UpdateMetadata(ctx context.Context, seriesID string, update *model.SeriesMetadataUpdate) error

	// GetMetadata 获取系列元数据
	GetMetadata(ctx context.Context, seriesID string) (*model.SeriesMetadata, error)

	// Analyze 分析系列所有书籍
	Analyze(ctx context.Context, seriesID string) error

	// Scan queues an ordinary scan for one series.
	Scan(ctx context.Context, seriesID string) error

	// RefreshMetadata 刷新系列元数据
	RefreshMetadata(ctx context.Context, seriesID string) error
}

// SeriesServiceImpl 系列服务实现
type SeriesServiceImpl struct {
	seriesRepo                  repository.SeriesRepository
	libraryRepo                 repository.LibraryRepository
	metadataRepo                repository.SeriesMetadataRepository
	bookRepo                    repository.BookRepository
	bookMetadataAggregationRepo repository.BookMetadataAggregationRepository
	readProgressRepo            repository.ReadProgressRepository
	collectionRepo              repository.CollectionRepository
	thumbnailSeriesRepo         repository.ThumbnailSeriesRepository
	mediaRepo                   repository.MediaRepository
	taskRepo                    repository.TaskRepository
	bookService                 BookService
	eventBus                    *events.EventBus
}

// NewSeriesService 创建系列服务实例
func NewSeriesService(
	seriesRepo repository.SeriesRepository,
	libraryRepo repository.LibraryRepository,
	metadataRepo repository.SeriesMetadataRepository,
	bookRepo repository.BookRepository,
	bookMetadataAggregationRepo repository.BookMetadataAggregationRepository,
	readProgressRepo repository.ReadProgressRepository,
	collectionRepo repository.CollectionRepository,
	thumbnailSeriesRepo repository.ThumbnailSeriesRepository,
	mediaRepo repository.MediaRepository,
	bookService BookService,
	taskRepo repository.TaskRepository,
	eventBus *events.EventBus,
) SeriesService {
	return &SeriesServiceImpl{
		seriesRepo:                  seriesRepo,
		libraryRepo:                 libraryRepo,
		metadataRepo:                metadataRepo,
		bookRepo:                    bookRepo,
		bookMetadataAggregationRepo: bookMetadataAggregationRepo,
		readProgressRepo:            readProgressRepo,
		collectionRepo:              collectionRepo,
		thumbnailSeriesRepo:         thumbnailSeriesRepo,
		mediaRepo:                   mediaRepo,
		bookService:                 bookService,
		taskRepo:                    taskRepo,
		eventBus:                    eventBus,
	}
}

// NewSeriesServiceWithTaskRepo 创建系列服务实例（带任务仓库）
func NewSeriesServiceWithTaskRepo(
	seriesRepo repository.SeriesRepository,
	metadataRepo repository.SeriesMetadataRepository,
	bookRepo repository.BookRepository,
	taskRepo repository.TaskRepository,
) SeriesService {
	// 这是一个简化版本，可能在测试中使用。如果不全面，可能需要废弃或更新。
	// 为保持兼容，暂时只设置必要的字段，但Delete方法可能会panic如果依赖缺失。
	// 在完全实现后，建议移除此辅助方法或补全它。
	return &SeriesServiceImpl{
		seriesRepo:   seriesRepo,
		metadataRepo: metadataRepo,
		bookRepo:     bookRepo,
		taskRepo:     taskRepo,
	}
}

func (s *SeriesServiceImpl) FindByID(ctx context.Context, id string) (*model.Series, error) {
	series, err := s.seriesRepo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}

	// 加载元数据
	metadata, _ := s.metadataRepo.FindBySeriesID(ctx, id)
	series.Metadata = metadata

	return series, nil
}

// FindByIDs 根据 ID 列表查找系列（保持原始顺序）
func (s *SeriesServiceImpl) FindByIDs(ctx context.Context, ids []string) ([]*model.Series, error) {
	if len(ids) == 0 {
		return []*model.Series{}, nil
	}

	// 批量查询系列
	seriesList, err := s.seriesRepo.FindAllByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}

	// 创建 ID 到 Series 的映射
	seriesMap := make(map[string]*model.Series, len(seriesList))
	for _, series := range seriesList {
		seriesMap[series.ID] = series
	}

	// 批量加载元数据
	if s.metadataRepo != nil && len(ids) > 0 {
		// 收集有效的系列 ID
		validSeriesIDs := make([]string, 0, len(ids))
		for _, id := range ids {
			if _, ok := seriesMap[id]; ok {
				validSeriesIDs = append(validSeriesIDs, id)
			}
		}

		// 批量查询元数据
		if len(validSeriesIDs) > 0 {
			metadataList, _ := s.metadataRepo.FindBySeriesIDs(ctx, validSeriesIDs)
			metadataMap := make(map[string]*model.SeriesMetadata)
			for _, m := range metadataList {
				metadataMap[m.SeriesID] = m
			}

			// 关联元数据到系列
			for _, id := range validSeriesIDs {
				if series, ok := seriesMap[id]; ok {
					series.Metadata = metadataMap[id]
				}
			}
		}
	}

	// 按原始顺序重新排列结果
	result := make([]*model.Series, 0, len(ids))
	for _, id := range ids {
		if series, ok := seriesMap[id]; ok {
			result = append(result, series)
		}
	}

	return result, nil
}

func (s *SeriesServiceImpl) FindByLibraryID(ctx context.Context, libraryID string, page, size int) ([]*model.Series, int64, error) {
	return s.seriesRepo.FindByLibraryID(ctx, libraryID, page, size)
}

func (s *SeriesServiceImpl) FindAllByLibraryID(ctx context.Context, libraryID string) ([]*model.Series, error) {
	return s.seriesRepo.FindAllByLibraryIDNoPaging(ctx, libraryID)
}

func (s *SeriesServiceImpl) Search(ctx context.Context, query model.SearchQuery, pageable model.Pageable) ([]*model.Series, int64, error) {
	return s.seriesRepo.Search(ctx, query, pageable)
}

func (s *SeriesServiceImpl) findSeriesForDelete(ctx context.Context, id string) (*model.Series, error) {
	series, err := s.seriesRepo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if series == nil {
		return nil, model.ErrSeriesNotFound
	}
	return series, nil
}

func (s *SeriesServiceImpl) removeSeriesFromCollections(ctx context.Context, id string) error {
	collections, err := s.collectionRepo.FindBySeriesID(ctx, id)
	if err != nil {
		return err
	}
	for _, collection := range collections {
		var newIDs []string
		for _, sid := range collection.SeriesIDs {
			if sid != id {
				newIDs = append(newIDs, sid)
			}
		}
		if len(newIDs) == len(collection.SeriesIDs) {
			continue
		}
		collection.SeriesIDs = newIDs
		if err := s.collectionRepo.Upsert(ctx, collection); err != nil {
			return err
		}
	}
	return nil
}

func (s *SeriesServiceImpl) deleteSeriesRelatedData(ctx context.Context, id string) error {
	if err := s.thumbnailSeriesRepo.DeleteBySeriesID(ctx, id); err != nil {
		return err
	}
	if err := s.metadataRepo.Delete(ctx, id); err != nil {
		return err
	}
	if s.bookMetadataAggregationRepo == nil {
		return nil
	}
	return s.bookMetadataAggregationRepo.Delete(ctx, id)
}

func (s *SeriesServiceImpl) finalizeSeriesDelete(ctx context.Context, id string, series *model.Series) error {
	if err := s.seriesRepo.Delete(ctx, id); err != nil {
		return err
	}
	if s.eventBus != nil {
		s.eventBus.Publish(ctx, model.SeriesDeletedEvent(series))
	}
	return nil
}

func (s *SeriesServiceImpl) Delete(ctx context.Context, id string) error {
	series, err := s.findSeriesForDelete(ctx, id)
	if err != nil {
		return err
	}

	// BookService.DeleteBySeriesID 负责书籍级关联清理（read progress/metadata/media/thumbnails 等）
	if err := s.bookService.DeleteBySeriesID(ctx, id); err != nil {
		return err
	}
	if err := s.removeSeriesFromCollections(ctx, id); err != nil {
		return err
	}
	if err := s.deleteSeriesRelatedData(ctx, id); err != nil {
		return err
	}
	return s.finalizeSeriesDelete(ctx, id, series)
}

func (s *SeriesServiceImpl) DeleteFiles(ctx context.Context, id string) error {
	series, err := s.loadSeriesForDeleteFiles(ctx, id)
	if err != nil {
		return err
	}

	libraryRoot, err := s.resolveLibraryRootForDelete(ctx, series.LibraryID)
	if err != nil {
		return err
	}
	if err := s.deleteSeriesSidecarThumbnails(ctx, id, libraryRoot); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	if err := s.bookService.DeleteFilesBySeriesID(ctx, id); err != nil {
		// Log error but continue?
		log.Printf("Error deleting book files for series %s: %v", id, err)
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	if err := deleteSeriesDirectoryIfEmpty(ctx, series, libraryRoot, id); err != nil {
		return err
	}
	if err := s.seriesRepo.SoftDelete(ctx, id); err != nil {
		return err
	}

	s.publishSeriesUpdatedEvent(ctx, series)
	return nil
}

func (s *SeriesServiceImpl) loadSeriesForDeleteFiles(ctx context.Context, id string) (*model.Series, error) {
	series, err := s.seriesRepo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if series == nil {
		return nil, model.ErrSeriesNotFound
	}
	return series, nil
}

func (s *SeriesServiceImpl) deleteSeriesSidecarThumbnails(
	ctx context.Context,
	seriesID string,
	libraryRoot string,
) error {
	if s.thumbnailSeriesRepo == nil {
		return nil
	}

	thumbnails, err := s.thumbnailSeriesRepo.FindBySeriesID(ctx, seriesID)
	if err != nil {
		return nil
	}

	for _, thumbnail := range thumbnails {
		if err := ctx.Err(); err != nil {
			return err
		}
		if thumbnail.Type != model.ThumbnailSeriesTypeSidecar || thumbnail.URL == nil {
			continue
		}
		path, validateErr := utils.ValidateDeletePath(*thumbnail.URL, libraryRoot)
		if validateErr != nil {
			return fmt.Errorf("unsafe sidecar delete path for series %s: %w", seriesID, validateErr)
		}
		_ = os.Remove(path)
	}

	return nil
}

func deleteSeriesDirectoryIfEmpty(ctx context.Context, series *model.Series, libraryRoot string, id string) error {
	path, err := utils.ValidateDeletePath(series.URL, libraryRoot)
	if err != nil {
		return fmt.Errorf("unsafe series delete path for series %s: %w", id, err)
	}
	if _, statErr := os.Stat(path); statErr != nil {
		return nil
	}

	entries, readErr := os.ReadDir(path)
	if readErr != nil || len(entries) != 0 {
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	if err := os.Remove(path); err != nil {
		log.Printf("Failed to remove series directory: %v", err)
	}
	return nil
}

func (s *SeriesServiceImpl) publishSeriesUpdatedEvent(ctx context.Context, series *model.Series) {
	if s.eventBus == nil {
		return
	}
	s.eventBus.Publish(ctx, model.SeriesUpdatedEvent(series))
}

func (s *SeriesServiceImpl) resolveLibraryRootForDelete(ctx context.Context, libraryID string) (string, error) {
	if s.libraryRepo == nil {
		return "", fmt.Errorf("library repository not available for delete path validation")
	}
	if libraryID == "" {
		return "", fmt.Errorf("library ID is empty for delete path validation")
	}

	library, err := s.libraryRepo.FindByID(ctx, libraryID)
	if err != nil {
		return "", fmt.Errorf("load library %s for delete path validation: %w", libraryID, err)
	}
	if library == nil {
		return "", fmt.Errorf("library %s not found for delete path validation", libraryID)
	}

	root, err := utils.NormalizeLocalPath(library.Root)
	if err != nil {
		return "", fmt.Errorf("normalize library root %q: %w", library.Root, err)
	}
	if root == "" {
		return "", fmt.Errorf("library %s root is empty", libraryID)
	}
	return root, nil
}

// SoftDeleteForFileDeletion 软删除系列并发布事件（用于删除文件流程）
func (s *SeriesServiceImpl) SoftDeleteForFileDeletion(ctx context.Context, id string) error {
	series, err := s.seriesRepo.FindByID(ctx, id)
	if err != nil {
		return err
	}
	if series == nil {
		return model.ErrSeriesNotFound
	}

	// 1. 获取系列下的所有书籍（用于发送SSE事件）
	books, err := s.bookRepo.FindAllBySeriesID(ctx, id)
	if err != nil {
		return err
	}

	// 2. Soft-delete books and mark file deletion pending so EmptyTrash cannot
	// hard-delete rows before DELETE_SERIES finishes physical deletion.
	if err := s.bookRepo.SoftDeleteBySeriesID(ctx, id); err != nil {
		return err
	}

	// 3. 发布每本书的 BookUpdated 事件（前端需要每本书的事件来刷新UI）
	now := time.Now().UTC()
	if s.eventBus != nil {
		for _, book := range books {
			book.DeletedDate = &now
			if book.FileDeleteStatus != model.BookFileDeleteStatusCompleted {
				book.FileDeleteStatus = model.BookFileDeleteStatusPending
				if book.FileDeleteRequestedAt == nil {
					book.FileDeleteRequestedAt = &now
				}
				book.FileDeletedAt = nil
				book.FileDeleteError = ""
			}
			s.eventBus.Publish(ctx, model.BookUpdatedEvent(book))
		}
	}

	// 4. 软删除系列
	if err := s.seriesRepo.SoftDelete(ctx, id); err != nil {
		return err
	}

	// 5. 发布 SeriesUpdated 事件，前端立即刷新
	if s.eventBus != nil {
		s.eventBus.Publish(ctx, model.SeriesUpdatedEvent(series))
	}

	return nil
}

func (s *SeriesServiceImpl) UpdateMetadata(ctx context.Context, seriesID string, update *model.SeriesMetadataUpdate) error {
	// 确保系列存在
	series, err := s.seriesRepo.FindByID(ctx, seriesID)
	if err != nil {
		return err
	}

	// fetch-merge-upsert：delta 合并到既有行，未提供字段保持原值
	// （修复：此前直接 Upsert 请求体转出的零值行，编辑任一字段即清空其余全部字段）
	existing, err := s.metadataRepo.FindBySeriesID(ctx, seriesID)
	if err != nil {
		return err
	}
	if existing == nil {
		existing = &model.SeriesMetadata{}
	}
	update.ApplyTo(existing)
	existing.SeriesID = seriesID

	if err := s.metadataRepo.Upsert(ctx, existing); err != nil {
		return err
	}

	// 发布 SeriesUpdated 事件
	if s.eventBus != nil {
		s.eventBus.Publish(ctx, model.SeriesUpdatedEvent(series))
	}

	return nil
}

func (s *SeriesServiceImpl) GetMetadata(ctx context.Context, seriesID string) (*model.SeriesMetadata, error) {
	return s.metadataRepo.FindBySeriesID(ctx, seriesID)
}

func (s *SeriesServiceImpl) Scan(ctx context.Context, seriesID string) error {
	if s.seriesRepo == nil {
		return fmt.Errorf("series repository not available")
	}
	series, err := s.seriesRepo.FindByID(ctx, seriesID)
	if err != nil {
		return fmt.Errorf("find series for scan: %w", err)
	}
	if series == nil {
		return model.ErrSeriesNotFound
	}
	if s.taskRepo == nil {
		return fmt.Errorf("task repository not available")
	}

	task := &model.Task{
		Type:     model.TaskTypeScanSeries,
		UniqueID: "SCAN_SERIES_" + series.ID,
		Priority: model.TaskPriorityHighestValue,
		Status:   model.TaskStatusPending,
		Data: model.JsonMap{
			"seriesId":  series.ID,
			"libraryId": series.LibraryID,
		},
	}
	if err := s.taskRepo.Create(ctx, task); err != nil {
		return fmt.Errorf("enqueue series scan: %w", err)
	}
	return nil
}

func (s *SeriesServiceImpl) Analyze(ctx context.Context, seriesID string) error {
	// 检查系列是否存在
	_, err := s.seriesRepo.FindByID(ctx, seriesID)
	if err != nil {
		return err
	}

	if s.taskRepo == nil {
		return nil
	}

	// 获取系列下的所有书籍并批量创建分析任务
	books, _, err := s.bookRepo.FindBySeriesID(ctx, seriesID, 0, 0)
	if err != nil {
		return err
	}

	if len(books) == 0 {
		return nil
	}

	// 批量创建任务
	tasks := make([]*model.Task, len(books))
	for i, book := range books {
		tasks[i] = &model.Task{
			Type:     model.TaskTypeAnalyzeBook,
			Priority: model.TaskPriorityHighValue,
			Status:   model.TaskStatusPending,
			Data: map[string]interface{}{
				"bookId": book.ID,
			},
		}
	}

	return s.taskRepo.CreateBatch(ctx, tasks)
}

func (s *SeriesServiceImpl) RefreshMetadata(ctx context.Context, seriesID string) error {
	// 检查系列是否存在
	_, err := s.seriesRepo.FindByID(ctx, seriesID)
	if err != nil {
		return err
	}

	if s.taskRepo == nil {
		return nil
	}

	// 创建刷新书籍元数据任务
	bookMetadataTask := &model.Task{
		Type:     model.TaskTypeRefreshBookMetadata,
		Priority: model.TaskPriorityHighValue,
		Status:   model.TaskStatusPending,
		Data: map[string]interface{}{
			"seriesId": seriesID,
		},
	}
	if err := s.taskRepo.Create(ctx, bookMetadataTask); err != nil {
		return err
	}

	// 创建刷新书籍本地封面任务
	artworkTask := &model.Task{
		Type:     model.TaskTypeRefreshBookLocalArtwork,
		Priority: model.TaskPriorityHighValue,
		Status:   model.TaskStatusPending,
		Data: map[string]interface{}{
			"seriesId": seriesID,
		},
	}
	if err := s.taskRepo.Create(ctx, artworkTask); err != nil {
		return err
	}

	// 创建刷新系列元数据任务（聚合书籍元数据到系列，包括 totalBookCount）
	seriesMetadataTask := &model.Task{
		Type:     model.TaskTypeRefreshSeriesMetadata,
		Priority: model.TaskPriorityHighValue,
		Status:   model.TaskStatusPending,
		Data: map[string]interface{}{
			"seriesId": seriesID,
		},
	}

	return s.taskRepo.Create(ctx, seriesMetadataTask)
}
