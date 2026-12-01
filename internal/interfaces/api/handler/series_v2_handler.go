package handler

import (
	"context"
	"fmt"
	"net/http"
	"sort"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/domain/service"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/dto"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/middleware"
)

// SeriesV2Handler Series V2 API 处理器
type SeriesV2Handler struct {
	seriesService       service.SeriesService
	bookService         service.BookService
	userService         service.UserService
	seriesDtoRepo       repository.SeriesDtoRepository
	bookDtoRepo         repository.BookDtoRepository
	progressService     service.ReadProgressService
	readProgressDtoRepo repository.ReadProgressDtoRepository
}

// SeriesV2HandlerOption 可选依赖配置
type SeriesV2HandlerOption func(*SeriesV2Handler)

// WithV2BookService retains constructor compatibility; public reads use scoped DTOs.
func WithV2BookService(s service.BookService) SeriesV2HandlerOption {
	return func(h *SeriesV2Handler) { h.bookService = s }
}

func WithV2UserService(s service.UserService) SeriesV2HandlerOption {
	return func(h *SeriesV2Handler) { h.userService = s }
}

func WithV2SeriesDtoRepo(r repository.SeriesDtoRepository) SeriesV2HandlerOption {
	return func(h *SeriesV2Handler) { h.seriesDtoRepo = r }
}

func WithV2BookDtoRepo(r repository.BookDtoRepository) SeriesV2HandlerOption {
	return func(h *SeriesV2Handler) { h.bookDtoRepo = r }
}

// WithV2ProgressService 注入 ReadProgressService
func WithV2ProgressService(s service.ReadProgressService) SeriesV2HandlerOption {
	return func(h *SeriesV2Handler) { h.progressService = s }
}

// WithV2ReadProgressDtoRepo 注入 ReadProgressDtoRepository
func WithV2ReadProgressDtoRepo(r repository.ReadProgressDtoRepository) SeriesV2HandlerOption {
	return func(h *SeriesV2Handler) { h.readProgressDtoRepo = r }
}

// NewSeriesV2Handler 创建 Series V2 处理器
func NewSeriesV2Handler(seriesService service.SeriesService, opts ...SeriesV2HandlerOption) *SeriesV2Handler {
	h := &SeriesV2Handler{seriesService: seriesService}
	for _, opt := range opts {
		opt(h)
	}
	return h
}

// RegisterRoutes 注册 V2 路由
func (h *SeriesV2Handler) RegisterRoutes(router *gin.RouterGroup) {
	group := router.Group("/series")
	group.GET("/:seriesId/read-progress/tachiyomi", h.GetTachiyomiProgress)
	group.PUT("/:seriesId/read-progress/tachiyomi", h.UpdateTachiyomiProgress)
}

func (h *SeriesV2Handler) requireVisibleSeries(c *gin.Context) (model.SearchContext, bool) {
	sc, ok := resourceSearchContext(c, h.userService)
	if !ok {
		return sc, false
	}
	visible, ok := h.seriesDtoRepo.(repository.SeriesVisibilityRepository)
	if !ok {
		abortContentError(c, model.ErrAuthorizationUnavailable)
		return sc, false
	}
	item, err := visible.FindVisibleByIDOrNull(c.Request.Context(), c.Param("seriesId"), sc)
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

// GetTachiyomiProgress 获取 Tachiyomi 格式阅读进度
// @Summary 获取 Tachiyomi 格式阅读进度
// @Tags Tachiyomi
// @Produce json
// @Param seriesId path string true "Series ID"
// @Success 200 {object} dto.TachiyomiReadProgressV2DTO
// @Router /api/v2/series/{seriesId}/read-progress/tachiyomi [get]
func (h *SeriesV2Handler) GetTachiyomiProgress(c *gin.Context) {
	sc, ok := h.requireVisibleSeries(c)
	if !ok {
		return
	}
	if h.readProgressDtoRepo == nil {
		abortContentError(c, model.ErrAuthorizationUnavailable)
		return
	}
	progress, err := h.readProgressDtoRepo.FindProgressV2BySeries(c.Request.Context(), c.Param("seriesId"), sc.UserID)
	if err != nil {
		abortContentError(c, err)
		return
	}
	if progress == nil {
		abortContentError(c, fmt.Errorf("missing series progress result"))
		return
	}
	c.JSON(http.StatusOK, dto.TachiyomiReadProgressV2DTO{
		BooksCount:                   progress.BooksCount,
		BooksReadCount:               progress.BooksReadCount,
		BooksUnreadCount:             progress.BooksUnreadCount,
		BooksInProgressCount:         progress.BooksInProgressCount,
		LastReadContinuousNumberSort: progress.LastReadContinuousNumberSort,
		MaxNumberSort:                progress.MaxNumberSort,
	})
}

// UpdateTachiyomiProgress 更新 Tachiyomi 格式阅读进度
// @Summary 更新 Tachiyomi 格式阅读进度
// @Tags Tachiyomi
// @Accept json
// @Produce json
// @Param seriesId path string true "Series ID"
// @Param body body dto.TachiyomiReadProgressUpdateV2DTO true "Progress update"
// @Success 204
// @Router /api/v2/series/{seriesId}/read-progress/tachiyomi [put]
func (h *SeriesV2Handler) UpdateTachiyomiProgress(c *gin.Context) {
	sc, ok := h.requireVisibleSeries(c)
	if !ok {
		return
	}
	completion, ok := h.progressService.(service.CompletedProgressService)
	if !ok || h.bookDtoRepo == nil {
		abortReaderProgressError(c, model.ErrProgressVersionUnavailable)
		return
	}
	var req dto.TachiyomiReadProgressUpdateV2DTO
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.AbortWithError(c, http.StatusBadRequest, "Invalid progress update")
		return
	}
	books, err := h.loadSortedBooksWithMetadata(c.Request.Context(), c.Param("seriesId"), sc)
	if err != nil {
		abortContentError(c, err)
		return
	}
	for _, book := range books {
		// Upstream chapter numbers and request thresholds are Float. Comparing a
		// widened float32 threshold to float64 metadata loses equal decimals (1.3).
		if float32(book.NumberSort) > req.LastBookNumberSortRead {
			continue
		}
		if _, err := completion.MarkCompletedProgress(c.Request.Context(), book.ID, sc.UserID, 1); err != nil {
			abortReaderProgressError(c, err)
			return
		}
	}
	c.Status(http.StatusNoContent)
}

func (h *SeriesV2Handler) loadSortedBooksWithMetadata(ctx context.Context, seriesID string, sc model.SearchContext) ([]repository.BookDTO, error) {
	search := model.BookSearch{BookCondition: &model.SeriesIdCondition{Operator: model.EqualityOp[string]{Operator: model.OpIs, Value: seriesID}}}
	page, err := h.bookDtoRepo.FindAllWithSearch(ctx, search, sc,
		model.NewPageable(-1, -1, model.Sort{Property: "metadata.numberSort", Direction: "ASC"}))
	if err != nil {
		return nil, err
	}
	if page == nil {
		return nil, fmt.Errorf("missing scoped series books result")
	}
	books := page.Content
	sort.SliceStable(books, func(i, j int) bool {
		if books[i].NumberSort == books[j].NumberSort {
			return books[i].ID < books[j].ID
		}
		return books[i].NumberSort < books[j].NumberSort
	})
	return books, nil
}
