package task

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/domain/service"
	hashinfra "github.com/ha1baraOnly/komga-next/internal/infrastructure/hash"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/observability"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/sse"
	"github.com/ha1baraOnly/komga-next/pkg/utils"
)

// Handler 任务处理实现
type Handler struct {
	scannerService          service.ScannerService
	libraryService          service.LibraryService
	mediaService            service.MediaService
	bookService             service.BookService
	seriesService           service.SeriesService
	bookMetadataLifecycle   *service.BookMetadataLifecycle
	seriesMetadataLifecycle *service.SeriesMetadataLifecycle
	seriesRefreshIntent     repository.SeriesMetadataRefreshIntentRepository
	seriesRefreshWriter     repository.SeriesMetadataRefreshWriter
	localArtworkLifecycle   *service.LocalArtworkLifecycle
	searchIndexLifecycle    searchIndexLifecycle
	metrics                 *observability.MetricsProvider
	sseBroker               *sse.Broker
	thumbnailService        service.ThumbnailService
	bookConverter           bookConversionService
	taskService             service.TaskService
	pageHashRepo            repository.PageHashRepository
}

// SetPageHashRepository enables delete-count tracking for removed hashed pages.
func (h *Handler) SetPageHashRepository(repo repository.PageHashRepository) {
	h.pageHashRepo = repo
}

// SetSeriesMetadataRefresh enables the durable, generation-fenced refresh path.
func (h *Handler) SetSeriesMetadataRefresh(
	intent repository.SeriesMetadataRefreshIntentRepository,
	writer repository.SeriesMetadataRefreshWriter,
) {
	h.seriesRefreshIntent = intent
	h.seriesRefreshWriter = writer
}

type searchIndexLifecycle interface {
	InitializeIndexes(ctx context.Context) error
	RebuildAllIndexes(ctx context.Context) error
}

type bookConversionService interface {
	ConvertToZip(sourcePath, outputDir string) (*service.ConversionResult, error)
	IsSupportedFormat(filePath string) bool
	RepairExtension(filePath string) (string, error)
}

// NewHandler 创建任务处理器
func NewHandler(
	scannerService service.ScannerService,
	libraryService service.LibraryService,
	mediaService service.MediaService,
	bookService service.BookService,
	seriesService service.SeriesService,
	bookMetadataLifecycle *service.BookMetadataLifecycle,
	seriesMetadataLifecycle *service.SeriesMetadataLifecycle,
	localArtworkLifecycle *service.LocalArtworkLifecycle,
	searchIndexLifecycle searchIndexLifecycle,
	metrics *observability.MetricsProvider,
	sseBroker *sse.Broker,
	thumbnailService service.ThumbnailService,
	bookConverter *service.BookConverter,
	taskService service.TaskService,
) *Handler {
	var converter bookConversionService
	if bookConverter != nil {
		converter = bookConverter
	}
	return &Handler{
		scannerService:          scannerService,
		libraryService:          libraryService,
		mediaService:            mediaService,
		bookService:             bookService,
		seriesService:           seriesService,
		bookMetadataLifecycle:   bookMetadataLifecycle,
		seriesMetadataLifecycle: seriesMetadataLifecycle,
		localArtworkLifecycle:   localArtworkLifecycle,
		searchIndexLifecycle:    searchIndexLifecycle,
		metrics:                 metrics,
		sseBroker:               sseBroker,
		thumbnailService:        thumbnailService,
		bookConverter:           converter,
		taskService:             taskService,
	}
}

// ... (omitted methods) ...

func (h *Handler) handleDeleteBook(ctx context.Context, task *model.Task) error {
	bookID, ok := task.Data["bookId"].(string)
	if !ok || bookID == "" {
		return fmt.Errorf("missing or invalid bookId in task data")
	}

	log.Printf("Deleting book file for: %s", bookID)
	// DeleteBookFiles 会删除文件、软删除记录，并通过 EventBus 发布 BookUpdated 事件
	// SSE 推送由 app.go 中的 setupSSEEventListeners 统一处理
	if err := h.bookService.DeleteBookFiles(ctx, bookID); err != nil {
		log.Printf("Failed to delete book file for %s: %v", bookID, err)
		return err
	}

	log.Printf("Book file deleted for: %s", bookID)
	return nil
}

func (h *Handler) handlePurgeErrorBooks(ctx context.Context, task *model.Task) error {
	if err := h.validatePurgeErrorBooksDependencies(); err != nil {
		return err
	}

	libraryIDs, err := h.resolvePurgeLibraryIDs(ctx, parseTaskStringSlice(task.Data, "libraryIds"))
	if err != nil {
		return err
	}
	deleteFiles := parseTaskBool(task.Data, "deleteFiles", true)

	statuses := []model.MediaStatus{model.MediaStatusError, model.MediaStatusUnsupported}
	affectedSeries := make(map[string]struct{})

	for _, libraryID := range libraryIDs {
		if err := h.purgeErrorBooksInLibrary(ctx, libraryID, statuses, deleteFiles, affectedSeries); err != nil {
			return err
		}
	}

	return h.cleanupEmptySeriesAfterPurge(ctx, affectedSeries)
}

func (h *Handler) purgeBooksHard(ctx context.Context, bookIDs []string, deleteFiles bool) ([]string, error) {
	type purgeBooksHarder interface {
		PurgeBooksHard(ctx context.Context, bookIDs []string, deleteFiles bool) ([]string, error)
	}
	svc, ok := h.libraryService.(purgeBooksHarder)
	if !ok {
		return nil, fmt.Errorf("libraryService does not support PurgeBooksHard")
	}
	return svc.PurgeBooksHard(ctx, bookIDs, deleteFiles)
}

func (h *Handler) cleanupEmptySeriesAfterPurge(ctx context.Context, seriesIDs map[string]struct{}) error {
	if len(seriesIDs) == 0 {
		return nil
	}
	if h.seriesService == nil {
		return nil
	}

	ids := make([]string, 0, len(seriesIDs))
	for id := range seriesIDs {
		if id != "" {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)

	seriesList, err := h.seriesService.FindByIDs(ctx, ids)
	if err != nil {
		return err
	}
	libraryCleanupEnabled := make(map[string]bool)

	for _, series := range seriesList {
		if !isEmptySeriesCandidate(series) {
			continue
		}

		enabled, err := h.isLibraryCleanupEnabled(ctx, series.LibraryID, libraryCleanupEnabled)
		if err != nil {
			log.Printf("PurgeErrorBooks: failed to load library %s for series %s: %v", series.LibraryID, series.ID, err)
			continue
		}
		if !enabled {
			continue
		}

		if err := h.deleteSeriesAndCleanupDirectory(ctx, series); err != nil {
			if errors.Is(err, model.ErrSeriesNotFound) {
				continue
			}
			return err
		}
	}

	return nil
}

func (h *Handler) validatePurgeErrorBooksDependencies() error {
	if h.mediaService == nil {
		return fmt.Errorf("mediaService not available")
	}
	if h.libraryService == nil {
		return fmt.Errorf("libraryService not available")
	}
	return nil
}

func (h *Handler) resolvePurgeLibraryIDs(ctx context.Context, libraryIDs []string) ([]string, error) {
	if len(libraryIDs) > 0 {
		return libraryIDs, nil
	}

	libs, err := h.libraryService.FindAll(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(libs))
	for _, lib := range libs {
		if lib != nil && lib.ID != "" {
			out = append(out, lib.ID)
		}
	}
	return out, nil
}

func (h *Handler) purgeErrorBooksInLibrary(
	ctx context.Context,
	libraryID string,
	statuses []model.MediaStatus,
	deleteFiles bool,
	affectedSeries map[string]struct{},
) error {
	medias, err := h.mediaService.FindByLibraryIDAndStatus(ctx, libraryID, statuses)
	if err != nil {
		return err
	}

	bookIDs := collectMediaBookIDs(medias)
	if len(bookIDs) == 0 {
		return nil
	}

	const purgeBatchSize = 500
	for i := 0; i < len(bookIDs); i += purgeBatchSize {
		end := i + purgeBatchSize
		if end > len(bookIDs) {
			end = len(bookIDs)
		}
		seriesIDs, err := h.purgeBooksHard(ctx, bookIDs[i:end], deleteFiles)
		if err != nil {
			return err
		}
		addSeriesIDs(affectedSeries, seriesIDs)
	}
	return nil
}

func collectMediaBookIDs(medias []*model.Media) []string {
	bookIDs := make([]string, 0, len(medias))
	for _, media := range medias {
		if media != nil && media.BookID != "" {
			bookIDs = append(bookIDs, media.BookID)
		}
	}
	return bookIDs
}

func addSeriesIDs(set map[string]struct{}, seriesIDs []string) {
	for _, seriesID := range seriesIDs {
		if seriesID != "" {
			set[seriesID] = struct{}{}
		}
	}
}

func isEmptySeriesCandidate(series *model.Series) bool {
	return series != nil && series.BookCount == 0
}

func (h *Handler) isLibraryCleanupEnabled(
	ctx context.Context,
	libraryID string,
	cache map[string]bool,
) (bool, error) {
	if enabled, ok := cache[libraryID]; ok {
		return enabled, nil
	}

	lib, err := h.libraryService.FindByID(ctx, libraryID)
	if err != nil {
		cache[libraryID] = false
		return false, err
	}

	enabled := lib != nil && lib.EmptyTrashAfterScan != nil && *lib.EmptyTrashAfterScan
	cache[libraryID] = enabled
	return enabled, nil
}

func (h *Handler) deleteSeriesAndCleanupDirectory(ctx context.Context, series *model.Series) error {
	if series == nil {
		return nil
	}

	libraryRoot, err := h.resolveLibraryRoot(ctx, series.LibraryID)
	if err != nil {
		return err
	}
	seriesPath := series.Path()
	if _, err := utils.ValidateDeletePath(seriesPath, libraryRoot); err != nil {
		return fmt.Errorf("unsafe series cleanup path %q: %w", seriesPath, err)
	}
	if err := h.seriesService.Delete(ctx, series.ID); err != nil {
		return err
	}
	return h.removeDirIfEmpty(seriesPath, libraryRoot)
}

func (h *Handler) resolveLibraryRoot(ctx context.Context, libraryID string) (string, error) {
	lib, err := h.libraryService.FindByID(ctx, libraryID)
	if err != nil {
		return "", err
	}
	if lib == nil {
		return "", model.ErrLibraryNotFound
	}

	root, err := utils.NormalizeLocalPath(lib.Root)
	if err != nil {
		return "", fmt.Errorf("normalize library root for %s: %w", libraryID, err)
	}
	if root == "" {
		return "", fmt.Errorf("library %s has empty root path", libraryID)
	}
	return root, nil
}

func (h *Handler) removeDirIfEmpty(seriesPath string, libraryRoot string) error {
	if seriesPath == "" {
		return nil
	}

	safePath, err := utils.ValidateDeletePath(seriesPath, libraryRoot)
	if err != nil {
		return fmt.Errorf("unsafe series cleanup path %q: %w", seriesPath, err)
	}

	info, err := os.Stat(safePath)
	if err != nil {
		if !os.IsNotExist(err) {
			log.Printf("PurgeErrorBooks: stat series dir failed %s: %v", safePath, err)
		}
		return nil
	}
	if !info.IsDir() {
		return nil
	}

	entries, err := os.ReadDir(safePath)
	if err != nil {
		log.Printf("PurgeErrorBooks: readdir series dir failed %s: %v", safePath, err)
		return nil
	}
	if len(entries) != 0 {
		return nil
	}

	if err := os.Remove(safePath); err != nil && !os.IsNotExist(err) {
		log.Printf("PurgeErrorBooks: failed to delete empty series dir %s: %v", safePath, err)
		return err
	}
	return nil
}

func parseTaskStringSlice(data model.JsonMap, key string) []string {
	raw, ok := data[key]
	if !ok || raw == nil {
		return nil
	}

	switch v := raw.(type) {
	case []string:
		return filterNonEmptyStrings(v)
	case []interface{}:
		out := make([]string, 0, len(v))
		for _, item := range v {
			if s, ok := item.(string); ok && s != "" {
				out = append(out, s)
			}
		}
		return out
	case string:
		if v == "" {
			return nil
		}
		return []string{v}
	default:
		return nil
	}
}

func parseTaskBool(data model.JsonMap, key string, defaultValue bool) bool {
	raw, ok := data[key]
	if !ok || raw == nil {
		return defaultValue
	}
	if v, ok := raw.(bool); ok {
		return v
	}
	return defaultValue
}

func filterNonEmptyStrings(in []string) []string {
	out := make([]string, 0, len(in))
	for _, s := range in {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

// Handle 处理任务
func (h *Handler) Handle(ctx context.Context, task *model.Task) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if h.metrics != nil {
		h.metrics.IncrementTasksInProgress(ctx, string(task.Type))
		defer h.metrics.DecrementTasksInProgress(ctx, string(task.Type))
		defer func() {
			// 这里简单假设如果有 error 返回则视为失败，虽然 task pool 会处理重试逻辑
			// 实际的成功/失败状态在 metrics 中较难精确捕获，除非这里 recover 或者改变接口
			// 暂时只记录完成
			h.metrics.RecordTask(ctx, string(task.Type), "completed")
		}()
	}

	handled, err := h.dispatchTask(ctx, task)
	if handled {
		return err
	}
	return fmt.Errorf("unknown task type: %s", task.Type)
}

func (h *Handler) dispatchTask(ctx context.Context, task *model.Task) (bool, error) {
	if handled, err := h.dispatchTaskGroupInitial(ctx, task); handled {
		return true, err
	}
	if handled, err := h.dispatchTaskGroupProcessing(ctx, task); handled {
		return true, err
	}
	if handled, err := h.dispatchTaskGroupMaintenance(ctx, task); handled {
		return true, err
	}
	return false, nil
}

func (h *Handler) dispatchTaskGroupInitial(ctx context.Context, task *model.Task) (bool, error) {
	switch task.Type {
	case model.TaskTypeScanLibrary:
		return true, h.handleScanLibrary(ctx, task)
	case model.TaskTypeScanSeries:
		return true, h.handleScanSeries(ctx, task)
	case model.TaskTypeAnalyzeBook:
		return true, h.handleAnalyzeBook(ctx, task)
	case model.TaskTypeRefreshBookMetadata:
		return true, h.handleRefreshBookMetadata(ctx, task)
	case model.TaskTypeRefreshSeriesMetadata:
		return true, h.handleRefreshSeriesMetadata(ctx, task)
	case model.TaskTypeRefreshBookLocalArtwork:
		return true, h.handleRefreshBookLocalArtwork(ctx, task)
	case model.TaskTypeEmptyTrash:
		return true, h.handleEmptyTrash(ctx, task)
	case model.TaskTypeCleanSinglePageBooks:
		return true, h.handleCleanSinglePageBooks(ctx, task)
	case model.TaskTypeDeleteBook:
		return true, h.handleDeleteBook(ctx, task)
	case model.TaskTypeDeleteSeries:
		return true, h.handleDeleteSeries(ctx, task)
	default:
		return false, nil
	}
}

func (h *Handler) dispatchTaskGroupProcessing(ctx context.Context, task *model.Task) (bool, error) {
	switch task.Type {
	case model.TaskTypePurgeErrorBooks:
		return true, h.handlePurgeErrorBooks(ctx, task)
	case model.TaskTypeConvertBook:
		return true, h.handleConvertBook(ctx, task)
	case model.TaskTypeHashBook:
		return true, h.handleHashBook(ctx, task)
	case model.TaskTypeHashBookKoreader:
		return true, h.handleHashBookKoreader(ctx, task)
	case model.TaskTypeHashBookPages:
		return true, h.handleHashBookPages(ctx, task)
	case model.TaskTypeGenerateBookThumbnail:
		return true, h.handleGenerateBookThumbnail(ctx, task)
	case model.TaskTypeGenerateThumbnailBook:
		return true, h.handleGenerateBookThumbnail(ctx, task)
	case model.TaskTypeGenerateThumbnailSeries:
		return true, h.handleGenerateSeriesThumbnail(ctx, task)
	case model.TaskTypeFindBooksWithMissingPageHash:
		return true, h.handleFindBooksWithMissingPageHash(ctx, task)
	case model.TaskTypeFindBooksToConvert:
		return true, h.handleFindBooksToConvert(ctx, task)
	default:
		return false, nil
	}
}

func (h *Handler) dispatchTaskGroupMaintenance(ctx context.Context, task *model.Task) (bool, error) {
	switch task.Type {
	case model.TaskTypeFindDuplicatePagesToDelete:
		return true, h.handleFindDuplicatePagesToDelete(ctx, task)
	case model.TaskTypeAggregateSeriesMetadata:
		return true, h.handleAggregateSeriesMetadata(ctx, task)
	case model.TaskTypeRefreshSeriesLocalArtwork:
		return true, h.handleRefreshSeriesLocalArtwork(ctx, task)
	case model.TaskTypeRepairExtension:
		return true, h.handleRepairExtension(ctx, task)
	case model.TaskTypeRemoveHashedPages:
		return true, h.handleRemoveHashedPages(ctx, task)
	case model.TaskTypeFindBookThumbnailsToRegenerate:
		return true, h.handleFindBookThumbnailsToRegenerate(ctx, task)
	case model.TaskTypeImportBook:
		return true, h.handleImportBook(ctx, task)
	case model.TaskTypeRebuildIndex:
		return true, h.handleRebuildIndex(ctx, task)
	case model.TaskTypeUpgradeIndex:
		return true, h.handleUpgradeIndex(ctx, task)
	default:
		return false, nil
	}
}

func (h *Handler) handleScanSeries(ctx context.Context, task *model.Task) error {
	seriesID, ok := task.Data["seriesId"].(string)
	if !ok || strings.TrimSpace(seriesID) == "" {
		return fmt.Errorf("missing or invalid seriesId in task data")
	}
	libraryID, ok := task.Data["libraryId"].(string)
	if !ok || strings.TrimSpace(libraryID) == "" {
		return fmt.Errorf("missing or invalid libraryId in task data")
	}
	if h.scannerService == nil {
		return fmt.Errorf("scannerService not available")
	}
	if err := h.scannerService.ScanSeries(ctx, seriesID); err != nil {
		return fmt.Errorf("scan series %s: %w", seriesID, err)
	}
	shouldAutoAnalyze, _ := resolveAnalyzeFlagsFromEnv()
	if !shouldAutoAnalyze {
		return nil
	}
	if h.libraryService == nil {
		return fmt.Errorf("libraryService not available for series analysis")
	}
	if err := h.libraryService.AnalyzeUnknownAndOutdatedBooksInSeries(ctx, seriesID); err != nil {
		return fmt.Errorf("trigger analysis after series scan: %w", err)
	}
	return nil
}

func (h *Handler) handleScanLibrary(ctx context.Context, task *model.Task) error {
	libraryID, ok := task.Data["libraryId"].(string)
	if !ok {
		return fmt.Errorf("missing libraryId in task data")
	}

	deep, _ := task.Data["deep"].(bool)
	forceAnalyze, _ := task.Data["forceAnalyze"].(bool)

	log.Printf("Starting scan for library: %s (deep=%v, forceAnalyze=%v)", libraryID, deep, forceAnalyze)

	if err := h.scanLibraryFiles(ctx, libraryID); err != nil {
		return err
	}
	log.Printf("Scan completed for library: %s", libraryID)

	shouldAutoAnalyze, deepScanForceAnalyze := resolveAnalyzeFlagsFromEnv()
	shouldAutoAnalyze, forceAnalyzeAll := h.applyForceAnalyzePolicy(ctx, libraryID, deep, forceAnalyze, deepScanForceAnalyze, shouldAutoAnalyze)
	h.triggerAnalyzeTasks(ctx, libraryID, shouldAutoAnalyze, forceAnalyzeAll)

	// 对齐上游扫描完成语义：为 opt-in 图书馆补发哈希管线任务
	// （文件哈希 / KOReader partial MD5 / 页哈希发现），内部按 library 开关自行门控
	h.triggerHashTasks(ctx, libraryID)

	return nil
}

// triggerHashTasks 扫描完成后触发哈希管线，对齐上游 TaskHandler ScanLibrary 的收尾任务链
func (h *Handler) triggerHashTasks(ctx context.Context, libraryID string) {
	if svc, ok := h.libraryService.(interface {
		HashBooksWithoutHash(ctx context.Context, libraryID string) error
	}); ok {
		if err := svc.HashBooksWithoutHash(ctx, libraryID); err != nil {
			log.Printf("Failed to emit file hash tasks for library %s: %v", libraryID, err)
		}
	}
	if svc, ok := h.libraryService.(interface {
		HashBooksWithoutHashKoreader(ctx context.Context, libraryID string) error
	}); ok {
		if err := svc.HashBooksWithoutHashKoreader(ctx, libraryID); err != nil {
			log.Printf("Failed to emit Koreader hash tasks for library %s: %v", libraryID, err)
		}
	}
	// 页哈希走 FIND 任务（上游 exact 语义）：单任务延迟 fan-out，避免扫描任务内联放大
	if h.taskService != nil {
		if _, err := h.taskService.CreateTask(ctx, model.TaskTypeFindBooksWithMissingPageHash, map[string]interface{}{
			"libraryId": libraryID,
		}); err != nil {
			log.Printf("Failed to emit page hash discovery task for library %s: %v", libraryID, err)
		}
	}
}

func (h *Handler) scanLibraryFiles(ctx context.Context, libraryID string) error {
	if err := h.scannerService.ScanLibrary(ctx, libraryID); err != nil {
		log.Printf("Scan failed for library %s: %v", libraryID, err)
		return err
	}
	return nil
}

func resolveAnalyzeFlagsFromEnv() (bool, bool) {
	shouldAutoAnalyze := true
	if autoAnalyzeEnv := os.Getenv("KOMGA_AUTO_ANALYZE_AFTER_SCAN"); autoAnalyzeEnv != "" {
		shouldAutoAnalyze = autoAnalyzeEnv == "true" || autoAnalyzeEnv == "1"
	}

	deepScanForceAnalyze := false
	if deepForceEnv := os.Getenv("KOMGA_DEEP_SCAN_FORCE_ANALYZE"); deepForceEnv != "" {
		deepScanForceAnalyze = deepForceEnv == "true" || deepForceEnv == "1"
	}

	return shouldAutoAnalyze, deepScanForceAnalyze
}

func (h *Handler) applyForceAnalyzePolicy(
	ctx context.Context,
	libraryID string,
	deep bool,
	forceAnalyze bool,
	deepScanForceAnalyze bool,
	shouldAutoAnalyze bool,
) (bool, bool) {
	forceAnalyzeAll := forceAnalyze || (deep && deepScanForceAnalyze)
	if forceAnalyzeAll {
		log.Printf("Force analyze requested (deep=%v, deepForce=%v): scheduling analyze tasks for all books without downgrading media status for library: %s",
			deep,
			deepScanForceAnalyze,
			libraryID,
		)
		return true, true
	}

	if deep {
		log.Printf("Deep scan without force analyze for library %s (set KOMGA_DEEP_SCAN_FORCE_ANALYZE=true to force)", libraryID)
	}
	return shouldAutoAnalyze, false
}

func (h *Handler) triggerAnalyzeTasks(ctx context.Context, libraryID string, shouldAutoAnalyze bool, forceAnalyzeAll bool) {
	if !shouldAutoAnalyze {
		log.Printf("Auto-analyze disabled for library: %s", libraryID)
		return
	}

	if forceAnalyzeAll {
		log.Printf("Auto-triggering force analyze for library: %s", libraryID)
		if h.libraryService == nil {
			log.Printf("Library service unavailable, skip force analyze for library: %s", libraryID)
			return
		}
		if err := h.libraryService.Analyze(ctx, libraryID, true); err != nil {
			log.Printf("Failed to trigger force analyze for library %s: %v", libraryID, err)
		}
		return
	}

	log.Printf("Auto-triggering analyze for library: %s", libraryID)
	if svc, ok := h.libraryService.(interface {
		AnalyzeUnknownAndOutdatedBooks(ctx context.Context, libraryID string) error
	}); ok {
		if err := svc.AnalyzeUnknownAndOutdatedBooks(ctx, libraryID); err != nil {
			log.Printf("Failed to trigger analyze for library %s: %v", libraryID, err)
		}
	}
}

func (h *Handler) handleAnalyzeBook(ctx context.Context, task *model.Task) error {
	bookID, ok := task.Data["bookId"].(string)
	if !ok || bookID == "" {
		return fmt.Errorf("missing or invalid bookId in task data")
	}

	log.Printf("Analyzing book: %s", bookID)
	err := h.mediaService.AnalyzeBook(ctx, bookID)
	if err != nil {
		log.Printf("Book analysis failed for %s: %v", bookID, err)
		return err
	}
	log.Printf("Book analysis completed for: %s", bookID)

	// Trigger metadata refresh to parse ComicInfo.xml or Epub metadata
	if _, err := h.taskService.CreateTask(ctx, model.TaskTypeRefreshBookMetadata, map[string]interface{}{
		"bookId": bookID,
	}); err != nil {
		log.Printf("Failed to create refresh metadata task for book %s: %v", bookID, err)
	}

	// 分析完成后生成缩略图
	if err := h.thumbnailService.GenerateBookThumbnail(ctx, bookID); err != nil {
		log.Printf("Failed to generate thumbnail for book %s: %v", bookID, err)
	}

	// 分析完成后，检查是否需要触发格式转换
	h.checkAndTriggerConversion(ctx, bookID)

	return nil
}

// checkAndTriggerConversion 检查并触发书籍格式转换任务
func (h *Handler) checkAndTriggerConversion(ctx context.Context, bookID string) {
	if h.bookConverter == nil || h.taskService == nil {
		return
	}

	// 获取书籍信息
	book, err := h.bookService.FindByID(ctx, bookID)
	if err != nil || book == nil {
		return
	}

	// 获取所属图书馆
	library, err := h.libraryService.FindByID(ctx, book.LibraryID)
	if err != nil || library == nil {
		return
	}

	// 检查图书馆是否启用了自动转换
	if library.ConvertToCbz == nil || !*library.ConvertToCbz {
		return
	}

	// 检查文件格式是否支持转换（7z, rar, cbr, cb7）
	if !h.bookConverter.IsSupportedFormat(book.URL) {
		return
	}

	// 排除已经是 zip/cbz 格式的文件
	ext := filepath.Ext(book.URL)
	if ext == ".zip" || ext == ".cbz" || ext == ".epub" || ext == ".pdf" {
		return
	}

	log.Printf("Triggering conversion task for book: %s (%s)", bookID, book.URL)
	_, err = h.taskService.CreateTask(ctx, model.TaskTypeConvertBook, map[string]interface{}{
		"bookId":    bookID,
		"libraryId": library.ID,
	})
	if err != nil {
		log.Printf("Failed to create conversion task for book %s: %v", bookID, err)
	}
}

// parseTaskIntMap 解析任务数据中的 string->int 映射（JSON 数字为 float64）
func parseTaskIntMap(data model.JsonMap, key string) map[string]int {
	raw, ok := data[key]
	if !ok || raw == nil {
		return nil
	}
	result := make(map[string]int)
	switch v := raw.(type) {
	case map[string]int:
		for k, n := range v {
			result[k] = n
		}
	case map[string]interface{}:
		for k, item := range v {
			switch n := item.(type) {
			case float64:
				result[k] = int(n)
			case int:
				result[k] = n
			case int64:
				result[k] = int(n)
			}
		}
	}
	if len(result) == 0 {
		return nil
	}
	return result
}

func parseTaskBookID(task *model.Task) (string, error) {
	bookID, ok := task.Data["bookId"].(string)
	if !ok || strings.TrimSpace(bookID) == "" {
		return "", fmt.Errorf("missing or invalid bookId in task data")
	}
	return strings.TrimSpace(bookID), nil
}

func resolveLibraryFileHashType(library *model.Library) hashinfra.HashType {
	if library != nil && library.HashType != nil {
		switch *library.HashType {
		case model.HashTypeMD5:
			return hashinfra.HashTypeMD5
		case model.HashTypeSHA256:
			return hashinfra.HashTypeSHA256
		}
	}
	// 保持与迁移后的默认值一致
	return hashinfra.HashTypeSHA256
}

func (h *Handler) loadBookAndLibraryForHash(
	ctx context.Context,
	bookID string,
) (*model.Book, *model.Library, error) {
	if h.bookService == nil {
		return nil, nil, fmt.Errorf("bookService not available")
	}
	if h.libraryService == nil {
		return nil, nil, fmt.Errorf("libraryService not available")
	}

	book, err := h.bookService.FindByID(ctx, bookID)
	if err != nil {
		return nil, nil, fmt.Errorf("find book %s: %w", bookID, err)
	}
	if book == nil {
		return nil, nil, model.ErrBookNotFound
	}
	if strings.TrimSpace(book.LibraryID) == "" {
		return nil, nil, fmt.Errorf("book %s has empty libraryId", bookID)
	}

	library, err := h.libraryService.FindByID(ctx, book.LibraryID)
	if err != nil {
		return nil, nil, fmt.Errorf("find library %s for book %s: %w", book.LibraryID, bookID, err)
	}
	if library == nil {
		return nil, nil, model.ErrLibraryNotFound
	}

	return book, library, nil
}

func (h *Handler) handleHashBook(ctx context.Context, task *model.Task) error {
	bookID, err := parseTaskBookID(task)
	if err != nil {
		return err
	}

	book, library, err := h.loadBookAndLibraryForHash(ctx, bookID)
	if err != nil {
		return err
	}
	if library.HashFiles == nil || !*library.HashFiles {
		log.Printf("File hashing is disabled for library %s, skipping HASH_BOOK task for book %s", library.ID, bookID)
		return nil
	}
	if strings.TrimSpace(book.FileHash) != "" {
		log.Printf("Book %s already has file hash, skipping HASH_BOOK task", bookID)
		return nil
	}

	fileHasher := hashinfra.NewHasher(resolveLibraryFileHashType(library))
	fileHash, err := fileHasher.HashFile(book.URL)
	if err != nil {
		return fmt.Errorf("compute file hash for book %s: %w", bookID, err)
	}

	book.FileHash = fileHash
	if err := h.bookService.Update(ctx, book); err != nil {
		return fmt.Errorf("persist file hash for book %s: %w", bookID, err)
	}

	log.Printf("Computed and persisted file hash for book %s", bookID)
	return nil
}

func (h *Handler) handleHashBookKoreader(ctx context.Context, task *model.Task) error {
	bookID, err := parseTaskBookID(task)
	if err != nil {
		return err
	}

	book, library, err := h.loadBookAndLibraryForHash(ctx, bookID)
	if err != nil {
		return err
	}
	if library.HashKoreader == nil || !*library.HashKoreader {
		log.Printf("Koreader hashing is disabled for library %s, skipping HASH_BOOK_KOREADER task for book %s", library.ID, bookID)
		return nil
	}
	if strings.TrimSpace(book.FileHashKoreader) != "" {
		log.Printf("Book %s already has Koreader hash, skipping HASH_BOOK_KOREADER task", bookID)
		return nil
	}

	koreaderHasher := hashinfra.NewKoreaderHasher()
	fileHash, err := koreaderHasher.ComputeBookHash(book.URL)
	if err != nil {
		return fmt.Errorf("compute Koreader hash for book %s: %w", bookID, err)
	}

	book.FileHashKoreader = fileHash
	if err := h.bookService.Update(ctx, book); err != nil {
		return fmt.Errorf("persist Koreader hash for book %s: %w", bookID, err)
	}

	log.Printf("Computed and persisted Koreader hash for book %s", bookID)
	return nil
}

func (h *Handler) handleHashBookPages(ctx context.Context, task *model.Task) error {
	bookID, err := parseTaskBookID(task)
	if err != nil {
		return err
	}

	book, library, err := h.loadBookAndLibraryForHash(ctx, bookID)
	if err != nil {
		return err
	}
	if library.HashPages == nil || !*library.HashPages {
		log.Printf("Page hashing is disabled for library %s, skipping HASH_BOOK_PAGES task for book %s", library.ID, bookID)
		return nil
	}
	if h.mediaService == nil {
		return fmt.Errorf("mediaService not available")
	}

	if err := h.mediaService.HashBookPages(ctx, book.ID); err != nil {
		return fmt.Errorf("hash pages for book %s: %w", bookID, err)
	}

	log.Printf("Computed and persisted page hashes for book %s", bookID)

	// 对齐上游 DELETE_AUTO 语义：页 hash 计算后，命中 DELETE_AUTO known hash 的页自动删除
	if err := h.enqueueAutoDeleteForHashedBook(ctx, book.ID); err != nil {
		log.Printf("Failed to enqueue automatic duplicate page deletion for book %s: %v", bookID, err)
	}
	return nil
}

// enqueueAutoDeleteForHashedBook 检查该书页 hash 是否命中 DELETE_AUTO 的 known hash，
// 命中则按 hash 创建 REMOVE_HASHED_PAGES 任务（逐 hash 计数保证 delete_count 精确）。
func (h *Handler) enqueueAutoDeleteForHashedBook(ctx context.Context, bookID string) error {
	if h.pageHashRepo == nil || h.bookService == nil || h.taskService == nil {
		return nil
	}

	media, err := h.bookService.GetMedia(ctx, bookID)
	if err != nil || media == nil {
		return err
	}

	hashCounts := make(map[string]int)
	for _, page := range media.Pages {
		hash := strings.TrimSpace(page.FileHash)
		if hash == "" {
			continue
		}
		known, err := h.pageHashRepo.FindKnownByHash(ctx, hash)
		if err != nil {
			return fmt.Errorf("lookup known page hash: %w", err)
		}
		if known != nil && known.Action == model.PageHashActionDeleteAuto {
			hashCounts[hash]++
		}
	}
	if len(hashCounts) == 0 {
		return nil
	}

	hashes := make([]string, 0, len(hashCounts))
	for hash := range hashCounts {
		hashes = append(hashes, hash)
	}
	sort.Strings(hashes)

	// 按文件名精确删除：hash 删除模式会移除所有命中页，与逐页 fileName 等价但更直接；
	// 这里走 hashes 模式，RemoveHashedPages 按 hashMap 移除全部命中页。
	if _, err := h.taskService.CreateTask(ctx, model.TaskTypeRemoveHashedPages, map[string]interface{}{
		"bookId":         bookID,
		"hashes":         hashes,
		"hashPageCounts": hashCounts,
	}); err != nil {
		return fmt.Errorf("create REMOVE_HASHED_PAGES task for auto delete book %s: %w", bookID, err)
	}
	return nil
}

func parseTaskLibraryID(task *model.Task) (string, error) {
	libraryID, ok := task.Data["libraryId"].(string)
	if !ok || strings.TrimSpace(libraryID) == "" {
		return "", fmt.Errorf("missing or invalid libraryId in task data")
	}
	return strings.TrimSpace(libraryID), nil
}

func parseTaskSeriesID(task *model.Task) (string, error) {
	seriesID, ok := task.Data["seriesId"].(string)
	if !ok || strings.TrimSpace(seriesID) == "" {
		return "", fmt.Errorf("missing or invalid seriesId in task data")
	}
	return strings.TrimSpace(seriesID), nil
}

func (h *Handler) handleGenerateBookThumbnail(ctx context.Context, task *model.Task) error {
	bookID, err := parseTaskBookID(task)
	if err != nil {
		return err
	}
	if h.thumbnailService == nil {
		return fmt.Errorf("thumbnailService not available")
	}
	return h.thumbnailService.GenerateBookThumbnail(ctx, bookID)
}

func (h *Handler) handleGenerateSeriesThumbnail(ctx context.Context, task *model.Task) error {
	seriesID, err := parseTaskSeriesID(task)
	if err != nil {
		return err
	}
	if h.thumbnailService == nil {
		return fmt.Errorf("thumbnailService not available")
	}
	return h.thumbnailService.GenerateSeriesThumbnail(ctx, seriesID)
}

func (h *Handler) handleFindBooksWithMissingPageHash(ctx context.Context, task *model.Task) error {
	libraryID, err := parseTaskLibraryID(task)
	if err != nil {
		return err
	}

	if svc, ok := h.libraryService.(interface {
		FindBooksWithMissingPageHash(ctx context.Context, libraryID string) error
	}); ok {
		return svc.FindBooksWithMissingPageHash(ctx, libraryID)
	}

	if h.mediaService == nil || h.taskService == nil {
		return fmt.Errorf("mediaService or taskService not available")
	}

	medias, err := h.mediaService.FindByLibraryIDAndStatus(ctx, libraryID, []model.MediaStatus{model.MediaStatusReady})
	if err != nil {
		return err
	}

	bookSet := make(map[string]struct{})
	for _, media := range medias {
		if media == nil || media.BookID == "" {
			continue
		}
		for _, page := range media.Pages {
			if strings.TrimSpace(page.FileHash) == "" {
				bookSet[media.BookID] = struct{}{}
				break
			}
		}
	}

	for bookID := range bookSet {
		if _, err := h.taskService.CreateTask(ctx, model.TaskTypeHashBookPages, map[string]interface{}{
			"bookId":    bookID,
			"libraryId": libraryID,
		}); err != nil {
			log.Printf("Failed to create HASH_BOOK_PAGES task for %s: %v", bookID, err)
		}
	}

	return nil
}

//nolint:gocyclo // Task orchestration requires multiple guard branches and enqueue conditions.
func (h *Handler) handleFindBooksToConvert(ctx context.Context, task *model.Task) error {
	libraryID, err := parseTaskLibraryID(task)
	if err != nil {
		return err
	}
	if h.libraryService == nil || h.bookService == nil || h.taskService == nil || h.bookConverter == nil {
		return fmt.Errorf("libraryService/bookService/taskService/bookConverter not available")
	}

	library, err := h.libraryService.FindByID(ctx, libraryID)
	if err != nil {
		return err
	}
	if library == nil {
		return model.ErrLibraryNotFound
	}
	if library.ConvertToCbz == nil || !*library.ConvertToCbz {
		log.Printf("ConvertToCbz disabled for library %s, skipping FIND_BOOKS_TO_CONVERT", libraryID)
		return nil
	}

	books, err := h.bookService.FindAllByLibraryID(ctx, libraryID)
	if err != nil {
		return err
	}

	for _, book := range books {
		if book == nil || book.ID == "" || strings.TrimSpace(book.URL) == "" {
			continue
		}
		if !h.bookConverter.IsSupportedFormat(book.URL) {
			continue
		}
		ext := strings.ToLower(filepath.Ext(book.URL))
		if ext == ".zip" || ext == ".cbz" || ext == ".epub" || ext == ".pdf" {
			continue
		}
		if _, err := h.taskService.CreateTask(ctx, model.TaskTypeConvertBook, map[string]interface{}{
			"bookId":    book.ID,
			"libraryId": libraryID,
		}); err != nil {
			log.Printf("Failed to create CONVERT_BOOK task for %s: %v", book.ID, err)
		}
	}

	return nil
}

type hashedPageEntry struct {
	bookID   string
	fileName string
	hash     string
}

//nolint:gocyclo // Duplicate-page scan combines multi-level aggregation and enqueue flow.
func (h *Handler) handleFindDuplicatePagesToDelete(ctx context.Context, task *model.Task) error {
	libraryID, err := parseTaskLibraryID(task)
	if err != nil {
		return err
	}
	if h.bookService == nil || h.taskService == nil {
		return fmt.Errorf("bookService or taskService not available")
	}

	books, err := h.bookService.FindAllByLibraryID(ctx, libraryID)
	if err != nil {
		return err
	}

	hashEntries := make(map[string][]hashedPageEntry)
	for _, book := range books {
		if book == nil || book.ID == "" {
			continue
		}
		media, err := h.bookService.GetMedia(ctx, book.ID)
		if err != nil || media == nil {
			continue
		}

		for _, page := range media.Pages {
			hash := strings.TrimSpace(page.FileHash)
			if hash == "" {
				continue
			}
			hashEntries[hash] = append(hashEntries[hash], hashedPageEntry{
				bookID:   book.ID,
				fileName: page.FileName,
				hash:     hash,
			})
		}
	}

	pagesToDeleteByBook := make(map[string][]string)
	hashesToDeleteByBook := make(map[string][]string)

	for hash, entries := range hashEntries {
		if len(entries) <= 1 {
			continue
		}
		sort.Slice(entries, func(i, j int) bool {
			if entries[i].bookID == entries[j].bookID {
				return entries[i].fileName < entries[j].fileName
			}
			return entries[i].bookID < entries[j].bookID
		})

		// 保留排序后的第一张页面，其余作为可删除重复页
		for _, entry := range entries[1:] {
			pagesToDeleteByBook[entry.bookID] = append(pagesToDeleteByBook[entry.bookID], entry.fileName)
			hashesToDeleteByBook[entry.bookID] = append(hashesToDeleteByBook[entry.bookID], hash)
		}
	}

	for bookID, pages := range pagesToDeleteByBook {
		if len(pages) == 0 {
			continue
		}

		sort.Strings(pages)
		hashes := hashesToDeleteByBook[bookID]
		sort.Strings(hashes)

		hashPageCounts := make(map[string]int, len(hashes))
		for _, hash := range hashes {
			hashPageCounts[hash]++
		}

		if _, err := h.taskService.CreateTask(ctx, model.TaskTypeRemoveHashedPages, map[string]interface{}{
			"bookId":         bookID,
			"libraryId":      libraryID,
			"pages":          pages,
			"hashes":         hashes,
			"hashPageCounts": hashPageCounts,
		}); err != nil {
			log.Printf("Failed to create REMOVE_HASHED_PAGES task for %s: %v", bookID, err)
		}
	}

	return nil
}

func (h *Handler) handleAggregateSeriesMetadata(ctx context.Context, task *model.Task) error {
	seriesID, err := parseTaskSeriesID(task)
	if err != nil {
		return err
	}
	if h.seriesRefreshIntent == nil {
		return fmt.Errorf("series metadata refresh intent not available")
	}
	_, err = h.seriesRefreshIntent.MarkDirty(ctx, seriesID)
	return err
}

func (h *Handler) refreshSeriesLocalArtworkByID(ctx context.Context, seriesID string) error {
	if h.localArtworkLifecycle == nil || h.thumbnailService == nil || h.seriesService == nil {
		return fmt.Errorf("localArtworkLifecycle/thumbnailService/seriesService not available")
	}

	series, err := h.seriesService.FindByID(ctx, seriesID)
	if err != nil {
		return err
	}
	if series == nil {
		return model.ErrSeriesNotFound
	}

	result, err := h.localArtworkLifecycle.RefreshSeriesArtwork(*series)
	if err != nil {
		return err
	}
	if !result.Found {
		return nil
	}

	thumbnail, err := h.localArtworkLifecycle.CreateSeriesThumbnail(*series, result.ArtworkPath)
	if err != nil {
		return err
	}
	return h.thumbnailService.AddSeriesThumbnailSidecar(ctx, thumbnail)
}

func (h *Handler) handleRefreshSeriesLocalArtwork(ctx context.Context, task *model.Task) error {
	if seriesID, ok := task.Data["seriesId"].(string); ok && strings.TrimSpace(seriesID) != "" {
		return h.refreshSeriesLocalArtworkByID(ctx, strings.TrimSpace(seriesID))
	}
	if libraryID, ok := task.Data["libraryId"].(string); ok && strings.TrimSpace(libraryID) != "" {
		if h.seriesService == nil {
			return fmt.Errorf("seriesService not available")
		}
		seriesList, err := h.seriesService.FindAllByLibraryID(ctx, strings.TrimSpace(libraryID))
		if err != nil {
			return err
		}
		for _, s := range seriesList {
			if s == nil || s.ID == "" {
				continue
			}
			if err := h.refreshSeriesLocalArtworkByID(ctx, s.ID); err != nil {
				log.Printf("Failed to refresh local artwork for series %s: %v", s.ID, err)
			}
		}
	}
	return nil
}

func renameOrCopyFile(sourcePath string, targetPath string) error {
	if err := os.Rename(sourcePath, targetPath); err == nil {
		return nil
	}

	source, err := os.Open(sourcePath)
	if err != nil {
		return err
	}
	defer source.Close()

	target, err := os.Create(targetPath)
	if err != nil {
		return err
	}
	if _, err := io.Copy(target, source); err != nil {
		target.Close()
		return err
	}
	if err := target.Close(); err != nil {
		return err
	}
	return os.Remove(sourcePath)
}

func (h *Handler) handleRepairExtension(ctx context.Context, task *model.Task) error {
	bookID, err := parseTaskBookID(task)
	if err != nil {
		return err
	}
	if h.bookService == nil || h.bookConverter == nil {
		return fmt.Errorf("bookService or bookConverter not available")
	}

	book, err := h.bookService.FindByID(ctx, bookID)
	if err != nil {
		return err
	}
	if book == nil {
		return model.ErrBookNotFound
	}

	newPath, err := h.bookConverter.RepairExtension(book.URL)
	if err != nil {
		return err
	}
	if strings.TrimSpace(newPath) == "" || newPath == book.URL {
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	if err := renameOrCopyFile(book.URL, newPath); err != nil {
		return fmt.Errorf("replace file after extension repair: %w", err)
	}

	info, err := os.Stat(newPath)
	if err == nil {
		book.FileSize = info.Size()
		book.FileLastModified = info.ModTime()
	}
	book.URL = newPath
	return h.bookService.Update(ctx, book)
}

//nolint:gocyclo // Page-removal flow must branch between page-name and hash-based modes.
func (h *Handler) handleRemoveHashedPages(ctx context.Context, task *model.Task) error {
	bookID, err := parseTaskBookID(task)
	if err != nil {
		return err
	}
	if h.bookService == nil {
		return fmt.Errorf("bookService not available")
	}

	book, err := h.bookService.FindByID(ctx, bookID)
	if err != nil {
		return err
	}
	if book == nil {
		return model.ErrBookNotFound
	}

	media, err := h.bookService.GetMedia(ctx, bookID)
	if err != nil {
		return err
	}
	if media == nil {
		return model.ErrMediaNotFound
	}
	book.Media = media

	pagesToRemove := parseTaskStringSlice(task.Data, "pages")
	hashesToRemove := parseTaskStringSlice(task.Data, "hashes")
	if len(pagesToRemove) == 0 && len(hashesToRemove) == 0 {
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	editor := service.NewBookPageEditor()
	var result *service.PageEditResult

	if len(pagesToRemove) > 0 {
		result, err = editor.RemovePages(book.URL, pagesToRemove)
		if result != nil {
			result.BookID = book.ID
		}
	} else {
		hashMap := make(map[string]bool, len(hashesToRemove))
		for _, hash := range hashesToRemove {
			hash = strings.TrimSpace(hash)
			if hash != "" {
				hashMap[hash] = true
			}
		}
		result, err = editor.RemoveHashedPages(*book, hashMap)
	}
	if err != nil {
		return err
	}
	if result == nil || result.RemovedCount == 0 {
		return nil
	}

	// 对齐上游 BookPageEditor：按删除页的 fileHash 累加 known delete_count
	if h.pageHashRepo != nil {
		if hashCounts := parseTaskIntMap(task.Data, "hashPageCounts"); len(hashCounts) > 0 {
			for hash, count := range hashCounts {
				if err := h.pageHashRepo.IncrementDeleteCount(ctx, hash, count); err != nil {
					log.Printf("Failed to increment delete_count for page hash %s: %v", hash, err)
				}
			}
		}
	}

	if h.mediaService != nil {
		if err := h.mediaService.AnalyzeBook(ctx, bookID); err != nil {
			log.Printf("Failed to re-analyze book after REMOVE_HASHED_PAGES %s: %v", bookID, err)
		}
	}
	if h.thumbnailService != nil {
		if err := h.thumbnailService.GenerateBookThumbnail(ctx, bookID); err != nil {
			log.Printf("Failed to regenerate thumbnail after REMOVE_HASHED_PAGES %s: %v", bookID, err)
		}
	}

	return nil
}

func shouldRegenerateBookThumbnail(
	thumbnails []*model.ThumbnailBook,
	forBiggerResultOnly bool,
) bool {
	if !forBiggerResultOnly {
		return true
	}
	return len(thumbnails) == 0
}

//nolint:gocyclo // This fan-out task intentionally handles both library-scoped and global scans.
func (h *Handler) handleFindBookThumbnailsToRegenerate(ctx context.Context, task *model.Task) error {
	forBiggerResultOnly := parseTaskBool(task.Data, "forBiggerResultOnly", false)
	if h.taskService == nil || h.bookService == nil || h.libraryService == nil || h.thumbnailService == nil {
		return fmt.Errorf("taskService/bookService/libraryService/thumbnailService not available")
	}

	var books []*model.Book
	if libraryID, ok := task.Data["libraryId"].(string); ok && strings.TrimSpace(libraryID) != "" {
		libraryBooks, err := h.bookService.FindAllByLibraryID(ctx, strings.TrimSpace(libraryID))
		if err != nil {
			return err
		}
		books = append(books, libraryBooks...)
	} else {
		libraries, err := h.libraryService.FindAll(ctx)
		if err != nil {
			return err
		}
		for _, library := range libraries {
			if library == nil || library.ID == "" {
				continue
			}
			libraryBooks, err := h.bookService.FindAllByLibraryID(ctx, library.ID)
			if err != nil {
				log.Printf("Failed to list books for library %s: %v", library.ID, err)
				continue
			}
			books = append(books, libraryBooks...)
		}
	}

	for _, book := range books {
		if book == nil || book.ID == "" {
			continue
		}
		thumbnails, err := h.thumbnailService.GetBookThumbnails(ctx, book.ID)
		if err != nil {
			log.Printf("Failed to list thumbnails for book %s: %v", book.ID, err)
			continue
		}
		if !shouldRegenerateBookThumbnail(thumbnails, forBiggerResultOnly) {
			continue
		}
		if _, err := h.taskService.CreateTask(ctx, model.TaskTypeGenerateBookThumbnail, map[string]interface{}{
			"bookId": book.ID,
		}); err != nil {
			log.Printf("Failed to create GENERATE_BOOK_THUMBNAIL task for %s: %v", book.ID, err)
		}
	}

	return nil
}

func normalizeImportCopyMode(raw string) model.CopyMode {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case string(model.CopyModeMove):
		return model.CopyModeMove
	case string(model.CopyModeHardLink):
		return model.CopyModeHardLink
	default:
		return model.CopyModeCopy
	}
}

func executeImportCopyMode(mode model.CopyMode, sourcePath, destPath string) error {
	switch mode {
	case model.CopyModeCopy:
		source, err := os.Open(sourcePath)
		if err != nil {
			return err
		}
		defer source.Close()

		dest, err := os.Create(destPath)
		if err != nil {
			return err
		}
		if _, err := io.Copy(dest, source); err != nil {
			dest.Close()
			return err
		}
		return dest.Close()
	case model.CopyModeMove:
		return os.Rename(sourcePath, destPath)
	case model.CopyModeHardLink:
		return os.Link(sourcePath, destPath)
	default:
		return fmt.Errorf("invalid copy mode: %s", mode)
	}
}

//nolint:gocyclo // Import pipeline includes validation, file IO mode branching, and post-import analysis.
func (h *Handler) handleImportBook(ctx context.Context, task *model.Task) error {
	if h.bookService == nil || h.seriesService == nil {
		return fmt.Errorf("bookService or seriesService not available")
	}

	sourceFile, ok := task.Data["sourceFile"].(string)
	if !ok || strings.TrimSpace(sourceFile) == "" {
		return fmt.Errorf("missing or invalid sourceFile in task data")
	}
	seriesID, err := parseTaskSeriesID(task)
	if err != nil {
		return err
	}

	sourcePath, err := utils.NormalizeLocalPath(sourceFile)
	if err != nil || strings.TrimSpace(sourcePath) == "" {
		return fmt.Errorf("invalid source file path: %s", sourceFile)
	}

	series, err := h.seriesService.FindByID(ctx, seriesID)
	if err != nil {
		return err
	}
	if series == nil {
		return model.ErrSeriesNotFound
	}

	destinationName, _ := task.Data["destinationName"].(string)
	if strings.TrimSpace(destinationName) == "" {
		destinationName = filepath.Base(sourcePath)
	}
	destPath := filepath.Join(series.URL, destinationName)
	if err := ctx.Err(); err != nil {
		return err
	}

	if err := os.MkdirAll(series.URL, 0o755); err != nil {
		return err
	}

	copyMode := model.CopyModeCopy
	if rawMode, ok := task.Data["copyMode"].(string); ok {
		copyMode = normalizeImportCopyMode(rawMode)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := executeImportCopyMode(copyMode, sourcePath, destPath); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	now := time.Now()
	book := &model.Book{
		ID:               utils.GenerateTSID().String(),
		SeriesID:         series.ID,
		LibraryID:        series.LibraryID,
		Name:             destinationName,
		URL:              destPath,
		FileLastModified: now,
	}
	if info, err := os.Stat(destPath); err == nil {
		book.FileSize = info.Size()
		book.FileLastModified = info.ModTime()
	}

	if err := h.bookService.Update(ctx, book); err != nil {
		return err
	}
	if err := h.bookService.Analyze(ctx, book.ID); err != nil {
		log.Printf("Failed to trigger analyze after IMPORT_BOOK for %s: %v", book.ID, err)
	}
	return nil
}

func (h *Handler) handleRebuildIndex(ctx context.Context, task *model.Task) error {
	_ = task
	if h.searchIndexLifecycle == nil {
		log.Printf("REBUILD_INDEX task accepted but search index lifecycle is not wired in task handler yet; skipping")
		return nil
	}
	log.Printf("Rebuilding search indexes")
	return h.searchIndexLifecycle.RebuildAllIndexes(ctx)
}

func (h *Handler) handleUpgradeIndex(ctx context.Context, task *model.Task) error {
	_ = task
	if h.searchIndexLifecycle == nil {
		log.Printf("UPGRADE_INDEX task accepted but search index lifecycle is not wired in task handler yet; skipping")
		return nil
	}
	log.Printf("Upgrading search indexes")
	return h.searchIndexLifecycle.InitializeIndexes(ctx)
}

func (h *Handler) handleRefreshBookMetadata(ctx context.Context, task *model.Task) error {
	if bookID, ok := task.Data["bookId"].(string); ok && strings.TrimSpace(bookID) != "" {
		log.Printf("Refreshing metadata for book: %s", bookID)
		return h.bookMetadataLifecycle.RefreshMetadata(ctx, bookID, nil)
	}

	if libID, ok := task.Data["libraryId"].(string); ok && strings.TrimSpace(libID) != "" {
		log.Printf("Refreshing metadata for all books in library: %s", libID)
		books, err := h.bookService.FindAllByLibraryID(ctx, libID)
		if err != nil {
			return err
		}

		if h.taskService != nil {
			return h.enqueueBookMetadataRefreshTasks(ctx, libID, books)
		}

		log.Printf("Task service not available; refreshing library metadata inline for compatibility")
		return h.refreshBooksMetadataInline(ctx, books)
	}

	return nil
}

func (h *Handler) enqueueBookMetadataRefreshTasks(ctx context.Context, libraryID string, books []*model.Book) error {
	for _, book := range books {
		if book == nil || strings.TrimSpace(book.ID) == "" {
			continue
		}
		if _, err := h.taskService.CreateTask(ctx, model.TaskTypeRefreshBookMetadata, map[string]interface{}{
			"libraryId": libraryID,
			"bookId":    book.ID,
		}); err != nil {
			return fmt.Errorf("create refresh book metadata task for book %s: %w", book.ID, err)
		}
	}
	return nil
}

func (h *Handler) refreshBooksMetadataInline(ctx context.Context, books []*model.Book) error {
	if h.bookMetadataLifecycle == nil {
		return fmt.Errorf("book metadata lifecycle not available")
	}
	for _, book := range books {
		if book == nil || strings.TrimSpace(book.ID) == "" {
			continue
		}
		if err := h.bookMetadataLifecycle.RefreshMetadata(ctx, book.ID, nil); err != nil {
			log.Printf("Failed to refresh metadata for book %s: %v", book.ID, err)
		}
	}
	return nil
}

func (h *Handler) handleRefreshSeriesMetadata(ctx context.Context, task *model.Task) error {
	if h.seriesRefreshIntent == nil || h.seriesRefreshWriter == nil || h.seriesMetadataLifecycle == nil {
		return fmt.Errorf("series metadata durable refresh not available")
	}
	if libID, ok := task.Data["libraryId"].(string); ok {
		return h.requestLibrarySeriesMetadataRefresh(ctx, libID)
	}

	seriesID, ok := task.Data["seriesId"].(string)
	if !ok || strings.TrimSpace(seriesID) == "" {
		return fmt.Errorf("missing seriesId in series metadata refresh task")
	}
	if task.UniqueID == "" {
		_, err := h.seriesRefreshIntent.MarkDirty(ctx, seriesID)
		return err
	}
	return h.runManagedSeriesMetadataRefresh(ctx, task, seriesID)
}

func (h *Handler) requestLibrarySeriesMetadataRefresh(ctx context.Context, libraryID string) error {
	// Legacy library tasks are requests only. The coordinator creates fenced
	// per-series execution tasks from the durable intent rows.
	seriesList, err := h.seriesService.FindAllByLibraryID(ctx, libraryID)
	if err != nil {
		return err
	}
	for _, series := range seriesList {
		if _, err := h.seriesRefreshIntent.MarkDirty(ctx, series.ID); err != nil {
			return fmt.Errorf("request metadata refresh for series %s: %w", series.ID, err)
		}
	}
	return nil
}

func (h *Handler) runManagedSeriesMetadataRefresh(ctx context.Context, task *model.Task, seriesID string) error {
	intent, err := h.seriesRefreshIntent.FindBySeriesID(ctx, seriesID)
	if err != nil || intent == nil {
		return err
	}
	if intent.DesiredGeneration <= intent.AppliedGeneration {
		return nil
	}
	computed, err := h.seriesMetadataLifecycle.ComputeRefresh(ctx, seriesID)
	if err != nil {
		return err
	}
	applied, changed, err := h.seriesRefreshWriter.Apply(ctx, task.Lease(), seriesID,
		intent.DesiredGeneration, computed.Aggregation, computed.Patches, computed.Collections)
	if err != nil {
		return err
	}
	if applied && changed {
		h.seriesMetadataLifecycle.PublishRefreshResult(ctx, computed.Series)
	}
	return nil
}

func (h *Handler) handleRefreshBookLocalArtwork(ctx context.Context, task *model.Task) error {
	if libID, ok := task.Data["libraryId"].(string); ok {
		log.Printf("Refreshing local artwork for all books in library: %s", libID)
		books, err := h.bookService.FindAllByLibraryID(ctx, libID)
		if err != nil {
			return err
		}

		// 刷新书籍封面并更新数据库
		// 流程与 scanner_service.go 中的处理逻辑一致：
		// 1. 调用 RefreshBookArtwork 检测本地封面
		// 2. 如果找到封面，调用 CreateBookThumbnail 创建缩略图信息
		// 3. 调用 ThumbnailService.AddBookThumbnailSidecar 保存到数据库
		if h.localArtworkLifecycle == nil || h.thumbnailService == nil {
			log.Printf("LocalArtworkLifecycle or ThumbnailService not initialized, skipping artwork refresh")
			return nil
		}

		for _, book := range books {
			result, err := h.localArtworkLifecycle.RefreshBookArtwork(*book)
			if err != nil {
				log.Printf("Failed to refresh artwork for book %s: %v", book.ID, err)
				continue
			}
			if result.Found {
				thumbnail, err := h.localArtworkLifecycle.CreateBookThumbnail(*book, result.ArtworkPath)
				if err != nil {
					log.Printf("Failed to create thumbnail for book %s: %v", book.ID, err)
					continue
				}
				if err := h.thumbnailService.AddBookThumbnailSidecar(ctx, thumbnail); err != nil {
					log.Printf("Failed to save thumbnail for book %s: %v", book.ID, err)
				}
			}
		}
		return nil
	}
	return nil
}

func (h *Handler) handleEmptyTrash(ctx context.Context, task *model.Task) error {
	onlySoftDeleted := false
	if raw, exists := task.Data["onlySoftDeleted"]; exists {
		value, ok := raw.(bool)
		if !ok {
			return fmt.Errorf("invalid onlySoftDeleted in task data: expected boolean")
		}
		onlySoftDeleted = value
	}
	libID, ok := task.Data["libraryId"].(string)
	if !ok {
		return nil
	}
	if h.libraryService == nil {
		return fmt.Errorf("library service is required for empty trash")
	}
	if onlySoftDeleted {
		limited, ok := h.libraryService.(service.LibrarySoftDeletedTrashService)
		if !ok {
			return fmt.Errorf("library service does not support soft-deleted-only trash cleanup")
		}
		log.Printf("Executing soft-deleted-only EmptyTrash for library: %s", libID)
		return limited.EmptySoftDeletedTrashAction(ctx, libID)
	}
	log.Printf("Executing EmptyTrash for library: %s", libID)
	return h.libraryService.EmptyTrashAction(ctx, libID)
}

func (h *Handler) handleCleanSinglePageBooks(ctx context.Context, task *model.Task) error {
	if libID, ok := task.Data["libraryId"].(string); ok {
		log.Printf("Executing CleanSinglePageBooks for library: %s", libID)
		return h.libraryService.CleanSinglePageBooksAction(ctx, libID)
	}
	return nil
}

func (h *Handler) handleDeleteSeries(ctx context.Context, task *model.Task) error {
	seriesID, ok := task.Data["seriesId"].(string)
	if !ok || seriesID == "" {
		return fmt.Errorf("missing or invalid seriesId in task data")
	}

	log.Printf("Deleting series files for: %s", seriesID)
	if err := h.seriesService.DeleteFiles(ctx, seriesID); err != nil {
		log.Printf("Failed to delete series files for %s: %v", seriesID, err)
		return err
	}

	log.Printf("Series files deleted for: %s", seriesID)
	return nil
}

func (h *Handler) handleConvertBook(ctx context.Context, task *model.Task) error {
	bookID, ok := task.Data["bookId"].(string)
	if !ok || bookID == "" {
		return fmt.Errorf("missing or invalid bookId in task data")
	}
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("convert book %s: %w", bookID, err)
	}

	book, err := h.bookService.FindByID(ctx, bookID)
	if err != nil {
		log.Printf("Failed to find book %s to convert: %v", bookID, err)
		return err
	}
	if book == nil {
		return model.ErrBookNotFound
	}
	if h.bookConverter == nil {
		return fmt.Errorf("bookConverter not available")
	}

	log.Printf("Converting book: %s (%s)", book.ID, book.URL)
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("convert book %s: %w", book.ID, err)
	}

	outputDir := filepath.Dir(book.URL)
	result, err := h.bookConverter.ConvertToZip(book.URL, outputDir)
	if err != nil {
		return fmt.Errorf("convert book %s: %w", book.ID, err)
	}
	return h.completeBookConversion(ctx, book, result)
}

func (h *Handler) completeBookConversion(ctx context.Context, book *model.Book, result *service.ConversionResult) error {
	if result == nil {
		return fmt.Errorf("convert book %s: missing conversion result", book.ID)
	}
	if result.Error != nil {
		return fmt.Errorf("convert book %s: %w", book.ID, result.Error)
	}
	if !result.Success {
		return fmt.Errorf("convert book %s: conversion did not succeed", book.ID)
	}
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("convert book %s: %w", book.ID, err)
	}

	fileInfo, err := validateConvertedBookOutput(result.OutputPath)
	if err != nil {
		return fmt.Errorf("validate converted book %s: %w", book.ID, err)
	}
	sourcePath := book.URL
	if filepath.Clean(sourcePath) == filepath.Clean(result.OutputPath) {
		return nil
	}
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("persist converted book %s: %w", book.ID, err)
	}

	updatedBook := *book
	updatedBook.URL = result.OutputPath
	updatedBook.FileSize = fileInfo.Size()
	updatedBook.FileLastModified = fileInfo.ModTime()
	if err := h.bookService.Update(ctx, &updatedBook); err != nil {
		return fmt.Errorf("persist converted book %s; source %s and output %s retained: %w", book.ID, sourcePath, result.OutputPath, err)
	}

	// Persistence is confirmed; cancellation or cleanup errors still retain both files.
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("converted book %s persisted at %s; source %s retained, manual cleanup required: %w", book.ID, result.OutputPath, sourcePath, err)
	}
	if err := os.Remove(sourcePath); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("converted book %s persisted at %s; remove source %s, manual cleanup required: %w", book.ID, result.OutputPath, sourcePath, err)
	}

	log.Printf("Book converted and persisted: %s (%s -> %s)", book.ID, sourcePath, result.OutputPath)
	return nil
}

func validateConvertedBookOutput(path string) (os.FileInfo, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("stat output %s: %w", path, err)
	}
	if !info.Mode().IsRegular() || info.Size() == 0 {
		return nil, fmt.Errorf("output %s is not a nonempty regular file", path)
	}

	reader, err := zip.OpenReader(path)
	if reader != nil {
		err = errors.Join(err, reader.Close())
	}
	if err != nil {
		return nil, fmt.Errorf("read output zip directory %s: %w", path, err)
	}
	for _, entry := range reader.File {
		if !entry.FileInfo().IsDir() {
			return info, nil
		}
	}
	return nil, fmt.Errorf("output zip %s contains no files", path)
}
