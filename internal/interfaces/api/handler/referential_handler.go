package handler

import (
	"context"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/domain/service"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/dto"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/middleware"
)

// ReferentialHandler 引用数据处理器
type ReferentialHandler struct {
	seriesRepo  repository.SeriesRepository
	bookRepo    repository.BookRepository
	refService  ReferentialService
	userService service.UserService
}

// ReferentialService 引用数据服务接口
type ReferentialService interface {
	GetAllAgeRatings(ctx context.Context, searchCtx model.SearchContext, scope service.ReferentialScope) ([]string, error)
	GetAllGenres(ctx context.Context, searchCtx model.SearchContext, scope service.ReferentialScope) ([]string, error)
	GetAllTags(ctx context.Context, searchCtx model.SearchContext, scope service.ReferentialScope) ([]string, error)
	GetAllBookTags(ctx context.Context, searchCtx model.SearchContext, scope service.ReferentialScope) ([]string, error)
	GetAllSeriesTags(ctx context.Context, searchCtx model.SearchContext) ([]string, error)
	GetAllLanguages(ctx context.Context, searchCtx model.SearchContext, scope service.ReferentialScope) ([]string, error)
	GetAllPublishers(ctx context.Context, searchCtx model.SearchContext, scope service.ReferentialScope) ([]string, error)
	GetAllSharingLabels(ctx context.Context, searchCtx model.SearchContext, scope service.ReferentialScope) ([]string, error)
	GetAuthorNames(ctx context.Context, searchCtx model.SearchContext, search string) ([]string, error)
	GetAuthorRoles(ctx context.Context, searchCtx model.SearchContext) ([]string, error)
	GetAuthors(ctx context.Context, searchCtx model.SearchContext, search, role string, scope service.ReferentialScope, page, size int) ([]model.Author, int64, error)

	// V2 paged queries with upstream FilterBy semantics.
	GetAuthorsV2(ctx context.Context, searchCtx model.SearchContext, search, role string, filterBy *model.FilterBy, page, size int) ([]model.Author, int64, error)
	GetAuthorRolesV2(ctx context.Context, searchCtx model.SearchContext, filterBy *model.FilterBy, page, size int) ([]string, int64, error)
	GetAuthorNamesV2(ctx context.Context, searchCtx model.SearchContext, search, role string, filterBy *model.FilterBy, page, size int) ([]string, int64, error)
	GetGenresV2(ctx context.Context, searchCtx model.SearchContext, search string, filterBy *model.FilterBy, page, size int) ([]string, int64, error)
	GetSharingLabelsV2(ctx context.Context, searchCtx model.SearchContext, search string, filterBy *model.FilterBy, page, size int) ([]string, int64, error)
	GetLanguagesV2(ctx context.Context, searchCtx model.SearchContext, search string, filterBy *model.FilterBy, page, size int) ([]string, int64, error)
	GetPublishersV2(ctx context.Context, searchCtx model.SearchContext, search string, filterBy *model.FilterBy, page, size int) ([]string, int64, error)
	GetTagsV2(ctx context.Context, searchCtx model.SearchContext, search string, filterBy *model.FilterBy, include model.FilterTags, page, size int) ([]string, int64, error)
	GetSeriesReleaseYearsV2(ctx context.Context, searchCtx model.SearchContext, filterBy *model.FilterBy, page, size int) ([]string, int64, error)
	GetAgeRatingsV2(ctx context.Context, searchCtx model.SearchContext, filterBy *model.FilterBy, page, size int) ([]int, int64, error)
}

// referentialScope parses the optional collection/series/readlist scoping params.
func referentialScope(c *gin.Context) service.ReferentialScope {
	return service.ReferentialScope{
		CollectionID: c.Query("collection_id"),
		SeriesID:     c.Query("series_id"),
		ReadListID:   c.Query("readlist_id"),
	}
}

type ReferentialHandlerOption func(*ReferentialHandler)

func WithReferentialUserService(userService service.UserService) ReferentialHandlerOption {
	return func(h *ReferentialHandler) { h.userService = userService }
}

// NewReferentialHandler 创建引用数据处理器
func NewReferentialHandler(
	seriesRepo repository.SeriesRepository,
	bookRepo repository.BookRepository,
	refService ReferentialService,
	opts ...ReferentialHandlerOption,
) *ReferentialHandler {
	h := &ReferentialHandler{
		seriesRepo: seriesRepo,
		bookRepo:   bookRepo,
		refService: refService,
	}
	for _, opt := range opts {
		opt(h)
	}
	return h
}

// RegisterRoutes 注册路由
func (h *ReferentialHandler) RegisterRoutes(r *gin.RouterGroup) {
	// Referential APIs - /api/v1/*
	r.GET("/age-ratings", h.GetAgeRatings)
	r.GET("/genres", h.GetGenres)
	r.GET("/tags", h.GetTags)
	r.GET("/tags/book", h.GetBookTags)
	r.GET("/tags/series", h.GetSeriesTags)
	r.GET("/languages", h.GetLanguages)
	r.GET("/publishers", h.GetPublishers)
	r.GET("/sharing-labels", h.GetSharingLabels)
	r.GET("/authors", h.GetAuthorsV1)
	r.GET("/authors/names", h.GetAuthorNames)
	r.GET("/authors/roles", h.GetAuthorRoles)
}

// RegisterRoutesV2 注册 V2 路由
func (h *ReferentialHandler) RegisterRoutesV2(r *gin.RouterGroup) {
	r.GET("/authors", h.GetAuthorsV2)
	r.GET("/authors/roles", h.GetAuthorRolesV2)
	r.GET("/authors/names", h.GetAuthorNamesV2)
	r.GET("/genres", h.GetGenresV2)
	r.GET("/sharing-labels", h.GetSharingLabelsV2)
	r.GET("/languages", h.GetLanguagesV2)
	r.GET("/publishers", h.GetPublishersV2)
	r.GET("/tags", h.GetTagsV2)
	r.GET("/series/release-years", h.GetSeriesReleaseYearsV2)
	r.GET("/age-ratings", h.GetAgeRatingsV2)
}

// GetAgeRatings 获取所有年龄分级
// @Summary 获取所有年龄分级
// @Tags Referential
// @Produce json
// @Param library_id query []string false "Library IDs"
// @Param collection_id query string false "Collection ID"
// @Success 200 {array} string
// @Failure 400 {object} dto.ValidationErrorResponse
// @Router /api/v1/age-ratings [get]
func (h *ReferentialHandler) GetAgeRatings(c *gin.Context) {
	h.writeStrings(c, func(searchCtx model.SearchContext) ([]string, error) {
		return h.refService.GetAllAgeRatings(c.Request.Context(), searchCtx, referentialScope(c))
	})
}

// GetGenres 获取所有类型
// @Summary 获取所有类型
// @Tags Referential
// @Produce json
// @Param library_id query []string false "Library IDs"
// @Success 200 {array} string
// @Router /api/v1/genres [get]
func (h *ReferentialHandler) GetGenres(c *gin.Context) {
	h.writeStrings(c, func(searchCtx model.SearchContext) ([]string, error) {
		return h.refService.GetAllGenres(c.Request.Context(), searchCtx, referentialScope(c))
	})
}

// GetTags 获取所有标签
// @Summary 获取所有标签
// @Tags Referential
// @Produce json
// @Param library_id query []string false "Library IDs"
// @Success 200 {array} string
// @Router /api/v1/tags [get]
func (h *ReferentialHandler) GetTags(c *gin.Context) {
	h.writeStrings(c, func(searchCtx model.SearchContext) ([]string, error) {
		return h.refService.GetAllTags(c.Request.Context(), searchCtx, referentialScope(c))
	})
}

// GetBookTags 获取书籍标签
// @Summary 获取书籍标签
// @Tags Referential
// @Produce json
// @Param library_id query []string false "Library IDs"
// @Success 200 {array} string
// @Router /api/v1/tags/book [get]
func (h *ReferentialHandler) GetBookTags(c *gin.Context) {
	h.writeStrings(c, func(searchCtx model.SearchContext) ([]string, error) {
		return h.refService.GetAllBookTags(c.Request.Context(), searchCtx, referentialScope(c))
	})
}

// GetSeriesTags 获取系列标签
// @Summary 获取系列标签
// @Tags Referential
// @Produce json
// @Param library_id query []string false "Library IDs"
// @Success 200 {array} string
// @Router /api/v1/tags/series [get]
func (h *ReferentialHandler) GetSeriesTags(c *gin.Context) {
	h.writeStrings(c, func(searchCtx model.SearchContext) ([]string, error) {
		return h.refService.GetAllSeriesTags(c.Request.Context(), searchCtx)
	})
}

// GetLanguages 获取所有语言
// @Summary 获取所有语言
// @Tags Referential
// @Produce json
// @Param library_id query []string false "Library IDs"
// @Success 200 {array} string
// @Router /api/v1/languages [get]
func (h *ReferentialHandler) GetLanguages(c *gin.Context) {
	h.writeStrings(c, func(searchCtx model.SearchContext) ([]string, error) {
		return h.refService.GetAllLanguages(c.Request.Context(), searchCtx, referentialScope(c))
	})
}

// GetPublishers 获取所有出版商
// @Summary 获取所有出版商
// @Tags Referential
// @Produce json
// @Param library_id query []string false "Library IDs"
// @Success 200 {array} string
// @Router /api/v1/publishers [get]
func (h *ReferentialHandler) GetPublishers(c *gin.Context) {
	h.writeStrings(c, func(searchCtx model.SearchContext) ([]string, error) {
		return h.refService.GetAllPublishers(c.Request.Context(), searchCtx, referentialScope(c))
	})
}

// GetSharingLabels 获取所有共享标签
// @Summary 获取所有共享标签
// @Tags Referential
// @Produce json
// @Param library_id query []string false "Library IDs"
// @Success 200 {array} string
// @Router /api/v1/sharing-labels [get]
func (h *ReferentialHandler) GetSharingLabels(c *gin.Context) {
	h.writeStrings(c, func(searchCtx model.SearchContext) ([]string, error) {
		return h.refService.GetAllSharingLabels(c.Request.Context(), searchCtx, referentialScope(c))
	})
}

// GetAuthorNames 获取作者名称列表
// @Summary 获取作者名称列表
// @Tags Referential
// @Produce json
// @Param library_id query []string false "Library IDs"
// @Param search query string false "Search term"
// @Success 200 {array} string
// @Failure 400 {object} dto.ValidationErrorResponse
// @Router /api/v1/authors/names [get]
func (h *ReferentialHandler) GetAuthorNames(c *gin.Context) {
	h.writeStrings(c, func(searchCtx model.SearchContext) ([]string, error) {
		return h.refService.GetAuthorNames(c.Request.Context(), searchCtx, c.Query("search"))
	})
}

// GetAuthorRoles 获取作者角色列表
// @Summary 获取作者角色列表
// @Tags Referential
// @Produce json
// @Param library_id query []string false "Library IDs"
// @Success 200 {array} string
// @Failure 400 {object} dto.ValidationErrorResponse
// @Router /api/v1/authors/roles [get]
func (h *ReferentialHandler) GetAuthorRoles(c *gin.Context) {
	h.writeStrings(c, func(searchCtx model.SearchContext) ([]string, error) {
		return h.refService.GetAuthorRoles(c.Request.Context(), searchCtx)
	})
}

// GetAuthorsV1 获取作者列表 (分页, v1 兼容路由)
// @Summary 获取作者列表 (分页, v1 兼容路由)
// @Tags Referential
// @Produce json
// @Param library_id query []string false "Library IDs"
// @Param search query string false "Search term"
// @Param role query string false "Author role"
// @Param page query int false "Page number"
// @Param size query int false "Page size"
// @Success 200 {object} dto.PageResponse[dto.AuthorDTO]
// @Router /api/v1/authors [get]
func (h *ReferentialHandler) GetAuthorsV1(c *gin.Context) {
	searchCtx, ok := h.requireContext(c)
	if !ok {
		return
	}
	// Upstream parity: the deprecated V1 endpoint returns the full unpaged list.
	authors, _, err := h.refService.GetAuthors(c.Request.Context(), searchCtx, c.Query("search"), c.Query("role"), referentialScope(c), -1, -1)
	if err != nil {
		abortReferentialError(c, err)
		return
	}
	content := make([]dto.AuthorDTO, len(authors))
	for i, author := range authors {
		content[i] = dto.AuthorDTO{Name: author.Name, Role: author.Role}
	}
	c.JSON(http.StatusOK, content)
}

// GetAuthorsV2 获取作者列表 (分页)
// @Summary 获取作者列表 (分页)
// @Tags Referential
// @Produce json
// @Param library_id query []string false "Library IDs"
// @Param search query string false "Search term"
// @Param role query string false "Author role"
// @Param page query int false "Page number"
// @Param size query int false "Page size"
// @Success 200 {object} dto.PageResponse[dto.AuthorDTO]
// @Router /api/v2/authors [get]
func (h *ReferentialHandler) GetAuthorsV2(c *gin.Context) {
	searchCtx, page, size, ok := h.requireV2Context(c)
	if !ok {
		return
	}
	authors, total, err := h.refService.GetAuthorsV2(c.Request.Context(), searchCtx, c.Query("search"), c.Query("role"), referentialFilterByAll(c), page, size)
	if err != nil {
		abortReferentialError(c, err)
		return
	}
	content := make([]dto.AuthorDTO, len(authors))
	for i, author := range authors {
		content[i] = dto.AuthorDTO{Name: author.Name, Role: author.Role}
	}
	c.JSON(http.StatusOK, dto.NewPageResponse(content, total, page, size))
}

// ---------------------------------------------------------------------------
// V2 referential endpoints (upstream ReferentialV2Controller parity)
// ---------------------------------------------------------------------------

// referentialFilterByAll resolves the upstream entity filter from multi-value
// query params for endpoints accepting all four scopes (authors and tags).
func referentialFilterByAll(c *gin.Context) *model.FilterBy {
	return model.ResolveReferentialFilter(
		normalizeRequestedLibraryIDs(c.QueryArray("library_id")),
		normalizeRequestedLibraryIDs(c.QueryArray("collection_id")),
		normalizeRequestedLibraryIDs(c.QueryArray("series_id")),
		normalizeRequestedLibraryIDs(c.QueryArray("readlist_id")),
	)
}

// referentialFilterByLibraryCollection resolves the entity filter for endpoints
// whose upstream contract only accepts library and collection scoping
// (genres/sharing-labels/languages/publishers/release-years/age-ratings).
func referentialFilterByLibraryCollection(c *gin.Context) *model.FilterBy {
	return model.ResolveReferentialFilter(
		normalizeRequestedLibraryIDs(c.QueryArray("library_id")),
		normalizeRequestedLibraryIDs(c.QueryArray("collection_id")),
		nil,
		nil,
	)
}

func v2PageRequest(c *gin.Context) (int, int) {
	if c.Query("unpaged") == "true" {
		return -1, -1
	}
	return middleware.GetPageRequest(c)
}

func (h *ReferentialHandler) requireV2Context(c *gin.Context) (model.SearchContext, int, int, bool) {
	searchCtx, ok := h.requireContext(c)
	if !ok {
		return model.SearchContext{}, 0, 0, false
	}
	page, size := v2PageRequest(c)
	return searchCtx, page, size, true
}

func (h *ReferentialHandler) writePagedStrings(c *gin.Context, lookup func() ([]string, int64, error), page, size int) {
	values, total, err := lookup()
	if err != nil {
		abortReferentialError(c, err)
		return
	}
	if values == nil {
		values = []string{}
	}
	c.JSON(http.StatusOK, dto.NewPageResponse(values, total, page, size))
}

// GetAuthorRolesV2 获取作者角色列表 (分页)
// @Summary 获取作者角色列表 (分页)
// @Tags Referential
// @Produce json
// @Param library_id query []string false "Library IDs"
// @Param collection_id query []string false "Collection IDs"
// @Param series_id query []string false "Series IDs"
// @Param readlist_id query []string false "Read list IDs"
// @Param unpaged query bool false "Disable pagination"
// @Param page query int false "Page number (0-based)"
// @Param size query int false "Page size"
// @Success 200 {object} dto.PageResponse[string]
// @Router /api/v2/authors/roles [get]
func (h *ReferentialHandler) GetAuthorRolesV2(c *gin.Context) {
	searchCtx, page, size, ok := h.requireV2Context(c)
	if !ok {
		return
	}
	h.writePagedStrings(c, func() ([]string, int64, error) {
		return h.refService.GetAuthorRolesV2(c.Request.Context(), searchCtx, referentialFilterByAll(c), page, size)
	}, page, size)
}

// GetAuthorNamesV2 获取作者名称列表 (分页)
// @Summary 获取作者名称列表 (分页)
// @Tags Referential
// @Produce json
// @Param search query string false "Search term"
// @Param role query string false "Author role"
// @Param library_id query []string false "Library IDs"
// @Param collection_id query []string false "Collection IDs"
// @Param series_id query []string false "Series IDs"
// @Param readlist_id query []string false "Read list IDs"
// @Param unpaged query bool false "Disable pagination"
// @Param page query int false "Page number (0-based)"
// @Param size query int false "Page size"
// @Success 200 {object} dto.PageResponse[string]
// @Router /api/v2/authors/names [get]
func (h *ReferentialHandler) GetAuthorNamesV2(c *gin.Context) {
	searchCtx, page, size, ok := h.requireV2Context(c)
	if !ok {
		return
	}
	h.writePagedStrings(c, func() ([]string, int64, error) {
		return h.refService.GetAuthorNamesV2(c.Request.Context(), searchCtx, c.Query("search"), c.Query("role"), referentialFilterByAll(c), page, size)
	}, page, size)
}

// GetGenresV2 获取类型列表 (分页)
// @Summary 获取类型列表 (分页)
// @Tags Referential
// @Produce json
// @Param search query string false "Search term"
// @Param library_id query []string false "Library IDs"
// @Param collection_id query []string false "Collection IDs"
// @Param unpaged query bool false "Disable pagination"
// @Param page query int false "Page number (0-based)"
// @Param size query int false "Page size"
// @Success 200 {object} dto.PageResponse[string]
// @Router /api/v2/genres [get]
func (h *ReferentialHandler) GetGenresV2(c *gin.Context) {
	searchCtx, page, size, ok := h.requireV2Context(c)
	if !ok {
		return
	}
	h.writePagedStrings(c, func() ([]string, int64, error) {
		return h.refService.GetGenresV2(c.Request.Context(), searchCtx, c.Query("search"), referentialFilterByLibraryCollection(c), page, size)
	}, page, size)
}

// GetSharingLabelsV2 获取共享标签列表 (分页)
// @Summary 获取共享标签列表 (分页)
// @Tags Referential
// @Produce json
// @Param search query string false "Search term"
// @Param library_id query []string false "Library IDs"
// @Param collection_id query []string false "Collection IDs"
// @Param unpaged query bool false "Disable pagination"
// @Param page query int false "Page number (0-based)"
// @Param size query int false "Page size"
// @Success 200 {object} dto.PageResponse[string]
// @Router /api/v2/sharing-labels [get]
func (h *ReferentialHandler) GetSharingLabelsV2(c *gin.Context) {
	searchCtx, page, size, ok := h.requireV2Context(c)
	if !ok {
		return
	}
	h.writePagedStrings(c, func() ([]string, int64, error) {
		return h.refService.GetSharingLabelsV2(c.Request.Context(), searchCtx, c.Query("search"), referentialFilterByLibraryCollection(c), page, size)
	}, page, size)
}

// GetLanguagesV2 获取语言列表 (分页)
// @Summary 获取语言列表 (分页)
// @Tags Referential
// @Produce json
// @Param search query string false "Search term"
// @Param library_id query []string false "Library IDs"
// @Param collection_id query []string false "Collection IDs"
// @Param unpaged query bool false "Disable pagination"
// @Param page query int false "Page number (0-based)"
// @Param size query int false "Page size"
// @Success 200 {object} dto.PageResponse[string]
// @Router /api/v2/languages [get]
func (h *ReferentialHandler) GetLanguagesV2(c *gin.Context) {
	searchCtx, page, size, ok := h.requireV2Context(c)
	if !ok {
		return
	}
	h.writePagedStrings(c, func() ([]string, int64, error) {
		return h.refService.GetLanguagesV2(c.Request.Context(), searchCtx, c.Query("search"), referentialFilterByLibraryCollection(c), page, size)
	}, page, size)
}

// GetPublishersV2 获取出版商列表 (分页)
// @Summary 获取出版商列表 (分页)
// @Tags Referential
// @Produce json
// @Param search query string false "Search term"
// @Param library_id query []string false "Library IDs"
// @Param collection_id query []string false "Collection IDs"
// @Param unpaged query bool false "Disable pagination"
// @Param page query int false "Page number (0-based)"
// @Param size query int false "Page size"
// @Success 200 {object} dto.PageResponse[string]
// @Router /api/v2/publishers [get]
func (h *ReferentialHandler) GetPublishersV2(c *gin.Context) {
	searchCtx, page, size, ok := h.requireV2Context(c)
	if !ok {
		return
	}
	h.writePagedStrings(c, func() ([]string, int64, error) {
		return h.refService.GetPublishersV2(c.Request.Context(), searchCtx, c.Query("search"), referentialFilterByLibraryCollection(c), page, size)
	}, page, size)
}

// GetTagsV2 获取标签列表 (分页)
// @Summary 获取标签列表 (分页)
// @Tags Referential
// @Produce json
// @Param search query string false "Search term"
// @Param library_id query []string false "Library IDs"
// @Param collection_id query []string false "Collection IDs"
// @Param series_id query []string false "Series IDs"
// @Param readlist_id query []string false "Read list IDs"
// @Param include query string false "Tag source: BOTH, SERIES or BOOK (default BOTH)"
// @Param unpaged query bool false "Disable pagination"
// @Param page query int false "Page number (0-based)"
// @Param size query int false "Page size"
// @Success 200 {object} dto.PageResponse[string]
// @Failure 400 {object} dto.ValidationErrorResponse
// @Router /api/v2/tags [get]
func (h *ReferentialHandler) GetTagsV2(c *gin.Context) {
	searchCtx, page, size, ok := h.requireV2Context(c)
	if !ok {
		return
	}
	include, err := model.ParseFilterTags(c.Query("include"))
	if err != nil {
		middleware.AbortWithError(c, http.StatusBadRequest, err.Error())
		return
	}
	h.writePagedStrings(c, func() ([]string, int64, error) {
		return h.refService.GetTagsV2(c.Request.Context(), searchCtx, c.Query("search"), referentialFilterByAll(c), include, page, size)
	}, page, size)
}

// GetSeriesReleaseYearsV2 获取系列发布年份列表 (分页)
// @Summary 获取系列发布年份列表 (分页)
// @Tags Referential
// @Produce json
// @Param library_id query []string false "Library IDs"
// @Param collection_id query []string false "Collection IDs"
// @Param unpaged query bool false "Disable pagination"
// @Param page query int false "Page number (0-based)"
// @Param size query int false "Page size"
// @Success 200 {object} dto.PageResponse[string]
// @Router /api/v2/series/release-years [get]
func (h *ReferentialHandler) GetSeriesReleaseYearsV2(c *gin.Context) {
	searchCtx, page, size, ok := h.requireV2Context(c)
	if !ok {
		return
	}
	h.writePagedStrings(c, func() ([]string, int64, error) {
		return h.refService.GetSeriesReleaseYearsV2(c.Request.Context(), searchCtx, referentialFilterByLibraryCollection(c), page, size)
	}, page, size)
}

// GetAgeRatingsV2 获取年龄分级列表 (分页)
// @Summary 获取年龄分级列表 (分页)
// @Tags Referential
// @Produce json
// @Param library_id query []string false "Library IDs"
// @Param collection_id query []string false "Collection IDs"
// @Param unpaged query bool false "Disable pagination"
// @Param page query int false "Page number (0-based)"
// @Param size query int false "Page size"
// @Success 200 {object} dto.PageResponse[int]
// @Router /api/v2/age-ratings [get]
func (h *ReferentialHandler) GetAgeRatingsV2(c *gin.Context) {
	searchCtx, page, size, ok := h.requireV2Context(c)
	if !ok {
		return
	}
	ratings, total, err := h.refService.GetAgeRatingsV2(c.Request.Context(), searchCtx, referentialFilterByLibraryCollection(c), page, size)
	if err != nil {
		abortReferentialError(c, err)
		return
	}
	if ratings == nil {
		ratings = []int{}
	}
	c.JSON(http.StatusOK, dto.NewPageResponse(ratings, total, page, size))
}

func (h *ReferentialHandler) requireContext(c *gin.Context) (model.SearchContext, bool) {
	searchCtx, ok := requireSearchContext(c, h.userService, c.QueryArray("library_id"))
	if !ok {
		return model.SearchContext{}, false
	}
	if h.refService == nil {
		middleware.AbortWithError(c, http.StatusServiceUnavailable, "Referential service not available")
		return model.SearchContext{}, false
	}
	return searchCtx, true
}

func (h *ReferentialHandler) writeStrings(c *gin.Context, lookup func(model.SearchContext) ([]string, error)) {
	searchCtx, ok := h.requireContext(c)
	if !ok {
		return
	}
	values, err := lookup(searchCtx)
	if err != nil {
		abortReferentialError(c, err)
		return
	}
	if values == nil {
		values = []string{}
	}
	c.JSON(http.StatusOK, values)
}

func abortReferentialError(c *gin.Context, err error) {
	if errors.Is(err, model.ErrAuthorizationUnavailable) {
		middleware.AbortWithError(c, http.StatusServiceUnavailable, "Referential authorization not available")
		return
	}
	_ = c.Error(err)
	middleware.AbortWithError(c, http.StatusInternalServerError, "Failed to retrieve referential data")
}
