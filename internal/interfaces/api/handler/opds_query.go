package handler

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/middleware"
)

// OPDS uses the same zero-based page/size convention as the REST repositories.
// Clamp oversized pages, but never truncate the result set without navigation.
func opdsPageable(c *gin.Context, sorts ...model.Sort) (model.Pageable, bool) {
	page, size := 0, 20
	var err error
	if raw, exists := c.GetQuery("page"); exists {
		page, err = strconv.Atoi(raw)
		if err != nil || page < 0 {
			middleware.AbortWithError(c, http.StatusBadRequest, "Invalid page")
			return model.Pageable{}, false
		}
	}
	if raw, exists := c.GetQuery("size"); exists {
		size, err = strconv.Atoi(raw)
		if err != nil || size <= 0 {
			middleware.AbortWithError(c, http.StatusBadRequest, "Invalid page size")
			return model.Pageable{}, false
		}
	}
	if size > 2000 {
		size = 2000
	}
	// Repositories calculate page*size, and OPDS 2 exposes page+1.
	if page > (int(^uint(0)>>1)-1)/size {
		middleware.AbortWithError(c, http.StatusBadRequest, "Invalid page")
		return model.Pageable{}, false
	}
	return model.NewPageable(page, size, sorts...), true
}

func opdsBookSearch(conditions ...model.BookCond) model.BookSearch {
	all := []model.BookCond{
		&model.MediaStatusCondition{Operator: model.EqualityOp[model.MediaStatus]{Operator: model.OpIs, Value: model.MediaStatusReady}},
		&model.DeletedCondition{Operator: model.BooleanOp{Operator: model.OpIsFalse}},
	}
	all = append(all, conditions...)
	return model.BookSearch{BookCondition: &model.BookAllOf{Conditions: all}}
}

func opdsSeriesSearch(conditions ...model.SeriesCond) model.SeriesSearch {
	all := []model.SeriesCond{&model.DeletedCondition{Operator: model.BooleanOp{Operator: model.OpIsFalse}}}
	all = append(all, conditions...)
	return model.SeriesSearch{Condition: &model.SeriesAllOf{Conditions: all}}
}

func opdsQuery(c *gin.Context) string {
	for _, key := range []string{"search", "query", "q"} {
		if value := strings.TrimSpace(c.Query(key)); value != "" {
			return value
		}
	}
	return ""
}

// Links retain every filter (including repeated publishers) while replacing
// page and size, so clients can follow next/previous without changing results.
func opdsPageURL(c *gin.Context, page, size int) string {
	location := *c.Request.URL
	query := location.Query()
	query.Set("page", strconv.Itoa(page))
	query.Set("size", strconv.Itoa(size))
	location.RawQuery = query.Encode()
	return location.RequestURI()
}

func opdsLibraryAllowed(scope model.SearchContext, id string) bool {
	if scope.LibraryIDs == nil {
		return true
	}
	for _, allowed := range scope.LibraryIDs {
		if allowed == id {
			return true
		}
	}
	return false
}

func (h *OPDSHandler) opdsBookPage(c *gin.Context, search model.BookSearch, scope model.SearchContext, pageable model.Pageable) (*model.Page[repository.BookDTO], bool) {
	if h.bookDtoRepo == nil {
		abortContentError(c, model.ErrAuthorizationUnavailable)
		return nil, false
	}
	page, err := h.bookDtoRepo.FindAllWithSearch(c.Request.Context(), search, scope, pageable)
	if err != nil {
		abortContentError(c, err)
		return nil, false
	}
	if page == nil {
		abortContentError(c, errors.New("book repository returned no page"))
		return nil, false
	}
	return page, true
}

func (h *OPDSHandler) opdsSeriesPage(c *gin.Context, search model.SeriesSearch, scope model.SearchContext, pageable model.Pageable) (*model.Page[repository.SeriesDTO], bool) {
	if h.seriesDtoRepo == nil {
		abortContentError(c, model.ErrAuthorizationUnavailable)
		return nil, false
	}
	page, err := h.seriesDtoRepo.FindAllWithSearch(c.Request.Context(), search, scope, pageable)
	if err != nil {
		abortContentError(c, err)
		return nil, false
	}
	if page == nil {
		abortContentError(c, errors.New("series repository returned no page"))
		return nil, false
	}
	return page, true
}

func (h *OPDSHandler) opdsOnDeckPage(c *gin.Context, scope model.SearchContext, pageable model.Pageable) (*model.Page[repository.BookDTO], bool) {
	if h.bookOnDeckRepo == nil {
		abortContentError(c, model.ErrAuthorizationUnavailable)
		return nil, false
	}
	page, err := h.bookOnDeckRepo.FindAllOnDeckVisible(c.Request.Context(), scope, pageable)
	if err != nil {
		abortContentError(c, err)
		return nil, false
	}
	if page == nil {
		abortContentError(c, errors.New("on-deck repository returned no page"))
		return nil, false
	}
	return page, true
}
