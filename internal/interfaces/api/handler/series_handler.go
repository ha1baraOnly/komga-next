package handler

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/domain/service"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/dto"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/middleware"
)

// SeriesHandler 系列处理器
type SeriesHandler struct {
	seriesService     service.SeriesService
	bookService       service.BookService
	userService       service.UserService
	thumbnailService  service.ThumbnailService
	progressService   service.ReadProgressService
	collectionService service.CollectionService
	seriesDtoRepo     repository.SeriesDtoRepository
	bookDtoRepo       repository.BookDtoRepository
	taskRepo          repository.TaskRepository
	referentialRepo   repository.ReferentialRepository
}

// SeriesHandlerOption 可选依赖
type SeriesHandlerOption func(*SeriesHandler)

// WithSeriesThumbnailService 注入缩略图服务
func WithSeriesThumbnailService(s service.ThumbnailService) SeriesHandlerOption {
	return func(h *SeriesHandler) {
		h.thumbnailService = s
	}
}

// WithSeriesTaskRepo 注入任务仓库
func WithSeriesTaskRepo(r repository.TaskRepository) SeriesHandlerOption {
	return func(h *SeriesHandler) {
		h.taskRepo = r
	}
}

// WithSeriesProgressService 注入阅读进度服务
func WithSeriesProgressService(s service.ReadProgressService) SeriesHandlerOption {
	return func(h *SeriesHandler) {
		h.progressService = s
	}
}

// WithSeriesCollectionService 注入合集服务
func WithSeriesCollectionService(s service.CollectionService) SeriesHandlerOption {
	return func(h *SeriesHandler) {
		h.collectionService = s
	}
}

// WithSeriesDtoRepo 注入系列 DTO 仓库
func WithSeriesDtoRepo(r repository.SeriesDtoRepository) SeriesHandlerOption {
	return func(h *SeriesHandler) {
		h.seriesDtoRepo = r
	}
}

// WithSeriesBookDtoRepo 注入书籍 DTO 仓库
func WithSeriesBookDtoRepo(r repository.BookDtoRepository) SeriesHandlerOption {
	return func(h *SeriesHandler) {
		h.bookDtoRepo = r
	}
}

// WithSeriesUserService 注入用户服务
func WithSeriesUserService(s service.UserService) SeriesHandlerOption {
	return func(h *SeriesHandler) {
		h.userService = s
	}
}

// WithSeriesReferentialRepo 注入引用数据仓库
func WithSeriesReferentialRepo(r repository.ReferentialRepository) SeriesHandlerOption {
	return func(h *SeriesHandler) {
		h.referentialRepo = r
	}
}

// NewSeriesHandler 创建系列处理器
func NewSeriesHandler(seriesService service.SeriesService, bookService service.BookService, opts ...SeriesHandlerOption) *SeriesHandler {
	h := &SeriesHandler{
		seriesService: seriesService,
		bookService:   bookService,
	}
	for _, opt := range opts {
		opt(h)
	}
	return h
}

// RegisterRoutes 注册路由
func (h *SeriesHandler) RegisterRoutes(router *gin.RouterGroup) {
	group := router.Group("/series")
	{
		group.GET("", h.GetAll)
		group.POST("/list", h.GetAllPost)
		group.GET("/latest", h.GetLatest)
		group.GET("/new", h.GetNew)
		group.GET("/updated", h.GetUpdated)
		group.GET("/alphabetical-groups", h.GetAlphabeticalGroups)
		group.POST("/list/alphabetical-groups", h.GetAlphabeticalGroupsPost)
		group.GET("/release-dates", h.GetReleaseDates)
		group.GET("/:id", h.GetByID)
		group.PATCH("/:id", middleware.RequireRole("ADMIN"), h.Update)
		group.DELETE("/:id", h.Delete)
		group.GET("/:id/file", h.GetSeriesFile)
		group.DELETE("/:id/file", middleware.RequireRole("ADMIN"), h.DeleteSeriesFile)
		group.GET("/:id/books", h.GetBooks)
		group.GET("/:id/metadata", h.GetMetadata)
		group.PATCH("/:id/metadata", middleware.RequireRole("ADMIN"), h.UpdateMetadata)
		group.GET("/:id/thumbnail", h.GetThumbnail)
		group.PUT("/:id/thumbnail", middleware.RequireRole("ADMIN"), h.PutThumbnail)
		group.POST("/:id/thumbnails", middleware.RequireRole("ADMIN"), h.UploadThumbnail)
		group.DELETE("/:id/thumbnail", middleware.RequireRole("ADMIN"), h.DeleteThumbnail)
		group.GET("/:id/thumbnails", h.GetThumbnails)
		group.GET("/:id/thumbnails/:thumbnailId", h.GetThumbnailByID)
		group.DELETE("/:id/thumbnails/:thumbnailId", middleware.RequireRole("ADMIN"), h.DeleteThumbnailByID)
		group.PUT("/:id/thumbnails/:thumbnailId/selected", middleware.RequireRole("ADMIN"), h.SetThumbnailSelected)
		group.GET("/:id/collections", h.GetSeriesCollections)
		group.POST("/:id/read-progress", h.MarkSeriesAsRead)
		group.DELETE("/:id/read-progress", h.DeleteSeriesReadProgress)
		group.POST("/:id/analyze", middleware.RequireRole("ADMIN"), h.Analyze)
		group.POST("/:id/scan", middleware.RequireRole("ADMIN"), h.Scan)
		group.POST("/:id/metadata/refresh", middleware.RequireRole("ADMIN"), h.RefreshMetadata)
	}
}

// GetAll 获取系列列表
// @Summary 获取系列列表
// @Tags Series
// @Produce json
// @Param page query int false "Page number (0-based)"
// @Param size query int false "Page size"
// @Param sort query []string false "Sort clauses"
// @Param library_id query string false "Library ID"
// @Param deleted query bool false "Filter deleted series"
// @Param search query string false "Search term"
// @Success 200 {object} dto.PageResponse[dto.SeriesDTO]
// @Failure 500 {object} middleware.ErrorResponse
// @Router /api/v1/series [get]
func (h *SeriesHandler) GetAll(c *gin.Context) {
	page, size := middleware.GetPageRequest(c)
	search, requestedLibraryIDs := seriesGetSearch(c)

	// DEBUG: 打印请求参数
	log.Printf("[DEBUG] GetAll Series Request: page=%d, size=%d, library_id=%s, deleted=%s, search=%s, raw_query=%s",
		page, size, c.Query("library_id"), c.Query("deleted"), search.FullTextSearch, c.Request.URL.RawQuery)

	// 解析排序参数
	var sorts []model.Sort
	sortParams := c.QueryArray("sort")
	log.Printf("[DEBUG] GetAll Series: sortParams=%+v", sortParams)
	for _, s := range sortParams {
		parts := strings.Split(s, ",")
		property := parts[0]
		direction := "ASC"
		if len(parts) > 1 && strings.ToUpper(parts[1]) == "DESC" {
			direction = "DESC"
		}
		log.Printf("[DEBUG] GetAll Series: parsed sort property=%s, direction=%s", property, direction)
		sorts = append(sorts, model.Sort{Property: property, Direction: direction})
	}

	pageable := model.NewPageable(page, size, sorts...)

	// 使用 seriesDtoRepo 获取完整数据
	if h.seriesDtoRepo != nil {
		log.Printf("[DEBUG] SeriesSearch: FullTextSearch=%s, HasCondition=%v", search.FullTextSearch, search.Condition != nil)

		searchCtx, ok := requireSearchContext(c, h.userService, requestedLibraryIDs)
		if !ok {
			return
		}
		result, err := h.seriesDtoRepo.FindAllWithSearch(c.Request.Context(), search, searchCtx, pageable)
		if err != nil {
			log.Printf("[DEBUG] FindAllWithSearch Error: %v", err)
			middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
			return
		}
		log.Printf("[DEBUG] FindAllWithSearch Result: total=%d, returned=%d", result.TotalElements, len(result.Content))
		c.JSON(http.StatusOK, dto.NewPageResponse(dto.ToSeriesDTOListFromRepository(result.Content), result.TotalElements, page, size))
		return
	}

	// fallback: 使用 seriesService
	query := model.SearchQuery{}
	if libraryID := c.Query("library_id"); libraryID != "" {
		query.AllOf = append(query.AllOf, model.NewSearchCondition(model.SearchConditionLibraryID, model.SearchOperatorIs, libraryID))
	}
	series, total, err := h.seriesService.Search(c.Request.Context(), query, pageable)
	if err != nil {
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}

	c.JSON(http.StatusOK, dto.NewPageResponse(dto.ToSeriesDTOList(series), total, page, size))
}

func seriesGetSearch(c *gin.Context) (model.SeriesSearch, []string) {
	search := model.SeriesSearch{FullTextSearch: c.Query("search")}
	if deleted := c.Query("deleted"); deleted != "" {
		operator := model.OpIsFalse
		if deleted == "true" {
			operator = model.OpIsTrue
		}
		search.Condition = &model.DeletedCondition{Operator: model.BooleanOp{Operator: operator}}
	}
	if libraries := c.QueryArray("library_id"); len(libraries) > 0 {
		return search, normalizeRequestedLibraryIDs(libraries)
	}
	return search, nil
}

// GetAllPost 获取系列列表 (POST)
// @Summary 搜索系列列表
// @Tags Series
// @Accept json
// @Produce json
// @Param request body dto.SeriesSearchRequest true "Series search request"
// @Success 200 {object} dto.PageResponse[dto.SeriesDTO]
// @Failure 400 {object} middleware.ErrorResponse
// @Failure 500 {object} middleware.ErrorResponse
// @Router /api/v1/series/list [post]
func (h *SeriesHandler) GetAllPost(c *gin.Context) {
	req, page, size, pageable, err := parseSeriesSearchRequest(c)
	if err != nil {
		middleware.AbortWithError(c, http.StatusBadRequest, err.Error())
		return
	}

	if h.seriesDtoRepo != nil {
		h.getAllPostViaSeriesDTORepo(c, req, pageable, page, size)
		return
	}

	h.getAllPostViaSeriesService(c, pageable, page, size)
}

func parseSeriesSearchRequest(c *gin.Context) (*dto.SeriesSearchRequest, int, int, model.Pageable, error) {
	var req dto.SeriesSearchRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		return nil, 0, 0, model.Pageable{}, err
	}

	mergeSeriesSearchQueryParams(c, &req)
	page, size := resolveSeriesSearchPagination(req.Page, req.Size, req.Unpaged)
	sorts := parseSeriesSearchSorts(req.Sort, req.FullTextSearch)

	return &req, page, size, model.NewPageable(page, size, sorts...), nil
}

func mergeSeriesSearchQueryParams(c *gin.Context, req *dto.SeriesSearchRequest) {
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

func resolveSeriesSearchPagination(page, size int, unpaged bool) (int, int) {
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

func parseSeriesSearchSorts(rawSort []string, fullTextSearch string) []model.Sort {
	log.Printf("[DEBUG] GetAllPost Series: req.Sort(raw)=%+v", rawSort)
	sorts := make([]model.Sort, 0, len(rawSort))
	hasSortParam := len(rawSort) > 0
	for _, sortItem := range rawSort {
		properties, direction := parseSpringSortItem(sortItem)
		for _, property := range properties {
			property = strings.TrimSpace(property)
			if property == "" {
				continue
			}
			log.Printf("[DEBUG] GetAllPost Series: parsing sort property=%s, direction=%s", property, direction)
			sorts = append(sorts, model.Sort{Property: property, Direction: direction})
		}
	}
	if !hasSortParam && fullTextSearch != "" {
		return []model.Sort{{Property: "relevance", Direction: "ASC"}}
	}
	return sorts
}

func (h *SeriesHandler) getAllPostViaSeriesDTORepo(
	c *gin.Context,
	req *dto.SeriesSearchRequest,
	pageable model.Pageable,
	page int,
	size int,
) {
	search := model.SeriesSearch{FullTextSearch: req.FullTextSearch}
	if req.Condition != nil {
		search.Condition = req.Condition.Condition
	}

	log.Printf("[DEBUG] GetAllPost: FullTextSearch=%s, HasCondition=%v, Condition=%+v",
		search.FullTextSearch, search.Condition != nil, search.Condition)

	searchCtx, ok := requireSearchContext(c, h.userService, req.LibraryIDs)
	if !ok {
		return
	}
	result, err := h.seriesDtoRepo.FindAllWithSearch(c.Request.Context(), search, searchCtx, pageable)
	if err != nil {
		log.Printf("[DEBUG] GetAllPost FindAllWithSearch Error: %v", err)
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}
	log.Printf("[DEBUG] GetAllPost Result: total=%d, returned=%d", result.TotalElements, len(result.Content))
	c.JSON(http.StatusOK, dto.NewPageResponse(dto.ToSeriesDTOListFromRepository(result.Content), result.TotalElements, page, size))
}

func (h *SeriesHandler) getAllPostViaSeriesService(c *gin.Context, pageable model.Pageable, page, size int) {
	query := model.SearchQuery{}
	series, total, err := h.seriesService.Search(c.Request.Context(), query, pageable)
	if err != nil {
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}

	c.JSON(http.StatusOK, dto.NewPageResponse(dto.ToSeriesDTOList(series), total, page, size))
}

// GetLatest 获取最新系列
// @Summary 获取最新系列
// @Tags Series
// @Produce json
// @Param page query int false "Page number (0-based)"
// @Param size query int false "Page size"
// @Success 200 {object} dto.PageResponse[dto.SeriesDTO]
// @Failure 500 {object} middleware.ErrorResponse
// @Router /api/v1/series/latest [get]
func (h *SeriesHandler) GetLatest(c *gin.Context) {
	page, size := middleware.GetPageRequest(c)
	userID := middleware.GetUserID(c)
	sorts := []model.Sort{{Property: "lastModifiedDate", Direction: "DESC"}}
	pageable := model.NewPageable(page, size, sorts...)

	if h.seriesDtoRepo != nil {
		searchCtx := model.SearchContext{UserID: userID}
		result, err := h.seriesDtoRepo.FindAllWithSearch(c.Request.Context(), model.SeriesSearch{}, searchCtx, pageable)
		if err != nil {
			middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
			return
		}
		c.JSON(http.StatusOK, dto.NewPageResponse(dto.ToSeriesDTOListFromRepository(result.Content), result.TotalElements, page, size))
		return
	}

	query := model.SearchQuery{}
	series, total, err := h.seriesService.Search(c.Request.Context(), query, pageable)
	if err != nil {
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}

	c.JSON(http.StatusOK, dto.NewPageResponse(dto.ToSeriesDTOList(series), total, page, size))
}

// GetNew 获取最新添加系列
// @Summary 获取最新添加系列
// @Tags Series
// @Produce json
// @Param page query int false "Page number (0-based)"
// @Param size query int false "Page size"
// @Param library_id query string false "Library ID"
// @Param oneshot query bool false "Filter oneshot"
// @Success 200 {object} dto.PageResponse[dto.SeriesDTO]
// @Failure 500 {object} middleware.ErrorResponse
// @Router /api/v1/series/new [get]
func (h *SeriesHandler) GetNew(c *gin.Context) {
	page, size := middleware.GetPageRequest(c)
	userID := middleware.GetUserID(c)
	libraryID := c.Query("library_id")
	oneshot := c.Query("oneshot")

	// 按创建时间排序
	sorts := []model.Sort{{Property: "createdDate", Direction: "DESC"}}
	pageable := model.NewPageable(page, size, sorts...)

	if h.seriesDtoRepo != nil {
		search := model.SeriesSearch{}
		// 构建搜索条件
		if oneshot != "" {
			var conditions []model.SeriesCond
			// library_id handled via searchCtx.LibraryIDs
			switch oneshot {
			case "true":
				conditions = append(conditions, &model.OneShotCondition{
					Operator: model.BooleanOp{Operator: model.OpIsTrue},
				})
			case "false":
				conditions = append(conditions, &model.OneShotCondition{
					Operator: model.BooleanOp{Operator: model.OpIsFalse},
				})
			}
			if len(conditions) > 0 {
				search.Condition = &model.SeriesAllOf{Conditions: conditions}
			}
		}
		searchCtx := model.SearchContext{
			UserID: userID,
		}
		if libraryID != "" {
			searchCtx.LibraryIDs = strings.Split(libraryID, ",")
		}
		result, err := h.seriesDtoRepo.FindAllWithSearch(c.Request.Context(), search, searchCtx, pageable)
		if err != nil {
			middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
			return
		}
		c.JSON(http.StatusOK, dto.NewPageResponse(dto.ToSeriesDTOListFromRepository(result.Content), result.TotalElements, page, size))
		return
	}

	// fallback
	query := model.SearchQuery{}
	if libraryID != "" {
		query.AllOf = append(query.AllOf, model.NewSearchCondition(model.SearchConditionLibraryID, model.SearchOperatorIs, libraryID))
	}
	switch oneshot {
	case "true":
		query.AllOf = append(query.AllOf, model.NewSearchCondition(model.SearchConditionOneShot, model.SearchOperatorIs, true))
	case "false":
		query.AllOf = append(query.AllOf, model.NewSearchCondition(model.SearchConditionOneShot, model.SearchOperatorIs, false))
	}

	series, total, err := h.seriesService.Search(c.Request.Context(), query, pageable)
	if err != nil {
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}

	c.JSON(http.StatusOK, dto.NewPageResponse(dto.ToSeriesDTOList(series), total, page, size))
}

// GetByID 获取指定系列
// @Summary 获取指定系列
// @Tags Series
// @Produce json
// @Param id path string true "Series ID"
// @Success 200 {object} dto.SeriesDTO
// @Failure 404 {object} middleware.ErrorResponse
// @Failure 500 {object} middleware.ErrorResponse
// @Router /api/v1/series/{id} [get]
func (h *SeriesHandler) GetByID(c *gin.Context) {
	id := c.Param("id")
	userID := middleware.GetUserID(c)

	// 使用 seriesDtoRepo 获取完整数据（包括阅读进度）
	if h.seriesDtoRepo != nil {
		seriesDTO, err := h.seriesDtoRepo.FindByIDOrNull(c.Request.Context(), id, userID)
		if err != nil {
			middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
			return
		}
		if seriesDTO == nil {
			middleware.AbortWithError(c, http.StatusNotFound, "Series not found")
			return
		}
		c.JSON(http.StatusOK, dto.ToSeriesDTOFromRepo(seriesDTO))
		return
	}

	// fallback: 使用 seriesService
	series, err := h.seriesService.FindByID(c.Request.Context(), id)
	if err != nil {
		if err == model.ErrSeriesNotFound {
			middleware.AbortWithError(c, http.StatusNotFound, "Series not found")
		} else {
			middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		}
		return
	}
	c.JSON(http.StatusOK, dto.ToSeriesDTO(series))
}

// Update 更新系列（用于 PATCH /:id - 主要更新元数据）
// @Summary 更新系列元数据
// @Tags Series
// @Accept json
// @Produce json
// @Param id path string true "Series ID"
// @Param request body dto.UpdateSeriesMetadataRequest true "Series metadata update"
// @Success 200 {object} dto.SeriesDTO
// @Failure 400 {object} middleware.ErrorResponse
// @Failure 404 {object} middleware.ErrorResponse
// @Failure 500 {object} middleware.ErrorResponse
// @Router /api/v1/series/{id} [patch]
func (h *SeriesHandler) Update(c *gin.Context) {
	id := c.Param("id")
	var req dto.UpdateSeriesMetadataRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.AbortWithError(c, http.StatusBadRequest, err.Error())
		return
	}

	update := req.ToUpdate()

	if err := h.seriesService.UpdateMetadata(c.Request.Context(), id, update); err != nil {
		if err == model.ErrSeriesNotFound {
			middleware.AbortWithError(c, http.StatusNotFound, "Series not found")
		} else {
			middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		}
		return
	}

	// 返回更新后的系列
	series, _ := h.seriesService.FindByID(c.Request.Context(), id)
	c.JSON(http.StatusOK, dto.ToSeriesDTO(series))
}

// Delete 删除系列
// @Summary 删除系列
// @Tags Series
// @Param id path string true "Series ID"
// @Success 204
// @Failure 404 {object} middleware.ErrorResponse
// @Failure 500 {object} middleware.ErrorResponse
// @Router /api/v1/series/{id} [delete]
func (h *SeriesHandler) Delete(c *gin.Context) {
	id := c.Param("id")
	if err := h.seriesService.Delete(c.Request.Context(), id); err != nil {
		if err == model.ErrSeriesNotFound {
			middleware.AbortWithError(c, http.StatusNotFound, "Series not found")
		} else {
			middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		}
		return
	}
	c.Status(http.StatusNoContent)
}

// GetBooks 获取系列下的书籍
// @Summary 获取系列下的书籍
// @Tags Series
// @Produce json
// @Param id path string true "Series ID"
// @Param page query int false "Page number (0-based)"
// @Param size query int false "Page size"
// @Param sort query []string false "Sort clauses"
// @Param media_status query string false "Media status filter"
// @Param deleted query bool false "Filter deleted books"
// @Success 200 {object} dto.PageResponse[dto.BookDTO]
// @Failure 500 {object} middleware.ErrorResponse
// @Router /api/v1/series/{id}/books [get]
func (h *SeriesHandler) GetBooks(c *gin.Context) {
	id := c.Param("id")
	page, size := middleware.GetPageRequest(c)
	userID := middleware.GetUserID(c)

	// Handle Sort from query
	sortParams := c.QueryArray("sort")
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
		sorts = append(sorts, model.Sort{Property: property, Direction: direction})
	}

	pageable := model.NewPageable(page, size, sorts...)

	// 构建搜索条件
	var conditions []model.SearchCondition
	conditions = append(conditions, model.NewSearchCondition(model.SearchConditionSeriesID, model.SearchOperatorIs, id))

	// media_status 过滤
	if mediaStatus := c.Query("media_status"); mediaStatus != "" {
		conditions = append(conditions, model.NewSearchCondition(model.SearchConditionMediaStatus, model.SearchOperatorIs, mediaStatus))
	}

	// deleted 过滤
	if deleted := c.Query("deleted"); deleted != "" {
		conditions = append(conditions, model.NewSearchCondition(model.SearchConditionDeleted, model.SearchOperatorIs, deleted))
	}

	search := model.BookSearch{Condition: &model.SearchQuery{AllOf: conditions}}
	searchCtx := model.SearchContext{UserID: userID}

	pageResult, err := h.bookDtoRepo.FindAllWithSearch(c.Request.Context(), search, searchCtx, pageable)
	if err != nil {
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}

	c.JSON(http.StatusOK, dto.NewPageResponse(dto.ToBookDTOListFromRepository(pageResult.Content), pageResult.TotalElements, page, size))
}

// GetMetadata 获取系列元数据
// @Summary 获取系列元数据
// @Tags Series
// @Produce json
// @Param id path string true "Series ID"
// @Success 200 {object} dto.SeriesMetadataDTO
// @Failure 404 {object} middleware.ErrorResponse
// @Failure 500 {object} middleware.ErrorResponse
// @Router /api/v1/series/{id}/metadata [get]
func (h *SeriesHandler) GetMetadata(c *gin.Context) {
	id := c.Param("id")
	metadata, err := h.seriesService.GetMetadata(c.Request.Context(), id)
	if err != nil {
		if err == model.ErrSeriesNotFound {
			middleware.AbortWithError(c, http.StatusNotFound, "Series not found")
		} else {
			middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		}
		return
	}
	c.JSON(http.StatusOK, dto.ToSeriesMetadataDTO(metadata))
}

// UpdateMetadata 更新系列元数据
// @Summary 更新系列元数据
// @Tags Series
// @Accept json
// @Produce json
// @Param id path string true "Series ID"
// @Param request body dto.UpdateSeriesMetadataRequest true "Series metadata update"
// @Success 200 {object} dto.SeriesMetadataDTO
// @Failure 400 {object} middleware.ErrorResponse
// @Failure 404 {object} middleware.ErrorResponse
// @Failure 500 {object} middleware.ErrorResponse
// @Router /api/v1/series/{id}/metadata [patch]
func (h *SeriesHandler) UpdateMetadata(c *gin.Context) {
	id := c.Param("id")
	var req dto.UpdateSeriesMetadataRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.AbortWithError(c, http.StatusBadRequest, err.Error())
		return
	}

	update := req.ToUpdate()
	if err := h.seriesService.UpdateMetadata(c.Request.Context(), id, update); err != nil {
		if err == model.ErrSeriesNotFound {
			middleware.AbortWithError(c, http.StatusNotFound, "Series not found")
		} else {
			middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		}
		return
	}

	// 重新获取元数据以返回更新后的状态
	updatedMeta, _ := h.seriesService.GetMetadata(c.Request.Context(), id)
	c.JSON(http.StatusOK, dto.ToSeriesMetadataDTO(updatedMeta))
}

// GetThumbnail 获取系列缩略图
// @Summary 获取系列缩略图
// @Tags Series
// @Produce image/jpeg,image/png,image/webp
// @Param id path string true "Series ID"
// @Success 200 {file} binary
// @Router /api/v1/series/{id}/thumbnail [get]
func (h *SeriesHandler) GetThumbnail(c *gin.Context) {
	scope, ok := requireVisibleSeries(c, h.userService, h.seriesDtoRepo)
	if !ok {
		return
	}
	id := c.Param("id")

	if h.thumbnailService == nil {
		abortContentError(c, model.ErrAuthorizationUnavailable)
		return
	}

	data, contentType, err := h.thumbnailService.GetSeriesThumbnail(c.Request.Context(), id, scope.UserID)
	if err != nil {
		abortContentError(c, err)
		return
	}

	c.Header("Cache-Control", "private, max-age=3600")
	c.Data(http.StatusOK, contentType, data)
}

// DeleteThumbnail 删除系列缩略图
// @Summary 删除系列缩略图
// @Tags Series
// @Param id path string true "Series ID"
// @Success 202
// @Failure 404 {object} middleware.ErrorResponse
// @Router /api/v1/series/{id}/thumbnail [delete]
func (h *SeriesHandler) DeleteThumbnail(c *gin.Context) {
	if _, ok := requireVisibleSeries(c, h.userService, h.seriesDtoRepo); !ok {
		return
	}
	id := c.Param("id")

	if h.thumbnailService == nil {
		abortContentError(c, model.ErrAuthorizationUnavailable)
		return
	}

	if err := h.thumbnailService.DeleteSelectedSeriesThumbnail(c.Request.Context(), id); err != nil {
		abortContentError(c, err)
		return
	}
	c.Status(http.StatusAccepted)
}

// GetThumbnails 获取系列所有缩略图
// @Summary 获取系列所有缩略图
// @Tags Series
// @Produce json
// @Param id path string true "Series ID"
// @Success 200 {array} dto.ThumbnailSeriesDTO
// @Failure 404 {object} middleware.ErrorResponse
// @Router /api/v1/series/{id}/thumbnails [get]
func (h *SeriesHandler) GetThumbnails(c *gin.Context) {
	if _, ok := requireVisibleSeries(c, h.userService, h.seriesDtoRepo); !ok {
		return
	}
	id := c.Param("id")

	if h.thumbnailService == nil {
		abortContentError(c, model.ErrAuthorizationUnavailable)
		return
	}

	thumbnails, err := h.thumbnailService.GetSeriesThumbnails(c.Request.Context(), id)
	if err != nil {
		abortContentError(c, err)
		return
	}

	result := make([]dto.ThumbnailSeriesDTO, len(thumbnails))
	for i, t := range thumbnails {
		result[i] = dto.ToThumbnailSeriesDTO(t)
	}

	c.JSON(http.StatusOK, result)
}

// GetThumbnailByID 获取指定缩略图
// @Summary 获取指定缩略图
// @Tags Series
// @Produce image/jpeg
// @Param id path string true "Series ID"
// @Param thumbnailId path string true "Thumbnail ID"
// @Success 200 {file} binary
// @Failure 404 {object} middleware.ErrorResponse
// @Router /api/v1/series/{id}/thumbnails/{thumbnailId} [get]
func (h *SeriesHandler) GetThumbnailByID(c *gin.Context) {
	if _, ok := requireVisibleSeries(c, h.userService, h.seriesDtoRepo); !ok {
		return
	}
	seriesID := c.Param("id")
	thumbnailID := c.Param("thumbnailId")

	if h.thumbnailService == nil {
		abortContentError(c, model.ErrAuthorizationUnavailable)
		return
	}

	data, contentType, err := h.thumbnailService.GetSeriesThumbnailByID(c.Request.Context(), seriesID, thumbnailID)
	if err != nil {
		abortContentError(c, err)
		return
	}

	c.Header("Cache-Control", "private, max-age=3600")
	c.Data(http.StatusOK, contentType, data)
}

// DeleteThumbnailByID 删除指定缩略图
// @Summary 删除指定缩略图
// @Tags Series
// @Param id path string true "Series ID"
// @Param thumbnailId path string true "Thumbnail ID"
// @Success 202
// @Failure 404 {object} middleware.ErrorResponse
// @Router /api/v1/series/{id}/thumbnails/{thumbnailId} [delete]
func (h *SeriesHandler) DeleteThumbnailByID(c *gin.Context) {
	if _, ok := requireVisibleSeries(c, h.userService, h.seriesDtoRepo); !ok {
		return
	}
	seriesID := c.Param("id")
	thumbnailID := c.Param("thumbnailId")

	if h.thumbnailService == nil {
		abortContentError(c, model.ErrAuthorizationUnavailable)
		return
	}

	err := h.thumbnailService.DeleteSeriesThumbnail(c.Request.Context(), seriesID, thumbnailID)
	if err != nil {
		abortContentError(c, err)
		return
	}

	c.Status(http.StatusAccepted)
}

// PutThumbnail 上传系列缩略图(PUT方式)
// @Summary 上传系列缩略图(PUT方式)
// @Tags Series Thumbnail
// @Accept multipart/form-data
// @Produce json
// @Param id path string true "Series ID"
// @Param file formData file true "Thumbnail image file"
// @Success 200 {object} dto.ThumbnailSeriesDTO
// @Failure 404 {object} middleware.ErrorResponse
// @Failure 415 {object} middleware.ErrorResponse
// @Router /api/v1/series/{id}/thumbnail [put]
func (h *SeriesHandler) PutThumbnail(c *gin.Context) {
	if _, ok := requireVisibleSeries(c, h.userService, h.seriesDtoRepo); !ok {
		return
	}
	seriesID := c.Param("id")

	if h.thumbnailService == nil {
		abortContentError(c, model.ErrAuthorizationUnavailable)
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

	thumbnail := &model.ThumbnailSeries{
		SeriesID:  seriesID,
		Thumbnail: fileBytes,
		Type:      model.ThumbnailSeriesTypeUserUploaded,
		Selected:  true, // PUT方式默认设为选中
		MediaType: mediaType,
		FileSize:  int64(len(fileBytes)),
	}

	result, err := h.thumbnailService.AddSeriesThumbnail(c.Request.Context(), thumbnail, true)
	if err != nil {
		abortContentError(c, err)
		return
	}

	c.JSON(http.StatusOK, dto.ToThumbnailSeriesDTO(result))
}

// UploadThumbnail 上传系列缩略图
// @Summary 上传系列缩略图
// @Tags Series Thumbnail
// @Accept multipart/form-data
// @Produce json
// @Param id path string true "Series ID"
// @Param file formData file true "Thumbnail image file"
// @Param selected formData bool false "Set as selected thumbnail"
// @Success 200 {object} dto.ThumbnailSeriesDTO
// @Failure 404 {object} middleware.ErrorResponse
// @Failure 415 {object} middleware.ErrorResponse
// @Router /api/v1/series/{id}/thumbnails [post]
func (h *SeriesHandler) UploadThumbnail(c *gin.Context) {
	if _, ok := requireVisibleSeries(c, h.userService, h.seriesDtoRepo); !ok {
		return
	}
	seriesID := c.Param("id")

	if h.thumbnailService == nil {
		abortContentError(c, model.ErrAuthorizationUnavailable)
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

	thumbnail := &model.ThumbnailSeries{
		SeriesID:  seriesID,
		Thumbnail: fileBytes,
		Type:      model.ThumbnailSeriesTypeUserUploaded,
		Selected:  selected,
		MediaType: mediaType,
		FileSize:  int64(len(fileBytes)),
	}

	result, err := h.thumbnailService.AddSeriesThumbnail(c.Request.Context(), thumbnail, selected)
	if err != nil {
		abortContentError(c, err)
		return
	}

	c.JSON(http.StatusOK, dto.ToThumbnailSeriesDTO(result))
}

// SetThumbnailSelected 设置选中的缩略图
// @Summary 设置选中的缩略图
// @Tags Series Thumbnail
// @Param id path string true "Series ID"
// @Param thumbnailId path string true "Thumbnail ID"
// @Success 202
// @Failure 404 {object} middleware.ErrorResponse
// @Router /api/v1/series/{id}/thumbnails/{thumbnailId}/selected [put]
func (h *SeriesHandler) SetThumbnailSelected(c *gin.Context) {
	if _, ok := requireVisibleSeries(c, h.userService, h.seriesDtoRepo); !ok {
		return
	}
	seriesID := c.Param("id")
	thumbnailID := c.Param("thumbnailId")

	if h.thumbnailService == nil {
		abortContentError(c, model.ErrAuthorizationUnavailable)
		return
	}

	if err := h.thumbnailService.SetSeriesThumbnailSelected(c.Request.Context(), seriesID, thumbnailID); err != nil {
		abortContentError(c, err)
		return
	}

	c.Status(http.StatusAccepted)
}

// GetUpdated 获取最近更新的系列
// @Summary 获取最近更新的系列
// @Tags Series
// @Produce json
// @Param page query int false "Page number"
// @Param size query int false "Page size"
// @Param library_id query string false "Library ID"
// @Param oneshot query bool false "Filter oneshot"
// @Success 200 {object} dto.PageResponse[dto.SeriesDTO]
// @Router /api/v1/series/updated [get]
func (h *SeriesHandler) GetUpdated(c *gin.Context) {
	page, size := middleware.GetPageRequest(c)
	userID := middleware.GetUserID(c)
	libraryID := c.Query("library_id")
	oneshot := c.Query("oneshot")

	// 按修改时间排序
	sorts := []model.Sort{{Property: "lastModifiedDate", Direction: "DESC"}}
	pageable := model.NewPageable(page, size, sorts...)

	if h.seriesDtoRepo != nil {
		search := model.SeriesSearch{}
		if oneshot != "" {
			var conditions []model.SeriesCond
			// library_id handled via searchCtx.LibraryIDs
			switch oneshot {
			case "true":
				conditions = append(conditions, &model.OneShotCondition{
					Operator: model.BooleanOp{Operator: model.OpIsTrue},
				})
			case "false":
				conditions = append(conditions, &model.OneShotCondition{
					Operator: model.BooleanOp{Operator: model.OpIsFalse},
				})
			}
			if len(conditions) > 0 {
				search.Condition = &model.SeriesAllOf{Conditions: conditions}
			}
		}
		searchCtx := model.SearchContext{
			UserID: userID,
		}
		if libraryID != "" {
			searchCtx.LibraryIDs = strings.Split(libraryID, ",")
		}
		result, err := h.seriesDtoRepo.FindAllWithSearch(c.Request.Context(), search, searchCtx, pageable)
		if err != nil {
			middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
			return
		}
		c.JSON(http.StatusOK, dto.NewPageResponse(dto.ToSeriesDTOListFromRepository(result.Content), result.TotalElements, page, size))
		return
	}

	// fallback
	query := model.SearchQuery{}
	if libraryID != "" {
		query.AllOf = append(query.AllOf, model.NewSearchCondition(model.SearchConditionLibraryID, model.SearchOperatorIs, libraryID))
	}
	switch oneshot {
	case "true":
		query.AllOf = append(query.AllOf, model.NewSearchCondition(model.SearchConditionOneShot, model.SearchOperatorIs, true))
	case "false":
		query.AllOf = append(query.AllOf, model.NewSearchCondition(model.SearchConditionOneShot, model.SearchOperatorIs, false))
	}

	series, total, err := h.seriesService.Search(c.Request.Context(), query, pageable)
	if err != nil {
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}

	c.JSON(http.StatusOK, dto.NewPageResponse(dto.ToSeriesDTOList(series), total, page, size))
}

// GetAlphabeticalGroups 获取系列字母分组
// @Summary 获取系列字母分组
// @Tags Series
// @Produce json
// @Success 200 {array} dto.GroupCountDTO
// @Router /api/v1/series/alphabetical-groups [get]
func (h *SeriesHandler) GetAlphabeticalGroups(c *gin.Context) {
	search, requestedLibraryIDs := seriesGetSearch(c)
	searchCtx, ok := requireSearchContext(c, h.userService, requestedLibraryIDs)
	if !ok {
		return
	}
	if h.seriesDtoRepo == nil {
		c.JSON(http.StatusOK, []dto.GroupCountDTO{})
		return
	}
	groups, err := h.seriesDtoRepo.CountByFirstCharacter(c.Request.Context(), search, searchCtx)
	if err != nil {
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}

	result := make([]dto.GroupCountDTO, len(groups))
	for i, g := range groups {
		result[i] = dto.GroupCountDTO{Group: g.Group, Count: int(g.Count)}
	}
	c.JSON(http.StatusOK, result)
}

// GetAlphabeticalGroupsPost POST 方式获取系列字母分组
// @Summary POST 方式获取系列字母分组
// @Tags Series
// @Accept json
// @Produce json
// @Success 200 {array} dto.GroupCountDTO
// @Router /api/v1/series/list/alphabetical-groups [post]
func (h *SeriesHandler) GetAlphabeticalGroupsPost(c *gin.Context) {
	var req dto.SeriesSearchRequest
	if err := c.ShouldBindJSON(&req); err != nil && err.Error() != "EOF" {
		middleware.AbortWithError(c, http.StatusBadRequest, err.Error())
		return
	}

	mergeSeriesSearchQueryParams(c, &req)
	search := model.SeriesSearch{FullTextSearch: req.FullTextSearch}
	if req.Condition != nil {
		search.Condition = req.Condition.Condition
	}

	searchCtx, ok := requireSearchContext(c, h.userService, req.LibraryIDs)
	if !ok {
		return
	}
	if h.seriesDtoRepo == nil {
		c.JSON(http.StatusOK, []dto.GroupCountDTO{})
		return
	}
	groups, err := h.seriesDtoRepo.CountByFirstCharacter(c.Request.Context(), search, searchCtx)
	if err != nil {
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}

	result := make([]dto.GroupCountDTO, len(groups))
	for i, g := range groups {
		result[i] = dto.GroupCountDTO{Group: g.Group, Count: int(g.Count)}
	}
	c.JSON(http.StatusOK, result)
}

// GetReleaseDates 获取系列发布日期列表
// @Summary 获取系列发布日期列表
// @Tags Series
// @Produce json
// @Param library_id query []string false "Library IDs"
// @Param collection_id query string false "Collection ID"
// @Success 200 {array} string
// @Router /api/v1/series/release-dates [get]
func (h *SeriesHandler) GetReleaseDates(c *gin.Context) {
	scope, ok := resourceSearchContext(c, h.userService)
	if !ok {
		return
	}
	scoped, ok := h.referentialRepo.(repository.ScopedReferentialRepository)
	if !ok {
		abortContentError(c, model.ErrAuthorizationUnavailable)
		return
	}

	libraryIDs := c.QueryArray("library_id")
	collectionID := c.Query("collection_id")
	var releaseDates []time.Time
	var err error
	ctx := c.Request.Context()

	switch {
	case len(libraryIDs) > 0:
		releaseDates, err = scoped.FindAllSeriesReleaseDatesByLibrariesWithContext(ctx, libraryIDs, scope)
	case collectionID != "":
		releaseDates, err = scoped.FindAllSeriesReleaseDatesByCollectionWithContext(ctx, collectionID, scope)
	default:
		releaseDates, err = scoped.FindAllSeriesReleaseDatesWithContext(ctx, scope)
	}
	if err != nil {
		abortContentError(c, err)
		return
	}

	c.JSON(http.StatusOK, convertDatesToYearStrings(releaseDates))
}

// convertDatesToYearStrings 将日期列表转换为年份字符串集合（去重）
func convertDatesToYearStrings(dates []time.Time) []string {
	yearSet := make(map[string]bool)
	for _, date := range dates {
		year := strconv.Itoa(date.Year())
		yearSet[year] = true
	}

	// 转换为切片并排序（降序）
	years := make([]string, 0, len(yearSet))
	for year := range yearSet {
		years = append(years, year)
	}

	// 简单的降序排序
	for i := 0; i < len(years)-1; i++ {
		for j := i + 1; j < len(years); j++ {
			if years[i] < years[j] {
				years[i], years[j] = years[j], years[i]
			}
		}
	}

	return years
}

// GetSeriesCollections 获取系列所属的集合
// @Summary 获取系列所属的集合
// @Tags Series
// @Produce json
// @Param id path string true "Series ID"
// @Success 200 {array} dto.CollectionDTO
// @Router /api/v1/series/{id}/collections [get]
func (h *SeriesHandler) GetSeriesCollections(c *gin.Context) {
	scope, ok := requireVisibleSeries(c, h.userService, h.seriesDtoRepo)
	if !ok {
		return
	}
	id := c.Param("id")

	visible, ok := h.collectionService.(service.CollectionVisibilityService)
	if !ok {
		abortContentError(c, model.ErrAuthorizationUnavailable)
		return
	}

	collections, err := visible.FindVisibleBySeriesID(c.Request.Context(), id, scope)
	if err != nil {
		abortContentError(c, err)
		return
	}

	result := make([]dto.CollectionDTO, len(collections))
	for i, col := range collections {
		result[i] = dto.ToCollectionDTO(col)
	}

	c.JSON(http.StatusOK, result)
}

// DeleteSeriesReadProgress 删除系列阅读进度
// @Summary 删除系列阅读进度
// @Tags Series
// @Param id path string true "Series ID"
// @Success 204
// @Router /api/v1/series/{id}/read-progress [delete]
func (h *SeriesHandler) DeleteSeriesReadProgress(c *gin.Context) {
	id := c.Param("id")
	userID := middleware.GetUserID(c)

	if h.progressService == nil {
		middleware.AbortWithError(c, http.StatusServiceUnavailable, "Progress service not available")
		return
	}

	// 检查系列是否存在
	_, err := h.seriesService.FindByID(c.Request.Context(), id)
	if err != nil {
		if err == model.ErrSeriesNotFound {
			middleware.AbortWithError(c, http.StatusNotFound, "Series not found")
		} else {
			middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		}
		return
	}

	if err := h.progressService.MarkSeriesAsUnread(c.Request.Context(), id, userID); err != nil {
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}

	c.Status(http.StatusNoContent)
}

// MarkSeriesAsRead 标记系列为已读
// @Summary 标记系列为已读
// @Description 将系列中所有书籍标记为已读
// @Tags Series
// @Param id path string true "Series ID"
// @Success 204
// @Router /api/v1/series/{id}/read-progress [post]
func (h *SeriesHandler) MarkSeriesAsRead(c *gin.Context) {
	id := c.Param("id")
	userID := middleware.GetUserID(c)

	if h.progressService == nil {
		middleware.AbortWithError(c, http.StatusServiceUnavailable, "Progress service not available")
		return
	}

	// 检查系列是否存在
	_, err := h.seriesService.FindByID(c.Request.Context(), id)
	if err != nil {
		if err == model.ErrSeriesNotFound {
			middleware.AbortWithError(c, http.StatusNotFound, "Series not found")
		} else {
			middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		}
		return
	}

	if err := h.progressService.MarkSeriesAsRead(c.Request.Context(), id, userID); err != nil {
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}

	c.Status(http.StatusNoContent)
}

// Scan queues an ordinary scan for one series.
// @Summary Scan series
// @Description Queue an ordinary scan and analyze only eligible books in this series when automatic analysis is enabled. Requires ADMIN.
// @Tags Series
// @Param id path string true "Series ID"
// @Success 202
// @Failure 401 {object} middleware.ErrorResponse
// @Failure 403 {object} middleware.ErrorResponse
// @Failure 404 {object} middleware.ErrorResponse
// @Failure 500 {object} middleware.ErrorResponse
// @Router /api/v1/series/{id}/scan [post]
func (h *SeriesHandler) Scan(c *gin.Context) {
	if h.seriesService == nil {
		middleware.AbortWithError(c, http.StatusInternalServerError, "Failed to scan series")
		return
	}
	if err := h.seriesService.Scan(c.Request.Context(), c.Param("id")); err != nil {
		if errors.Is(err, model.ErrSeriesNotFound) {
			middleware.AbortWithError(c, http.StatusNotFound, "Series not found")
			return
		}
		log.Printf("Failed to queue scan for series %s: %v", c.Param("id"), err)
		middleware.AbortWithError(c, http.StatusInternalServerError, "Failed to scan series")
		return
	}
	c.Status(http.StatusAccepted)
}

// Analyze 分析系列所有书籍
// @Summary 分析系列
// @Tags Series
// @Param id path string true "Series ID"
// @Success 202
// @Router /api/v1/series/{id}/analyze [post]
func (h *SeriesHandler) Analyze(c *gin.Context) {
	id := c.Param("id")

	if err := h.seriesService.Analyze(c.Request.Context(), id); err != nil {
		if err == model.ErrSeriesNotFound {
			middleware.AbortWithError(c, http.StatusNotFound, "Series not found")
			return
		}
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}

	c.Status(http.StatusAccepted)
}

// RefreshMetadata 刷新系列元数据
// @Summary 刷新系列元数据
// @Tags Series
// @Param id path string true "Series ID"
// @Success 202
// @Router /api/v1/series/{id}/metadata/refresh [post]
func (h *SeriesHandler) RefreshMetadata(c *gin.Context) {
	id := c.Param("id")

	if err := h.seriesService.RefreshMetadata(c.Request.Context(), id); err != nil {
		if err == model.ErrSeriesNotFound {
			middleware.AbortWithError(c, http.StatusNotFound, "Series not found")
			return
		}
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}

	c.Status(http.StatusAccepted)
}

// GetSeriesFile 下载系列打包文件
// @Summary 下载系列打包文件
// @Tags Series
// @Produce application/zip
// @Param id path string true "Series ID"
// @Success 200 {file} binary
// @Failure 404 {object} middleware.ErrorResponse
// @Router /api/v1/series/{id}/file [get]
func (h *SeriesHandler) GetSeriesFile(c *gin.Context) {
	id := c.Param("id")

	// 检查系列是否存在
	series, err := h.seriesService.FindByID(c.Request.Context(), id)
	if err != nil {
		if err == model.ErrSeriesNotFound {
			middleware.AbortWithError(c, http.StatusNotFound, "Series not found")
		} else {
			middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		}
		return
	}

	// 获取系列下所有书籍
	books, _, err := h.bookService.FindBySeriesID(c.Request.Context(), id, 0, 10000)
	if err != nil {
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}

	if len(books) == 0 {
		middleware.AbortWithError(c, http.StatusNotFound, "No books in series")
		return
	}

	// 设置响应头
	filename := url.PathEscape(series.Name + ".zip")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename*=UTF-8''%s", filename))
	c.Header("Content-Type", "application/zip")

	// 创建 ZIP writer
	zipWriter := zip.NewWriter(c.Writer)
	defer zipWriter.Close()

	for _, book := range books {
		bookPath := book.Path()

		file, err := os.Open(bookPath)
		if err != nil {
			continue // 跳过无法打开的文件
		}

		info, err := file.Stat()
		if err != nil {
			file.Close()
			continue
		}

		header, err := zip.FileInfoHeader(info)
		if err != nil {
			file.Close()
			continue
		}
		header.Name = filepath.Base(bookPath)
		header.Method = zip.Store // 不压缩，直接存储

		writer, err := zipWriter.CreateHeader(header)
		if err != nil {
			file.Close()
			continue
		}

		io.Copy(writer, file)
		file.Close()
	}
}

// DeleteSeriesFile 删除系列文件
// @Summary 删除系列文件
// @Tags Series
// @Param id path string true "Series ID"
// @Success 204
// @Failure 404 {object} middleware.ErrorResponse
// @Router /api/v1/series/{id}/file [delete]
func (h *SeriesHandler) DeleteSeriesFile(c *gin.Context) {
	id := c.Param("id")

	// 检查系列是否存在
	series, err := h.seriesService.FindByID(c.Request.Context(), id)
	if err != nil {
		if err == model.ErrSeriesNotFound {
			middleware.AbortWithError(c, http.StatusNotFound, "Series not found")
		} else {
			middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		}
		return
	}

	// 1. 先软删除系列并发布 SSE 事件，确保前端立即刷新
	if err := h.seriesService.SoftDeleteForFileDeletion(c.Request.Context(), id); err != nil {
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}

	// 2. 创建后台任务删除物理文件
	if h.taskRepo != nil {
		task := &model.Task{
			Type:     model.TaskTypeDeleteSeries,
			Priority: model.TaskPriorityHighValue,
			Status:   model.TaskStatusPending,
			Data: map[string]interface{}{
				"seriesId": series.ID,
			},
		}
		if err := h.taskRepo.Create(c.Request.Context(), task); err != nil {
			log.Printf("Failed to create delete series task: %v", err)
		}
		c.Status(http.StatusAccepted)
	} else {
		// 没有任务仓库时，直接同步删除文件
		if err := h.seriesService.DeleteFiles(c.Request.Context(), id); err != nil {
			log.Printf("Failed to delete series files: %v", err)
		}
		c.Status(http.StatusAccepted)
	}
}
