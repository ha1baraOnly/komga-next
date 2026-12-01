package handler

import (
	"errors"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/domain/service"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/dto"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/middleware"
)

// TransientBooksHandler 临时书籍处理器
// 匹配 Kotlin: TransientBooksController
type TransientBooksHandler struct {
	lifecycle         *service.TransientBookLifecycle
	transientBookRepo repository.TransientBookRepository
}

// NewTransientBooksHandler 创建临时书籍处理器
func NewTransientBooksHandler(
	lifecycle *service.TransientBookLifecycle,
	transientBookRepo repository.TransientBookRepository,
) *TransientBooksHandler {
	return &TransientBooksHandler{
		lifecycle:         lifecycle,
		transientBookRepo: transientBookRepo,
	}
}

// RegisterRoutes 注册路由
func (h *TransientBooksHandler) RegisterRoutes(rg *gin.RouterGroup) {
	group := rg.Group("/transient-books")
	{
		// 扫描文件夹获取临时书籍
		group.POST("", middleware.RequireRole("ADMIN"), h.ScanTransientBooks)
		// 删除所有临时书籍（清空缓存）
		group.DELETE("", middleware.RequireRole("ADMIN"), h.DeleteAllTransientBooks)
		// 分析临时书籍
		group.POST("/:id/analyze", middleware.RequireRole("ADMIN"), h.AnalyzeTransientBook)
		// 获取临时书籍页面
		group.GET("/:id/pages/:pageNumber", middleware.RequireRole("ADMIN"), h.GetTransientBookPage)
	}
}

// ScanTransientBooks 扫描文件夹获取临时书籍
// @Summary 扫描文件夹获取临时书籍
// @Tags Transient Books
// @Accept json
// @Produce json
// @Param request body dto.ScanRequestDTO true "Scan request"
// @Success 200 {array} dto.TransientBookDTO
// @Failure 400 {object} middleware.ErrorResponse
// @Router /api/v1/transient-books [post]
func (h *TransientBooksHandler) ScanTransientBooks(c *gin.Context) {
	var req dto.ScanRequestDTO
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.AbortWithError(c, http.StatusBadRequest, "Invalid request: "+err.Error())
		return
	}

	// 扫描并持久化
	books, release, err := h.lifecycle.ScanAndPersist(c.Request.Context(), req.Path)
	if err != nil {
		if abortTransientBookError(c, err) {
			return
		}
		// 检查是否是路径冲突错误
		if contains(err.Error(), "ERR_1017") {
			middleware.AbortWithError(c, http.StatusBadRequest, "ERR_1017")
			return
		}
		middleware.AbortWithError(c, http.StatusInternalServerError, "Failed to scan folder")
		return
	}
	if release != nil {
		defer release()
	}

	// 按路径排序
	sort.Slice(books, func(i, j int) bool {
		return books[i].URL < books[j].URL
	})

	// 转换为 DTO
	result := make([]dto.TransientBookDTO, 0, len(books))
	for _, book := range books {
		fileLastModified, err := h.lifecycle.GetFileLastModified(book.URL)
		if err != nil {
			fileLastModified = time.Now()
		}
		result = append(result, dto.ToTransientBookDTO(book, fileLastModified))
	}

	c.JSON(http.StatusOK, result)
}

// DeleteAllTransientBooks 删除所有临时书籍
// @Summary 删除所有临时书籍
// @Tags Transient Books
// @Success 204
// @Router /api/v1/transient-books [delete]
func (h *TransientBooksHandler) DeleteAllTransientBooks(c *gin.Context) {
	if err := h.transientBookRepo.Clear(c.Request.Context()); err != nil {
		middleware.AbortWithError(c, http.StatusInternalServerError, "Failed to clear transient books")
		return
	}
	c.Status(http.StatusNoContent)
}

// AnalyzeTransientBook 分析临时书籍
// @Summary 分析临时书籍
// @Tags Transient Books
// @Produce json
// @Param id path string true "Transient Book ID"
// @Success 200 {object} dto.TransientBookDTO
// @Failure 404 {object} middleware.ErrorResponse
// @Router /api/v1/transient-books/{id}/analyze [post]
func (h *TransientBooksHandler) AnalyzeTransientBook(c *gin.Context) {
	id := c.Param("id")

	// 分析并持久化
	lease, err := h.lifecycle.AnalyzeAndPersist(c.Request.Context(), id)
	if err != nil {
		if abortTransientBookError(c, err) {
			return
		}
		middleware.AbortWithError(c, http.StatusInternalServerError, "Failed to analyze transient book")
		return
	}
	defer lease.Release()
	analyzed := lease.Book()

	// 转换为 DTO
	fileLastModified, err := h.lifecycle.GetFileLastModified(analyzed.URL)
	if err != nil {
		fileLastModified = time.Now()
	}
	if err := lease.ValidateFile(c.Request.Context()); err != nil {
		if abortTransientBookError(c, err) {
			return
		}
		middleware.AbortWithError(c, http.StatusInternalServerError, "Failed to read transient book")
		return
	}
	result := dto.ToTransientBookDTO(analyzed, fileLastModified)

	c.JSON(http.StatusOK, result)
}

// GetTransientBookPage 获取临时书籍页面
// @Summary 获取临时书籍页面
// @Tags Transient Books
// @Produce image/*
// @Param id path string true "Transient Book ID"
// @Param pageNumber path int true "Page number"
// @Success 200 {file} binary
// @Failure 404 {object} middleware.ErrorResponse
// @Router /api/v1/transient-books/{id}/pages/{pageNumber} [get]
func (h *TransientBooksHandler) GetTransientBookPage(c *gin.Context) {
	id := c.Param("id")
	pageNumberStr := c.Param("pageNumber")

	pageNumber, err := strconv.Atoi(pageNumberStr)
	if err != nil || pageNumber < 1 {
		middleware.AbortWithError(c, http.StatusBadRequest, "Invalid page number")
		return
	}

	// 上游对齐：私有 Last-Modified/304 条件缓存（transient 页面按用户授权，不做共享缓存）。
	// 304 前置判断在读取页面内容之前，避免未修改时的解压开销。
	lastModified, err := h.lifecycle.GetBookLastModified(c.Request.Context(), id)
	if err != nil {
		if abortTransientBookError(c, err) {
			return
		}
		middleware.AbortWithError(c, http.StatusInternalServerError, "Failed to get page")
		return
	}
	lastModified = lastModified.UTC().Truncate(time.Second)
	if checkNotModified(c, lastModified) {
		c.Header("Cache-Control", "private")
		c.Header("Last-Modified", lastModified.Format(http.TimeFormat))
		c.Status(http.StatusNotModified)
		return
	}

	// 获取页面内容
	pageContent, mediaType, _, err := h.lifecycle.GetBookPage(c.Request.Context(), id, pageNumber)
	if err != nil {
		if abortTransientBookError(c, err) {
			return
		}
		if errors.Is(err, service.ErrTransientPageNotFound) {
			middleware.AbortWithError(c, http.StatusBadRequest, "Page number does not exist")
			return
		}
		if contains(err.Error(), "not implemented") {
			middleware.AbortWithError(c, http.StatusNotFound, "Book analysis failed")
			return
		}
		middleware.AbortWithError(c, http.StatusInternalServerError, "Failed to get page")
		return
	}

	c.Header("Cache-Control", "private")
	c.Header("Last-Modified", lastModified.Format(http.TimeFormat))

	// 返回页面内容
	c.Data(http.StatusOK, mediaType, pageContent)
}

// checkNotModified 比对 If-Modified-Since 与资源修改时间（秒级精度，对齐 HTTP 日期语义）。
func checkNotModified(c *gin.Context, lastModified time.Time) bool {
	ims := c.GetHeader("If-Modified-Since")
	if ims == "" {
		return false
	}
	parsed, err := http.ParseTime(ims)
	if err != nil {
		return false
	}
	return !lastModified.After(parsed)
}

func abortTransientBookError(c *gin.Context, err error) bool {
	switch {
	case errors.Is(err, repository.ErrTransientCacheCapacity):
		middleware.AbortWithError(c, http.StatusServiceUnavailable, "TRANSIENT_CACHE_CAPACITY")
	case errors.Is(err, repository.ErrTransientCacheStopped):
		middleware.AbortWithError(c, http.StatusServiceUnavailable, "Transient book cache unavailable")
	case errors.Is(err, repository.ErrTransientFileChanged), errors.Is(err, repository.ErrTransientLeaseStale):
		middleware.AbortWithError(c, http.StatusConflict, "Transient book changed; scan again")
	case errors.Is(err, service.ErrTransientBookNotFound):
		middleware.AbortWithError(c, http.StatusNotFound, "Transient book not found")
	default:
		return false
	}
	return true
}

// contains 检查字符串是否包含子串
func contains(s, substr string) bool {
	return strings.Contains(s, substr)
}
