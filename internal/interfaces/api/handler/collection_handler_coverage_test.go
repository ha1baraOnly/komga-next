package handler

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/middleware"
)

type stubCollectionServiceForHandler struct {
	findAllFn       func(ctx context.Context, page, size int, libraryIDs []string) ([]*model.SeriesCollection, int64, error)
	searchFn        func(ctx context.Context, query string, page, size int, libraryIDs []string) ([]*model.SeriesCollection, int64, error)
	createFn        func(ctx context.Context, name string, ordered bool, seriesIDs []string) (*model.SeriesCollection, error)
	findByIDFn      func(ctx context.Context, id string) (*model.SeriesCollection, error)
	updateFn        func(ctx context.Context, collection *model.SeriesCollection) error
	deleteFn        func(ctx context.Context, id string) error
	visibleByIDFn   func(ctx context.Context, id string, sc model.SearchContext) (*model.SeriesCollection, error)
	visibleAllFn    func(ctx context.Context, search string, page, size int, sc model.SearchContext, belongs []string) ([]*model.SeriesCollection, int64, error)
	visibleSeriesFn func(ctx context.Context, id string, page, size int, sc model.SearchContext) ([]*model.Series, int64, error)
}

func (s *stubCollectionServiceForHandler) FindVisibleByID(ctx context.Context, id string, sc model.SearchContext) (*model.SeriesCollection, error) {
	if s.visibleByIDFn == nil {
		return nil, model.ErrAuthorizationUnavailable
	}
	return s.visibleByIDFn(ctx, id, sc)
}

func (s *stubCollectionServiceForHandler) FindAllVisible(ctx context.Context, search string, page, size int, sc model.SearchContext, belongs []string) ([]*model.SeriesCollection, int64, error) {
	if s.visibleAllFn == nil {
		return nil, 0, model.ErrAuthorizationUnavailable
	}
	return s.visibleAllFn(ctx, search, page, size, sc, belongs)
}

func (s *stubCollectionServiceForHandler) FindVisibleBySeriesID(ctx context.Context, id string, sc model.SearchContext) ([]*model.SeriesCollection, error) {
	return nil, model.ErrAuthorizationUnavailable
}

func (s *stubCollectionServiceForHandler) GetVisibleSeries(ctx context.Context, id string, page, size int, sc model.SearchContext) ([]*model.Series, int64, error) {
	if s.visibleSeriesFn == nil {
		return nil, 0, model.ErrAuthorizationUnavailable
	}
	return s.visibleSeriesFn(ctx, id, page, size, sc)
}

func collectionHandlerTestUsers() *contentAuthorizationUsers {
	return &contentAuthorizationUsers{users: map[string]*model.KomgaUser{
		"collection-test": {ID: "collection-test", Roles: []model.UserRole{model.UserRoleAdmin}},
	}}
}

func (s *stubCollectionServiceForHandler) Create(ctx context.Context, name string, ordered bool, seriesIDs []string) (*model.SeriesCollection, error) {
	if s.createFn != nil {
		return s.createFn(ctx, name, ordered, seriesIDs)
	}
	return &model.SeriesCollection{ID: "c1", Name: name, Ordered: ordered, SeriesIDs: seriesIDs}, nil
}

func (s *stubCollectionServiceForHandler) Update(ctx context.Context, collection *model.SeriesCollection) error {
	if s.updateFn != nil {
		return s.updateFn(ctx, collection)
	}
	return nil
}

func (s *stubCollectionServiceForHandler) Delete(ctx context.Context, id string) error {
	if s.deleteFn != nil {
		return s.deleteFn(ctx, id)
	}
	return nil
}

func (s *stubCollectionServiceForHandler) FindByID(ctx context.Context, id string) (*model.SeriesCollection, error) {
	if s.findByIDFn != nil {
		return s.findByIDFn(ctx, id)
	}
	return nil, model.ErrCollectionNotFound
}

func (s *stubCollectionServiceForHandler) FindAll(ctx context.Context, page, size int, libraryIDs []string) ([]*model.SeriesCollection, int64, error) {
	if s.findAllFn != nil {
		return s.findAllFn(ctx, page, size, libraryIDs)
	}
	return []*model.SeriesCollection{}, 0, nil
}

func (s *stubCollectionServiceForHandler) Search(ctx context.Context, query string, page, size int, libraryIDs []string) ([]*model.SeriesCollection, int64, error) {
	if s.searchFn != nil {
		return s.searchFn(ctx, query, page, size, libraryIDs)
	}
	return []*model.SeriesCollection{}, 0, nil
}

func (s *stubCollectionServiceForHandler) AddSeries(ctx context.Context, collectionID, seriesID string) error {
	return nil
}

func (s *stubCollectionServiceForHandler) RemoveSeries(ctx context.Context, collectionID, seriesID string) error {
	return nil
}

func (s *stubCollectionServiceForHandler) FindBySeriesID(ctx context.Context, seriesID string) ([]*model.SeriesCollection, error) {
	return []*model.SeriesCollection{}, nil
}

func newCollectionHandlerTestContext(method, target, body string) (*gin.Context, *httptest.ResponseRecorder) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Set("user_id", "collection-test")
	c.Set("user_roles", []string{"ADMIN"})
	if body == "" {
		c.Request = httptest.NewRequest(method, target, nil)
	} else {
		c.Request = httptest.NewRequest(method, target, bytes.NewBufferString(body))
		c.Request.Header.Set("Content-Type", "application/json")
	}
	return c, w
}

func TestCollectionHandler_CrudAndListing(t *testing.T) {
	gin.SetMode(gin.TestMode)
	if err := middleware.InitLogger("error", "console"); err != nil {
		t.Fatalf("failed to init logger: %v", err)
	}

	svc := &stubCollectionServiceForHandler{
		findAllFn: func(ctx context.Context, page, size int, libraryIDs []string) ([]*model.SeriesCollection, int64, error) {
			if len(libraryIDs) > 0 && libraryIDs[0] == "err" {
				return nil, 0, errors.New("find all failed")
			}
			return []*model.SeriesCollection{{ID: "c1", Name: "all"}}, 1, nil
		},
		searchFn: func(ctx context.Context, query string, page, size int, libraryIDs []string) ([]*model.SeriesCollection, int64, error) {
			if query == "err" {
				return nil, 0, errors.New("search failed")
			}
			return []*model.SeriesCollection{{ID: "c2", Name: "search"}}, 1, nil
		},
		createFn: func(ctx context.Context, name string, ordered bool, seriesIDs []string) (*model.SeriesCollection, error) {
			if name == "fail" {
				return nil, errors.New("create failed")
			}
			return &model.SeriesCollection{ID: "new", Name: name, Ordered: ordered, SeriesIDs: seriesIDs}, nil
		},
		findByIDFn: func(ctx context.Context, id string) (*model.SeriesCollection, error) {
			switch id {
			case "missing":
				return nil, model.ErrCollectionNotFound
			case "boom":
				return nil, errors.New("db error")
			default:
				return &model.SeriesCollection{ID: id, Name: "old", SeriesIDs: []string{"s1"}}, nil
			}
		},
		updateFn: func(ctx context.Context, collection *model.SeriesCollection) error {
			if collection.ID == "update-fail" {
				return errors.New("update failed")
			}
			return nil
		},
		deleteFn: func(ctx context.Context, id string) error {
			if id == "missing" {
				return model.ErrCollectionNotFound
			}
			if id == "boom" {
				return errors.New("delete failed")
			}
			return nil
		},
	}
	svc.visibleByIDFn = func(ctx context.Context, id string, sc model.SearchContext) (*model.SeriesCollection, error) {
		return svc.findByIDFn(ctx, id)
	}
	svc.visibleAllFn = func(ctx context.Context, search string, page, size int, sc model.SearchContext, belongs []string) ([]*model.SeriesCollection, int64, error) {
		if search != "" {
			return svc.searchFn(ctx, search, page, size, belongs)
		}
		return svc.findAllFn(ctx, page, size, belongs)
	}
	h := NewCollectionHandler(svc, nil, WithCollectionUserService(collectionHandlerTestUsers()))

	c, w := newCollectionHandlerTestContext(http.MethodGet, "/api/v1/collections?search=abc", "")
	h.GetAll(c)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}

	c, w = newCollectionHandlerTestContext(http.MethodGet, "/api/v1/collections?search=err", "")
	h.GetAll(c)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", w.Code)
	}

	c, w = newCollectionHandlerTestContext(http.MethodGet, "/api/v1/collections?library_id=err", "")
	h.GetAll(c)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", w.Code)
	}

	c, w = newCollectionHandlerTestContext(http.MethodPost, "/api/v1/collections", "{")
	h.Create(c)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}

	c, w = newCollectionHandlerTestContext(http.MethodPost, "/api/v1/collections", `{"name":"fail","ordered":true,"seriesIds":[]}`)
	h.Create(c)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", w.Code)
	}

	c, w = newCollectionHandlerTestContext(http.MethodPost, "/api/v1/collections", `{"name":"ok","ordered":true,"seriesIds":["s1"]}`)
	h.Create(c)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}

	c, w = newCollectionHandlerTestContext(http.MethodGet, "/api/v1/collections/missing", "")
	c.Params = gin.Params{{Key: "id", Value: "missing"}}
	h.GetByID(c)
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", w.Code)
	}

	c, w = newCollectionHandlerTestContext(http.MethodGet, "/api/v1/collections/boom", "")
	c.Params = gin.Params{{Key: "id", Value: "boom"}}
	h.GetByID(c)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", w.Code)
	}

	c, w = newCollectionHandlerTestContext(http.MethodGet, "/api/v1/collections/c1", "")
	c.Params = gin.Params{{Key: "id", Value: "c1"}}
	h.GetByID(c)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}

	c, w = newCollectionHandlerTestContext(http.MethodPatch, "/api/v1/collections/c1", "{")
	c.Params = gin.Params{{Key: "id", Value: "c1"}}
	h.Update(c)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}

	c, w = newCollectionHandlerTestContext(http.MethodPatch, "/api/v1/collections/missing", `{"name":"new"}`)
	c.Params = gin.Params{{Key: "id", Value: "missing"}}
	h.Update(c)
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", w.Code)
	}

	c, w = newCollectionHandlerTestContext(http.MethodPatch, "/api/v1/collections/update-fail", `{"name":"new"}`)
	c.Params = gin.Params{{Key: "id", Value: "update-fail"}}
	h.Update(c)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", w.Code)
	}

	c, w = newCollectionHandlerTestContext(http.MethodPatch, "/api/v1/collections/c1", `{"name":"new","ordered":false}`)
	c.Params = gin.Params{{Key: "id", Value: "c1"}}
	h.Update(c)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}

	c, w = newCollectionHandlerTestContext(http.MethodDelete, "/api/v1/collections/missing", "")
	c.Params = gin.Params{{Key: "id", Value: "missing"}}
	h.Delete(c)
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", w.Code)
	}

	c, w = newCollectionHandlerTestContext(http.MethodDelete, "/api/v1/collections/boom", "")
	c.Params = gin.Params{{Key: "id", Value: "boom"}}
	h.Delete(c)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", w.Code)
	}

	c, _ = newCollectionHandlerTestContext(http.MethodDelete, "/api/v1/collections/c1", "")
	c.Params = gin.Params{{Key: "id", Value: "c1"}}
	h.Delete(c)
	if c.Writer.Status() != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", c.Writer.Status())
	}
}

func TestCollectionHandler_AdditionalBranches(t *testing.T) {
	gin.SetMode(gin.TestMode)
	if err := middleware.InitLogger("error", "console"); err != nil {
		t.Fatalf("failed to init logger: %v", err)
	}

	svc := &stubCollectionServiceForHandler{
		findByIDFn: func(ctx context.Context, id string) (*model.SeriesCollection, error) {
			if id == "missing" {
				return nil, model.ErrCollectionNotFound
			}
			return &model.SeriesCollection{ID: id, Name: "ok"}, nil
		},
	}
	svc.visibleByIDFn = func(ctx context.Context, id string, sc model.SearchContext) (*model.SeriesCollection, error) {
		return svc.findByIDFn(ctx, id)
	}
	h := NewCollectionHandler(svc, nil, WithCollectionUserService(collectionHandlerTestUsers()))

	c, w := newCollectionHandlerTestContext(http.MethodGet, "/api/v1/collections/missing/series", "")
	c.Params = gin.Params{{Key: "id", Value: "missing"}}
	h.GetSeries(c)
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", w.Code)
	}

	c, w = newCollectionHandlerTestContext(http.MethodGet, "/api/v1/collections/missing/thumbnail", "")
	c.Params = gin.Params{{Key: "id", Value: "missing"}}
	h.GetThumbnail(c)
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", w.Code)
	}

	c, w = newCollectionHandlerTestContext(http.MethodGet, "/api/v1/collections/c1/thumbnail", "")
	c.Params = gin.Params{{Key: "id", Value: "c1"}}
	h.GetThumbnail(c)
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d", w.Code)
	}

	c, w = newCollectionHandlerTestContext(http.MethodPut, "/api/v1/collections/c1/thumbnail", "")
	c.Params = gin.Params{{Key: "id", Value: "c1"}}
	h.PutThumbnail(c)
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d", w.Code)
	}

	c, w = newCollectionHandlerTestContext(http.MethodPost, "/api/v1/collections/c1/thumbnails", "")
	c.Params = gin.Params{{Key: "id", Value: "c1"}}
	h.UploadThumbnail(c)
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d", w.Code)
	}

	c, w = newCollectionHandlerTestContext(http.MethodDelete, "/api/v1/collections/c1/thumbnail", "")
	c.Params = gin.Params{{Key: "id", Value: "c1"}}
	h.DeleteThumbnail(c)
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d", w.Code)
	}

	c, w = newCollectionHandlerTestContext(http.MethodGet, "/api/v1/collections/c1/thumbnails", "")
	c.Params = gin.Params{{Key: "id", Value: "c1"}}
	h.GetThumbnails(c)
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d", w.Code)
	}

	c, w = newCollectionHandlerTestContext(http.MethodGet, "/api/v1/collections/c1/thumbnails/t1", "")
	c.Params = gin.Params{{Key: "id", Value: "c1"}, {Key: "thumbnailId", Value: "t1"}}
	h.GetThumbnailByID(c)
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d", w.Code)
	}

	c, w = newCollectionHandlerTestContext(http.MethodDelete, "/api/v1/collections/c1/thumbnails/t1", "")
	c.Params = gin.Params{{Key: "id", Value: "c1"}, {Key: "thumbnailId", Value: "t1"}}
	h.DeleteThumbnailByID(c)
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d", w.Code)
	}

	c, w = newCollectionHandlerTestContext(http.MethodPut, "/api/v1/collections/c1/thumbnails/t1/selected", "")
	c.Params = gin.Params{{Key: "id", Value: "c1"}, {Key: "thumbnailId", Value: "t1"}}
	h.SetThumbnailSelected(c)
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d", w.Code)
	}
}
