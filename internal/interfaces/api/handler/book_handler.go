package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/domain/service"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/observability"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/sse"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/dto"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/middleware"
	"github.com/ha1baraOnly/komga-next/pkg/utils"
)

// BookHandler 书籍处理器
type BookHandler struct {
	bookService            service.BookService
	mediaService           service.MediaService
	userService            service.UserService
	seriesService          service.SeriesService
	thumbnailService       service.ThumbnailService
	pageThumbnailProcessor service.ThumbnailImageProcessor
	progressService        service.ReadProgressService
	sseBroker              *sse.Broker
	taskRepo               repository.TaskRepository
	bookDtoRepo            repository.BookDtoRepository
	readListRepo           repository.ReadListRepository
	metricsProvider        *observability.MetricsProvider
}

// BookHandlerOption 可选依赖
type BookHandlerOption func(*BookHandler)

func WithPageThumbnailProcessor(processor service.ThumbnailImageProcessor) BookHandlerOption {
	return func(h *BookHandler) { h.pageThumbnailProcessor = processor }
}

// WithThumbnailService 注入缩略图服务
func WithThumbnailService(s service.ThumbnailService) BookHandlerOption {
	return func(h *BookHandler) {
		h.thumbnailService = s
	}
}

// WithMediaService 注入媒体服务
func WithMediaService(s service.MediaService) BookHandlerOption {
	return func(h *BookHandler) {
		h.mediaService = s
	}
}

// WithProgressService 注入阅读进度服务
func WithProgressService(s service.ReadProgressService) BookHandlerOption {
	return func(h *BookHandler) {
		h.progressService = s
	}
}

// WithSSEBroker 注入SSE广播服务
func WithSSEBroker(broker *sse.Broker) BookHandlerOption {
	return func(h *BookHandler) {
		h.sseBroker = broker
	}
}

// WithTaskRepo 注入任务仓库
func WithTaskRepo(repo repository.TaskRepository) BookHandlerOption {
	return func(h *BookHandler) {
		h.taskRepo = repo
	}
}

// WithSeriesService 注入系列服务
func WithSeriesService(s service.SeriesService) BookHandlerOption {
	return func(h *BookHandler) {
		h.seriesService = s
	}
}

// WithBookUserService 注入用户服务
func WithBookUserService(s service.UserService) BookHandlerOption {
	return func(h *BookHandler) {
		h.userService = s
	}
}

// WithBookDtoRepo 注入书籍 DTO 仓库
func WithBookDtoRepo(repo repository.BookDtoRepository) BookHandlerOption {
	return func(h *BookHandler) {
		h.bookDtoRepo = repo
	}
}

// WithReadListRepo 注入阅读列表仓库
func WithReadListRepo(repo repository.ReadListRepository) BookHandlerOption {
	return func(h *BookHandler) {
		h.readListRepo = repo
	}
}

// WithMetricsProvider 注入指标提供者
func WithMetricsProvider(provider *observability.MetricsProvider) BookHandlerOption {
	return func(h *BookHandler) {
		h.metricsProvider = provider
	}
}

// NewBookHandler 创建书籍处理器
func NewBookHandler(bookService service.BookService, opts ...interface{}) *BookHandler {
	handler := &BookHandler{
		bookService: bookService,
	}
	// 支持旧的可变参数形式 (ThumbnailService...)
	for _, opt := range opts {
		switch v := opt.(type) {
		case service.ThumbnailService:
			handler.thumbnailService = v
		case BookHandlerOption:
			v(handler)
		}
	}
	return handler
}

// RegisterRoutes 注册路由
func (h *BookHandler) RegisterRoutes(router *gin.RouterGroup) {
	group := router.Group("/books")
	{
		group.GET("", h.GetAll)
		group.POST("/list", h.GetAllPost)
		group.POST("/purge-errors", middleware.RequireRole("ADMIN"), h.PurgeErrors)
		group.GET("/latest", h.GetLatest)
		group.GET("/ondeck", h.GetOnDeck)
		group.GET("/duplicates", h.GetDuplicates)
		group.POST("/import", middleware.RequireRole("ADMIN"), h.ImportBook)
		group.PATCH("/metadata", middleware.RequireRole("ADMIN"), h.BatchUpdateMetadata)
		group.PATCH("/thumbnails", middleware.RequireRole("ADMIN"), h.BatchUpdateThumbnails)
		group.PUT("/thumbnails", middleware.RequireRole("ADMIN"), h.BatchUpdateThumbnailsPut)
		group.GET("/:id", h.GetByID)
		group.PATCH("/:id", h.Update)
		group.DELETE("/:id", h.Delete)
		group.POST("/:id/analyze", middleware.RequireRole("ADMIN"), h.Analyze)
		group.GET("/:id/file", middleware.RequireRole("FILE_DOWNLOAD"), h.GetFile)
		group.DELETE("/:id/file", middleware.RequireRole("ADMIN"), h.DeleteFile)
		group.GET("/:id/file/*path", middleware.RequireRole("FILE_DOWNLOAD"), h.GetFileWithPath)
		group.GET("/:id/metadata", h.GetMetadata)
		group.PATCH("/:id/metadata", middleware.RequireRole("ADMIN"), h.UpdateMetadata)
		group.POST("/:id/metadata/refresh", middleware.RequireRole("ADMIN"), h.RefreshMetadata)
		group.GET("/:id/pages", h.GetPages)
		group.GET("/:id/pages/:pageNumber", middleware.RequireRole("PAGE_STREAMING"), h.GetPage)
		group.GET("/:id/pages/:pageNumber/raw", middleware.RequireRole("PAGE_STREAMING"), h.GetPageRaw)
		group.GET("/:id/pages/:pageNumber/thumbnail", h.GetPageThumbnail)
		group.GET("/:id/thumbnail", h.GetThumbnail)
		group.PUT("/:id/thumbnail", middleware.RequireRole("ADMIN"), h.PutThumbnail)
		group.POST("/:id/thumbnails", middleware.RequireRole("ADMIN"), h.UploadThumbnail)
		group.DELETE("/:id/thumbnail", middleware.RequireRole("ADMIN"), h.DeleteThumbnail)
		group.GET("/:id/thumbnails", h.GetThumbnails)
		group.GET("/:id/thumbnails/:thumbnailId", h.GetThumbnailByID)
		group.DELETE("/:id/thumbnails/:thumbnailId", middleware.RequireRole("ADMIN"), h.DeleteThumbnailByID)
		group.PUT("/:id/thumbnails/:thumbnailId/selected", middleware.RequireRole("ADMIN"), h.SetThumbnailSelected)
		group.GET("/:id/read-progress", h.GetReadProgress)
		group.GET("/:id/read-progress/state", h.GetReadProgressState)
		group.PATCH("/:id/read-progress", h.UpdateReadProgress)
		group.DELETE("/:id/read-progress", h.DeleteReadProgress)
		group.GET("/:id/progression", h.GetProgression)
		group.PUT("/:id/progression", h.UpdateProgression)
		group.GET("/:id/manifest", h.GetManifest)
		group.GET("/:id/manifest/divina", h.GetDivinaManifest)
		group.GET("/:id/manifest/epub", h.GetEpubManifest)
		group.GET("/:id/manifest/pdf", h.GetPdfManifest)
		group.GET("/:id/resource/*resource", h.GetResource)
		group.GET("/:id/next", h.GetNextBook)
		group.POST("/:id/next", h.GetNextBook)
		group.GET("/:id/previous", h.GetPreviousBook)
		group.GET("/:id/readlists", h.GetBookReadLists)
		group.GET("/:id/positions", h.GetPositions)
	}
}

// GetAll 获取书籍列表
// @Summary 获取书籍列表
// @Tags Books
// @Produce json
// @Param page query int false "Page number (0-based)"
// @Param size query int false "Page size"
// @Param sort query []string false "Sort clauses"
// @Param unpaged query bool false "Return all results without pagination"
// @Success 200 {object} dto.PageResponse[dto.BookDTO]
// @Failure 500 {object} middleware.ErrorResponse
// @Router /api/v1/books [get]
func (h *BookHandler) GetAll(c *gin.Context) {
	page, size := middleware.GetPageRequest(c)

	// Handle Sort from query
	sortParams := c.QueryArray("sort")
	log.Printf("[DEBUG] GetAll Books: sortParams=%+v", sortParams)
	var sorts []model.Sort
	for _, s := range sortParams {
		parts := strings.Split(s, ",")
		property := parts[0]
		direction := "ASC"
		if len(parts) > 1 {
			if strings.ToUpper(parts[1]) == "DESC" {
				direction = "DESC"
			}
		}
		log.Printf("[DEBUG] GetAll Books: parsed sort property=%s, direction=%s", property, direction)
		sorts = append(sorts, model.Sort{Property: property, Direction: direction})
	}
	// Check for unpaged
	unpaged := c.Query("unpaged") == "true"
	if unpaged {
		page = -1
		size = -1
	}

	pageable := model.NewPageable(page, size, sorts...)

	query := model.SearchQuery{}

	books, total, err := h.bookService.Search(c.Request.Context(), query, pageable)
	if err != nil {
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}

	dtos := dto.ToBookDTOList(books)
	if len(dtos) > 0 {
		b := dtos[0]
		// DEBUG LIST LOG
		log.Printf("[DEBUG] GetAll FirstBook ID=%s, MediaStatus=%s, Profile=%s, Divina=%v",
			b.ID, b.Media.Status, b.Media.MediaProfile, b.Media.EpubDivinaCompatible)
	}

	c.JSON(http.StatusOK, dto.NewPageResponse(dtos, total, page, size))
}

// GetAllPost 获取书籍列表 (POST)
// @Summary 搜索书籍列表
// @Tags Books
// @Accept json
// @Produce json
// @Param request body dto.BookSearchRequest true "Book search request"
// @Success 200 {object} dto.PageResponse[dto.BookDTO]
// @Failure 400 {object} middleware.ErrorResponse
// @Failure 500 {object} middleware.ErrorResponse
// @Router /api/v1/books/list [post]
func (h *BookHandler) GetAllPost(c *gin.Context) {
	req, err := bindBookSearchRequest(c)
	if err != nil {
		middleware.AbortWithError(c, http.StatusBadRequest, err.Error())
		return
	}

	logBookSearchConditionDebug(req)

	mergeBookSearchQueryParams(c, &req)

	page, size := resolveBookSearchPagination(req.Page, req.Size, req.Unpaged)
	sorts := parseBookSearchSorts(req.Sort, req.FullTextSearch)
	pageable := model.NewPageable(page, size, sorts...)
	typedCondition := buildBookSearchCondition(req)

	userID := middleware.GetUserID(c)
	isAdmin := middleware.IsAdmin(c)

	if h.bookDtoRepo != nil {
		h.respondWithBookDtoRepo(c, req, typedCondition, pageable, page, size, userID, isAdmin)
		return
	}

	query := buildBookSearchQuery(req)
	h.respondWithBookService(c, query, pageable, page, size, isAdmin)
}

func bindBookSearchRequest(c *gin.Context) (dto.BookSearchRequest, error) {
	var req dto.BookSearchRequest
	if err := c.ShouldBindJSON(&req); err != nil && err.Error() != "EOF" {
		return dto.BookSearchRequest{}, err
	}
	return req, nil
}

func logBookSearchConditionDebug(req dto.BookSearchRequest) {
	log.Printf("[DEBUG] GetAllPost Books: req.Condition=%+v", req.Condition)
	if req.Condition != nil && req.Condition.Condition != nil {
		log.Printf("[DEBUG] GetAllPost Books: Condition type=%T, value=%+v", req.Condition.Condition, req.Condition.Condition)
	}
}

func mergeBookSearchQueryParams(c *gin.Context, req *dto.BookSearchRequest) {
	if req.Page == 0 && c.Query("page") != "" {
		req.Page, _ = strconv.Atoi(c.Query("page"))
	}
	if req.Size == 0 && c.Query("size") != "" {
		req.Size, _ = strconv.Atoi(c.Query("size"))
	}
	if len(req.Sort) == 0 {
		req.Sort = c.QueryArray("sort")
	}
	if !req.Unpaged && c.Query("unpaged") == "true" {
		req.Unpaged = true
	}
	if len(req.LibraryIDs) == 0 {
		req.LibraryIDs = normalizeRequestedLibraryIDs(c.QueryArray("library_id"))
	}
}

func resolveBookSearchPagination(page, size int, unpaged bool) (int, int) {
	if unpaged {
		return -1, -1
	}
	if page < 0 {
		page = 0
	}
	if size <= 0 {
		size = 20
	}
	return page, size
}

func parseBookSearchSorts(rawSort []string, fullTextSearch string) []model.Sort {
	log.Printf("[DEBUG] GetAllPost: req.Sort(raw)=%+v", rawSort)
	sorts := make([]model.Sort, 0, len(rawSort))
	hasSortParam := len(rawSort) > 0
	for _, sortItem := range rawSort {
		properties, direction := parseSpringSortItem(sortItem)
		for _, property := range properties {
			property = strings.TrimSpace(property)
			if property == "" {
				continue
			}
			log.Printf("[DEBUG] GetAllPost: parsing sort property=%s, direction=%s", property, direction)
			sorts = append(sorts, model.Sort{Property: property, Direction: direction})
		}
	}
	if !hasSortParam && fullTextSearch != "" {
		return []model.Sort{{Property: "relevance", Direction: "ASC"}}
	}
	return sorts
}

func parseSpringSortItem(raw string) ([]string, string) {
	parts := strings.Split(raw, ",")
	direction := "ASC"
	properties := parts
	if len(parts) > 1 {
		last := strings.ToUpper(parts[len(parts)-1])
		if last == "ASC" || last == "DESC" {
			direction = last
			properties = parts[:len(parts)-1]
		}
	}
	return properties, direction
}

func buildBookSearchQuery(req dto.BookSearchRequest) model.SearchQuery {
	query := model.SearchQuery{}

	if req.Condition != nil {
		if converted := req.Condition.ToSearchQuery(); converted != nil {
			query.AllOf = append(query.AllOf, converted.AllOf...)
			query.AnyOf = append(query.AnyOf, converted.AnyOf...)
		}
	}

	appendQueryValues := func(condType model.SearchConditionType, values []string) {
		if len(values) == 0 {
			return
		}
		query.AllOf = append(query.AllOf, model.NewSearchConditionWithValues(condType, model.SearchOperatorIs, toInterfaceSlice(values)...))
	}

	appendQueryValues(model.SearchConditionLibraryID, req.LibraryIDs)
	appendQueryValues(model.SearchConditionSeriesID, req.SeriesIDs)
	appendQueryValues(model.SearchConditionMediaStatus, req.Status)
	appendQueryValues(model.SearchConditionReadStatus, req.ReadStatus)
	appendQueryValues(model.SearchConditionTag, req.Tags)
	appendQueryValues(model.SearchConditionAuthor, req.Authors)

	if req.SearchTerm != "" {
		query.AllOf = append(query.AllOf, model.NewSearchCondition(model.SearchConditionTitle, model.SearchOperatorContains, req.SearchTerm))
	}
	if req.FullTextSearch != "" {
		query.AllOf = append(query.AllOf, model.NewSearchCondition(model.SearchConditionAny, model.SearchOperatorContains, req.FullTextSearch))
	}

	return query
}

func buildBookSearchCondition(req dto.BookSearchRequest) model.BookCond {
	var all []model.BookCond

	if req.Condition != nil && req.Condition.Condition != nil {
		all = append(all, req.Condition.ToModel())
	}
	if cond := buildAnyBookConditions(req.LibraryIDs, func(v string) model.BookCond {
		return &model.LibraryIdCondition{Operator: model.EqualityOp[string]{Operator: model.OpIs, Value: v}}
	}); cond != nil {
		all = append(all, cond)
	}
	if cond := buildAnyBookConditions(req.SeriesIDs, func(v string) model.BookCond {
		return &model.SeriesIdCondition{Operator: model.EqualityOp[string]{Operator: model.OpIs, Value: v}}
	}); cond != nil {
		all = append(all, cond)
	}
	if cond := buildAnyBookConditions(req.Status, func(v string) model.BookCond {
		return &model.MediaStatusCondition{Operator: model.EqualityOp[model.MediaStatus]{Operator: model.OpIs, Value: model.MediaStatus(strings.ToUpper(v))}}
	}); cond != nil {
		all = append(all, cond)
	}
	if cond := buildAnyBookConditions(req.ReadStatus, func(v string) model.BookCond {
		return &model.ReadStatusCondition{Operator: model.EqualityOp[model.ReadStatus]{Operator: model.OpIs, Value: model.ReadStatus(strings.ToUpper(v))}}
	}); cond != nil {
		all = append(all, cond)
	}
	if cond := buildAnyBookConditions(req.Tags, func(v string) model.BookCond {
		tag := v
		return &model.TagCondition{Operator: model.EqualityNullableOp[string]{Operator: model.OpIs, Value: &tag}}
	}); cond != nil {
		all = append(all, cond)
	}
	if cond := buildAnyBookConditions(req.Authors, func(v string) model.BookCond {
		name := v
		return &model.AuthorCondition{Operator: model.EqualityOp[model.AuthorMatch]{
			Operator: model.OpIs,
			Value:    model.AuthorMatch{Name: &name},
		}}
	}); cond != nil {
		all = append(all, cond)
	}
	if req.SearchTerm != "" {
		all = append(all, &model.TitleCondition{
			Operator: model.StringOp{
				Operator: model.OpContains,
				Value:    req.SearchTerm,
			},
		})
	}

	return collapseBookAllOf(all)
}

func buildAnyBookConditions(values []string, build func(string) model.BookCond) model.BookCond {
	conditions := make([]model.BookCond, 0, len(values))
	for _, value := range values {
		trimmed := strings.TrimSpace(value)
		if trimmed == "" {
			continue
		}
		conditions = append(conditions, build(trimmed))
	}
	if len(conditions) == 0 {
		return nil
	}
	if len(conditions) == 1 {
		return conditions[0]
	}
	return &model.BookAnyOf{Conditions: conditions}
}

func collapseBookAllOf(conditions []model.BookCond) model.BookCond {
	filtered := make([]model.BookCond, 0, len(conditions))
	for _, condition := range conditions {
		if condition != nil {
			filtered = append(filtered, condition)
		}
	}
	if len(filtered) == 0 {
		return nil
	}
	if len(filtered) == 1 {
		return filtered[0]
	}
	return &model.BookAllOf{Conditions: filtered}
}

func (h *BookHandler) respondWithBookDtoRepo(
	c *gin.Context,
	req dto.BookSearchRequest,
	condition model.BookCond,
	pageable model.Pageable,
	page, size int,
	userID string,
	isAdmin bool,
) {
	bookSearch := model.BookSearch{
		BookCondition:  condition,
		FullTextSearch: req.FullTextSearch,
	}
	searchCtx, err := buildSearchContextForUser(c.Request.Context(), h.userService, userID, req.LibraryIDs)
	if err != nil {
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}

	result, err := h.bookDtoRepo.FindAllWithSearch(c.Request.Context(), bookSearch, searchCtx, pageable)
	if err != nil {
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}

	log.Printf("[DEBUG] GetAllPost (BookDtoRepo): pageable.Sort=%+v, total=%d", pageable.Sort, result.TotalElements)

	dtos := dto.ToBookDTOListFromRepository(result.Content)
	restrictBookDTOURLs(dtos, !isAdmin)
	c.JSON(http.StatusOK, dto.NewPageResponse(dtos, result.TotalElements, page, size))
}

func (h *BookHandler) respondWithBookService(
	c *gin.Context,
	query model.SearchQuery,
	pageable model.Pageable,
	page, size int,
	isAdmin bool,
) {
	books, total, err := h.bookService.Search(c.Request.Context(), query, pageable)
	if err != nil {
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}

	log.Printf("[DEBUG] GetAllPost (fallback): pageable.Sort=%+v", pageable.Sort)
	for i, b := range books {
		numberSort := float64(0)
		if b.Metadata != nil {
			numberSort = b.Metadata.NumberSort
		}
		log.Printf("[DEBUG] GetAllPost: Result[%d] ID=%s, NumberSort=%f", i, b.ID, numberSort)
	}

	dtos := dto.ToBookDTOList(books)
	restrictBookDTOURLs(dtos, !isAdmin)
	c.JSON(http.StatusOK, dto.NewPageResponse(dtos, total, page, size))
}

func restrictBookDTOURLs(dtos []dto.BookDTO, restrict bool) {
	for i := range dtos {
		dtos[i] = dtos[i].RestrictUrl(restrict)
	}
}

// 辅助函数: string slice 转 interface slice
func toInterfaceSlice(slice []string) []interface{} {
	result := make([]interface{}, len(slice))
	for i, v := range slice {
		result[i] = v
	}
	return result
}

// GetLatest 获取最新书籍
// @Summary 获取最新书籍
// @Tags Books
// @Produce json
// @Param page query int false "Page number (0-based)"
// @Param size query int false "Page size"
// @Success 200 {object} dto.PageResponse[dto.BookDTO]
// @Failure 500 {object} middleware.ErrorResponse
// @Router /api/v1/books/latest [get]
func (h *BookHandler) GetLatest(c *gin.Context) {
	page, size := middleware.GetPageRequest(c)
	query := model.SearchQuery{}

	// 按创建日期降序排序
	pageable := model.NewPageable(page, size, model.Sort{Property: "createdDate", Direction: "DESC"})

	books, total, err := h.bookService.Search(c.Request.Context(), query, pageable)
	if err != nil {
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}

	c.JSON(http.StatusOK, dto.NewPageResponse(dto.ToBookDTOList(books), total, page, size))
}

// GetOnDeck 获取待阅读书籍
// @Summary 获取待阅读书籍
// @Tags Books
// @Produce json
// @Param page query int false "Page number"
// @Param page query int false "Page number (0-based)"
// @Param size query int false "Page size"
// @Param library_id query []string false "Library IDs"
// @Success 200 {object} dto.PageResponse[dto.BookDTO]
// @Router /api/v1/books/ondeck [get]
func (h *BookHandler) GetOnDeck(c *gin.Context) {
	searchCtx, ok := requireSearchContext(c, h.userService, c.QueryArray("library_id"))
	if !ok {
		return
	}
	scoped, ok := h.bookDtoRepo.(repository.BookOnDeckVisibilityRepository)
	if !ok {
		abortContentError(c, model.ErrAuthorizationUnavailable)
		return
	}
	page, size := middleware.GetPageRequest(c)

	books, err := scoped.FindAllOnDeckVisible(c.Request.Context(), searchCtx, model.NewPageable(page, size))
	if err != nil {
		abortContentError(c, err)
		return
	}

	c.JSON(http.StatusOK, dto.NewPageResponse(dto.ToBookDTOListFromRepository(books.Content), books.TotalElements, books.Number, books.Size))
}

// GetDuplicates 获取重复的书籍
// @Summary 获取重复的书籍
// @Tags Books
// @Produce json
// @Param page query int false "Page number"
// @Param size query int false "Page size"
// @Success 200 {object} dto.PageResponse[dto.BookDTO]
// @Router /api/v1/books/duplicates [get]
func (h *BookHandler) GetDuplicates(c *gin.Context) {
	page, size := middleware.GetPageRequest(c)
	userID := middleware.GetUserID(c)
	sorts := parseSortQueryParams(c.QueryArray("sort"))
	if len(sorts) == 0 {
		sorts = []model.Sort{
			{Property: "fileHash", Direction: "ASC"},
			{Property: "numberSort", Direction: "ASC"},
		}
	}
	pageable := model.NewPageable(page, size, sorts...)

	if h.bookDtoRepo != nil {
		duplicates, err := h.bookDtoRepo.FindAllDuplicates(c.Request.Context(), userID, pageable)
		if err != nil {
			middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
			return
		}
		c.JSON(http.StatusOK, dto.NewPageResponse(
			dto.ToBookDTOListFromRepository(duplicates.Content),
			duplicates.TotalElements,
			duplicates.Number,
			duplicates.Size,
		))
		return
	}

	if h.bookService == nil {
		middleware.AbortWithError(c, http.StatusInternalServerError, "Book service not configured")
		return
	}

	// 使用 Search 获取所有书籍（不分页）
	allBooks, _, err := h.bookService.Search(c.Request.Context(), model.SearchQuery{}, model.NewPageable(-1, -1, sorts...))
	if err != nil {
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}

	// 按文件哈希分组
	hashMap := make(map[string][]*model.Book)
	hashOrder := make([]string, 0)
	for _, book := range allBooks {
		if book.FileHash != "" {
			if _, exists := hashMap[book.FileHash]; !exists {
				hashOrder = append(hashOrder, book.FileHash)
			}
			hashMap[book.FileHash] = append(hashMap[book.FileHash], book)
		}
	}

	// 收集所有有重复的书籍
	var duplicates []*model.Book
	for _, hash := range hashOrder {
		books := hashMap[hash]
		if len(books) > 1 {
			duplicates = append(duplicates, books...)
		}
	}

	// 计算总数
	total := int64(len(duplicates))

	// 应用分页
	start := page * size
	end := start + size
	if start > len(duplicates) {
		start = len(duplicates)
	}
	if end > len(duplicates) {
		end = len(duplicates)
	}

	pagedDuplicates := duplicates[start:end]

	c.JSON(http.StatusOK, dto.NewPageResponse(dto.ToBookDTOList(pagedDuplicates), total, page, size))
}

func parseSortQueryParams(rawSort []string) []model.Sort {
	sorts := make([]model.Sort, 0, len(rawSort))
	for _, sortItem := range rawSort {
		properties, direction := parseSpringSortItem(sortItem)
		for _, property := range properties {
			property = strings.TrimSpace(property)
			if property == "" {
				continue
			}
			sorts = append(sorts, model.Sort{Property: property, Direction: direction})
		}
	}
	return sorts
}

// GetByID 获取指定书籍
// @Summary 获取指定书籍
// @Tags Books
// @Produce json
// @Param id path string true "Book ID"
// @Success 200 {object} dto.BookDTO
// @Failure 404 {object} middleware.ErrorResponse
// @Failure 500 {object} middleware.ErrorResponse
// @Router /api/v1/books/{id} [get]
func (h *BookHandler) GetByID(c *gin.Context) {
	id := c.Param("id")
	userID := middleware.GetUserID(c)

	book, err := h.bookService.FindByID(c.Request.Context(), id)
	if err != nil {
		if err == model.ErrBookNotFound {
			middleware.AbortWithError(c, http.StatusNotFound, "Book not found")
			return
		}
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}

	bookDTO := dto.ToBookDTO(book)

	// 查询并填充 SeriesTitle
	if h.seriesService != nil && book.SeriesID != "" {
		series, err := h.seriesService.FindByID(c.Request.Context(), book.SeriesID)
		if err == nil && series != nil {
			if series.Metadata != nil && series.Metadata.Title != "" {
				bookDTO.SeriesTitle = series.Metadata.Title
			} else {
				bookDTO.SeriesTitle = series.Name
			}
		}
	}

	// 查询并填充阅读进度
	if h.progressService != nil && userID != "" {
		progress, _ := h.progressService.GetProgress(c.Request.Context(), id, userID)
		if progress != nil {
			bookDTO.ReadProgress = &dto.ReadProgressDTO{
				Page:         progress.Page,
				Completed:    progress.Completed,
				ReadDate:     dto.UTCTime(progress.ReadDate),
				Created:      dto.UTCTime(progress.CreatedAt),
				LastModified: dto.UTCTime(progress.UpdatedAt),
				DeviceID:     progress.DeviceID,
				DeviceName:   progress.DeviceName,
			}
		}
	}

	// 调试：打印完整的 DTO JSON
	jsonBytes, _ := json.Marshal(bookDTO)
	log.Printf("DEBUG: BookDTO JSON: %s", string(jsonBytes))

	c.JSON(http.StatusOK, bookDTO)
}

// Update 更新书籍 (元数据)
// @Summary 更新书籍元数据
// @Tags Books
// @Accept json
// @Produce json
// @Param id path string true "Book ID"
// @Param request body dto.UpdateBookMetadataRequest true "Book metadata update"
// @Success 200 {object} dto.BookDTO
// @Failure 400 {object} middleware.ErrorResponse
// @Failure 500 {object} middleware.ErrorResponse
// @Router /api/v1/books/{id} [patch]
func (h *BookHandler) Update(c *gin.Context) {
	id := c.Param("id")
	var req dto.UpdateBookMetadataRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		log.Printf("[DEBUG] Update: JSON bind error: %v", err)
		middleware.AbortWithError(c, http.StatusBadRequest, err.Error())
		return
	}

	// 调试：打印接收到的请求内容
	reqBytes, _ := json.Marshal(req)
	log.Printf("[DEBUG] Update BookID=%s, Request: %s", id, string(reqBytes))

	patch := req.ToPatch()
	log.Printf("[DEBUG] Update: Patch created, Title=%v, TitleLock=%v", patch.Title, patch.TitleLock)

	if err := h.bookService.PatchMetadata(c.Request.Context(), id, patch); err != nil {
		log.Printf("[DEBUG] Update: PatchMetadata error: %v", err)
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}

	book, _ := h.bookService.FindByID(c.Request.Context(), id)
	dtoBook := dto.ToBookDTO(book)

	// DEBUG LOG
	log.Printf("[DEBUG] Update BookID=%s, MediaStatus=%s, MediaType=%s, Pages=%d, Profile=%s, Divina=%v",
		dtoBook.ID, dtoBook.Media.Status, dtoBook.Media.MediaType, dtoBook.Media.PagesCount,
		dtoBook.Media.MediaProfile, dtoBook.Media.EpubDivinaCompatible)

	// 发送 SSE 事件通知前端元数据变更
	if h.sseBroker != nil {
		// 使用 BookSseDto 格式: {bookId, seriesId, libraryId}
		event := sse.NewEvent(sse.EventTypeBookChanged, map[string]string{
			"bookId":    dtoBook.ID,
			"seriesId":  dtoBook.SeriesID,
			"libraryId": dtoBook.LibraryID,
		})
		h.sseBroker.Broadcast(event)
	}

	c.JSON(http.StatusOK, dtoBook)
}

// Delete 删除书籍
// @Summary 删除书籍
// @Tags Books
// @Param id path string true "Book ID"
// @Success 204
// @Failure 500 {object} middleware.ErrorResponse
// @Router /api/v1/books/{id} [delete]
func (h *BookHandler) Delete(c *gin.Context) {
	id := c.Param("id")
	if err := h.bookService.Delete(c.Request.Context(), id); err != nil {
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}

	// 手动广播 SSE 事件作为备份，以防 Service 层 EventBus 未能正确触发
	if h.sseBroker != nil {
		h.sseBroker.Broadcast(sse.NewEvent(sse.EventTypeBookDeleted, map[string]interface{}{
			"bookId": id,
		}))
	}

	c.Status(http.StatusNoContent)
}

// PurgeErrors creates a background task to purge all books whose media status is ERROR or UNSUPPORTED.
// @Summary Purge ERROR/UNSUPPORTED books
// @Tags Books
// @Accept json
// @Success 202
// @Failure 400 {object} middleware.ErrorResponse
// @Failure 500 {object} middleware.ErrorResponse
// @Router /api/v1/books/purge-errors [post]
func (h *BookHandler) PurgeErrors(c *gin.Context) {
	if h.taskRepo == nil {
		middleware.AbortWithError(c, http.StatusInternalServerError, "task repository not available")
		return
	}

	var req dto.PurgeErrorBooksRequest
	if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
		middleware.AbortWithError(c, http.StatusBadRequest, err.Error())
		return
	}

	task := &model.Task{
		Type:     model.TaskTypePurgeErrorBooks,
		Priority: model.TaskPriorityHighValue,
		Status:   model.TaskStatusPending,
		Data: map[string]interface{}{
			"libraryIds":  req.LibraryIDs,
			"deleteFiles": true,
		},
	}
	if err := h.taskRepo.Create(c.Request.Context(), task); err != nil {
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}

	c.Status(http.StatusAccepted)
}

// GetFile 下载书籍文件
// @Summary 下载书籍文件
// @Tags Books
// @Produce application/octet-stream
// @Param id path string true "Book ID"
// @Success 200 {file} binary
// @Failure 404 {object} middleware.ErrorResponse
// @Router /api/v1/books/{id}/file [get]
func (h *BookHandler) GetFile(c *gin.Context) {
	if _, ok := requireVisibleBook(c, h.userService, h.bookDtoRepo); !ok {
		return
	}
	id := c.Param("id")
	book, err := h.bookService.FindByID(c.Request.Context(), id)
	if err != nil {
		abortBookMediaError(c, err)
		return
	}
	media, err := h.bookService.GetMedia(c.Request.Context(), id)
	if err != nil {
		abortBookMediaError(c, err)
		return
	}
	contentType := "application/octet-stream"
	if media != nil && media.MediaType != "" {
		contentType = media.MediaType
	}
	file, err := os.Open(book.URL)
	if err != nil {
		abortBookMediaError(c, err)
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		abortBookMediaError(c, err)
		return
	}
	if !info.Mode().IsRegular() {
		middleware.AbortWithError(c, http.StatusNotFound, "Book file not found")
		return
	}
	fileName := filepath.Base(book.URL)
	c.Header("Content-Disposition", bookMediaDisposition("attachment", fileName))
	c.Header("Content-Type", contentType)
	setBookMediaCache(c, bookMediaETag(fmt.Sprintf("%s:file:%s:%d:%d", id, book.FileHash, info.Size(), info.ModTime().UnixNano())), info.ModTime())
	serveBookHTTPContent(c, fileName, info.ModTime(), file)
}

// GetMetadata 获取书籍元数据
// @Summary 获取书籍元数据
// @Tags Books
// @Produce json
// @Param id path string true "Book ID"
// @Success 200 {object} dto.BookMetadataDTO
// @Failure 404 {object} middleware.ErrorResponse
// @Failure 500 {object} middleware.ErrorResponse
// @Router /api/v1/books/{id}/metadata [get]
func (h *BookHandler) GetMetadata(c *gin.Context) {
	id := c.Param("id")
	metadata, err := h.bookService.GetMetadata(c.Request.Context(), id)
	if err != nil {
		if err == model.ErrBookNotFound {
			middleware.AbortWithError(c, http.StatusNotFound, "Book not found")
			return
		}
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}
	c.JSON(http.StatusOK, dto.ToBookMetadataDTO(metadata))
}

// UpdateMetadata 更新书籍元数据
// @Summary 更新书籍元数据
// @Tags Books
// @Accept json
// @Produce json
// @Param id path string true "Book ID"
// @Param request body dto.UpdateBookMetadataRequest true "Book metadata update"
// @Success 200 {object} dto.BookMetadataDTO
// @Failure 400 {object} middleware.ErrorResponse
// @Failure 500 {object} middleware.ErrorResponse
// @Router /api/v1/books/{id}/metadata [patch]
func (h *BookHandler) UpdateMetadata(c *gin.Context) {
	id := c.Param("id")
	log.Printf("[DEBUG] UpdateMetadata called for book ID=%s", id)

	var req dto.UpdateBookMetadataRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		log.Printf("[DEBUG] UpdateMetadata: JSON bind error: %v", err)
		middleware.AbortWithError(c, http.StatusBadRequest, err.Error())
		return
	}

	// 调试：打印接收到的请求内容
	reqBytes, _ := json.Marshal(req)
	log.Printf("[DEBUG] UpdateMetadata BookID=%s, Request: %s", id, string(reqBytes))

	patch := req.ToPatch()
	log.Printf("[DEBUG] UpdateMetadata: Patch created, Title=%v, Summary=%v", patch.Title, patch.Summary)

	if err := h.bookService.PatchMetadata(c.Request.Context(), id, patch); err != nil {
		log.Printf("[DEBUG] UpdateMetadata: PatchMetadata error: %v", err)
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}

	// Re-fetch to return updated
	updatedMeta, err := h.bookService.GetMetadata(c.Request.Context(), id)
	if err != nil {
		log.Printf("[DEBUG] UpdateMetadata: GetMetadata error: %v", err)
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}

	// 发送 SSE 事件通知前端元数据变更
	if h.sseBroker != nil {
		// 重新获取完整的书籍信息用于 SSE 通知
		book, _ := h.bookService.FindByID(c.Request.Context(), id)
		if book != nil {
			// 使用 BookSseDto 格式: {bookId, seriesId, libraryId}
			event := sse.NewEvent(sse.EventTypeBookChanged, map[string]string{
				"bookId":    book.ID,
				"seriesId":  book.SeriesID,
				"libraryId": book.LibraryID,
			})
			h.sseBroker.Broadcast(event)
		}
	}

	log.Printf("[DEBUG] UpdateMetadata success for book ID=%s, New Title=%s, NumberSort=%f", id, updatedMeta.Title, updatedMeta.NumberSort)
	c.JSON(http.StatusOK, dto.ToBookMetadataDTO(updatedMeta))
}

// GetPages 获取书籍页面列表
// @Summary 获取书籍页面列表
// @Tags Books
// @Produce json
// @Param id path string true "Book ID"
// @Success 200 {array} dto.PageDTO
// @Router /api/v1/books/{id}/pages [get]
func (h *BookHandler) GetPages(c *gin.Context) {
	if _, ok := requireVisibleBook(c, h.userService, h.bookDtoRepo); !ok {
		return
	}
	id := c.Param("id")
	_, err := h.bookService.FindByID(c.Request.Context(), id)
	if err != nil {
		if err == model.ErrBookNotFound {
			middleware.AbortWithError(c, http.StatusNotFound, "Book not found")
			return
		}
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}

	media, err := h.bookService.GetMedia(c.Request.Context(), id)
	if err != nil {
		log.Printf("[WARN] BookHandler.GetPages failed to load media, bookID=%s err=%v", id, err)
		middleware.AbortWithError(c, http.StatusInternalServerError, "Failed to load book pages")
		return
	}
	if media == nil {
		c.JSON(http.StatusOK, []dto.PageDTO{})
		return
	}

	h.ensurePageDimensions(c.Request.Context(), id, media)

	c.JSON(http.StatusOK, dto.ToPageDTOList(media.Pages))
}

// pagesMissingDimensions 检查是否存在未提取尺寸的图片页
func pagesMissingDimensions(pages model.MediaPages) bool {
	for _, page := range pages {
		if model.MediaType(page.MediaType).IsImage() && (page.Width <= 0 || page.Height <= 0) {
			return true
		}
	}
	return false
}

// ensurePageDimensions 懒惰回填:发现图片页缺尺寸时异步触发一次单本重分析,
// 避免为历史遗留数据全库重扫;每本每进程最多一次,重复触发开销为零。
func (h *BookHandler) ensurePageDimensions(ctx context.Context, bookID string, media *model.Media) {
	if h.mediaService == nil || media == nil {
		return
	}
	if pagesMissingDimensions(media.Pages) {
		h.mediaService.EnsurePageDimensions(ctx, bookID)
	}
}

// GetPage 获取书籍指定页面图片
// @Summary 获取书籍指定页面图片
// @Tags Books
// @Description Returns an authorized page with private conditional caching. PDF pages negotiate the Accept header unless contentNegotiation=false; raw pages have a separate endpoint.
// @Produce image/jpeg,image/png,image/webp,application/pdf
// @Param id path string true "Book ID"
// @Param pageNumber path int true "Page number (1-based unless zero_based=true)"
// @Param convert query string false "Convert the image representation" Enums(jpeg,png)
// @Param zero_based query bool false "Start page numbering at zero" default(false)
// @Param contentNegotiation query bool false "Allow PDF content negotiation using Accept; false always requests an image" default(true)
// @Param Accept header string false "Preferred page representation, including application/pdf or image/*"
// @Param Range header string false "Byte range of the selected representation"
// @Param If-Range header string false "Strong ETag of a generated representation; weak stream tags or dates fall back to the full response"
// @Param If-None-Match header string false "Representation ETag; takes precedence over If-Modified-Since"
// @Param If-Modified-Since header string false "Ignored for page images; use an ETag validator"
// @Param If-Match header string false "Strong representation ETag or existence wildcard"
// @Success 200 {file} binary
// @Success 206 {file} binary
// @Success 304
// @Failure 400 {object} middleware.ErrorResponse
// @Failure 412 {string} string "Representation precondition failed"
// @Failure 416 {string} string "Requested range not satisfiable"
// @Router /api/v1/books/{id}/pages/{pageNumber} [get]
func (h *BookHandler) GetPage(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	if _, ok := requireVisibleBook(c, h.userService, h.bookDtoRepo); !ok {
		return
	}
	h.servePageStream(c, "page")
}

type pageStreamRequest struct {
	bookID             string
	pageNumber         int
	pageIndex          int
	endpoint           string
	convertTo          string
	fileName           string
	pdfImage           bool
	contentNegotiation bool
}

func (h *BookHandler) servePageStream(c *gin.Context, endpoint string) {
	req, ok := h.parsePageStreamRequest(c, endpoint)
	if !ok {
		return
	}
	book, err := h.bookService.FindByID(c.Request.Context(), req.bookID)
	if err != nil {
		abortBookMediaError(c, err)
		return
	}

	media, mediaErr := h.bookService.GetMedia(c.Request.Context(), req.bookID)
	if mediaErr != nil {
		middleware.AbortWithError(c, http.StatusInternalServerError, "Failed to load book media")
		return
	}

	if !configureBookPageRequest(c, &req, book, media) {
		return
	}
	if h.tryServePDFPage(c, req, media) {
		return
	}

	h.serveImagePageStream(c, req)
}

func (h *BookHandler) parsePageStreamRequest(c *gin.Context, endpoint string) (pageStreamRequest, bool) {
	zeroBased, contentNegotiation := false, false
	if endpoint == "page" {
		var ok bool
		zeroBased, ok = parseBookPageBool(c, "zero_based", false)
		if !ok {
			return pageStreamRequest{}, false
		}
		contentNegotiation, ok = parseBookPageBool(c, "contentNegotiation", true)
		if !ok {
			return pageStreamRequest{}, false
		}
	}
	pageNumber, err := strconv.Atoi(c.Param("pageNumber"))
	if err != nil || pageNumber < 0 || (zeroBased && pageNumber == int(^uint(0)>>1)) {
		middleware.AbortWithError(c, http.StatusBadRequest, "Invalid page number")
		return pageStreamRequest{}, false
	}
	if zeroBased {
		pageNumber++
	}
	if pageNumber < 1 {
		middleware.AbortWithError(c, http.StatusBadRequest, "Invalid page number")
		return pageStreamRequest{}, false
	}

	convertTo := ""
	if endpoint != "raw" {
		convertTo = strings.ToLower(strings.TrimSpace(c.Query("convert")))
		if convertTo != "" && convertTo != "jpeg" && convertTo != "png" {
			middleware.AbortWithError(c, http.StatusBadRequest, "Invalid conversion format")
			return pageStreamRequest{}, false
		}
	}
	return pageStreamRequest{
		bookID:             c.Param("id"),
		pageNumber:         pageNumber,
		pageIndex:          pageNumber - 1,
		endpoint:           endpoint,
		convertTo:          convertTo,
		contentNegotiation: contentNegotiation,
	}, true
}

func (h *BookHandler) tryServePDFPage(c *gin.Context, req pageStreamRequest, media *model.Media) bool {
	if media == nil || !strings.EqualFold(media.MediaType, string(model.MediaTypePDF)) {
		return false
	}
	if req.pdfImage {
		h.servePDFPageAsImage(c, req)
		return true
	}
	h.servePDFPageContent(c, req)
	return true
}

func (h *BookHandler) servePDFPageAsImage(c *gin.Context, req pageStreamRequest) {
	renderFormat := resolvePDFRenderFormat(req.convertTo)
	start := time.Now()
	data, mediaType, imageErr := h.bookService.GetPageImageContent(c.Request.Context(), req.bookID, req.pageIndex, renderFormat)
	if imageErr != nil {
		abortBookMediaError(c, imageErr)
		return
	}

	mediaType = resolvePDFImageMediaType(mediaType, renderFormat)
	if req.endpoint == "thumbnail" {
		h.servePageThumbnailImage(c, req, data, mediaType, start)
		return
	}
	h.serveBookPageBytes(c, req, data, mediaType, start)
}

func resolvePDFRenderFormat(convertTo string) string {
	if convertTo == "" {
		return "jpeg"
	}
	return convertTo
}

func resolvePDFImageMediaType(mediaType, renderFormat string) string {
	if mediaType != "" {
		return mediaType
	}
	switch renderFormat {
	case "png":
		return "image/png"
	default:
		return "image/jpeg"
	}
}

func (h *BookHandler) servePDFPageContent(c *gin.Context, req pageStreamRequest) {
	start := time.Now()
	data, mediaType, contentErr := h.bookService.GetPageContent(c.Request.Context(), req.bookID, req.pageIndex)
	if contentErr != nil {
		abortBookMediaError(c, contentErr)
		return
	}
	if mediaType == "" {
		mediaType = string(model.MediaTypePDF)
	}

	h.serveBookPageBytes(c, req, data, mediaType, start)
}

func (h *BookHandler) serveImagePageStream(c *gin.Context, req pageStreamRequest) {
	start := time.Now()
	stream, mediaType, fileSize, err := h.bookService.GetPageStream(c.Request.Context(), req.bookID, req.pageIndex)
	if err != nil {
		abortBookMediaError(c, err)
		return
	}
	defer stream.Close()
	if entry, ok := stream.(interface{ ContentSize() int64 }); ok && entry.ContentSize() >= 0 {
		fileSize = entry.ContentSize()
	}

	if mediaType == "" {
		mediaType = "image/jpeg"
	}
	if req.endpoint == "thumbnail" {
		start := time.Now()
		data, err := io.ReadAll(stream)
		if err != nil {
			log.Printf("[ERROR] read page thumbnail failed: bookID=%s page=%d err=%v", req.bookID, req.pageNumber, err)
			middleware.AbortWithError(c, http.StatusInternalServerError, "Failed to read page thumbnail")
			return
		}
		h.servePageThumbnailImage(c, req, data, mediaType, start)
		return
	}

	if req.convertTo != "" {
		h.serveConvertedBookPage(c, req, stream, mediaType)
		return
	}
	if h.validatePageCache(c, req, pageStreamETag(req, mediaType, stream), start) {
		return
	}
	// Stream metadata tags are weak (or absent), so no If-Range can strongly
	// match them. Send the normal full stream without unnecessary temp spooling.
	if c.GetHeader("Range") != "" && c.GetHeader("If-Range") == "" {
		h.serveBookPageRange(c, req, stream, mediaType, fileSize)
		return
	}
	c.Header("Content-Type", mediaType)
	c.Header("Content-Disposition", bookMediaDisposition("inline", bookPageFileName(req, mediaType)))
	c.Header("Accept-Ranges", "bytes")
	if fileSize > 0 {
		c.Header("Content-Length", strconv.FormatInt(fileSize, 10))
	}
	c.Status(http.StatusOK)

	copyStart := time.Now()
	written, copyErr := copyPageStream(c.Writer, bookMediaContextReader{c.Request.Context(), stream}, fileSize)
	duration := time.Since(copyStart)

	result := h.resolvePageStreamCopyResult(c, copyErr, req, mediaType, written)
	h.recordBookPageStreamMetrics(c.Request.Context(), req.endpoint, result, written, duration)
	if copyErr != nil {
		if !c.Writer.Written() {
			disablePageCache(c.Writer.Header())
			c.Writer.Header().Del("Content-Length")
			c.Writer.Header().Del("Content-Type")
			middleware.AbortWithError(c, http.StatusInternalServerError, "Failed to read page")
		} else {
			// Leave Content-Length incomplete; never append JSON to a partial image.
			c.Abort()
		}
	}
}

func (h *BookHandler) servePageThumbnailImage(c *gin.Context, req pageStreamRequest, data []byte, mediaType string, start time.Time) {
	data, mediaType, err := h.pageThumbnailProcessor.GenerateThumbnailMaxEdge(c.Request.Context(), data, mediaType, 300)
	if err != nil {
		log.Printf("[ERROR] resize page thumbnail failed: bookID=%s page=%d err=%v", req.bookID, req.pageNumber, err)
		middleware.AbortWithError(c, http.StatusInternalServerError, "Failed to generate page thumbnail")
		return
	}
	h.serveBookPageBytes(c, req, data, mediaType, start)
}

func (h *BookHandler) resolvePageStreamCopyResult(
	c *gin.Context,
	copyErr error,
	req pageStreamRequest,
	mediaType string,
	written int64,
) string {
	if copyErr == nil {
		return "ok"
	}
	if isClientDisconnectError(copyErr) {
		log.Printf("[DEBUG] page stream canceled: endpoint=%s bookID=%s page=%d mediaType=%s written=%d err=%v", req.endpoint, req.bookID, req.pageNumber, mediaType, written, copyErr)
		return "canceled"
	}

	log.Printf("[ERROR] page stream failed: endpoint=%s bookID=%s page=%d mediaType=%s written=%d err=%v", req.endpoint, req.bookID, req.pageNumber, mediaType, written, copyErr)
	_ = c.Error(copyErr)
	return "error"
}

func (h *BookHandler) recordBookPageStreamMetrics(
	ctx context.Context,
	endpoint, result string,
	written int64,
	duration time.Duration,
) {
	if h.metricsProvider == nil {
		return
	}
	h.metricsProvider.RecordBookPageStream(ctx, endpoint, result, written, duration)
}

func isClientDisconnectError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.Canceled) {
		return true
	}
	errMsg := strings.ToLower(err.Error())
	return strings.Contains(errMsg, "broken pipe") || strings.Contains(errMsg, "connection reset by peer")
}

// GetThumbnail 获取书籍缩略图
// @Summary 获取书籍缩略图
// @Tags Books
// @Produce image/jpeg,image/png,image/webp
// @Param bookId path string true "Book ID"
// @Success 200 {file} binary
// @Success default {file} binary "default response"
// @Failure 400 {object} dto.ValidationErrorResponse "Bad Request"
// @Router /api/v1/books/{bookId}/thumbnail [get]
func (h *BookHandler) GetThumbnail(c *gin.Context) {
	if _, ok := requireVisibleBook(c, h.userService, h.bookDtoRepo); !ok {
		return
	}
	id := c.Param("id")

	if h.thumbnailService == nil {
		middleware.AbortWithError(c, http.StatusServiceUnavailable, "Thumbnail service not available")
		return
	}

	data, contentType, err := h.thumbnailService.GetBookThumbnail(c.Request.Context(), id)
	if err != nil {
		abortContentError(c, err)
		return
	}

	servePrivateBookBytes(c, data, contentType, bookMediaPayloadETag("thumbnail", data), time.Time{})
}

// GetReadProgress 获取书籍阅读进度
// @Summary 获取书籍阅读进度
// @Tags Books
// @Produce json
// @Param id path string true "Book ID"
// @Success 200 {object} dto.ReadProgressDTO
// @Failure 404 {object} middleware.ErrorResponse
// @Failure 503 {object} middleware.ErrorResponse
// @Router /api/v1/books/{id}/read-progress [get]
func (h *BookHandler) GetReadProgress(c *gin.Context) {
	if _, ok := requireVisibleBook(c, h.userService, h.bookDtoRepo); !ok {
		return
	}
	bookID := c.Param("id")
	userID := middleware.GetUserID(c)

	if h.progressService == nil {
		middleware.AbortWithError(c, http.StatusServiceUnavailable, "Progress service not available")
		return
	}

	progress, err := h.progressService.GetProgress(c.Request.Context(), bookID, userID)
	if err != nil {
		// 如果没有阅读进度，返回空对象
		c.JSON(http.StatusOK, nil)
		return
	}

	c.JSON(http.StatusOK, dto.ToReadProgressDTO(progress))
}

// UpdateReadProgress 更新书籍阅读进度
// @Summary 更新书籍阅读进度
// @Tags Books
// @Accept json
// @Produce json
// @Param id path string true "Book ID"
// @Param body body dto.UpdateReadProgressRequest true "Progress data"
// @Success 200 {object} dto.ReaderProgressWriteDTO "Conditional write or latest-operation replay"
// @Success 204 "No Content"
// @Failure 400 {object} middleware.ErrorResponse
// @Failure 403 {object} middleware.ErrorResponse
// @Failure 404 {object} middleware.ErrorResponse
// @Failure 409 {object} middleware.ErrorResponse
// @Failure 500 {object} middleware.ErrorResponse
// @Failure 503 {object} middleware.ErrorResponse
// @Router /api/v1/books/{id}/read-progress [patch]
func (h *BookHandler) UpdateReadProgress(c *gin.Context) {
	if _, ok := requireVisibleBook(c, h.userService, h.bookDtoRepo); !ok {
		return
	}
	bookID := c.Param("id")
	userID := middleware.GetUserID(c)

	log.Printf("[DEBUG] UpdateReadProgress: bookID=%s, userID=%s", bookID, userID)

	if h.progressService == nil {
		middleware.AbortWithError(c, http.StatusServiceUnavailable, "Progress service not available")
		return
	}

	var req dto.UpdateReadProgressRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		log.Printf("[ERROR] UpdateReadProgress: JSON bind error: %v", err)
		middleware.AbortWithError(c, http.StatusBadRequest, err.Error())
		return
	}
	baseRevision, operationID, ok := parseReaderProgressCondition(c, req.ReaderProgressConditionDTO)
	if !ok {
		return
	}

	// 打印完整的请求体用于调试
	log.Printf("[DEBUG] UpdateReadProgress: Request body - Page=%v, Completed=%v, DeviceID=%v, DeviceName=%v",
		req.Page, req.Completed, req.DeviceID, req.DeviceName)

	// 获取当前进度或创建默认值
	page := 1
	completed := false
	if req.Page != nil {
		page = *req.Page
	}
	if req.Completed != nil {
		completed = *req.Completed
	}
	if baseRevision != nil {
		reader, ok := h.requireReaderProgressService(c)
		if !ok {
			return
		}
		update := model.ReadProgressUpdate{
			Page: page, Completed: completed, Modified: req.Modified,
			BaseRevision: baseRevision, OperationID: operationID,
			Device: comicProgressDevice(req.DeviceID, req.DeviceName),
		}
		result, err := reader.MarkReaderProgress(c.Request.Context(), bookID, userID, update)
		if err != nil {
			abortReaderProgressError(c, err)
			return
		}
		h.completeReaderProgressWrite(c, bookID, userID, result, true)
		return
	}

	log.Printf("[DEBUG] UpdateReadProgress: Calling MarkProgress with page=%d, completed=%v", page, completed)

	applied := true
	var err error
	if req.Modified != nil {
		applied, err = h.progressService.MarkProgressAt(c.Request.Context(), bookID, userID, page, completed, nil, *req.Modified)
	} else {
		err = h.progressService.MarkProgress(c.Request.Context(), bookID, userID, page, completed, nil)
	}
	if err != nil {
		log.Printf("[ERROR] UpdateReadProgress: MarkProgress failed for bookID=%s, userID=%s, page=%d, completed=%v, error=%v",
			bookID, userID, page, completed, err)
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}
	if !applied {
		c.Status(http.StatusNoContent)
		return
	}

	log.Printf("[DEBUG] UpdateReadProgress: Successfully updated progress for bookID=%s, page=%d, completed=%v", bookID, page, completed)

	// 发送 SSE 事件通知前端状态变更
	h.broadcastProgressChanged(bookID, userID)

	// 原版返回 204 NO_CONTENT，前端通过 SSE 事件更新状态
	c.Status(http.StatusNoContent)
}

// DeleteReadProgress 删除书籍阅读进度
// @Summary 删除书籍阅读进度
// @Tags Books
// @Param id path string true "Book ID"
// @Success 204
// @Failure 404 {object} middleware.ErrorResponse
// @Failure 503 {object} middleware.ErrorResponse
// @Router /api/v1/books/{id}/read-progress [delete]
func (h *BookHandler) DeleteReadProgress(c *gin.Context) {
	if _, ok := requireVisibleBook(c, h.userService, h.bookDtoRepo); !ok {
		return
	}
	bookID := c.Param("id")
	userID := middleware.GetUserID(c)

	if h.progressService == nil {
		middleware.AbortWithError(c, http.StatusServiceUnavailable, "Progress service not available")
		return
	}

	if err := h.progressService.DeleteProgress(c.Request.Context(), bookID, userID); err != nil {
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}

	// 发送 SSE 事件通知前端状态变更
	if h.sseBroker != nil {
		event := sse.NewEvent(sse.EventTypeReadProgressDeleted, map[string]string{
			"bookId": bookID,
			"userId": userID,
		})
		h.sseBroker.BroadcastToUser(userID, event)
	}

	c.Status(http.StatusNoContent)
}

// GetManifest 获取WebPub Manifest
// @Summary 获取WebPub Manifest
// @Tags Books
// @Produce application/webpub+json
// @Param id path string true "Book ID"
// @Success 200 {object} dto.WebPubManifestDTO
// @Router /api/v1/books/{id}/manifest [get]
func (h *BookHandler) GetManifest(c *gin.Context) {
	if _, ok := requireVisibleBook(c, h.userService, h.bookDtoRepo); !ok {
		return
	}
	id := c.Param("id")
	book, err := h.bookService.FindByID(c.Request.Context(), id)
	if err != nil {
		if err == model.ErrBookNotFound {
			middleware.AbortWithError(c, http.StatusNotFound, "Book not found")
			return
		}
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}

	h.ensurePageDimensions(c.Request.Context(), id, book.Media)

	// 构建 WebPub Manifest
	manifest := dto.BuildWebPubManifest(book, c.Request)

	c.Header("Content-Type", "application/webpub+json")
	c.JSON(http.StatusOK, manifest)
}

// GetDivinaManifest 获取 DIVINA Manifest
// @Summary 获取 DIVINA Manifest
// @Tags Books
// @Produce application/divina+json
// @Param id path string true "Book ID"
// @Success 200 {object} dto.WebPubManifestDTO
// @Router /api/v1/books/{id}/manifest/divina [get]
func (h *BookHandler) GetDivinaManifest(c *gin.Context) {
	if _, ok := requireVisibleBook(c, h.userService, h.bookDtoRepo); !ok {
		return
	}
	id := c.Param("id")
	book, err := h.bookService.FindByID(c.Request.Context(), id)
	if err != nil {
		if err == model.ErrBookNotFound {
			middleware.AbortWithError(c, http.StatusNotFound, "Book not found")
			return
		}
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}

	h.ensurePageDimensions(c.Request.Context(), id, book.Media)

	manifest := dto.BuildDivinaManifest(book, c.Request)

	c.Header("Content-Type", "application/divina+json")
	c.JSON(http.StatusOK, manifest)
}

// GetEpubManifest 获取 EPUB Web Manifest
// @Summary 获取 EPUB Web Manifest
// @Tags Books
// @Produce application/webpub+json
// @Param id path string true "Book ID"
// @Success 200 {object} dto.WebPubManifestDTO
// @Router /api/v1/books/{id}/manifest/epub [get]
func (h *BookHandler) GetEpubManifest(c *gin.Context) {
	if _, ok := requireVisibleBook(c, h.userService, h.bookDtoRepo); !ok {
		return
	}
	id := c.Param("id")
	book, err := h.bookService.FindByID(c.Request.Context(), id)
	if err != nil {
		if err == model.ErrBookNotFound {
			middleware.AbortWithError(c, http.StatusNotFound, "Book not found")
			return
		}
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}

	// 构建 EPUB Manifest
	manifest := dto.BuildWebPubManifest(book, c.Request)

	c.Header("Content-Type", "application/webpub+json")
	c.JSON(http.StatusOK, manifest)
}

// GetPdfManifest 获取 PDF Web Manifest
// @Summary 获取 PDF Web Manifest
// @Tags Books
// @Produce application/webpub+json
// @Param id path string true "Book ID"
// @Success 200 {object} dto.WebPubManifestDTO
// @Router /api/v1/books/{id}/manifest/pdf [get]
func (h *BookHandler) GetPdfManifest(c *gin.Context) {
	if _, ok := requireVisibleBook(c, h.userService, h.bookDtoRepo); !ok {
		return
	}
	id := c.Param("id")
	book, err := h.bookService.FindByID(c.Request.Context(), id)
	if err != nil {
		if err == model.ErrBookNotFound {
			middleware.AbortWithError(c, http.StatusNotFound, "Book not found")
			return
		}
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}

	// 构建 PDF Manifest
	manifest := dto.BuildWebPubManifest(book, c.Request)

	c.Header("Content-Type", "application/webpub+json")
	c.JSON(http.StatusOK, manifest)
}

const (
	nextBookModeSeries    = "series"
	nextBookModeRandom    = "random"
	nextBookModeLibrary   = "library"
	nextBookModeAll       = "all"
	nextBookModeAllRandom = "all-random"

	invalidNextBookModeMessage = "Invalid mode, supported values: series, random, library, all, all-random"
)

var defaultBrowseBooksSort = []model.Sort{
	{Property: "series", Direction: "ASC"},
	{Property: "metadata.numberSort", Direction: "ASC"},
}

// GetNextBook 获取下一本书籍
// @Summary 获取下一本书籍
// @Tags Books
// @Produce json
// @Param id path string true "Book ID"
// @Success 200 {object} dto.BookDTO
// @Router /api/v1/books/{id}/next [get]
// @Router /api/v1/books/{id}/next [post]
func (h *BookHandler) GetNextBook(c *gin.Context) {
	id := c.Param("id")
	userID := middleware.GetUserID(c)
	mode := strings.ToLower(strings.TrimSpace(c.DefaultQuery("mode", "series")))

	if h.bookDtoRepo == nil {
		middleware.AbortWithError(c, http.StatusServiceUnavailable, "Book DTO repository not available")
		return
	}
	// Next-book (including random) is only served for authenticated users.
	// API routes already require auth; this is a hard guard for empty user_id.
	if userID == "" {
		middleware.AbortWithError(c, http.StatusUnauthorized, "Authentication required")
		return
	}

	req, err := bindOptionalNextBookRequest(c)
	if err != nil {
		middleware.AbortWithError(c, http.StatusBadRequest, err.Error())
		return
	}

	var (
		nextBook *repository.BookDTO
	)

	switch mode {
	case "", nextBookModeSeries:
		nextBook, err = h.bookDtoRepo.FindNextInSeriesOrNull(c.Request.Context(), id, userID)
	case nextBookModeRandom:
		nextBook, err = h.findRandomNextBook(c.Request.Context(), id, userID, req)
	case nextBookModeLibrary:
		nextBook, err = h.findNextBookBySearch(c.Request.Context(), id, userID, req, true, false)
	case nextBookModeAll:
		nextBook, err = h.findNextBookBySearch(c.Request.Context(), id, userID, req, false, false)
	case nextBookModeAllRandom:
		nextBook, err = h.findNextBookBySearch(c.Request.Context(), id, userID, req, false, true)
	default:
		middleware.AbortWithError(c, http.StatusBadRequest, invalidNextBookModeMessage)
		return
	}

	if err != nil {
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}

	if nextBook == nil {
		middleware.AbortWithError(c, http.StatusNotFound, "No next book found")
		return
	}

	c.JSON(http.StatusOK, dto.RepositoryBookDTOToResponse(nextBook))
}

func bindOptionalNextBookRequest(c *gin.Context) (dto.BookSearchRequest, error) {
	var req dto.BookSearchRequest
	if c.Request.Body == nil || c.Request.Body == http.NoBody {
		return req, nil
	}
	if c.Request.ContentLength == 0 {
		return req, nil
	}
	if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
		return dto.BookSearchRequest{}, err
	}
	return req, nil
}

func (h *BookHandler) findRandomNextBook(
	ctx context.Context,
	bookID string,
	userID string,
	req dto.BookSearchRequest,
) (*repository.BookDTO, error) {
	condition := applyDefaultRandomNotCompletedCondition(buildBookSearchCondition(req))
	search := model.BookSearch{
		BookCondition:  condition,
		FullTextSearch: req.FullTextSearch,
	}
	// mode=random is always scoped to the current book's library.
	searchCtx, err := buildSearchContextForUser(ctx, h.userService, userID, nil)
	if err != nil {
		return nil, err
	}
	return h.bookDtoRepo.FindRandomNextOrNull(ctx, bookID, userID, search, searchCtx)
}

func (h *BookHandler) findNextBookBySearch(
	ctx context.Context,
	bookID string,
	userID string,
	req dto.BookSearchRequest,
	forceCurrentLibrary bool,
	random bool,
) (*repository.BookDTO, error) {
	condition := buildBookSearchCondition(req)
	if random {
		// The repository also enforces active/ready/not-completed/current exclusions.
		condition = collapseBookAllOf([]model.BookCond{
			applyDefaultRandomNotCompletedCondition(condition),
			&model.BookIdCondition{Operator: model.EqualityOp[string]{Operator: model.OpIsNot, Value: bookID}},
		})
	}

	search := model.BookSearch{
		BookCondition:  condition,
		FullTextSearch: req.FullTextSearch,
	}
	searchCtx, err := buildSearchContextForUser(ctx, h.userService, userID, req.LibraryIDs)
	if err != nil {
		return nil, err
	}

	if random {
		return h.bookDtoRepo.FindAllRandomNextOrNull(ctx, bookID, search, searchCtx)
	}
	return h.bookDtoRepo.FindFollowingBySearchOrNull(
		ctx,
		bookID,
		search,
		searchCtx,
		resolveNextBookSorts(req),
		forceCurrentLibrary,
	)
}

// applyDefaultRandomNotCompletedCondition hard-excludes completed books for random-next modes
// (mode=random and mode=all-random). Next-book endpoints require an authenticated user.
// Explicit READ filters in the request are still combined with this condition (may yield empty).
func applyDefaultRandomNotCompletedCondition(condition model.BookCond) model.BookCond {
	notCompleted := &model.ReadStatusCondition{
		Operator: model.EqualityOp[model.ReadStatus]{
			Operator: model.OpIsNot,
			Value:    model.ReadStatusRead,
		},
	}
	return collapseBookAllOf([]model.BookCond{condition, notCompleted})
}

func resolveNextBookSorts(req dto.BookSearchRequest) []model.Sort {
	sorts := parseBookSearchSorts(req.Sort, req.FullTextSearch)
	if len(sorts) > 0 {
		return sorts
	}
	return defaultBrowseBooksSort
}

// GetPreviousBook 获取上一本书籍
// @Summary 获取上一本书籍
// @Tags Books
// @Produce json
// @Param id path string true "Book ID"
// @Success 200 {object} dto.BookDTO
// @Router /api/v1/books/{id}/previous [get]
func (h *BookHandler) GetPreviousBook(c *gin.Context) {
	id := c.Param("id")
	userID := middleware.GetUserID(c)

	if h.bookDtoRepo == nil {
		middleware.AbortWithError(c, http.StatusServiceUnavailable, "Book DTO repository not available")
		return
	}

	// 通过 bookDtoRepo 查找上一本书籍
	prevBook, err := h.bookDtoRepo.FindPreviousInSeriesOrNull(c.Request.Context(), id, userID)
	if err != nil {
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}

	if prevBook == nil {
		middleware.AbortWithError(c, http.StatusNotFound, "No previous book found")
		return
	}

	c.JSON(http.StatusOK, dto.RepositoryBookDTOToResponse(prevBook))
}

// GetBookReadLists 获取书籍所属的阅读列表
// @Summary 获取书籍所属的阅读列表
// @Tags Books
// @Produce json
// @Param id path string true "Book ID"
// @Success 200 {array} dto.ReadListDTO
// @Router /api/v1/books/{id}/readlists [get]
func (h *BookHandler) GetBookReadLists(c *gin.Context) {
	sc, ok := requireVisibleBook(c, h.userService, h.bookDtoRepo)
	if !ok {
		return
	}
	bookID := c.Param("id")

	visible, ok := h.readListRepo.(repository.ReadListVisibilityRepository)
	if !ok {
		abortContentError(c, model.ErrAuthorizationUnavailable)
		return
	}

	readLists, err := visible.FindVisibleByBookID(c.Request.Context(), bookID, sc)
	if err != nil {
		abortContentError(c, err)
		return
	}

	// 转换为 DTO
	dtos := make([]dto.ReadListDTO, len(readLists))
	for i, rl := range readLists {
		dtos[i] = dto.ReadListDTO{
			ID:               rl.ID,
			Name:             rl.Name,
			Summary:          rl.Summary,
			Ordered:          rl.Ordered,
			BookIDs:          rl.BookIDs,
			CreatedDate:      dto.UTCTime(rl.CreatedAt),
			LastModifiedDate: dto.UTCTime(rl.UpdatedAt),
			Filtered:         rl.Filtered,
		}
	}

	c.JSON(http.StatusOK, dtos)
}

// Analyze 分析书籍
// @Summary 分析书籍
// @Tags Books
// @Param id path string true "Book ID"
// @Success 202
// @Failure 404 {object} middleware.ErrorResponse
// @Router /api/v1/books/{id}/analyze [post]
func (h *BookHandler) Analyze(c *gin.Context) {
	id := c.Param("id")

	err := h.bookService.Analyze(c.Request.Context(), id)
	if err != nil {
		if err == model.ErrBookNotFound {
			middleware.AbortWithError(c, http.StatusNotFound, "Book not found")
			return
		}
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}

	c.Status(http.StatusAccepted)
}

// RefreshMetadata 刷新书籍元数据
// @Summary 刷新书籍元数据
// @Tags Books
// @Param id path string true "Book ID"
// @Success 202
// @Failure 404 {object} middleware.ErrorResponse
// @Router /api/v1/books/{id}/metadata/refresh [post]
func (h *BookHandler) RefreshMetadata(c *gin.Context) {
	id := c.Param("id")

	err := h.bookService.RefreshMetadata(c.Request.Context(), id)
	if err != nil {
		if err == model.ErrBookNotFound {
			middleware.AbortWithError(c, http.StatusNotFound, "Book not found")
			return
		}
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}

	c.Status(http.StatusAccepted)
}

// DeleteThumbnail 删除书籍缩略图
// @Summary 删除书籍缩略图
// @Tags Books
// @Param id path string true "Book ID"
// @Success 202
// @Failure 404 {object} middleware.ErrorResponse
// @Router /api/v1/books/{id}/thumbnail [delete]
func (h *BookHandler) DeleteThumbnail(c *gin.Context) {
	if _, ok := requireVisibleBook(c, h.userService, h.bookDtoRepo); !ok {
		return
	}
	if h.thumbnailService == nil {
		abortContentError(c, model.ErrAuthorizationUnavailable)
		return
	}
	if err := h.thumbnailService.DeleteSelectedBookThumbnail(c.Request.Context(), c.Param("id")); err != nil {
		abortContentError(c, err)
		return
	}
	c.Status(http.StatusAccepted)
}

// GetThumbnails 获取书籍所有缩略图
// @Summary 获取书籍所有缩略图
// @Tags Books
// @Produce json
// @Param id path string true "Book ID"
// @Success 200 {array} dto.ThumbnailBookDTO
// @Failure 404 {object} middleware.ErrorResponse
// @Router /api/v1/books/{id}/thumbnails [get]
func (h *BookHandler) GetThumbnails(c *gin.Context) {
	if _, ok := requireVisibleBook(c, h.userService, h.bookDtoRepo); !ok {
		return
	}
	id := c.Param("id")

	if h.thumbnailService == nil {
		middleware.AbortWithError(c, http.StatusServiceUnavailable, "Thumbnail service not available")
		return
	}

	thumbnails, err := h.thumbnailService.GetBookThumbnails(c.Request.Context(), id)
	if err != nil {
		abortContentError(c, err)
		return
	}

	result := make([]dto.ThumbnailBookDTO, len(thumbnails))
	for i, t := range thumbnails {
		result[i] = dto.ToThumbnailBookDTO(t)
	}

	c.JSON(http.StatusOK, result)
}

// GetThumbnailByID 获取指定缩略图
// @Summary 获取指定缩略图
// @Tags Books
// @Produce image/jpeg
// @Param id path string true "Book ID"
// @Param thumbnailId path string true "Thumbnail ID"
// @Success 200 {file} binary
// @Failure 404 {object} middleware.ErrorResponse
// @Router /api/v1/books/{id}/thumbnails/{thumbnailId} [get]
func (h *BookHandler) GetThumbnailByID(c *gin.Context) {
	if _, ok := requireVisibleBook(c, h.userService, h.bookDtoRepo); !ok {
		return
	}
	thumbnailID := c.Param("thumbnailId")

	if h.thumbnailService == nil {
		middleware.AbortWithError(c, http.StatusServiceUnavailable, "Thumbnail service not available")
		return
	}

	data, contentType, err := h.thumbnailService.GetBookThumbnailByID(c.Request.Context(), c.Param("id"), thumbnailID)
	if err != nil {
		abortContentError(c, err)
		return
	}

	c.Header("Cache-Control", "private, max-age=3600")
	c.Data(http.StatusOK, contentType, data)
}

// DeleteThumbnailByID 删除指定缩略图
// @Summary 删除指定缩略图
// @Tags Books
// @Param id path string true "Book ID"
// @Param thumbnailId path string true "Thumbnail ID"
// @Success 202
// @Failure 404 {object} middleware.ErrorResponse
// @Router /api/v1/books/{id}/thumbnails/{thumbnailId} [delete]
func (h *BookHandler) DeleteThumbnailByID(c *gin.Context) {
	if _, ok := requireVisibleBook(c, h.userService, h.bookDtoRepo); !ok {
		return
	}
	thumbnailID := c.Param("thumbnailId")

	if h.thumbnailService == nil {
		middleware.AbortWithError(c, http.StatusServiceUnavailable, "Thumbnail service not available")
		return
	}

	err := h.thumbnailService.DeleteBookThumbnail(c.Request.Context(), c.Param("id"), thumbnailID)
	if err != nil {
		abortContentError(c, err)
		return
	}

	c.Status(http.StatusAccepted)
}

// PutThumbnail 上传书籍缩略图(PUT方式)
// @Summary 上传书籍缩略图(PUT方式)
// @Tags Book Thumbnail
// @Accept multipart/form-data
// @Produce json
// @Param id path string true "Book ID"
// @Param file formData file true "Thumbnail image file"
// @Success 200 {object} dto.ThumbnailBookDTO
// @Failure 404 {object} middleware.ErrorResponse
// @Failure 415 {object} middleware.ErrorResponse
// @Router /api/v1/books/{id}/thumbnail [put]
func (h *BookHandler) PutThumbnail(c *gin.Context) {
	if _, ok := requireVisibleBook(c, h.userService, h.bookDtoRepo); !ok {
		return
	}
	bookID := c.Param("id")

	if h.thumbnailService == nil {
		middleware.AbortWithError(c, http.StatusServiceUnavailable, "Thumbnail service not available")
		return
	}

	// 获取上传的文件
	file, err := uploadFormFile(c, "file")
	if err != nil {
		abortUploadError(c, err, "File is required")
		return
	}

	fileBytes, ok := readThumbnailBytes(c, file)
	if !ok {
		return
	}

	// 检测媒体类型
	mediaType := file.Header.Get("Content-Type")
	if mediaType == "" {
		mediaType = "image/jpeg"
	}

	// 验证是否为图片类型
	if mediaType != "image/jpeg" && mediaType != "image/png" && mediaType != "image/gif" && mediaType != "image/webp" {
		middleware.AbortWithError(c, http.StatusUnsupportedMediaType, "Only image files are supported")
		return
	}

	thumbnail := &model.ThumbnailBook{
		BookID:    bookID,
		Thumbnail: fileBytes,
		Type:      model.ThumbnailBookTypeUserUploaded,
		Selected:  true, // PUT方式默认设为选中
		MediaType: mediaType,
		FileSize:  int64(len(fileBytes)),
	}

	result, err := h.thumbnailService.AddBookThumbnail(c.Request.Context(), thumbnail, true)
	if err != nil {
		abortContentError(c, err)
		return
	}

	c.JSON(http.StatusOK, dto.ToThumbnailBookDTO(result))
}

// UploadThumbnail 上传书籍缩略图
// @Summary 上传书籍缩略图
// @Tags Book Thumbnail
// @Accept multipart/form-data
// @Produce json
// @Param id path string true "Book ID"
// @Param file formData file true "Thumbnail image file"
// @Param selected formData bool false "Set as selected thumbnail"
// @Success 200 {object} dto.ThumbnailBookDTO
// @Failure 404 {object} middleware.ErrorResponse
// @Failure 415 {object} middleware.ErrorResponse
// @Router /api/v1/books/{id}/thumbnails [post]
func (h *BookHandler) UploadThumbnail(c *gin.Context) {
	if _, ok := requireVisibleBook(c, h.userService, h.bookDtoRepo); !ok {
		return
	}
	bookID := c.Param("id")

	if h.thumbnailService == nil {
		middleware.AbortWithError(c, http.StatusServiceUnavailable, "Thumbnail service not available")
		return
	}

	// 获取上传的文件
	file, err := uploadFormFile(c, "file")
	if err != nil {
		abortUploadError(c, err, "File is required")
		return
	}

	fileBytes, ok := readThumbnailBytes(c, file)
	if !ok {
		return
	}

	// 从文件内容检测实际媒体类型 (更可靠，不依赖 header)
	mediaType := http.DetectContentType(fileBytes)
	headerType := file.Header.Get("Content-Type")

	// 如果检测为 application/octet-stream，尝试使用 header
	if mediaType == "application/octet-stream" {
		if headerType != "" && headerType != "application/octet-stream" {
			mediaType = headerType
		}
	}

	// 验证是否为图片类型 (支持更多图片类型)
	isImage := strings.HasPrefix(mediaType, "image/")
	if !isImage {
		middleware.AbortWithError(c, http.StatusUnsupportedMediaType, fmt.Sprintf("Only image files are supported, got: %s", mediaType))
		return
	}

	selected := c.DefaultPostForm("selected", "true") == "true"

	thumbnail := &model.ThumbnailBook{
		BookID:    bookID,
		Thumbnail: fileBytes,
		Type:      model.ThumbnailBookTypeUserUploaded,
		Selected:  selected,
		MediaType: mediaType,
		FileSize:  int64(len(fileBytes)),
	}

	result, err := h.thumbnailService.AddBookThumbnail(c.Request.Context(), thumbnail, selected)
	if err != nil {
		abortContentError(c, err)
		return
	}

	c.JSON(http.StatusOK, dto.ToThumbnailBookDTO(result))
}

// SetThumbnailSelected 设置选中的缩略图
// @Summary 设置选中的缩略图
// @Tags Book Thumbnail
// @Param id path string true "Book ID"
// @Param thumbnailId path string true "Thumbnail ID"
// @Success 202
// @Failure 404 {object} middleware.ErrorResponse
// @Router /api/v1/books/{id}/thumbnails/{thumbnailId}/selected [put]
func (h *BookHandler) SetThumbnailSelected(c *gin.Context) {
	if _, ok := requireVisibleBook(c, h.userService, h.bookDtoRepo); !ok {
		return
	}
	bookID := c.Param("id")
	thumbnailID := c.Param("thumbnailId")

	if h.thumbnailService == nil {
		middleware.AbortWithError(c, http.StatusServiceUnavailable, "Thumbnail service not available")
		return
	}

	err := h.thumbnailService.SetBookThumbnailSelected(c.Request.Context(), bookID, thumbnailID)
	if err != nil {
		abortContentError(c, err)
		return
	}

	c.Status(http.StatusAccepted)
}

// GetPositions 获取 EPUB 位置信息
// @Summary 获取 EPUB 位置信息
// @Description The Positions API is a proposed standard for OPDS 2 and Readium. It is used by the Epub Reader.
// @Tags Books
// @Produce application/vnd.readium.position-list+json
// @Param id path string true "Book ID"
// @Success 200 {object} dto.R2PositionsDTO
// @Failure 404 {object} middleware.ErrorResponse
// @Router /api/v1/books/{id}/positions [get]
func (h *BookHandler) GetPositions(c *gin.Context) {
	if _, ok := requireVisibleBook(c, h.userService, h.bookDtoRepo); !ok {
		return
	}
	id := c.Param("id")

	_, err := h.bookService.FindByID(c.Request.Context(), id)
	if err != nil {
		if err == model.ErrBookNotFound {
			middleware.AbortWithError(c, http.StatusNotFound, "Book not found")
			return
		}
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}

	media, err := h.bookService.GetMedia(c.Request.Context(), id)
	if err != nil {
		middleware.AbortWithError(c, http.StatusInternalServerError, "Failed to load media")
		return
	}

	if media == nil || !strings.EqualFold(media.MediaType, string(model.MediaTypeEPUB)) {
		c.JSON(http.StatusOK, dto.R2PositionsDTO{
			Total:     0,
			Positions: []dto.R2PositionDTO{},
		})
		return
	}

	positions := buildEpubPositions(media.Files)
	c.JSON(http.StatusOK, dto.R2PositionsDTO{
		Total:     len(positions),
		Positions: positions,
	})
}

func buildEpubPositions(files model.MediaFiles) []dto.R2PositionDTO {
	pageFiles := collectEpubPageFiles(files)
	if len(pageFiles) == 0 {
		return []dto.R2PositionDTO{}
	}

	positions := make([]dto.R2PositionDTO, 0)
	positionIndex := 1
	for _, file := range pageFiles {
		chunkCount := 1
		if file.FileSize > 0 {
			chunkCount = int(math.Ceil(float64(file.FileSize) / 1024.0))
			if chunkCount < 1 {
				chunkCount = 1
			}
		}

		mediaType := strings.TrimSpace(file.MediaType)
		if mediaType == "" {
			mediaType = string(model.MediaTypeFromExtension(file.FileName))
		}
		if mediaType == "" {
			mediaType = "application/octet-stream"
		}

		for i := 0; i < chunkCount; i++ {
			position := positionIndex
			positionIndex++
			progression := float64(i) / float64(chunkCount)

			positions = append(positions, dto.R2PositionDTO{
				HREF: file.FileName,
				Type: mediaType,
				Locations: &dto.R2LocationsDTO{
					Position:    &position,
					Progression: &progression,
				},
			})
		}
	}

	total := len(positions)
	if total == 0 {
		return []dto.R2PositionDTO{}
	}
	for i := range positions {
		if positions[i].Locations == nil {
			continue
		}
		totalProgression := float64(i+1) / float64(total)
		positions[i].Locations.TotalProgression = &totalProgression
	}
	return positions
}

func collectEpubPageFiles(files model.MediaFiles) []model.MediaFile {
	pageFiles := make([]model.MediaFile, 0)
	for _, file := range files {
		if isEpubPageResourceFile(file) {
			pageFiles = append(pageFiles, file)
		}
	}
	if len(pageFiles) > 0 {
		return pageFiles
	}
	for _, file := range files {
		if isHTMLResourceFile(file.MediaType, file.FileName) {
			pageFiles = append(pageFiles, file)
		}
	}
	return pageFiles
}

func isEpubPageResourceFile(file model.MediaFile) bool {
	if strings.EqualFold(file.SubType, model.MediaFileSubTypeEpubPage) {
		return true
	}
	if strings.EqualFold(file.SubType, model.MediaFileSubTypeEpubAsset) {
		return false
	}
	return isHTMLResourceFile(file.MediaType, file.FileName)
}

func isHTMLResourceFile(mediaType, fileName string) bool {
	switch strings.ToLower(strings.TrimSpace(mediaType)) {
	case "application/xhtml+xml", "text/html", "application/html":
		return true
	}
	ext := strings.ToLower(filepath.Ext(fileName))
	return ext == ".xhtml" || ext == ".html" || ext == ".htm"
}

// GetProgression 获取 R2 格式阅读进度
// @Summary 获取 R2 格式阅读进度
// @Description The Progression API is a proposed standard for OPDS 2 and Readium
// @Tags Books
// @Produce application/vnd.readium.progression+json
// @Param id path string true "Book ID"
// @Success 200 {object} dto.R2ProgressionDTO
// @Success 204
// @Failure 404 {object} middleware.ErrorResponse
// @Router /api/v1/books/{id}/progression [get]
func (h *BookHandler) GetProgression(c *gin.Context) {
	if _, ok := requireVisibleBook(c, h.userService, h.bookDtoRepo); !ok {
		return
	}
	bookID := c.Param("id")
	userID := middleware.GetUserID(c)

	if h.progressService == nil {
		middleware.AbortWithError(c, http.StatusServiceUnavailable, "Progress service not available")
		return
	}

	// 从 ReadProgress 服务获取进度
	progress, err := h.progressService.GetProgress(c.Request.Context(), bookID, userID)
	if err != nil {
		log.Printf("[WARN] GetProgression: failed to load progression bookID=%s userID=%s err=%v", bookID, userID, err)
		middleware.AbortWithError(c, http.StatusInternalServerError, "Failed to load progression")
		return
	}
	if progress == nil {
		// 没有进度时返回 NoContent
		c.Status(http.StatusNoContent)
		return
	}

	c.Header("Content-Type", "application/vnd.readium.progression+json")
	c.JSON(http.StatusOK, dto.ToR2ProgressionDTO(progress))
}

// UpdateProgression 更新 R2 格式阅读进度
// @Summary 更新 R2 格式阅读进度
// @Description The Progression API is a proposed standard for OPDS 2 and Readium
// @Tags Books
// @Accept application/vnd.readium.progression+json
// @Param id path string true "Book ID"
// @Param progression body dto.R2ProgressionDTO true "Progression"
// @Success 200 {object} dto.ReaderProgressWriteDTO "Conditional write or latest-operation replay"
// @Success 204
// @Failure 400 {object} middleware.ErrorResponse
// @Failure 403 {object} middleware.ErrorResponse
// @Failure 404 {object} middleware.ErrorResponse
// @Failure 409 {object} middleware.ErrorResponse
// @Failure 500 {object} middleware.ErrorResponse
// @Failure 503 {object} middleware.ErrorResponse
// @Router /api/v1/books/{id}/progression [put]
func (h *BookHandler) UpdateProgression(c *gin.Context) {
	if _, ok := requireVisibleBook(c, h.userService, h.bookDtoRepo); !ok {
		return
	}
	bookID := c.Param("id")
	userID := middleware.GetUserID(c)
	reader, ok := h.requireReaderProgressService(c)
	if !ok {
		return
	}

	log.Printf("[DEBUG] UpdateProgression: bookID=%s, userID=%s", bookID, userID)

	var req dto.R2ProgressionDTO
	if err := c.ShouldBindJSON(&req); err != nil {
		log.Printf("[ERROR] UpdateProgression: JSON bind error: %v", err)
		middleware.AbortWithError(c, http.StatusBadRequest, err.Error())
		return
	}

	baseRevision, operationID, ok := parseReaderProgressCondition(c, req.ReaderProgressConditionDTO)
	if !ok {
		return
	}

	page, completed := extractR2ProgressionState(req)
	logR2ProgressionDetails(req, page, completed)

	update := model.ReadProgressUpdate{
		Page: page, Completed: completed, Locator: buildModelLocator(req.Locator),
		Device:       &model.R2Device{ID: req.Device.ID, Name: req.Device.Name},
		BaseRevision: baseRevision, OperationID: operationID,
	}
	if !req.Modified.IsZero() {
		update.Modified = &req.Modified
	}
	result, err := reader.MarkReaderProgress(c.Request.Context(), bookID, userID, update)
	if err != nil {
		abortReaderProgressError(c, err)
		return
	}
	h.completeReaderProgressWrite(c, bookID, userID, result, baseRevision != nil)
}

func extractR2ProgressionState(req dto.R2ProgressionDTO) (int, bool) {
	page := 1
	completed := false
	if req.Locator == nil || req.Locator.Locations == nil {
		return page, completed
	}

	if req.Locator.Locations.Position != nil {
		page = *req.Locator.Locations.Position
	}
	if req.Locator.Locations.TotalProgression != nil && *req.Locator.Locations.TotalProgression >= 1.0 {
		completed = true
	}
	return page, completed
}

func logR2ProgressionDetails(req dto.R2ProgressionDTO, page int, completed bool) {
	locatorHref := "nil"
	position := interface{}("nil")
	progression := interface{}("nil")
	totalProgression := interface{}("nil")
	if req.Locator != nil {
		locatorHref = req.Locator.HREF
		if req.Locator.Locations != nil {
			position = req.Locator.Locations.Position
			progression = req.Locator.Locations.Progression
			totalProgression = req.Locator.Locations.TotalProgression
		}
	}

	log.Printf("[DEBUG] UpdateProgression: R2 Progression - Device=%s/%s, Locator.HREF=%s, Position=%v, Progression=%v, TotalProgression=%v",
		req.Device.ID, req.Device.Name, locatorHref, position, progression, totalProgression)
	log.Printf("[DEBUG] UpdateProgression: Extracted values - page=%d, completed=%v", page, completed)
}

func buildModelLocator(locatorDTO *dto.R2LocatorDTO) *model.R2Locator {
	if locatorDTO == nil {
		return nil
	}

	locator := &model.R2Locator{
		Href:  locatorDTO.HREF,
		Type:  locatorDTO.Type,
		Title: locatorDTO.Title,
	}
	if locatorDTO.Locations != nil {
		locator.Locations = &model.R2LocatorLocations{
			Position:         locatorDTO.Locations.Position,
			Progression:      locatorDTO.Locations.Progression,
			TotalProgression: locatorDTO.Locations.TotalProgression,
		}
		if len(locatorDTO.Locations.Fragment) > 0 {
			locator.Locations.Fragments = append(model.StringSlice{}, locatorDTO.Locations.Fragment...)
		}
	}
	locator.Text = buildModelLocatorText(locatorDTO.Text)
	return locator
}

func buildModelLocatorText(textDTO *dto.R2TextDTO) *model.R2LocatorText {
	if textDTO == nil {
		return nil
	}

	text := &model.R2LocatorText{}
	if textDTO.Before != nil {
		text.Before = *textDTO.Before
	}
	if textDTO.Highlight != nil {
		text.Highlight = *textDTO.Highlight
	}
	if textDTO.After != nil {
		text.After = *textDTO.After
	}
	return text
}

// GetFileWithPath 获取书籍文件（带路径）
// @Summary 下载书籍文件
// @Tags Books
// @Produce application/octet-stream
// @Param id path string true "Book ID"
// @Param path path string true "File path"
// @Success 200 {file} binary
// @Failure 404 {object} middleware.ErrorResponse
// @Router /api/v1/books/{id}/file/{path} [get]
func (h *BookHandler) GetFileWithPath(c *gin.Context) {
	// Spring's file/* alias accepts one filename segment, not a recursive path.
	name := strings.TrimPrefix(c.Param("path"), "/")
	if strings.ContainsAny(name, "/\\\x00") || name == "." || name == ".." {
		middleware.AbortWithError(c, http.StatusNotFound, "File route not found")
		return
	}
	h.GetFile(c)
}

// GetPageRaw 获取书籍页面原始图片
// @Summary 获取书籍页面原始图片
// @Tags Book Pages
// @Produce image/*
// @Param id path string true "Book ID"
// @Param pageNumber path int true "Page number (1-based)"
// @Success 200 {file} binary
// @Failure 404 {object} middleware.ErrorResponse
// @Router /api/v1/books/{id}/pages/{pageNumber}/raw [get]
func (h *BookHandler) GetPageRaw(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	if _, ok := requireVisibleBook(c, h.userService, h.bookDtoRepo); !ok {
		return
	}
	h.servePageStream(c, "raw")
}

// GetPageThumbnail 获取书籍页面缩略图
// @Summary 获取书籍页面缩略图
// @Tags Book Pages
// @Produce image/*
// @Param id path string true "Book ID"
// @Param pageNumber path int true "Page number (1-based)"
// @Success 200 {file} binary
// @Failure 404 {object} middleware.ErrorResponse
// @Router /api/v1/books/{id}/pages/{pageNumber}/thumbnail [get]
func (h *BookHandler) GetPageThumbnail(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	if _, ok := requireVisibleBook(c, h.userService, h.bookDtoRepo); !ok {
		return
	}
	if h.pageThumbnailProcessor == nil {
		middleware.AbortWithError(c, http.StatusServiceUnavailable, "Thumbnail processor not available")
		return
	}
	h.servePageStream(c, "thumbnail")
}

// GetResource 获取 WebPub 资源文件
// @Summary 获取 WebPub 资源文件
// @Description 返回 Epub 书籍中的资源文件
// @Tags Book WebPub
// @Produce */*
// @Param id path string true "Book ID"
// @Param resource path string true "Resource path"
// @Success 200 {file} binary
// @Failure 404 {object} middleware.ErrorResponse
// @Router /api/v1/books/{id}/resource/{resource} [get]
func (h *BookHandler) GetResource(c *gin.Context) {
	if _, ok := requireVisibleBook(c, h.userService, h.bookDtoRepo); !ok {
		return
	}
	id := c.Param("id")
	resource := strings.TrimPrefix(c.Param("resource"), "/")
	book, err := h.bookService.FindByID(c.Request.Context(), id)
	if err != nil {
		abortBookMediaError(c, err)
		return
	}
	media := book.Media
	if media == nil {
		media, err = h.bookService.GetMedia(c.Request.Context(), id)
		if err != nil {
			abortBookMediaError(c, err)
			return
		}
	}
	if media == nil {
		middleware.AbortWithError(c, http.StatusNotFound, "Book analysis failed")
		return
	}
	if !strings.EqualFold(media.MediaType, string(model.MediaTypeEPUB)) {
		middleware.AbortWithError(c, http.StatusBadRequest, "Book media type not compatible with requested profile")
		return
	}
	data, mediaType, err := h.bookService.GetResourceContent(c.Request.Context(), id, resource)
	if err != nil {
		if errors.Is(err, model.ErrResourceNotFound) {
			middleware.AbortWithError(c, http.StatusNotFound, "Resource not found")
		} else {
			abortBookMediaError(c, err)
		}
		return
	}
	if mediaType == "" {
		mediaType = "application/octet-stream"
	}
	c.Header("Content-Security-Policy", "script-src 'none'; object-src 'none';")
	c.Header("Content-Disposition", bookMediaDisposition("inline", filepath.Base(resource)))
	servePrivateBookBytes(c, data, mediaType, bookMediaPayloadETag("resource:"+resource, data), bookMediaModified(book, media))
}

// ImportBook 导入书籍
// @Summary 导入书籍
// @Tags Books
// @Accept json
// @Produce json
// @Param body body dto.BookImportDTO true "Book import request"
// @Success 200 {object} dto.BookDTO
// @Failure 400 {object} middleware.ErrorResponse
// @Router /api/v1/books/import [post]
func (h *BookHandler) ImportBook(c *gin.Context) {
	var req dto.BookImportDTO
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.AbortWithError(c, http.StatusBadRequest, err.Error())
		return
	}

	sourcePath, err := resolveImportSourcePath(req.SourceFile)
	if err != nil {
		middleware.AbortWithError(c, http.StatusBadRequest, err.Error())
		return
	}

	series, err := h.findImportSeries(c.Request.Context(), req.SeriesId)
	if err != nil {
		middleware.AbortWithError(c, http.StatusBadRequest, err.Error())
		return
	}

	destName, destPath, err := buildImportDestination(series.URL, sourcePath, req.DestinationName)
	if err != nil {
		middleware.AbortWithError(c, http.StatusBadRequest, err.Error())
		return
	}
	copyMode := normalizeImportCopyMode(req.CopyMode)
	if err := executeImportCopyMode(copyMode, sourcePath, destPath); err != nil {
		status := http.StatusInternalServerError
		if strings.HasPrefix(err.Error(), "invalid copy mode") {
			status = http.StatusBadRequest
		}
		middleware.AbortWithError(c, status, err.Error())
		return
	}

	book := &model.Book{
		ID:        uuid.New().String(),
		Name:      destName,
		URL:       destPath,
		SeriesID:  req.SeriesId,
		LibraryID: series.LibraryID,
	}

	if err := h.bookService.Update(c.Request.Context(), book); err != nil {
		cleanupImportedFile(copyMode, destPath)
		middleware.AbortWithError(c, http.StatusInternalServerError, fmt.Sprintf("Failed to create book record: %v", err))
		return
	}

	if err := h.bookService.Analyze(c.Request.Context(), book.ID); err != nil {
		log.Printf("[WARN] Failed to trigger book analysis: %v", err)
	}

	createdBook, err := h.bookService.FindByID(c.Request.Context(), book.ID)
	if err != nil {
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}

	c.JSON(http.StatusOK, dto.ToBookDTO(createdBook))
}

func resolveImportSourcePath(sourceFile string) (string, error) {
	normalizedPath, err := utils.NormalizeLocalPath(sourceFile)
	if err != nil {
		return "", fmt.Errorf("invalid source file path: %w", err)
	}
	if normalizedPath == "" {
		return "", fmt.Errorf("source file path is empty")
	}
	if _, err := filepath.EvalSymlinks(normalizedPath); err != nil {
		return "", fmt.Errorf("source file not found: %s", normalizedPath)
	}
	return normalizedPath, nil
}

func (h *BookHandler) findImportSeries(ctx context.Context, seriesID string) (*model.Series, error) {
	if h.seriesService == nil {
		return nil, fmt.Errorf("series service not available")
	}

	series, err := h.seriesService.FindByID(ctx, seriesID)
	if err != nil || series == nil {
		return nil, fmt.Errorf("target series not found: %s", seriesID)
	}
	return series, nil
}

func buildImportDestination(seriesURL, sourcePath, destinationName string) (string, string, error) {
	destName := destinationName
	if destName == "" {
		destName = filepath.Base(sourcePath)
	}
	seriesPath, err := utils.NormalizeLocalPath(seriesURL)
	if err != nil {
		return "", "", fmt.Errorf("invalid series path: %w", err)
	}
	if seriesPath == "" {
		return "", "", fmt.Errorf("series path is empty")
	}
	return destName, filepath.Join(seriesPath, destName), nil
}

func normalizeImportCopyMode(copyMode string) string {
	mode := strings.ToUpper(copyMode)
	if mode == "" {
		mode = "COPY"
	}
	return mode
}

func executeImportCopyMode(copyMode, sourcePath, destPath string) error {
	switch copyMode {
	case "COPY":
		if err := copyFile(sourcePath, destPath); err != nil {
			return fmt.Errorf("failed to copy file: %v", err)
		}
		log.Printf("[INFO] Copied file from %s to %s", sourcePath, destPath)
		return nil
	case "MOVE":
		if err := os.Rename(sourcePath, destPath); err != nil {
			return fmt.Errorf("failed to move file: %v", err)
		}
		log.Printf("[INFO] Moved file from %s to %s", sourcePath, destPath)
		return nil
	case "HARDLINK":
		if err := os.Link(sourcePath, destPath); err != nil {
			return fmt.Errorf("failed to create hardlink: %v", err)
		}
		log.Printf("[INFO] Created hardlink from %s to %s", sourcePath, destPath)
		return nil
	default:
		return fmt.Errorf("invalid copy mode: %s (must be COPY, MOVE, or HARDLINK)", copyMode)
	}
}

func cleanupImportedFile(copyMode, destPath string) {
	if copyMode == "COPY" || copyMode == "HARDLINK" {
		_ = os.Remove(destPath)
	}
}

// copyFile 复制文件的辅助函数
func copyFile(src, dst string) error {
	sourceFile, err := os.Open(src)
	if err != nil {
		return err
	}
	defer sourceFile.Close()

	destFile, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer destFile.Close()

	if _, err := destFile.ReadFrom(sourceFile); err != nil {
		return err
	}

	// 同步文件系统以确保数据写入磁盘
	return destFile.Sync()
}

// BatchUpdateMetadata 批量更新书籍元数据
// @Summary 批量更新书籍元数据
// @Tags Books
// @Accept json
// @Param body body dto.BookMetadataBatchUpdateDTO true "Batch update request"
// @Success 204
// @Failure 400 {object} middleware.ErrorResponse
// @Router /api/v1/books/metadata [patch]
func (h *BookHandler) BatchUpdateMetadata(c *gin.Context) {
	var req dto.BookMetadataBatchUpdateDTO
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.AbortWithError(c, http.StatusBadRequest, err.Error())
		return
	}

	// 验证请求
	if len(req.BookIds) == 0 {
		middleware.AbortWithError(c, http.StatusBadRequest, "BookIds cannot be empty")
		return
	}

	patch := req.Metadata.ToPatch()

	for _, bookID := range req.BookIds {
		if err := h.bookService.PatchMetadata(c.Request.Context(), bookID, patch); err != nil {
			log.Printf("[ERROR] Failed to update metadata for book %s: %v", bookID, err)
			// 继续处理其他书籍，不中断整个批量操作
		}
	}

	c.Status(http.StatusNoContent)
}

// BatchUpdateThumbnails 批量更新书籍缩略图
// @Summary 批量更新书籍缩略图
// @Tags Books
// @Accept json
// @Param body body dto.BookThumbnailBatchUpdateDTO true "Batch update request"
// @Success 204
// @Failure 400 {object} middleware.ErrorResponse
// @Router /api/v1/books/thumbnails [patch]
func (h *BookHandler) BatchUpdateThumbnails(c *gin.Context) {
	var req dto.BookThumbnailBatchUpdateDTO
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.AbortWithError(c, http.StatusBadRequest, err.Error())
		return
	}

	// 验证请求
	if len(req.BookIds) == 0 {
		middleware.AbortWithError(c, http.StatusBadRequest, "BookIds cannot be empty")
		return
	}
	if !h.requireVisibleThumbnailBooks(c, req.BookIds) {
		return
	}

	if h.thumbnailService == nil {
		middleware.AbortWithError(c, http.StatusServiceUnavailable, "Thumbnail service not available")
		return
	}

	// 根据 ThumbnailType 批量更新缩略图
	// GENERATED: 重新生成缩略图
	// SIDECAR: 使用 sidecar 文件作为缩略图
	for _, bookID := range req.BookIds {
		switch req.ThumbnailType {
		case "GENERATED":
			// 重新生成缩略图（通常需要触发分析任务）
			if err := h.bookService.Analyze(c.Request.Context(), bookID); err != nil {
				log.Printf("[ERROR] Failed to regenerate thumbnail for book %s: %v", bookID, err)
			}
		case "SIDECAR":
			// 使用 sidecar 文件作为缩略图
			book, err := h.bookService.FindByID(c.Request.Context(), bookID)
			if err != nil {
				log.Printf("[ERROR] Failed to find book %s: %v", bookID, err)
				continue
			}

			bookPath := book.Path()

			// 计算 Sidecar 路径 (同名图片)
			ext := filepath.Ext(bookPath)
			basePath := strings.TrimSuffix(bookPath, ext)

			var sidecarPath string
			// 尝试常见图片扩展名
			for _, e := range []string{".jpg", ".jpeg", ".png", ".webp", ".tbn"} {
				path := basePath + e
				if _, err := os.Stat(path); err == nil {
					sidecarPath = path
					break
				}
			}

			if sidecarPath != "" {
				data, err := os.ReadFile(sidecarPath)
				if err != nil {
					log.Printf("[ERROR] Failed to read sidecar file %s: %v", sidecarPath, err)
					continue
				}

				mediaType := http.DetectContentType(data)
				thumb := &model.ThumbnailBook{
					BookID:    bookID,
					Thumbnail: data,
					Type:      model.ThumbnailBookTypeSidecar,
					Selected:  true,
					MediaType: mediaType,
					FileSize:  int64(len(data)),
				}

				if err := h.thumbnailService.AddBookThumbnailSidecar(c.Request.Context(), thumb); err != nil {
					abortContentError(c, err)
					return
				}
			} else {
				log.Printf("[WARN] No sidecar file found for book %s", bookID)
			}
		default:
			log.Printf("[WARN] Unknown thumbnail type %s for book %s", req.ThumbnailType, bookID)
		}
	}

	c.Status(http.StatusNoContent)
}

// BatchUpdateThumbnailsPut 批量更新书籍缩略图 (PUT)
// @Summary 批量更新书籍缩略图
// @Tags Books
// @Accept json
// @Param body body dto.BookThumbnailBatchUpdateDTO true "Batch update request"
// @Success 204
// @Failure 400 {object} middleware.ErrorResponse
// @Router /api/v1/books/thumbnails [put]
func (h *BookHandler) BatchUpdateThumbnailsPut(c *gin.Context) {
	var req dto.BookThumbnailBatchUpdateDTO
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.AbortWithError(c, http.StatusBadRequest, err.Error())
		return
	}

	// 验证请求
	if len(req.BookIds) == 0 {
		middleware.AbortWithError(c, http.StatusBadRequest, "BookIds cannot be empty")
		return
	}
	if !h.requireVisibleThumbnailBooks(c, req.BookIds) {
		return
	}

	if h.thumbnailService == nil {
		middleware.AbortWithError(c, http.StatusServiceUnavailable, "Thumbnail service not available")
		return
	}

	// 根据 ThumbnailType 批量更新缩略图
	// GENERATED: 重新生成缩略图
	// SIDECAR: 使用 sidecar 文件作为缩略图
	for _, bookID := range req.BookIds {
		switch req.ThumbnailType {
		case "GENERATED":
			// 重新生成缩略图（通常需要触发分析任务）
			if err := h.bookService.Analyze(c.Request.Context(), bookID); err != nil {
				log.Printf("[ERROR] Failed to regenerate thumbnail for book %s: %v", bookID, err)
			}
		case "SIDECAR":
			// 使用 sidecar 文件作为缩略图
			book, err := h.bookService.FindByID(c.Request.Context(), bookID)
			if err != nil {
				log.Printf("[ERROR] Failed to find book %s: %v", bookID, err)
				continue
			}

			bookPath := book.Path()

			// 计算 Sidecar 路径 (同名图片)
			ext := filepath.Ext(bookPath)
			basePath := strings.TrimSuffix(bookPath, ext)

			var sidecarPath string
			// 尝试常见图片扩展名
			for _, e := range []string{".jpg", ".jpeg", ".png", ".webp", ".tbn"} {
				path := basePath + e
				if _, err := os.Stat(path); err == nil {
					sidecarPath = path
					break
				}
			}

			if sidecarPath != "" {
				data, err := os.ReadFile(sidecarPath)
				if err != nil {
					log.Printf("[ERROR] Failed to read sidecar file %s: %v", sidecarPath, err)
					continue
				}

				mediaType := http.DetectContentType(data)
				thumb := &model.ThumbnailBook{
					BookID:    bookID,
					Thumbnail: data,
					Type:      model.ThumbnailBookTypeSidecar,
					Selected:  true,
					MediaType: mediaType,
					FileSize:  int64(len(data)),
				}

				if err := h.thumbnailService.AddBookThumbnailSidecar(c.Request.Context(), thumb); err != nil {
					abortContentError(c, err)
					return
				}
			} else {
				log.Printf("[WARN] No sidecar file found for book %s", bookID)
			}
		default:
			log.Printf("[WARN] Unknown thumbnail type %s for book %s", req.ThumbnailType, bookID)
		}
	}

	c.Status(http.StatusNoContent)
}

func (h *BookHandler) requireVisibleThumbnailBooks(c *gin.Context, bookIDs []string) bool {
	for _, bookID := range bookIDs {
		if _, ok := requireVisibleBookID(c, h.userService, h.bookDtoRepo, bookID); !ok {
			return false
		}
	}
	return true
}

// DeleteFile 删除书籍文件
// @Summary 删除书籍文件
// @Tags Books
// @Param id path string true "Book ID"
// @Success 202 "File deletion task accepted"
// @Failure 404 {object} middleware.ErrorResponse
// @Router /api/v1/books/{id}/file [delete]
func (h *BookHandler) DeleteFile(c *gin.Context) {
	id := c.Param("id")

	if err := h.bookService.RequestFileDeletion(c.Request.Context(), id); err != nil {
		if errors.Is(err, model.ErrBookNotFound) {
			middleware.AbortWithError(c, http.StatusNotFound, "Book not found")
			return
		}
		middleware.AbortWithError(c, http.StatusInternalServerError, "Failed to request book file deletion")
		return
	}
	c.Status(http.StatusAccepted)
}
