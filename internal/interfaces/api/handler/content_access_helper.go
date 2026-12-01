package handler

import (
	"errors"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/domain/service"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/middleware"
)

const resourceScopeKey = "komga.resource_scope"

func resourceSearchContext(c *gin.Context, users service.UserService) (model.SearchContext, bool) {
	if value, exists := c.Get(resourceScopeKey); exists {
		if sc, ok := value.(model.SearchContext); ok {
			return sc, true
		}
	}
	sc, ok := requireSearchContext(c, users, nil)
	if ok {
		c.Set(resourceScopeKey, sc)
	}
	return sc, ok
}

func abortContentError(c *gin.Context, err error) {
	var outcome interface{ TransactionOutcomeUnknown() bool }
	switch {
	case errors.As(err, &outcome) && outcome.TransactionOutcomeUnknown():
		log.Printf("Content mutation outcome unknown: %v", err)
		middleware.AbortWithError(c, http.StatusInternalServerError, "Unable to access content")
	case errors.Is(err, model.ErrAuthorizationUnavailable), errors.Is(err, model.ErrServiceNotAvailable):
		middleware.AbortWithError(c, http.StatusServiceUnavailable, "Content access service unavailable")
	case errors.Is(err, model.ErrBookNotFound), errors.Is(err, model.ErrSeriesNotFound),
		errors.Is(err, model.ErrCollectionNotFound), errors.Is(err, model.ErrReadListNotFound),
		errors.Is(err, model.ErrThumbnailNotFound):
		middleware.AbortWithError(c, http.StatusNotFound, "Content not found")
	default:
		log.Printf("Content access failed: %v", err)
		middleware.AbortWithError(c, http.StatusInternalServerError, "Unable to access content")
	}
}

var errUploadFileTooLarge = errors.New("uploaded file exceeds the server upload size limit")

// uploadFormFile 解析 multipart 上传文件并强制执行服务器上传大小上限。
// 上限通过 http.MaxBytesReader 在解析期硬约束，超限返回 errUploadFileTooLarge（413）。
func uploadFormFile(c *gin.Context, field string) (*multipart.FileHeader, error) {
	maxBytes := middleware.GetMaxUploadFileSizeBytes(c)
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBytes)

	fileHeader, err := c.FormFile(field)
	if err != nil {
		if strings.Contains(err.Error(), "request body too large") {
			return nil, errUploadFileTooLarge
		}
		return nil, err
	}
	if fileHeader.Size > maxBytes {
		return nil, errUploadFileTooLarge
	}
	return fileHeader, nil
}

// abortUploadError 统一映射上传错误：超限 413，其余 400。
func abortUploadError(c *gin.Context, err error, message string) {
	if errors.Is(err, errUploadFileTooLarge) {
		middleware.AbortWithError(c, http.StatusRequestEntityTooLarge, "Uploaded file exceeds the maximum upload size")
		return
	}
	middleware.AbortWithError(c, http.StatusBadRequest, message)
}

func readThumbnailBytes(c *gin.Context, fileHeader *multipart.FileHeader) ([]byte, bool) {
	file, err := fileHeader.Open()
	if err != nil {
		log.Printf("Open thumbnail upload failed: %v", err)
		middleware.AbortWithError(c, http.StatusInternalServerError, "Unable to read thumbnail upload")
		return nil, false
	}
	defer file.Close()
	data, err := io.ReadAll(file)
	if err != nil {
		log.Printf("Read thumbnail upload failed: %v", err)
		middleware.AbortWithError(c, http.StatusInternalServerError, "Unable to read thumbnail upload")
		return nil, false
	}
	return data, true
}

func requireVisibleBook(c *gin.Context, users service.UserService, books repository.BookDtoRepository) (model.SearchContext, bool) {
	return requireVisibleBookID(c, users, books, c.Param("id"))
}

func requireVisibleBookID(c *gin.Context, users service.UserService, books repository.BookDtoRepository, id string) (model.SearchContext, bool) {
	sc, ok := resourceSearchContext(c, users)
	if !ok {
		return sc, false
	}
	visible, ok := books.(repository.BookVisibilityRepository)
	if !ok {
		abortContentError(c, model.ErrAuthorizationUnavailable)
		return sc, false
	}
	book, err := visible.FindVisibleByIDOrNull(c.Request.Context(), id, sc)
	if err != nil {
		abortContentError(c, err)
		return sc, false
	}
	if book == nil {
		abortContentError(c, model.ErrBookNotFound)
		return sc, false
	}
	return sc, true
}

func requireVisibleSeries(c *gin.Context, users service.UserService, series repository.SeriesDtoRepository) (model.SearchContext, bool) {
	sc, ok := resourceSearchContext(c, users)
	if !ok {
		return sc, false
	}
	visible, ok := series.(repository.SeriesVisibilityRepository)
	if !ok {
		abortContentError(c, model.ErrAuthorizationUnavailable)
		return sc, false
	}
	item, err := visible.FindVisibleByIDOrNull(c.Request.Context(), c.Param("id"), sc)
	if err != nil {
		abortContentError(c, err)
		return sc, false
	}
	if item == nil {
		abortContentError(c, model.ErrSeriesNotFound)
		return sc, false
	}
	return sc, true
}

func (h *ReadListHandler) visibleReadList(c *gin.Context) (*model.ReadList, model.SearchContext, bool) {
	sc, ok := resourceSearchContext(c, h.userService)
	if !ok {
		return nil, sc, false
	}
	visible, ok := h.readListService.(service.ReadListVisibilityService)
	if !ok {
		abortContentError(c, model.ErrAuthorizationUnavailable)
		return nil, sc, false
	}
	item, err := visible.FindVisibleByID(c.Request.Context(), c.Param("id"), sc)
	if err != nil {
		abortContentError(c, err)
		return nil, sc, false
	}
	if item == nil {
		abortContentError(c, model.ErrReadListNotFound)
		return nil, sc, false
	}
	return item, sc, true
}

func (h *CollectionHandler) visibleCollection(c *gin.Context) (*model.SeriesCollection, model.SearchContext, bool) {
	sc, ok := resourceSearchContext(c, h.userService)
	if !ok {
		return nil, sc, false
	}
	visible, ok := h.collectionService.(service.CollectionVisibilityService)
	if !ok {
		abortContentError(c, model.ErrAuthorizationUnavailable)
		return nil, sc, false
	}
	item, err := visible.FindVisibleByID(c.Request.Context(), c.Param("id"), sc)
	if err != nil {
		abortContentError(c, err)
		return nil, sc, false
	}
	if item == nil {
		abortContentError(c, model.ErrCollectionNotFound)
		return nil, sc, false
	}
	return item, sc, true
}
