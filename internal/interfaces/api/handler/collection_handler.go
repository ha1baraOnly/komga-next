package handler

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/service"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/dto"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/middleware"
)

// CollectionHandler 合集处理器
type CollectionHandler struct {
	collectionService service.CollectionService
	seriesService     service.SeriesService
	thumbnailService  service.ThumbnailService
	userService       service.UserService
}

type CollectionHandlerOption func(*CollectionHandler)

func WithCollectionUserService(s service.UserService) CollectionHandlerOption {
	return func(h *CollectionHandler) { h.userService = s }
}

// NewCollectionHandler 创建合集处理器
func NewCollectionHandler(collectionService service.CollectionService, seriesService service.SeriesService, opts ...CollectionHandlerOption) *CollectionHandler {
	h := &CollectionHandler{
		collectionService: collectionService,
		seriesService:     seriesService,
	}
	for _, opt := range opts {
		opt(h)
	}
	return h
}

// NewCollectionHandlerWithThumbnail 创建合集处理器（带缩略图服务）
func NewCollectionHandlerWithThumbnail(collectionService service.CollectionService, seriesService service.SeriesService, thumbnailService service.ThumbnailService, opts ...CollectionHandlerOption) *CollectionHandler {
	h := NewCollectionHandler(collectionService, seriesService, opts...)
	h.thumbnailService = thumbnailService
	return h
}

// RegisterRoutes 注册路由
func (h *CollectionHandler) RegisterRoutes(router *gin.RouterGroup) {
	group := router.Group("/collections")
	{
		group.GET("", h.GetAll)
		group.POST("", middleware.RequireRole("ADMIN"), h.Create)
		group.GET("/:id", h.GetByID)
		group.PATCH("/:id", middleware.RequireRole("ADMIN"), h.Update)
		group.DELETE("/:id", middleware.RequireRole("ADMIN"), h.Delete)
		group.GET("/:id/series", h.GetSeries)
		group.GET("/:id/thumbnail", h.GetThumbnail)
		group.PUT("/:id/thumbnail", middleware.RequireRole("ADMIN"), h.PutThumbnail)
		group.POST("/:id/thumbnails", middleware.RequireRole("ADMIN"), h.UploadThumbnail)
		group.DELETE("/:id/thumbnail", middleware.RequireRole("ADMIN"), h.DeleteThumbnail)
		group.GET("/:id/thumbnails", h.GetThumbnails)
		group.GET("/:id/thumbnails/:thumbnailId", h.GetThumbnailByID)
		group.DELETE("/:id/thumbnails/:thumbnailId", middleware.RequireRole("ADMIN"), h.DeleteThumbnailByID)
		group.PUT("/:id/thumbnails/:thumbnailId/selected", middleware.RequireRole("ADMIN"), h.SetThumbnailSelected)
	}
}

// GetAll 获取所有合集
// @Summary 获取所有合集
// @Tags Collections
// @Produce json
// @Param page query int false "Page number (0-based)"
// @Param size query int false "Page size"
// @Param search query string false "Search term"
// @Param library_id query []string false "Library IDs"
// @Success 200 {object} dto.PageResponse[dto.CollectionDTO]
// @Router /api/v1/collections [get]
func (h *CollectionHandler) GetAll(c *gin.Context) {
	page, size := middleware.GetPageRequest(c)
	sc, ok := resourceSearchContext(c, h.userService)
	if !ok {
		return
	}
	visible, ok := h.collectionService.(service.CollectionVisibilityService)
	if !ok {
		abortContentError(c, model.ErrAuthorizationUnavailable)
		return
	}
	collections, total, err := visible.FindAllVisible(c.Request.Context(), c.Query("search"), page, size, sc, normalizeRequestedLibraryIDs(c.QueryArray("library_id")))
	if err != nil {
		abortContentError(c, err)
		return
	}
	c.JSON(http.StatusOK, dto.NewPageResponse(dto.ToCollectionDTOList(collections), total, page, size))
}

// Create 创建合集
// @Summary 创建合集
// @Tags Collections
// @Accept json
// @Produce json
// @Param body body dto.CreateCollectionRequest true "Collection data"
// @Success 200 {object} dto.CollectionDTO
// @Router /api/v1/collections [post]
func (h *CollectionHandler) Create(c *gin.Context) {
	sc, ok := resourceSearchContext(c, h.userService)
	if !ok {
		return
	}
	visible, ok := h.collectionService.(service.CollectionVisibilityService)
	if !ok {
		abortContentError(c, model.ErrAuthorizationUnavailable)
		return
	}
	var req dto.CreateCollectionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.AbortWithError(c, http.StatusBadRequest, err.Error())
		return
	}

	collection, err := h.collectionService.Create(c.Request.Context(), req.Name, req.Ordered, req.SeriesIDs)
	if err != nil {
		abortContentError(c, err)
		return
	}
	if collection == nil {
		abortContentError(c, fmt.Errorf("missing created collection result"))
		return
	}
	projection, ok := h.mutationResponse(c, collection, visible, sc)
	if !ok {
		return
	}
	c.JSON(http.StatusOK, dto.ToCollectionDTO(projection))
}

// GetByID 获取指定合集
// @Summary 获取指定合集
// @Tags Collections
// @Produce json
// @Param id path string true "Collection ID"
// @Success 200 {object} dto.CollectionDTO
// @Router /api/v1/collections/{id} [get]
func (h *CollectionHandler) GetByID(c *gin.Context) {
	collection, _, ok := h.visibleCollection(c)
	if !ok {
		return
	}
	c.JSON(http.StatusOK, dto.ToCollectionDTO(collection))
}

// Update 更新合集
// @Summary 更新合集
// @Tags Collections
// @Accept json
// @Produce json
// @Param id path string true "Collection ID"
// @Param body body dto.UpdateCollectionRequest true "Collection data"
// @Success 200 {object} dto.CollectionDTO
// @Router /api/v1/collections/{id} [patch]
func (h *CollectionHandler) Update(c *gin.Context) {
	_, sc, ok := h.visibleCollection(c)
	if !ok {
		return
	}
	id := c.Param("id")
	var req dto.UpdateCollectionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.AbortWithError(c, http.StatusBadRequest, err.Error())
		return
	}

	// 获取现有合集
	collection, err := h.collectionService.FindByID(c.Request.Context(), id)
	if err != nil {
		abortContentError(c, err)
		return
	}
	if collection == nil {
		abortContentError(c, model.ErrCollectionNotFound)
		return
	}

	// 更新字段
	if req.Name != nil {
		collection.Name = *req.Name
	}
	if req.Ordered != nil {
		collection.Ordered = *req.Ordered
	}
	if req.SeriesIDs != nil {
		collection.SeriesIDs = req.SeriesIDs
	}

	if err := h.collectionService.Update(c.Request.Context(), collection); err != nil {
		abortContentError(c, err)
		return
	}
	projection, ok := h.mutationResponse(c, collection, h.collectionService.(service.CollectionVisibilityService), sc)
	if !ok {
		return
	}
	c.JSON(http.StatusOK, dto.ToCollectionDTO(projection))
}

func (h *CollectionHandler) mutationResponse(c *gin.Context, collection *model.SeriesCollection, visible service.CollectionVisibilityService, scope model.SearchContext) (*model.SeriesCollection, bool) {
	projection, err := visible.FindVisibleByID(c.Request.Context(), collection.ID, scope)
	if errors.Is(err, model.ErrCollectionNotFound) || (err == nil && projection == nil) {
		// Preserve the successful mutation response without exposing newly hidden members.
		ack := *collection
		ack.SeriesIDs = model.StringSlice{}
		ack.Filtered = len(collection.SeriesIDs) > 0
		return &ack, true
	}
	if err != nil {
		abortContentError(c, err)
		return nil, false
	}
	return projection, true
}

// Delete 删除合集
// @Summary 删除合集
// @Tags Collections
// @Param id path string true "Collection ID"
// @Success 204
// @Router /api/v1/collections/{id} [delete]
func (h *CollectionHandler) Delete(c *gin.Context) {
	if _, _, ok := h.visibleCollection(c); !ok {
		return
	}
	id := c.Param("id")
	if err := h.collectionService.Delete(c.Request.Context(), id); err != nil {
		abortContentError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// GetSeries 获取合集中的系列
// @Summary 获取合集中的系列
// @Tags Collections
// @Produce json
// @Param id path string true "Collection ID"
// @Param page query int false "Page number (0-based)"
// @Param size query int false "Page size"
// @Success 200 {object} dto.PageResponse[dto.SeriesDTO]
// @Router /api/v1/collections/{id}/series [get]
func (h *CollectionHandler) GetSeries(c *gin.Context) {
	collection, sc, ok := h.visibleCollection(c)
	if !ok {
		return
	}
	page, size := middleware.GetPageRequest(c)
	visible := h.collectionService.(service.CollectionVisibilityService)
	seriesList, total, err := visible.GetVisibleSeries(c.Request.Context(), collection.ID, page, size, sc)
	if err != nil {
		abortContentError(c, err)
		return
	}
	result := dto.ToSeriesDTOList(seriesList)
	for i := range result {
		result[i] = result[i].RestrictUrl(!middleware.IsAdmin(c))
	}
	c.JSON(http.StatusOK, dto.NewPageResponse(result, total, page, size))
}

// GetThumbnail 获取合集缩略图
// @Summary 获取合集缩略图
// @Tags Collections
// @Produce image/jpeg
// @Param id path string true "Collection ID"
// @Success 200 {file} binary
// @Router /api/v1/collections/{id}/thumbnail [get]
func (h *CollectionHandler) GetThumbnail(c *gin.Context) {
	collection, sc, ok := h.visibleCollection(c)
	if !ok {
		return
	}
	if h.thumbnailService == nil {
		abortContentError(c, model.ErrAuthorizationUnavailable)
		return
	}
	data, mediaType, err := h.thumbnailService.GetCollectionThumbnail(c.Request.Context(), collection, sc.UserID)
	if err != nil {
		abortContentError(c, err)
		return
	}
	if mediaType == "" {
		mediaType = "image/jpeg"
	}
	c.Header("Cache-Control", "private, max-age=3600")
	c.Data(http.StatusOK, mediaType, data)
}

// PutThumbnail 上传合集缩略图(PUT方式)
// @Summary 上传合集缩略图(PUT方式)
// @Tags Collection Thumbnail
// @Accept multipart/form-data
// @Produce json
// @Param id path string true "Collection ID"
// @Param file formData file true "Thumbnail image file"
// @Success 200 {object} dto.ThumbnailCollectionDTO
// @Failure 404 {object} middleware.ErrorResponse
// @Router /api/v1/collections/{id}/thumbnail [put]
func (h *CollectionHandler) PutThumbnail(c *gin.Context) {
	h.uploadThumbnail(c, true)
}

// UploadThumbnail 上传合集缩略图
// @Summary 上传合集缩略图
// @Tags Collection Thumbnail
// @Accept multipart/form-data
// @Produce json
// @Param id path string true "Collection ID"
// @Param file formData file true "Thumbnail image file"
// @Param selected formData bool false "Set as selected thumbnail"
// @Success 200 {object} dto.ThumbnailCollectionDTO
// @Failure 404 {object} middleware.ErrorResponse
// @Router /api/v1/collections/{id}/thumbnails [post]
func (h *CollectionHandler) UploadThumbnail(c *gin.Context) {
	h.uploadThumbnail(c, false)
}

func (h *CollectionHandler) uploadThumbnail(c *gin.Context, forceSelected bool) {
	collection, _, ok := h.visibleCollection(c)
	if !ok {
		return
	}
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
	data, ok := readThumbnailBytes(c, file)
	if !ok {
		return
	}
	mediaType := file.Header.Get("Content-Type")
	if mediaType == "" {
		mediaType = "image/jpeg"
	}

	selected := forceSelected || c.DefaultPostForm("selected", "true") == "true"
	thumbnail := &model.ThumbnailCollection{
		CollectionID: collection.ID,
		Type:         model.ThumbnailCollectionTypeUserUploaded,
		Thumbnail:    data,
		Selected:     selected,
		MediaType:    mediaType,
		FileSize:     int64(len(data)),
	}

	result, err := h.thumbnailService.AddCollectionThumbnail(c.Request.Context(), thumbnail, selected)
	if err != nil {
		abortContentError(c, err)
		return
	}
	if result == nil {
		abortContentError(c, fmt.Errorf("missing uploaded collection thumbnail result"))
		return
	}

	c.JSON(http.StatusOK, dto.ToThumbnailCollectionDTO(result))
}

// DeleteThumbnail 删除合集缩略图
// @Summary 删除合集缩略图
// @Tags Collection Thumbnail
// @Param id path string true "Collection ID"
// @Success 202
// @Failure 404 {object} middleware.ErrorResponse
// @Router /api/v1/collections/{id}/thumbnail [delete]
func (h *CollectionHandler) DeleteThumbnail(c *gin.Context) {
	if _, _, ok := h.visibleCollection(c); !ok {
		return
	}
	if h.thumbnailService == nil {
		abortContentError(c, model.ErrAuthorizationUnavailable)
		return
	}
	if err := h.thumbnailService.DeleteSelectedCollectionThumbnail(c.Request.Context(), c.Param("id")); err != nil {
		abortContentError(c, err)
		return
	}
	c.Status(http.StatusAccepted)
}

// GetThumbnails 获取合集所有缩略图
// @Summary 获取合集所有缩略图
// @Tags Collection Thumbnail
// @Produce json
// @Param id path string true "Collection ID"
// @Success 200 {array} dto.ThumbnailCollectionDTO
// @Failure 404 {object} middleware.ErrorResponse
// @Router /api/v1/collections/{id}/thumbnails [get]
func (h *CollectionHandler) GetThumbnails(c *gin.Context) {
	collection, _, ok := h.visibleCollection(c)
	if !ok {
		return
	}
	if h.thumbnailService == nil {
		abortContentError(c, model.ErrAuthorizationUnavailable)
		return
	}

	thumbnails, err := h.thumbnailService.GetCollectionThumbnails(c.Request.Context(), collection.ID)
	if err != nil {
		abortContentError(c, err)
		return
	}

	result := make([]dto.ThumbnailCollectionDTO, len(thumbnails))
	for i, t := range thumbnails {
		result[i] = dto.ToThumbnailCollectionDTO(t)
	}

	c.JSON(http.StatusOK, result)
}

// GetThumbnailByID 获取指定缩略图
// @Summary 获取指定缩略图
// @Tags Collection Thumbnail
// @Produce image/jpeg
// @Param id path string true "Collection ID"
// @Param thumbnailId path string true "Thumbnail ID"
// @Success 200 {file} binary
// @Failure 404 {object} middleware.ErrorResponse
// @Router /api/v1/collections/{id}/thumbnails/{thumbnailId} [get]
func (h *CollectionHandler) GetThumbnailByID(c *gin.Context) {
	if _, _, ok := h.visibleCollection(c); !ok {
		return
	}
	if h.thumbnailService == nil {
		abortContentError(c, model.ErrAuthorizationUnavailable)
		return
	}

	data, contentType, err := h.thumbnailService.GetCollectionThumbnailByID(c.Request.Context(), c.Param("id"), c.Param("thumbnailId"))
	if err != nil {
		abortContentError(c, err)
		return
	}

	c.Header("Cache-Control", "private, max-age=3600")
	c.Data(http.StatusOK, contentType, data)
}

// DeleteThumbnailByID 删除指定缩略图
// @Summary 删除指定缩略图
// @Tags Collection Thumbnail
// @Param id path string true "Collection ID"
// @Param thumbnailId path string true "Thumbnail ID"
// @Success 202
// @Failure 404 {object} middleware.ErrorResponse
// @Router /api/v1/collections/{id}/thumbnails/{thumbnailId} [delete]
func (h *CollectionHandler) DeleteThumbnailByID(c *gin.Context) {
	if _, _, ok := h.visibleCollection(c); !ok {
		return
	}
	if h.thumbnailService == nil {
		abortContentError(c, model.ErrAuthorizationUnavailable)
		return
	}

	err := h.thumbnailService.DeleteCollectionThumbnail(c.Request.Context(), c.Param("id"), c.Param("thumbnailId"))
	if err != nil {
		abortContentError(c, err)
		return
	}

	c.Status(http.StatusAccepted)
}

// SetThumbnailSelected 设置选中的缩略图
// @Summary 设置选中的缩略图
// @Tags Collection Thumbnail
// @Param id path string true "Collection ID"
// @Param thumbnailId path string true "Thumbnail ID"
// @Success 202
// @Failure 404 {object} middleware.ErrorResponse
// @Router /api/v1/collections/{id}/thumbnails/{thumbnailId}/selected [put]
func (h *CollectionHandler) SetThumbnailSelected(c *gin.Context) {
	if _, _, ok := h.visibleCollection(c); !ok {
		return
	}
	if h.thumbnailService == nil {
		abortContentError(c, model.ErrAuthorizationUnavailable)
		return
	}

	err := h.thumbnailService.SetCollectionThumbnailSelected(c.Request.Context(), c.Param("id"), c.Param("thumbnailId"))
	if err != nil {
		abortContentError(c, err)
		return
	}

	c.Status(http.StatusAccepted)
}
