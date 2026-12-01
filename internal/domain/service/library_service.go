package service

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/ha1baraOnly/komga-next/internal/app/events"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/pkg/utils"
)

// LibraryService 图书馆服务接口
type LibraryService interface {
	// Create 创建图书馆
	Create(ctx context.Context, library *model.Library) error

	// Update 更新图书馆
	Update(ctx context.Context, library *model.Library) error

	// Delete 删除图书馆
	Delete(ctx context.Context, id string) error

	// FindByID 根据 ID 查找图书馆
	FindByID(ctx context.Context, id string) (*model.Library, error)

	// FindAll 查找所有图书馆
	FindAll(ctx context.Context) ([]*model.Library, error)

	// Scan 扫描图书馆
	Scan(ctx context.Context, libraryID string, deep bool, forceAnalyze bool) error

	// Analyze 分析图书馆所有书籍
	Analyze(ctx context.Context, libraryID string, force bool) error

	// AnalyzeUnknownAndOutdatedBooksInSeries queues analysis only for eligible books in the series.
	AnalyzeUnknownAndOutdatedBooksInSeries(ctx context.Context, seriesID string) error

	// RefreshMetadata 刷新图书馆元数据
	RefreshMetadata(ctx context.Context, libraryID string) error

	// EmptyTrash 清空图书馆回收站 (创建任务)
	EmptyTrash(ctx context.Context, libraryID string) error

	// EmptyTrashAction 执行清空回收站操作 (由Worker调用)
	EmptyTrashAction(ctx context.Context, libraryID string) error

	// CleanSinglePageBooks 清理单页书籍 (创建任务)
	CleanSinglePageBooks(ctx context.Context, libraryID string) error

	// CleanSinglePageBooksAction 执行清理单页书籍操作 (由Worker调用)
	CleanSinglePageBooksAction(ctx context.Context, libraryID string) error

	// CleanAllLibrariesSinglePageBooks 清理所有库的单页书籍
	CleanAllLibrariesSinglePageBooks(ctx context.Context) error
}

// LibrarySoftDeletedTrashService cleans confirmed soft-deleted records without discovering new candidates.
type LibrarySoftDeletedTrashService interface {
	EmptySoftDeletedTrashAction(ctx context.Context, libraryID string) error
}

// LibraryServiceImpl 图书馆服务实现
type LibraryServiceImpl struct {
	libraryRepo        repository.LibraryRepository
	seriesRepo         repository.SeriesRepository
	bookRepo           repository.BookRepository
	mediaRepo          repository.MediaRepository
	bookMetadataRepo   repository.BookMetadataRepository
	seriesMetadataRepo repository.SeriesMetadataRepository
	thumbnailBookRepo  repository.ThumbnailBookRepository
	readProgressRepo   repository.ReadProgressRepository
	taskRepo           repository.TaskRepository
	eventBus           *events.EventBus
	seriesRefresher    SeriesMetadataRefresher
	scanSkipUnchanged  bool // 如果为 true，跳过文件修改时间未变化且已分析的书籍
}

// NewLibraryService 创建图书馆服务实例
func NewLibraryService(
	libraryRepo repository.LibraryRepository,
	seriesRepo repository.SeriesRepository,
	bookRepo repository.BookRepository,
	mediaRepo repository.MediaRepository,
	bookMetadataRepo repository.BookMetadataRepository,
	seriesMetadataRepo repository.SeriesMetadataRepository,
	thumbnailBookRepo repository.ThumbnailBookRepository,
	readProgressRepo repository.ReadProgressRepository,
	taskRepo repository.TaskRepository,
	eventBus *events.EventBus,
	scanSkipUnchanged bool,
) LibraryService {
	return &LibraryServiceImpl{
		libraryRepo:        libraryRepo,
		seriesRepo:         seriesRepo,
		bookRepo:           bookRepo,
		mediaRepo:          mediaRepo,
		bookMetadataRepo:   bookMetadataRepo,
		seriesMetadataRepo: seriesMetadataRepo,
		thumbnailBookRepo:  thumbnailBookRepo,
		readProgressRepo:   readProgressRepo,
		taskRepo:           taskRepo,
		eventBus:           eventBus,
		scanSkipUnchanged:  scanSkipUnchanged,
	}
}

// NewLibraryServiceWithBookRepo 创建图书馆服务实例（简化版，向后兼容）
// Deprecated: 使用 NewLibraryService 代替
func NewLibraryServiceWithBookRepo(libraryRepo repository.LibraryRepository, bookRepo repository.BookRepository, taskRepo repository.TaskRepository, eventBus *events.EventBus) LibraryService {
	return &LibraryServiceImpl{
		libraryRepo: libraryRepo,
		bookRepo:    bookRepo,
		taskRepo:    taskRepo,
		eventBus:    eventBus,
	}
}

// SetSeriesMetadataRefresher 设置系列元数据刷新器。
// 用于在批量删除后按 series 去重执行一次最终聚合刷新。
func (s *LibraryServiceImpl) SetSeriesMetadataRefresher(refresher SeriesMetadataRefresher) {
	s.seriesRefresher = refresher
}

func (s *LibraryServiceImpl) Create(ctx context.Context, library *model.Library) error {
	// 如果没有提供 ID，则自动生成
	if library.ID == "" {
		library.ID = uuid.New().String()
	}

	// 验证
	if err := library.Validate(); err != nil {
		return err
	}

	// 检查名称是否已存在
	exists, err := s.libraryRepo.ExistsByName(ctx, library.Name)
	if err != nil {
		return err
	}
	if exists {
		return model.ErrLibraryNameExists
	}

	// 规范化并检查目录
	normalizedRoot, err := utils.NormalizeLocalPath(library.Root)
	if err != nil {
		return fmt.Errorf("normalize library root: %w", err)
	}
	if normalizedRoot == "" {
		return model.ErrLibraryRootRequired
	}
	library.Root = normalizedRoot

	info, err := os.Stat(library.Root)
	if err != nil {
		if os.IsNotExist(err) {
			return model.ErrDirectoryNotFound
		}
		return err
	}
	if !info.IsDir() {
		return model.ErrDirectoryNotFound
	}

	library.CreatedAt = time.Now()
	library.UpdatedAt = time.Now()

	err = s.libraryRepo.Upsert(ctx, library)
	if err != nil {
		return err
	}

	// 发布 LibraryAdded 事件
	if s.eventBus != nil {
		s.eventBus.Publish(ctx, model.LibraryAddedEvent(library))
	}
	return nil
}

func (s *LibraryServiceImpl) Update(ctx context.Context, library *model.Library) error {
	if err := library.Validate(); err != nil {
		return err
	}

	// 检查图书馆是否存在
	existing, err := s.libraryRepo.FindByID(ctx, library.ID)
	if err != nil {
		return err
	}
	if existing == nil {
		return model.ErrLibraryNotFound
	}

	// 如果名称改变，检查新名称是否已存在
	if existing.Name != library.Name {
		exists, err := s.libraryRepo.ExistsByName(ctx, library.Name)
		if err != nil {
			return err
		}
		if exists {
			return model.ErrLibraryNameExists
		}
	}

	normalizedRoot, err := utils.NormalizeLocalPath(library.Root)
	if err != nil {
		return fmt.Errorf("normalize library root: %w", err)
	}
	if normalizedRoot == "" {
		return model.ErrLibraryRootRequired
	}
	library.Root = normalizedRoot

	library.UpdatedAt = time.Now()

	err = s.libraryRepo.Upsert(ctx, library)
	if err != nil {
		return err
	}

	// 对齐上游 LibraryLifecycle.update：哈希开关 off→on 切换时触发补算管线
	s.triggerHashPipelinesOnEnable(ctx, existing, library)

	// 发布 LibraryUpdated 事件
	if s.eventBus != nil {
		s.eventBus.Publish(ctx, model.LibraryUpdatedEvent(library))
	}
	return nil
}

// triggerHashPipelinesOnEnable 检测哈希相关开关的 off→on 切换并触发对应补算管线。
// 对齐上游：hashFiles/hashKoreader 直接按书发射哈希任务，hashPages 发射 FIND 发现任务。
// 各方法内部再次校验开关状态，幂等且失败不影响更新主流程。
func (s *LibraryServiceImpl) triggerHashPipelinesOnEnable(ctx context.Context, current, updated *model.Library) {
	if updated == nil || current == nil {
		return
	}
	if flagEnabled(updated.HashFiles) && !flagEnabled(current.HashFiles) {
		if err := s.HashBooksWithoutHash(ctx, updated.ID); err != nil {
			log.Printf("Failed to emit file hash tasks for library %s: %v", updated.ID, err)
		}
	}
	if flagEnabled(updated.HashKoreader) && !flagEnabled(current.HashKoreader) {
		if err := s.HashBooksWithoutHashKoreader(ctx, updated.ID); err != nil {
			log.Printf("Failed to emit Koreader hash tasks for library %s: %v", updated.ID, err)
		}
	}
	if flagEnabled(updated.HashPages) && !flagEnabled(current.HashPages) {
		if err := s.FindBooksWithMissingPageHash(ctx, updated.ID); err != nil {
			log.Printf("Failed to emit page hash discovery for library %s: %v", updated.ID, err)
		}
	}
}

func flagEnabled(flag *bool) bool {
	return flag != nil && *flag
}

func (s *LibraryServiceImpl) Delete(ctx context.Context, id string) error {
	library, err := s.libraryRepo.FindByID(ctx, id)
	if err != nil {
		return err
	}

	if err := s.deleteLibraryBooks(ctx, id); err != nil {
		return err
	}
	if err := s.deleteLibrarySeries(ctx, id); err != nil {
		return err
	}
	if err := s.libraryRepo.Delete(ctx, id); err != nil {
		return err
	}

	if s.eventBus != nil {
		s.eventBus.Publish(ctx, model.LibraryDeletedEvent(library))
	}
	return nil
}

func (s *LibraryServiceImpl) deleteLibraryBooks(ctx context.Context, libraryID string) error {
	if s.bookRepo == nil {
		return nil
	}

	bookIDs, err := s.bookRepo.FindAllIDsByLibraryID(ctx, libraryID)
	if err != nil || len(bookIDs) == 0 {
		return err
	}

	if s.readProgressRepo != nil {
		if err := s.readProgressRepo.DeleteByBookIDs(ctx, bookIDs); err != nil {
			return err
		}
	}
	if s.mediaRepo != nil {
		if err := s.mediaRepo.DeleteByBookIDs(ctx, bookIDs); err != nil {
			return err
		}
	}
	if s.bookMetadataRepo != nil {
		if err := s.bookMetadataRepo.DeleteByBookIDs(ctx, bookIDs); err != nil {
			return err
		}
	}
	return s.bookRepo.DeleteByIDs(ctx, bookIDs)
}

func (s *LibraryServiceImpl) deleteLibrarySeries(ctx context.Context, libraryID string) error {
	if s.seriesRepo == nil {
		return nil
	}

	seriesIDs, err := s.seriesRepo.FindAllIDsByLibraryID(ctx, libraryID)
	if err != nil || len(seriesIDs) == 0 {
		return err
	}

	if s.seriesMetadataRepo != nil {
		if err := s.seriesMetadataRepo.DeleteBySeriesIDs(ctx, seriesIDs); err != nil {
			return err
		}
	}
	return s.seriesRepo.DeleteByIDs(ctx, seriesIDs)
}

func (s *LibraryServiceImpl) FindByID(ctx context.Context, id string) (*model.Library, error) {
	return s.libraryRepo.FindByID(ctx, id)
}

func (s *LibraryServiceImpl) FindAll(ctx context.Context) ([]*model.Library, error) {
	return s.libraryRepo.FindAll(ctx)
}

func (s *LibraryServiceImpl) Scan(ctx context.Context, libraryID string, deep bool, forceAnalyze bool) error {
	// 检查图书馆是否存在
	_, err := s.libraryRepo.FindByID(ctx, libraryID)
	if err != nil {
		return err
	}

	// 创建扫描任务
	task := &model.Task{
		Type:     model.TaskTypeScanLibrary,
		Priority: model.TaskPriorityHighestValue,
		Status:   model.TaskStatusPending,
		Data: map[string]interface{}{
			"libraryId":    libraryID,
			"deep":         deep,
			"forceAnalyze": forceAnalyze,
		},
	}

	return s.taskRepo.Create(ctx, task)
}

func (s *LibraryServiceImpl) Analyze(ctx context.Context, libraryID string, force bool) error {
	_, err := s.libraryRepo.FindByID(ctx, libraryID)
	if err != nil {
		return err
	}

	if s.bookRepo == nil {
		return s.createAnalyzeFallbackTask(ctx, libraryID)
	}

	books, err := s.bookRepo.FindAllByLibraryIDNoPaging(ctx, libraryID)
	if err != nil {
		return err
	}
	if len(books) == 0 {
		return nil
	}

	mediaMap := s.loadAnalyzeMediaMap(ctx, books)
	tasks, skippedCount := s.buildAnalyzeTasks(books, mediaMap, force)
	if len(tasks) > 0 {
		if err := s.taskRepo.CreateBatch(ctx, tasks); err != nil {
			return err
		}
	}
	if s.scanSkipUnchanged {
		log.Printf("Analyze: created %d tasks, skipped %d unchanged books for library %s", len(tasks), skippedCount, libraryID)
	}
	return nil
}

func (s *LibraryServiceImpl) createAnalyzeFallbackTask(ctx context.Context, libraryID string) error {
	return s.taskRepo.Create(ctx, &model.Task{
		Type:     model.TaskTypeAnalyzeBook,
		Priority: model.TaskPriorityHighValue,
		Status:   model.TaskStatusPending,
		Data: map[string]interface{}{
			"libraryId": libraryID,
		},
	})
}

func (s *LibraryServiceImpl) loadAnalyzeMediaMap(ctx context.Context, books []*model.Book) map[string]*model.Media {
	if !s.scanSkipUnchanged || s.mediaRepo == nil {
		return nil
	}

	bookIDs := make([]string, len(books))
	for i, b := range books {
		bookIDs[i] = b.ID
	}

	mediaList, err := s.mediaRepo.FindAllByBookIDs(ctx, bookIDs)
	if err != nil {
		return nil
	}

	mediaMap := make(map[string]*model.Media, len(mediaList))
	for _, m := range mediaList {
		mediaMap[m.BookID] = m
	}
	return mediaMap
}

func (s *LibraryServiceImpl) buildAnalyzeTasks(
	books []*model.Book,
	mediaMap map[string]*model.Media,
	force bool,
) ([]*model.Task, int) {
	skippedCount := 0
	tasks := make([]*model.Task, 0, len(books))

	for _, book := range books {
		if s.shouldSkipAnalyzeBook(force, mediaMap, book) {
			skippedCount++
			continue
		}
		tasks = append(tasks, &model.Task{
			Type:     model.TaskTypeAnalyzeBook,
			Priority: model.TaskPriorityHighValue,
			Status:   model.TaskStatusPending,
			Data: map[string]interface{}{
				"bookId": book.ID,
			},
		})
	}

	return tasks, skippedCount
}

func (s *LibraryServiceImpl) shouldSkipAnalyzeBook(force bool, mediaMap map[string]*model.Media, book *model.Book) bool {
	if force || !s.scanSkipUnchanged || mediaMap == nil {
		return false
	}

	media := mediaMap[book.ID]
	return media != nil &&
		media.Status == model.MediaStatusReady &&
		!media.UpdatedAt.Before(book.FileLastModified)
}

func (s *LibraryServiceImpl) RefreshMetadata(ctx context.Context, libraryID string) error {
	// 检查图书馆是否存在
	_, err := s.libraryRepo.FindByID(ctx, libraryID)
	if err != nil {
		return err
	}

	// 创建刷新书籍元数据任务
	bookMetadataTask := &model.Task{
		Type:     model.TaskTypeRefreshBookMetadata,
		Priority: model.TaskPriorityHighValue,
		Status:   model.TaskStatusPending,
		Data: map[string]interface{}{
			"libraryId": libraryID,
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
			"libraryId": libraryID,
		},
	}
	if err := s.taskRepo.Create(ctx, artworkTask); err != nil {
		return err
	}

	// 创建刷新系列元数据任务
	seriesMetadataTask := &model.Task{
		Type:     model.TaskTypeRefreshSeriesMetadata,
		Priority: model.TaskPriorityHighValue,
		Status:   model.TaskStatusPending,
		Data: map[string]interface{}{
			"libraryId": libraryID,
		},
	}

	return s.taskRepo.Create(ctx, seriesMetadataTask)
}

func (s *LibraryServiceImpl) EmptyTrash(ctx context.Context, libraryID string) error {
	// 检查图书馆是否存在
	_, err := s.libraryRepo.FindByID(ctx, libraryID)
	if err != nil {
		return err
	}

	// 创建清空回收站任务
	task := &model.Task{
		Type:     model.TaskTypeEmptyTrash,
		Priority: model.TaskPriorityHighValue,
		Status:   model.TaskStatusPending,
		Data: map[string]interface{}{
			"libraryId": libraryID,
		},
	}

	return s.taskRepo.Create(ctx, task)
}

func (s *LibraryServiceImpl) EmptyTrashAction(ctx context.Context, libraryID string) error {
	return s.emptyTrashAction(ctx, libraryID, false)
}

func (s *LibraryServiceImpl) EmptySoftDeletedTrashAction(ctx context.Context, libraryID string) error {
	return s.emptyTrashAction(ctx, libraryID, true)
}

func (s *LibraryServiceImpl) emptyTrashAction(ctx context.Context, libraryID string, onlySoftDeleted bool) error {
	// 检查图书馆是否存在
	library, err := s.libraryRepo.FindByID(ctx, libraryID)
	if err != nil {
		return err
	}

	affectedSeriesIDs := make(map[string]struct{})

	if err := s.deleteSoftDeletedBooksInLibrary(ctx, libraryID, affectedSeriesIDs); err != nil {
		return err
	}
	if err := s.deleteSoftDeletedSeriesInLibrary(ctx, libraryID); err != nil {
		return err
	}
	if onlySoftDeleted {
		return s.refreshAffectedSeriesMetadata(ctx, affectedSeriesIDs)
	}
	if err := s.cleanupMissingFileBooks(ctx, libraryID, library, affectedSeriesIDs); err != nil {
		return err
	}

	if err := s.refreshAffectedSeriesMetadata(ctx, affectedSeriesIDs); err != nil {
		return err
	}

	return s.cleanupEmptySeries(ctx, libraryID, library.Root)
}

func (s *LibraryServiceImpl) deleteSoftDeletedBooksInLibrary(
	ctx context.Context,
	libraryID string,
	affectedSeriesIDs map[string]struct{},
) error {
	if s.bookRepo == nil {
		return nil
	}

	softDeletedBooks, err := s.bookRepo.FindAllSoftDeletedByLibraryID(ctx, libraryID)
	if err != nil {
		return err
	}

	bookIDs := make([]string, 0, len(softDeletedBooks))
	for _, book := range softDeletedBooks {
		bookIDs = append(bookIDs, book.ID)
		if book.SeriesID != "" {
			affectedSeriesIDs[book.SeriesID] = struct{}{}
		}
	}

	return s.deleteBooks(ctx, bookIDs)
}

func (s *LibraryServiceImpl) deleteSoftDeletedSeriesInLibrary(ctx context.Context, libraryID string) error {
	if s.seriesRepo == nil {
		return nil
	}

	softDeletedSeries, err := s.seriesRepo.FindAllSoftDeletedByLibraryID(ctx, libraryID)
	if err != nil {
		return err
	}

	seriesIDs := make([]string, 0, len(softDeletedSeries))
	for _, series := range softDeletedSeries {
		// Skip series whose books still have in-flight physical file deletion.
		// EmptyTrash must not race DELETE_SERIES by hard-deleting those rows first.
		if s.bookRepo != nil {
			inFlight, err := s.bookRepo.HasInFlightFileDeletionBySeriesID(ctx, series.ID)
			if err != nil {
				return err
			}
			if inFlight {
				continue
			}
		}
		seriesIDs = append(seriesIDs, series.ID)
	}

	return s.deleteSeries(ctx, seriesIDs)
}

func (s *LibraryServiceImpl) cleanupMissingFileBooks(
	ctx context.Context,
	libraryID string,
	library *model.Library,
	affectedSeriesIDs map[string]struct{},
) error {
	// 优化策略：使用 filepath.WalkDir 一次性扫描文件系统，避免 N 次随机 os.Stat 调用
	if s.bookRepo == nil || s.mediaRepo == nil {
		return nil
	}

	log.Printf("EmptyTrash: checking for missing files in library %s", libraryID)

	allBooks, err := s.bookRepo.FindAllByLibraryIDNoPaging(ctx, libraryID)
	if err != nil {
		return err
	}
	if len(allBooks) == 0 {
		log.Printf("EmptyTrash: no books to check in library %s", libraryID)
		return nil
	}

	log.Printf("EmptyTrash: scanning filesystem for library %s (root: %s)", libraryID, library.Root)
	scanStart := time.Now()
	existingFiles, err := s.scanLibraryFiles(ctx, library.Root)
	scanDuration := time.Since(scanStart)
	if err != nil {
		log.Printf("EmptyTrash: failed to scan filesystem: %v", err)
		return err
	}

	log.Printf("EmptyTrash: filesystem scan completed in %v", scanDuration)
	log.Printf("EmptyTrash: found %d files in filesystem, checking %d books in database", len(existingFiles), len(allBooks))

	missingBookIDs, mediaUpdates, invalidPathBookIDs := buildMissingFileCleanupPayload(allBooks, existingFiles, affectedSeriesIDs)
	if len(invalidPathBookIDs) > 0 {
		log.Printf("EmptyTrash: skipped %d books with invalid URL paths during missing-file cleanup", len(invalidPathBookIDs))
	}
	if len(mediaUpdates) > 0 {
		log.Printf("EmptyTrash: updating %d media records to ERROR status", len(mediaUpdates))
		if err := s.mediaRepo.UpsertBatch(ctx, mediaUpdates); err != nil {
			log.Printf("EmptyTrash: failed to update media status: %v", err)
			// 继续执行，不中断流程
		}
	}

	if len(missingBookIDs) == 0 {
		log.Printf("EmptyTrash: no missing files found in library %s", libraryID)
		return nil
	}

	log.Printf("EmptyTrash: deleting %d books with missing files", len(missingBookIDs))
	return s.deleteBooks(ctx, missingBookIDs)
}

func buildMissingFileCleanupPayload(
	allBooks []*model.Book,
	existingFiles map[string]bool,
	affectedSeriesIDs map[string]struct{},
) ([]string, []*model.Media, []string) {
	missingBookIDs := make([]string, 0)
	mediaUpdates := make([]*model.Media, 0)
	invalidPathBookIDs := make([]string, 0)

	for _, book := range allBooks {
		// In-flight physical file deletion rows must survive EmptyTrash for
		// startup requeue / DELETE_SERIES, even if the file is already gone.
		if book.FileDeleteStatus == model.BookFileDeleteStatusPending ||
			book.FileDeleteStatus == model.BookFileDeleteStatusFailed {
			continue
		}

		bookPath, err := utils.NormalizeLocalPath(book.URL)
		if err != nil || bookPath == "" {
			invalidPathBookIDs = append(invalidPathBookIDs, book.ID)
			continue
		}

		if existingFiles[bookPath] {
			continue
		}
		missingBookIDs = append(missingBookIDs, book.ID)
		if book.SeriesID != "" {
			affectedSeriesIDs[book.SeriesID] = struct{}{}
		}
		mediaUpdates = append(mediaUpdates, &model.Media{
			BookID:  book.ID,
			Status:  model.MediaStatusError,
			Comment: model.ErrCodeFileNotFound,
		})
	}

	return missingBookIDs, mediaUpdates, invalidPathBookIDs
}

func (s *LibraryServiceImpl) cleanupEmptySeries(ctx context.Context, libraryID string, libraryRoot string) error {
	if s.seriesRepo == nil || s.bookRepo == nil {
		return nil
	}

	emptySeriesIDs, err := s.findEmptySeriesIDs(ctx, libraryID)
	if err != nil {
		return err
	}
	if len(emptySeriesIDs) == 0 {
		return nil
	}

	log.Printf("EmptyTrash: deleting %d empty series in library %s", len(emptySeriesIDs), libraryID)
	return s.deleteEmptySeriesAndFolders(ctx, emptySeriesIDs, libraryRoot, "unsafe empty-series cleanup path")
}

func (s *LibraryServiceImpl) refreshAffectedSeriesMetadata(ctx context.Context, seriesIDs map[string]struct{}) error {
	if s.seriesRefresher == nil || len(seriesIDs) == 0 {
		return nil
	}

	ids := make([]string, 0, len(seriesIDs))
	for seriesID := range seriesIDs {
		if seriesID != "" {
			ids = append(ids, seriesID)
		}
	}
	sort.Strings(ids)

	for _, seriesID := range ids {
		if err := s.seriesRefresher.RefreshMetadata(ctx, seriesID); err != nil {
			if errors.Is(err, model.ErrSeriesNotFound) {
				log.Printf("Skip final metadata refresh for deleted series %s", seriesID)
				continue
			}
			return err
		}
	}

	return nil
}

func (s *LibraryServiceImpl) CleanSinglePageBooks(ctx context.Context, libraryID string) error {
	_, err := s.libraryRepo.FindByID(ctx, libraryID)
	if err != nil {
		return err
	}

	task := &model.Task{
		Type:     model.TaskTypeCleanSinglePageBooks,
		Priority: model.TaskPriorityHighValue,
		Status:   model.TaskStatusPending,
		Data: map[string]interface{}{
			"libraryId": libraryID,
		},
	}

	return s.taskRepo.Create(ctx, task)
}

func (s *LibraryServiceImpl) CleanSinglePageBooksAction(ctx context.Context, libraryID string) error {
	library, err := s.libraryRepo.FindByID(ctx, libraryID)
	if err != nil {
		return err
	}

	if s.bookRepo == nil || s.mediaRepo == nil {
		return nil
	}

	if err := s.deleteSinglePageBooksByPage(ctx, libraryID); err != nil {
		return err
	}

	return s.cleanupEmptySeriesAfterSinglePageDeletion(ctx, libraryID, library.Root)
}

func (s *LibraryServiceImpl) deleteSinglePageBooksByPage(ctx context.Context, libraryID string) error {
	page := 0
	size := 100
	for {
		books, count, err := s.bookRepo.FindByLibraryID(ctx, libraryID, page, size)
		if err != nil {
			return err
		}
		if len(books) == 0 {
			break
		}

		mediaMap, err := s.loadMediaMapByBooks(ctx, books)
		if err != nil {
			return err
		}

		singlePageBookIDs := collectSinglePageBookIDs(books, mediaMap)

		if len(singlePageBookIDs) > 0 {
			log.Printf("CleanSinglePageBooks: deleting %d single-page books", len(singlePageBookIDs))
			if err := s.deleteBooks(ctx, singlePageBookIDs); err != nil {
				return err
			}
			continue
		}

		if int64((page+1)*size) >= count {
			break
		}
		page++
	}
	return nil
}

func (s *LibraryServiceImpl) loadMediaMapByBooks(ctx context.Context, books []*model.Book) (map[string]*model.Media, error) {
	bookIDs := make([]string, len(books))
	for i, book := range books {
		bookIDs[i] = book.ID
	}

	mediaList, err := s.mediaRepo.FindAllByBookIDs(ctx, bookIDs)
	if err != nil {
		return nil, err
	}

	mediaMap := make(map[string]*model.Media, len(mediaList))
	for _, media := range mediaList {
		mediaMap[media.BookID] = media
	}

	return mediaMap, nil
}

func collectSinglePageBookIDs(books []*model.Book, mediaMap map[string]*model.Media) []string {
	singlePageBookIDs := make([]string, 0, len(books))
	for _, book := range books {
		if media := mediaMap[book.ID]; media != nil && media.PageCount == 1 {
			singlePageBookIDs = append(singlePageBookIDs, book.ID)
		}
	}
	return singlePageBookIDs
}

func (s *LibraryServiceImpl) cleanupEmptySeriesAfterSinglePageDeletion(ctx context.Context, libraryID string, libraryRoot string) error {
	if s.seriesRepo == nil || s.bookRepo == nil {
		return nil
	}

	emptySeriesIDs, err := s.findEmptySeriesIDs(ctx, libraryID)
	if err != nil {
		return err
	}
	if len(emptySeriesIDs) == 0 {
		return nil
	}

	log.Printf("CleanSinglePageBooks: deleting %d empty series", len(emptySeriesIDs))
	return s.deleteEmptySeriesAndFolders(ctx, emptySeriesIDs, libraryRoot, "unsafe single-page cleanup path")
}

func (s *LibraryServiceImpl) findEmptySeriesIDs(ctx context.Context, libraryID string) ([]string, error) {
	allSeries, err := s.seriesRepo.FindAllByLibraryIDNoPaging(ctx, libraryID)
	if err != nil {
		return nil, err
	}
	if len(allSeries) == 0 {
		return nil, nil
	}

	seriesIDs := make([]string, len(allSeries))
	for i, series := range allSeries {
		seriesIDs[i] = series.ID
	}
	bookCounts, err := s.bookRepo.GetSeriesBookCounts(ctx, seriesIDs)
	if err != nil {
		return nil, err
	}

	emptySeriesIDs := make([]string, 0, len(allSeries))
	for _, series := range allSeries {
		if bookCounts[series.ID] == 0 {
			emptySeriesIDs = append(emptySeriesIDs, series.ID)
		}
	}
	return emptySeriesIDs, nil
}

func (s *LibraryServiceImpl) deleteEmptySeriesAndFolders(
	ctx context.Context,
	emptySeriesIDs []string,
	libraryRoot string,
	unsafePathPrefix string,
) error {
	emptySeriesList, err := s.seriesRepo.FindAllByIDs(ctx, emptySeriesIDs)
	if err != nil {
		return err
	}

	safeDeletePaths, err := buildSeriesSafeDeletePaths(emptySeriesList, libraryRoot, unsafePathPrefix)
	if err != nil {
		return err
	}

	if err := s.deleteSeries(ctx, emptySeriesIDs); err != nil {
		return err
	}

	deleteSeriesFolders(safeDeletePaths)
	return nil
}

func buildSeriesSafeDeletePaths(
	seriesList []*model.Series,
	libraryRoot string,
	unsafePathPrefix string,
) ([]string, error) {
	safeDeletePaths := make([]string, 0, len(seriesList))
	for _, series := range seriesList {
		if series.URL == "" {
			safeDeletePaths = append(safeDeletePaths, "")
			continue
		}
		safePath, validateErr := utils.ValidateDeletePath(series.URL, libraryRoot)
		if validateErr != nil {
			return nil, fmt.Errorf("%s for series %s: %w", unsafePathPrefix, series.ID, validateErr)
		}
		safeDeletePaths = append(safeDeletePaths, safePath)
	}
	return safeDeletePaths, nil
}

func deleteSeriesFolders(safeDeletePaths []string) {
	for _, safePath := range safeDeletePaths {
		if safePath == "" {
			continue
		}
		if err := os.RemoveAll(safePath); err != nil {
			log.Printf("Failed to delete empty series folder %s: %v", safePath, err)
		} else {
			log.Printf("Deleted empty series folder: %s", safePath)
		}
	}
}

func (s *LibraryServiceImpl) CleanAllLibrariesSinglePageBooks(ctx context.Context) error {
	libraries, err := s.libraryRepo.FindAll(ctx)
	if err != nil {
		return err
	}

	for _, library := range libraries {
		task := &model.Task{
			Type:     model.TaskTypeCleanSinglePageBooks,
			Priority: model.TaskPriorityHighValue,
			Status:   model.TaskStatusPending,
			Data: map[string]interface{}{
				"libraryId": library.ID,
			},
		}
		if err := s.taskRepo.Create(ctx, task); err != nil {
			log.Printf("Failed to create clean task for library %s: %v", library.ID, err)
		}
	}

	return nil
}

// scanLibraryFiles 扫描图书馆根目录，返回所有存在的文件路径集合
//
// 性能优化说明：
// - 使用 filepath.WalkDir 进行单次顺序扫描，避免多次随机 os.Stat 调用
// - 优化效果取决于存储介质：
//   - HDD (冷缓存): 100-200x 提升（从 16 分钟降至 <1 分钟，针对 100k 文件）
//   - HDD (热缓存): 30-50x 提升
//   - SSD: 5-10x 提升
//   - tmpfs/RAM: 1.3x 提升（测试环境）
//
// - 内存使用：约 100 bytes/file（100k 文件 ≈ 20-30 MB，可接受）
//
// 工作原理：
// - WalkDir 使用 ReadDir() 批量读取目录内容（而非逐个 stat）
// - ReadDir() 一次性获取目录中所有文件的元数据（名称、类型）
// - 减少系统调用次数：从 N 次（文件数）降至 M 次（目录数），M << N
// - 顺序访问模式触发文件系统预读优化
func (s *LibraryServiceImpl) scanLibraryFiles(ctx context.Context, root string) (map[string]bool, error) {
	existingFiles := make(map[string]bool)
	normalizedRoot, err := utils.NormalizeLocalPath(root)
	if err != nil {
		return nil, fmt.Errorf("normalize library root path %q: %w", root, err)
	}
	if normalizedRoot == "" {
		return nil, fmt.Errorf("library root path is empty")
	}
	info, err := os.Stat(normalizedRoot)
	if err != nil {
		return nil, fmt.Errorf("stat library root path %q: %w", normalizedRoot, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("library root path %q is not a directory", normalizedRoot)
	}

	err = filepath.WalkDir(normalizedRoot, func(path string, d os.DirEntry, err error) error {
		// 检查上下文是否已取消
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		// Missing-file cleanup requires a complete walk; partial results are unsafe.
		if err != nil {
			return fmt.Errorf("walk library path %q: %w", path, err)
		}

		// 只记录文件，跳过目录
		if !d.IsDir() {
			existingFiles[filepath.Clean(path)] = true
		}

		return nil
	})

	if err != nil {
		return nil, err
	}

	return existingFiles, nil
}

// PurgeBooksHard hard-deletes books and their core associations.
//
// This is intended for maintenance operations (e.g. purging ERROR/UNSUPPORTED books).
// It reuses the same deletion pipeline as EmptyTrash, but can optionally delete book files.
//
// Returns the unique series IDs affected by the deletion (for subsequent empty-series cleanup).
func (s *LibraryServiceImpl) PurgeBooksHard(
	ctx context.Context,
	bookIDs []string,
	deleteFiles bool,
) ([]string, error) {
	if len(bookIDs) == 0 {
		return nil, nil
	}

	books, seriesIDsToSync, err := s.loadBooksForDelete(ctx, bookIDs)
	if err != nil {
		return nil, err
	}

	if deleteFiles {
		if err := s.deleteBookFilesForPurge(ctx, books); err != nil {
			return nil, err
		}
	}

	if err := s.deleteBookAssociations(ctx, bookIDs); err != nil {
		return nil, err
	}
	if err := s.deleteBookEntities(ctx, bookIDs); err != nil {
		return nil, err
	}
	s.syncDeletedBookSeriesCounts(ctx, seriesIDsToSync)
	s.publishDeletedBookEvents(ctx, books)
	return sortedSeriesIDsForSync(seriesIDsToSync), nil
}

func (s *LibraryServiceImpl) deleteBookFilesForPurge(ctx context.Context, books []*model.Book) error {
	libraryRoots, err := s.loadLibraryRootsByBook(ctx, books)
	if err != nil {
		return err
	}

	for _, book := range books {
		if book == nil || book.URL == "" {
			continue
		}
		if err := deleteBookFileForPurge(book, libraryRoots); err != nil {
			return err
		}
	}
	return nil
}

func deleteBookFileForPurge(book *model.Book, libraryRoots map[string]string) error {
	libraryRoot := libraryRoots[book.LibraryID]
	if libraryRoot == "" {
		return fmt.Errorf("missing library root for book %s in library %s", book.ID, book.LibraryID)
	}
	path, validateErr := utils.ValidateDeletePath(book.URL, libraryRoot)
	if validateErr != nil {
		return fmt.Errorf("unsafe purge delete path for book %s: %w", book.ID, validateErr)
	}

	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		// Best-effort: continue purging DB records even if file deletion fails.
		log.Printf("PurgeBooksHard: failed to delete book file %s (book %s): %v", path, book.ID, err)
	}
	return nil
}

func sortedSeriesIDsForSync(seriesIDsToSync map[string]bool) []string {
	seriesIDs := make([]string, 0, len(seriesIDsToSync))
	for seriesID := range seriesIDsToSync {
		if seriesID == "" {
			continue
		}
		seriesIDs = append(seriesIDs, seriesID)
	}
	sort.Strings(seriesIDs)
	return seriesIDs
}

func (s *LibraryServiceImpl) loadLibraryRootsByBook(
	ctx context.Context,
	books []*model.Book,
) (map[string]string, error) {
	roots := make(map[string]string)
	if len(books) == 0 {
		return roots, nil
	}
	if s.libraryRepo == nil {
		return nil, fmt.Errorf("library repository is required for delete path validation")
	}

	for _, book := range books {
		if book == nil || book.LibraryID == "" {
			continue
		}
		if _, exists := roots[book.LibraryID]; exists {
			continue
		}

		library, err := s.libraryRepo.FindByID(ctx, book.LibraryID)
		if err != nil {
			return nil, fmt.Errorf("load library %s for delete path validation: %w", book.LibraryID, err)
		}
		if library == nil {
			return nil, fmt.Errorf("library %s not found for delete path validation", book.LibraryID)
		}
		normalizedRoot, err := utils.NormalizeLocalPath(library.Root)
		if err != nil {
			return nil, fmt.Errorf("normalize library root for %s: %w", book.LibraryID, err)
		}
		if normalizedRoot == "" {
			return nil, fmt.Errorf("library root is empty for %s", book.LibraryID)
		}
		roots[book.LibraryID] = normalizedRoot
	}

	return roots, nil
}

func (s *LibraryServiceImpl) deleteBooks(ctx context.Context, bookIDs []string) error {
	if len(bookIDs) == 0 {
		return nil
	}

	books, seriesIDsToSync, err := s.loadBooksForDelete(ctx, bookIDs)
	if err != nil {
		return err
	}

	if err := s.deleteBookAssociations(ctx, bookIDs); err != nil {
		return err
	}
	if err := s.deleteBookEntities(ctx, bookIDs); err != nil {
		return err
	}
	s.syncDeletedBookSeriesCounts(ctx, seriesIDsToSync)
	s.publishDeletedBookEvents(ctx, books)
	return nil
}

func (s *LibraryServiceImpl) loadBooksForDelete(
	ctx context.Context,
	bookIDs []string,
) ([]*model.Book, map[string]bool, error) {
	seriesIDsToSync := make(map[string]bool)
	if s.bookRepo == nil {
		return nil, seriesIDsToSync, nil
	}

	books, err := s.bookRepo.FindAllByIDs(ctx, bookIDs)
	if err != nil {
		return nil, nil, err
	}
	for _, book := range books {
		seriesIDsToSync[book.SeriesID] = true
	}
	return books, seriesIDsToSync, nil
}

func (s *LibraryServiceImpl) deleteBookAssociations(ctx context.Context, bookIDs []string) error {
	if s.mediaRepo != nil {
		if err := s.mediaRepo.DeleteByBookIDs(ctx, bookIDs); err != nil {
			return err
		}
	}
	if s.bookMetadataRepo != nil {
		if err := s.bookMetadataRepo.DeleteByBookIDs(ctx, bookIDs); err != nil {
			return err
		}
	}
	if s.thumbnailBookRepo != nil {
		if err := s.thumbnailBookRepo.DeleteByBookIDs(ctx, bookIDs); err != nil {
			return err
		}
	}
	if s.readProgressRepo != nil {
		if err := s.readProgressRepo.DeleteByBookIDs(ctx, bookIDs); err != nil {
			return err
		}
	}
	return nil
}

func (s *LibraryServiceImpl) deleteBookEntities(ctx context.Context, bookIDs []string) error {
	if s.bookRepo == nil {
		return nil
	}
	return s.bookRepo.DeleteByIDs(ctx, bookIDs)
}

func (s *LibraryServiceImpl) syncDeletedBookSeriesCounts(ctx context.Context, seriesIDsToSync map[string]bool) {
	if s.seriesRepo == nil {
		return
	}
	for seriesID := range seriesIDsToSync {
		if err := s.seriesRepo.SyncBookCount(ctx, seriesID); err != nil {
			log.Printf("Failed to sync book_count for series %s: %v", seriesID, err)
		}
	}
}

func (s *LibraryServiceImpl) publishDeletedBookEvents(ctx context.Context, books []*model.Book) {
	if s.eventBus == nil {
		return
	}
	for _, book := range books {
		s.eventBus.Publish(ctx, model.BookDeletedEvent(book))
	}
}

func (s *LibraryServiceImpl) deleteSeries(ctx context.Context, seriesIDs []string) error {
	if len(seriesIDs) == 0 {
		return nil
	}

	// 1. 获取系列信息以便发布事件
	var seriesList []*model.Series
	if s.seriesRepo != nil {
		var err error
		seriesList, err = s.seriesRepo.FindAllByIDs(ctx, seriesIDs)
		if err != nil {
			return err
		}
	}

	// 2. 删除系列下的书籍
	if s.bookRepo != nil {
		for _, seriesID := range seriesIDs {
			bookIDs, err := s.bookRepo.FindAllIDsBySeriesID(ctx, seriesID)
			if err != nil {
				return err
			}
			if err := s.deleteBooks(ctx, bookIDs); err != nil {
				return err
			}
		}
	}

	// 3. 删除关联数据
	// Metadata
	if s.seriesMetadataRepo != nil {
		if err := s.seriesMetadataRepo.DeleteBySeriesIDs(ctx, seriesIDs); err != nil {
			return err
		}
	}

	// 4. 删除系列
	if s.seriesRepo != nil {
		if err := s.seriesRepo.DeleteByIDs(ctx, seriesIDs); err != nil {
			return err
		}
	}

	// 5. 发布事件
	if s.eventBus != nil {
		for _, series := range seriesList {
			s.eventBus.Publish(ctx, model.SeriesDeletedEvent(series))
		}
	}

	return nil
}

// AnalyzeUnknownAndOutdatedBooks 分析所有 UNKNOWN/OUTDATED，
// 以及 READY 但疑似未完成分析（media_type 为空或 page_count <= 0）的书籍。
// 对齐 Komga 的 TaskEmitter.analyzeUnknownAndOutdatedBooks()，并增加自愈逻辑。
func (s *LibraryServiceImpl) AnalyzeUnknownAndOutdatedBooks(
	ctx context.Context,
	libraryID string,
) error {
	log.Printf("Analyzing unknown/outdated/suspicious books for library: %s", libraryID)

	medias, suspiciousCount, err := s.collectMediaForAnalyze(ctx, libraryID)
	if err != nil {
		return err
	}
	if len(medias) == 0 {
		log.Printf("No books to analyze in library %s", libraryID)
		return nil
	}

	tasks, skippedMissing, skippedLookupError := s.buildAnalyzeUnknownTasks(ctx, medias)

	if len(tasks) == 0 {
		log.Printf("No analyze tasks created for library %s after filtering (suspiciousReady=%d, skippedMissing=%d, skippedLookupError=%d)",
			libraryID, suspiciousCount, skippedMissing, skippedLookupError)
		return nil
	}

	if err := s.taskRepo.CreateBatch(ctx, tasks); err != nil {
		log.Printf("Failed to create analyze tasks for library %s: %v", libraryID, err)
		return err
	}

	log.Printf("Created %d analyze tasks for library %s (suspiciousReady=%d, skippedMissing=%d, skippedLookupError=%d)",
		len(tasks), libraryID, suspiciousCount, skippedMissing, skippedLookupError)
	return nil
}

func (s *LibraryServiceImpl) AnalyzeUnknownAndOutdatedBooksInSeries(ctx context.Context, seriesID string) error {
	if s.bookRepo == nil || s.mediaRepo == nil || s.taskRepo == nil {
		return fmt.Errorf("repositories for series analysis not available")
	}
	medias, err := s.collectMediaForSeriesAnalyze(ctx, seriesID)
	if err != nil {
		return err
	}
	tasks, skippedMissing, skippedLookupError := s.buildAnalyzeUnknownTasks(ctx, medias)
	if len(tasks) == 0 {
		return nil
	}
	if err := s.taskRepo.CreateBatch(ctx, tasks); err != nil {
		return fmt.Errorf("enqueue analysis for series %s: %w", seriesID, err)
	}
	log.Printf("Created %d analyze tasks for series %s (skippedMissing=%d, skippedLookupError=%d)",
		len(tasks), seriesID, skippedMissing, skippedLookupError)
	return nil
}

func (s *LibraryServiceImpl) collectMediaForSeriesAnalyze(ctx context.Context, seriesID string) ([]*model.Media, error) {
	bookIDs, err := s.findSeriesAnalysisBookIDs(ctx, seriesID)
	if err != nil || len(bookIDs) == 0 {
		return nil, err
	}
	medias, err := s.mediaRepo.FindAllByBookIDs(ctx, bookIDs)
	if err != nil {
		return nil, fmt.Errorf("find media for series analysis: %w", err)
	}
	eligibleIDs := make(map[string]struct{}, len(bookIDs))
	for _, id := range bookIDs {
		eligibleIDs[id] = struct{}{}
	}
	selected, suspicious := selectMediaForSeriesAnalysis(medias, eligibleIDs)
	if len(suspicious) > 0 {
		if err := s.mediaRepo.UpsertBatch(ctx, suspicious); err != nil {
			return nil, fmt.Errorf("mark incomplete series media outdated: %w", err)
		}
	}
	return selected, nil
}

func (s *LibraryServiceImpl) findSeriesAnalysisBookIDs(ctx context.Context, seriesID string) ([]string, error) {
	books, err := s.bookRepo.FindAllBySeriesID(ctx, seriesID)
	if err != nil {
		return nil, fmt.Errorf("find books for series analysis: %w", err)
	}
	ids := make([]string, 0, len(books))
	seen := make(map[string]struct{}, len(books))
	for _, book := range books {
		if !isBookEligibleForSeriesAnalysis(book, seriesID) {
			continue
		}
		if _, ok := seen[book.ID]; ok {
			continue
		}
		seen[book.ID] = struct{}{}
		ids = append(ids, book.ID)
	}
	return ids, nil
}

func isBookEligibleForSeriesAnalysis(book *model.Book, seriesID string) bool {
	return book != nil && book.ID != "" && book.SeriesID == seriesID && book.DeletedDate == nil &&
		book.FileDeleteStatus != model.BookFileDeleteStatusPending && book.FileDeleteStatus != model.BookFileDeleteStatusFailed
}

func selectMediaForSeriesAnalysis(medias []*model.Media, eligibleIDs map[string]struct{}) ([]*model.Media, []*model.Media) {
	selected := make([]*model.Media, 0, len(medias))
	suspicious := make([]*model.Media, 0)
	for _, media := range medias {
		if media == nil {
			continue
		}
		if _, ok := eligibleIDs[media.BookID]; !ok {
			continue
		}
		switch media.Status {
		case model.MediaStatusUnknown, model.MediaStatusOutdated:
			selected = append(selected, media)
		case model.MediaStatusReady:
			if media.MediaType == "" || media.PageCount <= 0 {
				outdated := *media
				outdated.Status = model.MediaStatusOutdated
				suspicious = append(suspicious, &outdated)
				selected = append(selected, &outdated)
			}
		}
	}
	return selected, suspicious
}

func (s *LibraryServiceImpl) collectMediaForAnalyze(
	ctx context.Context,
	libraryID string,
) ([]*model.Media, int, error) {
	medias, err := s.mediaRepo.FindByLibraryIDAndStatus(ctx, libraryID, []model.MediaStatus{
		model.MediaStatusUnknown,
		model.MediaStatusOutdated,
	})
	if err != nil {
		log.Printf("Failed to find media to analyze: %v", err)
		return nil, 0, err
	}

	suspicious, err := s.mediaRepo.FindSuspiciousReadyByLibraryID(ctx, libraryID)
	if err != nil {
		log.Printf("Failed to find suspicious READY media for library %s: %v", libraryID, err)
		return medias, 0, nil
	}
	if len(suspicious) == 0 {
		return medias, 0, nil
	}

	for _, media := range suspicious {
		media.Status = model.MediaStatusOutdated
	}
	if err := s.mediaRepo.UpsertBatch(ctx, suspicious); err != nil {
		log.Printf("Failed to mark suspicious READY media as OUTDATED for library %s: %v", libraryID, err)
		return medias, 0, nil
	}
	return append(medias, suspicious...), len(suspicious), nil
}

func (s *LibraryServiceImpl) buildAnalyzeUnknownTasks(
	ctx context.Context,
	medias []*model.Media,
) ([]*model.Task, int, int) {
	seen := make(map[string]struct{}, len(medias))
	tasks := make([]*model.Task, 0, len(medias))
	skippedMissing := 0
	skippedLookupError := 0

	for _, media := range medias {
		if media == nil || media.BookID == "" {
			continue
		}
		if _, ok := seen[media.BookID]; ok {
			continue
		}
		seen[media.BookID] = struct{}{}

		if s.shouldSkipAnalyzeUnknownMedia(ctx, media.BookID, &skippedMissing, &skippedLookupError) {
			continue
		}

		tasks = append(tasks, &model.Task{
			Type:     model.TaskTypeAnalyzeBook,
			Priority: model.TaskPriorityDefaultValue,
			Status:   model.TaskStatusPending,
			Data: map[string]interface{}{
				"bookId": media.BookID,
			},
		})
	}

	return tasks, skippedMissing, skippedLookupError
}

func (s *LibraryServiceImpl) shouldSkipAnalyzeUnknownMedia(
	ctx context.Context,
	bookID string,
	skippedMissing *int,
	skippedLookupError *int,
) bool {
	if s.bookRepo == nil {
		return false
	}

	book, err := s.bookRepo.FindByID(ctx, bookID)
	if err != nil || book == nil {
		*skippedLookupError = *skippedLookupError + 1
		return true
	}
	if _, err := os.Stat(book.URL); err != nil {
		*skippedMissing = *skippedMissing + 1
		return true
	}
	return false
}

// SetAllMediaOutdated 将图书馆所有书籍的 Media 状态设置为 OUTDATED
// 用于强制重新分析（deep scan）
func (s *LibraryServiceImpl) SetAllMediaOutdated(ctx context.Context, libraryID string) error {
	log.Printf("Setting all media to OUTDATED for library: %s", libraryID)
	return s.mediaRepo.UpdateStatusByLibraryID(ctx, libraryID, model.MediaStatusOutdated)
}

// HashBooksWithoutHash 为所有没有 Hash 的书籍创建 Hash 任务
// 对齐 Komga 的 TaskEmitter.hashBooksWithoutHash()
func (s *LibraryServiceImpl) HashBooksWithoutHash(ctx context.Context, libraryID string) error {
	// 1. 获取 Library 配置
	library, err := s.libraryRepo.FindByID(ctx, libraryID)
	if err != nil {
		return err
	}

	// 2. 检查 Library 是否启用了文件 Hash
	if library.HashFiles == nil || !*library.HashFiles {
		log.Printf("File hashing is disabled for library %s, skipping", libraryID)
		return nil
	}

	log.Printf("Hashing books without hash for library: %s", libraryID)

	// 3. 查询所有没有 Hash 的书籍
	books, err := s.bookRepo.FindAllByLibraryIDNoPaging(ctx, libraryID)
	if err != nil {
		log.Printf("Failed to find books: %v", err)
		return err
	}

	var count int
	for _, book := range books {
		// 跳过已有 Hash 的书籍
		if book.FileHash != "" {
			continue
		}

		// 创建 Hash 任务
		err := s.taskRepo.Create(ctx, &model.Task{
			Type:     model.TaskTypeHashBook,
			Priority: model.TaskPriorityLowestValue,
			Status:   model.TaskStatusPending,
			Data: map[string]interface{}{
				"bookId": book.ID,
			},
		})
		if err != nil {
			log.Printf("Failed to create hash task for book %s: %v", book.ID, err)
			continue
		}
		count++
	}

	log.Printf("Created %d hash tasks for library %s", count, libraryID)
	return nil
}

// HashBooksWithoutHashKoreader 为所有没有 Koreader Hash 的书籍创建 Hash 任务
// 对齐 Komga 的 TaskEmitter.hashBooksWithoutHashKoreader()
func (s *LibraryServiceImpl) HashBooksWithoutHashKoreader(ctx context.Context, libraryID string) error {
	// 1. 获取 Library 配置
	library, err := s.libraryRepo.FindByID(ctx, libraryID)
	if err != nil {
		return err
	}

	// 2. 检查 Library 是否启用了 Koreader Hash
	if library.HashKoreader == nil || !*library.HashKoreader {
		log.Printf("Koreader hashing is disabled for library %s, skipping", libraryID)
		return nil
	}

	log.Printf("Hashing books without Koreader hash for library: %s", libraryID)

	// 3. 查询所有没有 Koreader Hash 的书籍
	books, err := s.bookRepo.FindAllByLibraryIDNoPaging(ctx, libraryID)
	if err != nil {
		log.Printf("Failed to find books: %v", err)
		return err
	}

	var count int
	for _, book := range books {
		// 跳过已有 Koreader Hash 的书籍
		if book.FileHashKoreader != "" {
			continue
		}

		// 创建 Koreader Hash 任务
		err := s.taskRepo.Create(ctx, &model.Task{
			Type:     model.TaskTypeHashBookKoreader,
			Priority: model.TaskPriorityLowestValue,
			Status:   model.TaskStatusPending,
			Data: map[string]interface{}{
				"bookId": book.ID,
			},
		})
		if err != nil {
			log.Printf("Failed to create Koreader hash task for book %s: %v", book.ID, err)
			continue
		}
		count++
	}

	log.Printf("Created %d Koreader hash tasks for library %s", count, libraryID)
	return nil
}

// FindBooksWithMissingPageHash 查找缺少页面 Hash 的书籍并创建任务
// 对齐 Komga 的 TaskEmitter.findBooksWithMissingPageHash()
func (s *LibraryServiceImpl) FindBooksWithMissingPageHash(ctx context.Context, libraryID string) error {
	// 1. 获取 Library 配置
	library, err := s.libraryRepo.FindByID(ctx, libraryID)
	if err != nil {
		return err
	}

	// 2. 检查 Library 是否启用了页面 Hash
	if library.HashPages == nil || !*library.HashPages {
		log.Printf("Page hashing is disabled for library %s, skipping", libraryID)
		return nil
	}

	log.Printf("Finding books with missing page hash for library: %s", libraryID)

	// 3. 查询所有 Media 状态为 READY 的书籍
	medias, err := s.mediaRepo.FindByLibraryIDAndStatus(ctx, libraryID, []model.MediaStatus{
		model.MediaStatusReady,
	})
	if err != nil {
		log.Printf("Failed to find media: %v", err)
		return err
	}

	var count int
	for _, media := range medias {
		// 检查是否有页面缺少 Hash
		hasMissingHash := false
		for _, page := range media.Pages {
			if page.FileHash == "" {
				hasMissingHash = true
				break
			}
		}

		if !hasMissingHash {
			continue
		}

		// 创建页面 Hash 任务
		err := s.taskRepo.Create(ctx, &model.Task{
			Type:     model.TaskTypeHashBookPages,
			Priority: model.TaskPriorityLowestValue,
			Status:   model.TaskStatusPending,
			Data: map[string]interface{}{
				"bookId": media.BookID,
			},
		})
		if err != nil {
			log.Printf("Failed to create page hash task for book %s: %v", media.BookID, err)
			continue
		}
		count++
	}

	log.Printf("Created %d page hash tasks for library %s", count, libraryID)
	return nil
}
