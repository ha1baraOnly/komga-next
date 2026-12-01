package handler

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/domain/service"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/metadata"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/dto"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/middleware"
)

// ReadListHandler 阅读列表处理器
type ReadListHandler struct {
	readListService     service.ReadListService
	thumbnailService    service.ThumbnailService
	readProgressDtoRepo repository.ReadProgressDtoRepository
	bookService         service.BookService
	progressService     service.ReadProgressService
	userService         service.UserService
	seriesService       service.SeriesService
}

// NewReadListHandler 创建阅读列表处理器
func NewReadListHandler(readListService service.ReadListService) *ReadListHandler {
	return &ReadListHandler{
		readListService: readListService,
	}
}

// NewReadListHandlerWithThumbnail 创建阅读列表处理器（带缩略图服务）
func NewReadListHandlerWithThumbnail(readListService service.ReadListService, thumbnailService service.ThumbnailService) *ReadListHandler {
	return &ReadListHandler{
		readListService:  readListService,
		thumbnailService: thumbnailService,
	}
}

// ReadListHandlerOption 可选依赖配置
type ReadListHandlerOption func(*ReadListHandler)

func WithReadListUserService(s service.UserService) ReadListHandlerOption {
	return func(h *ReadListHandler) { h.userService = s }
}

func WithReadListThumbnailService(s service.ThumbnailService) ReadListHandlerOption {
	return func(h *ReadListHandler) { h.thumbnailService = s }
}

// WithReadListReadProgressDtoRepo 注入 ReadProgressDtoRepository
func WithReadListReadProgressDtoRepo(r repository.ReadProgressDtoRepository) ReadListHandlerOption {
	return func(h *ReadListHandler) {
		h.readProgressDtoRepo = r
	}
}

// WithReadListBookService 注入 BookService
func WithReadListBookService(s service.BookService) ReadListHandlerOption {
	return func(h *ReadListHandler) {
		h.bookService = s
	}
}

// WithReadListProgressService 注入 ReadProgressService
func WithReadListProgressService(s service.ReadProgressService) ReadListHandlerOption {
	return func(h *ReadListHandler) {
		h.progressService = s
	}
}

// WithReadListSeriesService 注入 SeriesService
func WithReadListSeriesService(s service.SeriesService) ReadListHandlerOption {
	return func(h *ReadListHandler) {
		h.seriesService = s
	}
}

// NewReadListHandlerWithOptions 创建阅读列表处理器（带可选依赖）
func NewReadListHandlerWithOptions(readListService service.ReadListService, opts ...ReadListHandlerOption) *ReadListHandler {
	h := &ReadListHandler{
		readListService: readListService,
	}
	for _, opt := range opts {
		opt(h)
	}
	return h
}

// RegisterRoutes 注册路由
func (h *ReadListHandler) RegisterRoutes(router *gin.RouterGroup) {
	group := router.Group("/readlists")
	{
		group.GET("", h.GetAll)
		group.POST("", middleware.RequireRole("ADMIN"), h.Create)
		group.POST("/match/comicrack", middleware.RequireRole("ADMIN"), h.MatchComicRack)
		group.GET("/:id", h.GetByID)
		group.PATCH("/:id", middleware.RequireRole("ADMIN"), h.Update)
		group.DELETE("/:id", middleware.RequireRole("ADMIN"), h.Delete)
		group.GET("/:id/books", h.GetBooks)
		group.GET("/:id/books/:bookId/next", h.GetNextBook)
		group.GET("/:id/books/:bookId/previous", h.GetPreviousBook)
		group.GET("/:id/file", middleware.RequireRole("FILE_DOWNLOAD"), h.GetReadListFile)
		group.GET("/:id/read-progress/tachiyomi", h.GetTachiyomiProgress)
		group.PUT("/:id/read-progress/tachiyomi", h.UpdateTachiyomiProgress)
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

// GetAll 获取所有阅读列表
// @Summary 获取所有阅读列表
// @Tags Readlists
// @Produce json
// @Param page query int false "Page number (0-based)"
// @Param size query int false "Page size"
// @Param search query string false "Search term"
// @Param library_id query []string false "Library IDs"
// @Success 200 {object} dto.PageResponse[dto.ReadListDTO]
// @Router /api/v1/readlists [get]
func (h *ReadListHandler) GetAll(c *gin.Context) {
	page, size := middleware.GetPageRequest(c)
	search := c.Query("search")
	sc, ok := resourceSearchContext(c, h.userService)
	if !ok {
		return
	}
	visible, ok := h.readListService.(service.ReadListVisibilityService)
	if !ok {
		abortContentError(c, model.ErrAuthorizationUnavailable)
		return
	}
	readLists, total, err := visible.FindAllVisible(c.Request.Context(), search, page, size, sc, normalizeRequestedLibraryIDs(c.QueryArray("library_id")))
	if err != nil {
		abortContentError(c, err)
		return
	}

	c.JSON(http.StatusOK, dto.NewPageResponse(dto.ToReadListDTOList(readLists), total, page, size))
}

// Create 创建阅读列表
// @Summary 创建阅读列表
// @Tags Readlists
// @Accept json
// @Produce json
// @Param request body model.ReadListCommand true "ReadList command"
// @Success 200 {object} dto.ReadListDTO
// @Failure 400 {object} middleware.ErrorResponse
// @Router /api/v1/readlists [post]
func (h *ReadListHandler) Create(c *gin.Context) {
	sc, ok := resourceSearchContext(c, h.userService)
	if !ok {
		return
	}
	visible, ok := h.readListService.(service.ReadListVisibilityService)
	if !ok {
		abortContentError(c, model.ErrAuthorizationUnavailable)
		return
	}
	var req model.ReadListCommand
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.AbortWithError(c, http.StatusBadRequest, err.Error())
		return
	}

	readList, err := h.readListService.Create(c.Request.Context(), req.Name, req.Summary, req.BookIDs)
	if err != nil {
		abortContentError(c, err)
		return
	}
	if readList == nil {
		abortContentError(c, fmt.Errorf("missing created readlist result"))
		return
	}
	projection, ok := h.mutationResponse(c, readList, visible, sc)
	if !ok {
		return
	}
	c.JSON(http.StatusOK, dto.ToReadListDTO(projection))
}

// GetByID 获取指定阅读列表
// @Summary 获取指定阅读列表
// @Tags Readlists
// @Produce json
// @Param id path string true "ReadList ID"
// @Success 200 {object} dto.ReadListDTO
// @Failure 404 {object} middleware.ErrorResponse
// @Router /api/v1/readlists/{id} [get]
func (h *ReadListHandler) GetByID(c *gin.Context) {
	readList, _, ok := h.visibleReadList(c)
	if !ok {
		return
	}
	c.JSON(http.StatusOK, dto.ToReadListDTO(readList))
}

// Update 更新阅读列表
// @Summary 更新阅读列表
// @Tags Readlists
// @Accept json
// @Produce json
// @Param id path string true "ReadList ID"
// @Param request body model.ReadListCommand true "ReadList command"
// @Success 200 {object} dto.ReadListDTO
// @Failure 400 {object} middleware.ErrorResponse
// @Failure 404 {object} middleware.ErrorResponse
// @Router /api/v1/readlists/{id} [patch]
func (h *ReadListHandler) Update(c *gin.Context) {
	_, sc, ok := h.visibleReadList(c)
	if !ok {
		return
	}
	id := c.Param("id")
	var req model.ReadListCommand
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.AbortWithError(c, http.StatusBadRequest, err.Error())
		return
	}

	readList, err := h.readListService.FindByID(c.Request.Context(), id)
	if err != nil {
		abortContentError(c, err)
		return
	}
	if readList == nil {
		abortContentError(c, model.ErrReadListNotFound)
		return
	}

	if req.Name != "" {
		readList.Name = req.Name
	}
	// Update summary if needed (logic specific: allow clearing?)
	readList.Summary = req.Summary

	if req.BookIDs != nil {
		readList.BookIDs = req.BookIDs
		readList.BookNumbers = nil
	}

	if err := h.readListService.Update(c.Request.Context(), readList); err != nil {
		abortContentError(c, err)
		return
	}
	projection, ok := h.mutationResponse(c, readList, h.readListService.(service.ReadListVisibilityService), sc)
	if !ok {
		return
	}
	c.JSON(http.StatusOK, dto.ToReadListDTO(projection))
}

func (h *ReadListHandler) mutationResponse(c *gin.Context, readList *model.ReadList, visible service.ReadListVisibilityService, scope model.SearchContext) (*model.ReadList, bool) {
	projection, err := visible.FindVisibleByID(c.Request.Context(), readList.ID, scope)
	if errors.Is(err, model.ErrReadListNotFound) || (err == nil && projection == nil) {
		// Preserve the successful mutation response without exposing newly hidden members.
		ack := *readList
		ack.BookIDs = model.StringSlice{}
		ack.BookNumbers = []int{}
		ack.Filtered = len(readList.BookIDs) > 0
		return &ack, true
	}
	if err != nil {
		abortContentError(c, err)
		return nil, false
	}
	return projection, true
}

// Delete 删除阅读列表
// @Summary 删除阅读列表
// @Tags Readlists
// @Param id path string true "ReadList ID"
// @Success 204
// @Failure 404 {object} middleware.ErrorResponse
// @Router /api/v1/readlists/{id} [delete]
func (h *ReadListHandler) Delete(c *gin.Context) {
	if _, _, ok := h.visibleReadList(c); !ok {
		return
	}
	id := c.Param("id")
	if err := h.readListService.Delete(c.Request.Context(), id); err != nil {
		abortContentError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// GetBooks 获取阅读列表中的书籍
// @Summary 获取阅读列表中的书籍
// @Tags Readlists
// @Produce json
// @Param id path string true "ReadList ID"
// @Param page query int false "Page number (0-based)"
// @Param size query int false "Page size"
// @Success 200 {object} dto.PageResponse[dto.BookDTO]
// @Failure 404 {object} middleware.ErrorResponse
// @Router /api/v1/readlists/{id}/books [get]
func (h *ReadListHandler) GetBooks(c *gin.Context) {
	id := c.Param("id")
	page, size := middleware.GetPageRequest(c)
	// Upstream parity: unpaged=true returns the whole list, which the edit-elements
	// mode relies on to reorder arbitrary positions (a >1000-book readlist would
	// otherwise be silently truncated at the page-size cap).
	if c.Query("unpaged") == "true" {
		page = -1
		size = -1
	}
	_, sc, ok := h.visibleReadList(c)
	if !ok {
		return
	}
	visible := h.readListService.(service.ReadListVisibilityService)
	books, total, err := visible.GetVisibleBooks(c.Request.Context(), id, page, size, sc)
	if err != nil {
		abortContentError(c, err)
		return
	}
	result := dto.ToBookDTOList(books)
	h.fillSeriesTitles(c, result)
	for i := range result {
		result[i] = result[i].RestrictUrl(!middleware.IsAdmin(c))
	}
	c.JSON(http.StatusOK, dto.NewPageResponse(result, total, page, size))
}

// fillSeriesTitles batch-fills the seriesTitle of book DTOs, mirroring the join the
// upstream BookDtoDao performs for every book payload. Read list books span multiple
// series, so the title is required for the client to distinguish entries (legacy
// jump menu renders "{seriesTitle} {number}: {title}").
func (h *ReadListHandler) fillSeriesTitles(c *gin.Context, books []dto.BookDTO) {
	if h.seriesService == nil || len(books) == 0 {
		return
	}
	seen := make(map[string]bool)
	seriesIDs := make([]string, 0, len(books))
	for _, b := range books {
		if b.SeriesID != "" && !seen[b.SeriesID] {
			seen[b.SeriesID] = true
			seriesIDs = append(seriesIDs, b.SeriesID)
		}
	}
	seriesList, err := h.seriesService.FindByIDs(c.Request.Context(), seriesIDs)
	if err != nil || len(seriesList) == 0 {
		return
	}
	titles := make(map[string]string, len(seriesList))
	for _, series := range seriesList {
		if series.Metadata != nil && series.Metadata.Title != "" {
			titles[series.ID] = series.Metadata.Title
		} else {
			titles[series.ID] = series.Name
		}
	}
	for i := range books {
		books[i].SeriesTitle = titles[books[i].SeriesID]
	}
}

// GetNextBook 获取阅读列表中下一本书
// @Summary 获取阅读列表中下一本书
// @Tags Readlists
// @Produce json
// @Param id path string true "ReadList ID"
// @Param bookId path string true "Book ID"
// @Success 200 {object} dto.BookDTO
// @Router /api/v1/readlists/{id}/books/{bookId}/next [get]
func (h *ReadListHandler) GetNextBook(c *gin.Context) {
	_, sc, ok := h.visibleReadList(c)
	if !ok {
		return
	}
	visible := h.readListService.(service.ReadListVisibilityService)
	book, err := visible.GetVisibleNextBook(c.Request.Context(), c.Param("id"), c.Param("bookId"), sc)
	if err != nil {
		abortContentError(c, err)
		return
	}
	bookDTOs := []dto.BookDTO{dto.ToBookDTO(book)}
	h.fillSeriesTitles(c, bookDTOs)
	c.JSON(http.StatusOK, bookDTOs[0].RestrictUrl(!middleware.IsAdmin(c)))
}

// GetPreviousBook 获取阅读列表中上一本书
// @Summary 获取阅读列表中上一本书
// @Tags Readlists
// @Produce json
// @Param id path string true "ReadList ID"
// @Param bookId path string true "Book ID"
// @Success 200 {object} dto.BookDTO
// @Router /api/v1/readlists/{id}/books/{bookId}/previous [get]
func (h *ReadListHandler) GetPreviousBook(c *gin.Context) {
	_, sc, ok := h.visibleReadList(c)
	if !ok {
		return
	}
	visible := h.readListService.(service.ReadListVisibilityService)
	book, err := visible.GetVisiblePreviousBook(c.Request.Context(), c.Param("id"), c.Param("bookId"), sc)
	if err != nil {
		abortContentError(c, err)
		return
	}
	bookDTOs := []dto.BookDTO{dto.ToBookDTO(book)}
	h.fillSeriesTitles(c, bookDTOs)
	c.JSON(http.StatusOK, bookDTOs[0].RestrictUrl(!middleware.IsAdmin(c)))
}

// GetTachiyomiProgress 获取阅读列表Tachiyomi进度
// @Summary 获取阅读列表Tachiyomi进度
// @Tags Readlists
// @Produce json
// @Param id path string true "ReadList ID"
// @Success 200 {object} dto.TachiyomiReadProgressDTO
// @Router /api/v1/readlists/{id}/read-progress/tachiyomi [get]
func (h *ReadListHandler) GetTachiyomiProgress(c *gin.Context) {
	_, sc, ok := h.visibleReadList(c)
	if !ok {
		return
	}
	progressRepo, ok := h.readProgressDtoRepo.(repository.ReadListProgressVisibilityRepository)
	if !ok {
		abortContentError(c, model.ErrAuthorizationUnavailable)
		return
	}
	progress, err := progressRepo.FindVisibleProgressByReadList(c.Request.Context(), c.Param("id"), sc.UserID, sc)
	if err != nil {
		abortContentError(c, err)
		return
	}
	if progress == nil {
		abortContentError(c, fmt.Errorf("missing readlist progress result"))
		return
	}
	c.JSON(http.StatusOK, dto.TachiyomiReadProgressDTO{
		BooksCount:              progress.BooksCount,
		BooksReadCount:          progress.BooksReadCount,
		BooksUnreadCount:        progress.BooksUnreadCount,
		BooksInProgressCount:    progress.BooksInProgressCount,
		LastReadContinuousIndex: progress.LastReadContinuousIndex,
	})
}

// UpdateTachiyomiProgress 更新阅读列表Tachiyomi进度
// @Summary 更新阅读列表Tachiyomi进度
// @Tags Readlists
// @Accept json
// @Produce json
// @Param id path string true "ReadList ID"
// @Param body body dto.TachiyomiReadProgressUpdateDTO true "Progress update"
// @Success 204
// @Router /api/v1/readlists/{id}/read-progress/tachiyomi [put]
func (h *ReadListHandler) UpdateTachiyomiProgress(c *gin.Context) {
	_, sc, ok := h.visibleReadList(c)
	if !ok {
		return
	}
	completion, ok := h.progressService.(service.CompletedProgressService)
	if !ok {
		abortReaderProgressError(c, model.ErrProgressVersionUnavailable)
		return
	}
	var req dto.TachiyomiReadProgressUpdateDTO
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.AbortWithError(c, http.StatusBadRequest, "Invalid progress update")
		return
	}
	visible := h.readListService.(service.ReadListVisibilityService)
	books, err := visible.GetVisibleBooksToMark(c.Request.Context(), c.Param("id"), req.LastBookRead, sc)
	if err != nil {
		abortContentError(c, err)
		return
	}
	for _, book := range books {
		if _, err := completion.MarkCompletedProgress(c.Request.Context(), book.ID, sc.UserID, 1); err != nil {
			abortReaderProgressError(c, err)
			return
		}
	}
	c.Status(http.StatusNoContent)
}

// GetThumbnail 获取阅读列表缩略图
// @Summary 获取阅读列表缩略图
// @Tags Readlists
// @Produce image/jpeg
// @Param id path string true "ReadList ID"
// @Success 200 {file} binary
// @Router /api/v1/readlists/{id}/thumbnail [get]
func (h *ReadListHandler) GetThumbnail(c *gin.Context) {
	readList, _, ok := h.visibleReadList(c)
	if !ok {
		return
	}
	if h.thumbnailService == nil {
		abortContentError(c, model.ErrAuthorizationUnavailable)
		return
	}
	data, mediaType, err := h.thumbnailService.GetReadListThumbnail(c.Request.Context(), readList)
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

// PutThumbnail 上传阅读列表缩略图(PUT方式)
// @Summary 上传阅读列表缩略图(PUT方式)
// @Tags Readlist Thumbnail
// @Accept multipart/form-data
// @Produce json
// @Param id path string true "ReadList ID"
// @Param file formData file true "Thumbnail image file"
// @Success 200 {object} dto.ThumbnailReadListDTO
// @Failure 404 {object} middleware.ErrorResponse
// @Router /api/v1/readlists/{id}/thumbnail [put]
func (h *ReadListHandler) PutThumbnail(c *gin.Context) {
	h.uploadThumbnail(c, true)
}

// UploadThumbnail 上传阅读列表缩略图
// @Summary 上传阅读列表缩略图
// @Tags Readlist Thumbnail
// @Accept multipart/form-data
// @Produce json
// @Param id path string true "ReadList ID"
// @Param file formData file true "Thumbnail image file"
// @Param selected formData bool false "Set as selected thumbnail"
// @Success 200 {object} dto.ThumbnailReadListDTO
// @Failure 404 {object} middleware.ErrorResponse
// @Router /api/v1/readlists/{id}/thumbnails [post]
func (h *ReadListHandler) UploadThumbnail(c *gin.Context) {
	h.uploadThumbnail(c, false)
}

func (h *ReadListHandler) uploadThumbnail(c *gin.Context, forceSelected bool) {
	readList, _, ok := h.visibleReadList(c)
	if !ok {
		return
	}
	if h.thumbnailService == nil {
		abortContentError(c, model.ErrAuthorizationUnavailable)
		return
	}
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
	thumbnail := &model.ThumbnailReadList{
		ReadListID: readList.ID,
		Type:       model.ThumbnailReadListTypeUserUploaded,
		Thumbnail:  data,
		Selected:   selected,
		MediaType:  mediaType,
		FileSize:   int64(len(data)),
	}

	result, err := h.thumbnailService.AddReadListThumbnail(c.Request.Context(), thumbnail, selected)
	if err != nil {
		abortContentError(c, err)
		return
	}
	if result == nil {
		abortContentError(c, fmt.Errorf("missing uploaded readlist thumbnail result"))
		return
	}

	c.JSON(http.StatusOK, dto.ToThumbnailReadListDTO(result))
}

// DeleteThumbnail 删除阅读列表缩略图
// @Summary 删除阅读列表缩略图
// @Tags Readlist Thumbnail
// @Param id path string true "ReadList ID"
// @Success 202
// @Failure 404 {object} middleware.ErrorResponse
// @Router /api/v1/readlists/{id}/thumbnail [delete]
func (h *ReadListHandler) DeleteThumbnail(c *gin.Context) {
	if _, _, ok := h.visibleReadList(c); !ok {
		return
	}
	if h.thumbnailService == nil {
		abortContentError(c, model.ErrAuthorizationUnavailable)
		return
	}
	if err := h.thumbnailService.DeleteSelectedReadListThumbnail(c.Request.Context(), c.Param("id")); err != nil {
		abortContentError(c, err)
		return
	}
	c.Status(http.StatusAccepted)
}

// GetThumbnails 获取阅读列表所有缩略图
// @Summary 获取阅读列表所有缩略图
// @Tags Readlist Thumbnail
// @Produce json
// @Param id path string true "ReadList ID"
// @Success 200 {array} dto.ThumbnailReadListDTO
// @Failure 404 {object} middleware.ErrorResponse
// @Router /api/v1/readlists/{id}/thumbnails [get]
func (h *ReadListHandler) GetThumbnails(c *gin.Context) {
	readList, _, ok := h.visibleReadList(c)
	if !ok {
		return
	}
	if h.thumbnailService == nil {
		abortContentError(c, model.ErrAuthorizationUnavailable)
		return
	}

	thumbnails, err := h.thumbnailService.GetReadListThumbnails(c.Request.Context(), readList.ID)
	if err != nil {
		abortContentError(c, err)
		return
	}

	result := make([]dto.ThumbnailReadListDTO, len(thumbnails))
	for i, t := range thumbnails {
		result[i] = dto.ToThumbnailReadListDTO(t)
	}

	c.JSON(http.StatusOK, result)
}

// GetThumbnailByID 获取指定缩略图
// @Summary 获取指定缩略图
// @Tags Readlist Thumbnail
// @Produce image/jpeg
// @Param id path string true "ReadList ID"
// @Param thumbnailId path string true "Thumbnail ID"
// @Success 200 {file} binary
// @Failure 404 {object} middleware.ErrorResponse
// @Router /api/v1/readlists/{id}/thumbnails/{thumbnailId} [get]
func (h *ReadListHandler) GetThumbnailByID(c *gin.Context) {
	if _, _, ok := h.visibleReadList(c); !ok {
		return
	}
	if h.thumbnailService == nil {
		abortContentError(c, model.ErrAuthorizationUnavailable)
		return
	}

	data, contentType, err := h.thumbnailService.GetReadListThumbnailByID(c.Request.Context(), c.Param("id"), c.Param("thumbnailId"))
	if err != nil {
		abortContentError(c, err)
		return
	}

	c.Header("Cache-Control", "private, max-age=3600")
	c.Data(http.StatusOK, contentType, data)
}

// DeleteThumbnailByID 删除指定缩略图
// @Summary 删除指定缩略图
// @Tags Readlist Thumbnail
// @Param id path string true "ReadList ID"
// @Param thumbnailId path string true "Thumbnail ID"
// @Success 202
// @Failure 404 {object} middleware.ErrorResponse
// @Router /api/v1/readlists/{id}/thumbnails/{thumbnailId} [delete]
func (h *ReadListHandler) DeleteThumbnailByID(c *gin.Context) {
	if _, _, ok := h.visibleReadList(c); !ok {
		return
	}
	if h.thumbnailService == nil {
		abortContentError(c, model.ErrAuthorizationUnavailable)
		return
	}

	err := h.thumbnailService.DeleteReadListThumbnail(c.Request.Context(), c.Param("id"), c.Param("thumbnailId"))
	if err != nil {
		abortContentError(c, err)
		return
	}

	c.Status(http.StatusAccepted)
}

// SetThumbnailSelected 设置选中的缩略图
// @Summary 设置选中的缩略图
// @Tags Readlist Thumbnail
// @Param id path string true "ReadList ID"
// @Param thumbnailId path string true "Thumbnail ID"
// @Success 202
// @Failure 404 {object} middleware.ErrorResponse
// @Router /api/v1/readlists/{id}/thumbnails/{thumbnailId}/selected [put]
func (h *ReadListHandler) SetThumbnailSelected(c *gin.Context) {
	if _, _, ok := h.visibleReadList(c); !ok {
		return
	}
	if h.thumbnailService == nil {
		abortContentError(c, model.ErrAuthorizationUnavailable)
		return
	}

	err := h.thumbnailService.SetReadListThumbnailSelected(c.Request.Context(), c.Param("id"), c.Param("thumbnailId"))
	if err != nil {
		abortContentError(c, err)
		return
	}

	c.Status(http.StatusAccepted)
}

// GetReadListFile 下载阅读列表打包文件
// @Summary 下载阅读列表打包文件
// @Tags Readlists
// @Produce application/zip
// @Param id path string true "ReadList ID"
// @Success 200 {file} binary
// @Failure 404 {object} middleware.ErrorResponse
// @Router /api/v1/readlists/{id}/file [get]
func (h *ReadListHandler) GetReadListFile(c *gin.Context) {
	readList, sc, ok := h.visibleReadList(c)
	if !ok {
		return
	}
	ctx := c.Request.Context()
	visible := h.readListService.(service.ReadListVisibilityService)
	books, _, err := visible.GetVisibleBooks(ctx, readList.ID, 0, 0, sc)
	if err != nil {
		abortContentError(c, err)
		return
	}
	filename := fmt.Sprintf("%s.zip", strings.ReplaceAll(readList.Name, "/", "_"))
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))
	c.Header("Content-Type", "application/zip")
	zipWriter := zip.NewWriter(c.Writer)
	defer zipWriter.Close()
	for _, book := range books {
		if ctx.Err() != nil {
			return
		}
		path := book.Path()
		if path == "" {
			continue
		}
		file, err := os.Open(path)
		if err != nil {
			log.Printf("Open readlist member failed: %v", err)
			continue
		}
		entry, err := zipWriter.Create(filepath.Base(path))
		if err != nil {
			file.Close()
			log.Printf("Create readlist ZIP entry failed: %v", err)
			return
		}
		_, copyErr := io.Copy(entry, file)
		file.Close()
		if copyErr != nil {
			log.Printf("Write readlist ZIP entry failed: %v", copyErr)
			return
		}
	}
}

// MatchComicRack 匹配 ComicRack 阅读列表
// @Summary 匹配 ComicRack 阅读列表
// @Tags Readlists
// @Accept multipart/form-data
// @Produce json
// @Param file formData file true "ComicRack CBL file"
// @Success 200 {object} object
// @Failure 400 {object} middleware.ErrorResponse
// @Router /api/v1/readlists/match/comicrack [post]
func (h *ReadListHandler) MatchComicRack(c *gin.Context) {
	if c.ContentType() == "multipart/form-data" || strings.HasPrefix(c.GetHeader("Content-Type"), "multipart/form-data") {
		h.matchComicRackFile(c)
		return
	}

	var req dto.ComicRackListMatchDTO
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.AbortWithError(c, http.StatusBadRequest, err.Error())
		return
	}

	// 转换为 Service 请求
	svcReqs := make([]service.ReadListMatchRequest, len(req.Requests))
	for i, r := range req.Requests {
		books := make([]service.ReadListBookEntry, len(r.Books))
		for j, b := range r.Books {
			books[j] = service.ReadListBookEntry{
				Series: b.Series,
				Number: b.Number,
				Volume: b.Volume,
				Year:   b.Year,
			}
		}
		svcReqs[i] = service.ReadListMatchRequest{
			Name:  r.Name,
			Books: books,
		}
	}

	results, err := h.readListService.MatchComicRack(c.Request.Context(), svcReqs)
	if err != nil {
		abortContentError(c, err)
		return
	}

	c.JSON(http.StatusOK, results)
}

func (h *ReadListHandler) matchComicRackFile(c *gin.Context) {
	fileHeader, err := uploadFormFile(c, "file")
	if err != nil {
		abortUploadError(c, err, err.Error())
		return
	}

	file, err := fileHeader.Open()
	if err != nil {
		middleware.AbortWithError(c, http.StatusBadRequest, err.Error())
		return
	}
	defer file.Close()

	data, err := io.ReadAll(file)
	if err != nil {
		middleware.AbortWithError(c, http.StatusBadRequest, err.Error())
		return
	}

	request, err := metadata.NewReadListProvider().ImportFromCBLBytes(data)
	if err != nil {
		var comicRackErr *model.ComicRackListException
		if errors.As(err, &comicRackErr) {
			middleware.AbortWithError(c, http.StatusBadRequest, comicRackErr.Code)
			return
		}
		abortContentError(c, err)
		return
	}

	result, err := h.readListService.MatchComicRackRequest(c.Request.Context(), request)
	if err != nil {
		abortContentError(c, err)
		return
	}

	c.JSON(http.StatusOK, result)
}
