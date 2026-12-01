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
)

type stubLibraryServiceForHandler struct {
	findAllFn                        func(ctx context.Context) ([]*model.Library, error)
	findByIDFn                       func(ctx context.Context, id string) (*model.Library, error)
	createFn                         func(ctx context.Context, library *model.Library) error
	updateFn                         func(ctx context.Context, library *model.Library) error
	deleteFn                         func(ctx context.Context, id string) error
	scanFn                           func(ctx context.Context, libraryID string, deep bool, forceAnalyze bool) error
	analyzeFn                        func(ctx context.Context, libraryID string, force bool) error
	refreshMetadataFn                func(ctx context.Context, libraryID string) error
	emptyTrashFn                     func(ctx context.Context, libraryID string) error
	cleanSinglePageBooksFn           func(ctx context.Context, libraryID string) error
	cleanAllLibrariesSinglePageBooks func(ctx context.Context) error
}

func (s *stubLibraryServiceForHandler) Create(ctx context.Context, library *model.Library) error {
	if s.createFn != nil {
		return s.createFn(ctx, library)
	}
	return nil
}

func (s *stubLibraryServiceForHandler) Update(ctx context.Context, library *model.Library) error {
	if s.updateFn != nil {
		return s.updateFn(ctx, library)
	}
	return nil
}

func (s *stubLibraryServiceForHandler) Delete(ctx context.Context, id string) error {
	if s.deleteFn != nil {
		return s.deleteFn(ctx, id)
	}
	return nil
}

func (s *stubLibraryServiceForHandler) FindByID(ctx context.Context, id string) (*model.Library, error) {
	if s.findByIDFn != nil {
		return s.findByIDFn(ctx, id)
	}
	return nil, model.ErrLibraryNotFound
}

func (s *stubLibraryServiceForHandler) FindAll(ctx context.Context) ([]*model.Library, error) {
	if s.findAllFn != nil {
		return s.findAllFn(ctx)
	}
	return []*model.Library{}, nil
}

func (s *stubLibraryServiceForHandler) Scan(ctx context.Context, libraryID string, deep bool, forceAnalyze bool) error {
	if s.scanFn != nil {
		return s.scanFn(ctx, libraryID, deep, forceAnalyze)
	}
	return nil
}

func (s *stubLibraryServiceForHandler) Analyze(ctx context.Context, libraryID string, force bool) error {
	if s.analyzeFn != nil {
		return s.analyzeFn(ctx, libraryID, force)
	}
	return nil
}

func (s *stubLibraryServiceForHandler) AnalyzeUnknownAndOutdatedBooksInSeries(ctx context.Context, seriesID string) error {
	return nil
}

func (s *stubLibraryServiceForHandler) RefreshMetadata(ctx context.Context, libraryID string) error {
	if s.refreshMetadataFn != nil {
		return s.refreshMetadataFn(ctx, libraryID)
	}
	return nil
}

func (s *stubLibraryServiceForHandler) EmptyTrash(ctx context.Context, libraryID string) error {
	if s.emptyTrashFn != nil {
		return s.emptyTrashFn(ctx, libraryID)
	}
	return nil
}

func (s *stubLibraryServiceForHandler) EmptyTrashAction(ctx context.Context, libraryID string) error {
	return nil
}

func (s *stubLibraryServiceForHandler) CleanSinglePageBooks(ctx context.Context, libraryID string) error {
	if s.cleanSinglePageBooksFn != nil {
		return s.cleanSinglePageBooksFn(ctx, libraryID)
	}
	return nil
}

func (s *stubLibraryServiceForHandler) CleanSinglePageBooksAction(ctx context.Context, libraryID string) error {
	return nil
}

func (s *stubLibraryServiceForHandler) CleanAllLibrariesSinglePageBooks(ctx context.Context) error {
	if s.cleanAllLibrariesSinglePageBooks != nil {
		return s.cleanAllLibrariesSinglePageBooks(ctx)
	}
	return nil
}

func newHandlerTestContext(method, target, body string) (*gin.Context, *httptest.ResponseRecorder) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	if body == "" {
		c.Request = httptest.NewRequest(method, target, nil)
	} else {
		c.Request = httptest.NewRequest(method, target, bytes.NewBufferString(body))
		c.Request.Header.Set("Content-Type", "application/json")
	}
	return c, w
}

func TestLibraryHandler_BasicCrudAndReads(t *testing.T) {
	gin.SetMode(gin.TestMode)

	h := NewLibraryHandler(&stubLibraryServiceForHandler{
		findAllFn: func(ctx context.Context) ([]*model.Library, error) {
			return []*model.Library{{ID: "l1", Name: "Main", Root: "/tmp"}}, nil
		},
		findByIDFn: func(ctx context.Context, id string) (*model.Library, error) {
			if id == "missing" {
				return nil, model.ErrLibraryNotFound
			}
			if id == "boom" {
				return nil, errors.New("db error")
			}
			return &model.Library{ID: id, Name: "Main", Root: "/tmp"}, nil
		},
	})

	c, w := newHandlerTestContext(http.MethodGet, "/api/v1/libraries", "")
	h.GetAll(c)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}

	hErr := NewLibraryHandler(&stubLibraryServiceForHandler{
		findAllFn: func(ctx context.Context) ([]*model.Library, error) {
			return nil, errors.New("failed")
		},
	})
	c, w = newHandlerTestContext(http.MethodGet, "/api/v1/libraries", "")
	hErr.GetAll(c)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", w.Code)
	}

	c, w = newHandlerTestContext(http.MethodGet, "/api/v1/libraries/missing", "")
	c.Params = gin.Params{{Key: "id", Value: "missing"}}
	h.GetByID(c)
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", w.Code)
	}

	c, w = newHandlerTestContext(http.MethodGet, "/api/v1/libraries/boom", "")
	c.Params = gin.Params{{Key: "id", Value: "boom"}}
	h.GetByID(c)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", w.Code)
	}

	c, w = newHandlerTestContext(http.MethodGet, "/api/v1/libraries/l1/series?page=2", "")
	c.Params = gin.Params{{Key: "id", Value: "l1"}}
	h.GetSeries(c)
	if w.Code != http.StatusTemporaryRedirect {
		t.Fatalf("expected 307, got %d", w.Code)
	}
}

func TestLibraryHandler_WriteAndActionRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)

	svc := &stubLibraryServiceForHandler{
		createFn: func(ctx context.Context, library *model.Library) error {
			if library.Name == "dup" {
				return model.ErrLibraryNameExists
			}
			if library.Name == "nodir" {
				return model.ErrDirectoryNotFound
			}
			return nil
		},
		findByIDFn: func(ctx context.Context, id string) (*model.Library, error) {
			if id == "missing" {
				return nil, model.ErrLibraryNotFound
			}
			return &model.Library{ID: id, Name: "old", Root: "/tmp"}, nil
		},
		updateFn: func(ctx context.Context, library *model.Library) error {
			if library.ID == "update-fail" {
				return errors.New("update failed")
			}
			return nil
		},
		deleteFn: func(ctx context.Context, id string) error {
			if id == "missing" {
				return model.ErrLibraryNotFound
			}
			return nil
		},
		scanFn: func(ctx context.Context, libraryID string, deep bool, forceAnalyze bool) error {
			if libraryID == "missing" {
				return model.ErrLibraryNotFound
			}
			if !deep || !forceAnalyze {
				return errors.New("scan flags not parsed")
			}
			return nil
		},
		analyzeFn: func(ctx context.Context, libraryID string, force bool) error {
			if libraryID == "missing" {
				return model.ErrLibraryNotFound
			}
			if !force {
				return errors.New("force flag missing")
			}
			return nil
		},
		refreshMetadataFn: func(ctx context.Context, libraryID string) error {
			if libraryID == "missing" {
				return model.ErrLibraryNotFound
			}
			return nil
		},
		emptyTrashFn: func(ctx context.Context, libraryID string) error {
			if libraryID == "missing" {
				return model.ErrLibraryNotFound
			}
			return nil
		},
		cleanSinglePageBooksFn: func(ctx context.Context, libraryID string) error {
			if libraryID == "missing" {
				return model.ErrLibraryNotFound
			}
			return nil
		},
		cleanAllLibrariesSinglePageBooks: func(ctx context.Context) error {
			return nil
		},
	}
	h := NewLibraryHandler(svc)

	c, w := newHandlerTestContext(http.MethodPost, "/api/v1/libraries", "{")
	h.Create(c)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}

	c, w = newHandlerTestContext(http.MethodPost, "/api/v1/libraries", `{"name":"dup","root":"/tmp"}`)
	h.Create(c)
	if w.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d", w.Code)
	}

	c, w = newHandlerTestContext(http.MethodPost, "/api/v1/libraries", `{"name":"nodir","root":"/tmp"}`)
	h.Create(c)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}

	c, w = newHandlerTestContext(http.MethodPost, "/api/v1/libraries", `{"name":"ok","root":"/tmp"}`)
	h.Create(c)
	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d", w.Code)
	}

	c, w = newHandlerTestContext(http.MethodPatch, "/api/v1/libraries/missing", `{"name":"x","root":"/tmp"}`)
	c.Params = gin.Params{{Key: "id", Value: "missing"}}
	h.Update(c)
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", w.Code)
	}

	c, w = newHandlerTestContext(http.MethodPatch, "/api/v1/libraries/l1", "{")
	c.Params = gin.Params{{Key: "id", Value: "l1"}}
	h.Update(c)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}

	c, w = newHandlerTestContext(http.MethodPatch, "/api/v1/libraries/update-fail", `{"name":"x","root":"/tmp"}`)
	c.Params = gin.Params{{Key: "id", Value: "update-fail"}}
	h.Update(c)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", w.Code)
	}

	c, w = newHandlerTestContext(http.MethodPatch, "/api/v1/libraries/l1", `{"name":"x","root":"/tmp"}`)
	c.Params = gin.Params{{Key: "id", Value: "l1"}}
	h.Update(c)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}

	c, w = newHandlerTestContext(http.MethodDelete, "/api/v1/libraries/missing", "")
	c.Params = gin.Params{{Key: "id", Value: "missing"}}
	h.Delete(c)
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", w.Code)
	}

	c, w = newHandlerTestContext(http.MethodDelete, "/api/v1/libraries/l1", "")
	c.Params = gin.Params{{Key: "id", Value: "l1"}}
	h.Delete(c)
	if c.Writer.Status() != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", c.Writer.Status())
	}

	c, w = newHandlerTestContext(http.MethodPost, "/api/v1/libraries/l1/scan?deep=true&forceAnalyze=true", "")
	c.Params = gin.Params{{Key: "id", Value: "l1"}}
	h.Scan(c)
	if c.Writer.Status() != http.StatusAccepted {
		t.Fatalf("expected 202, got %d", c.Writer.Status())
	}

	c, w = newHandlerTestContext(http.MethodPost, "/api/v1/libraries/missing/scan?deep=true&forceAnalyze=true", "")
	c.Params = gin.Params{{Key: "id", Value: "missing"}}
	h.Scan(c)
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", w.Code)
	}

	c, w = newHandlerTestContext(http.MethodPost, "/api/v1/libraries/l1/analyze?force=true", "")
	c.Params = gin.Params{{Key: "id", Value: "l1"}}
	h.Analyze(c)
	if c.Writer.Status() != http.StatusAccepted {
		t.Fatalf("expected 202, got %d", c.Writer.Status())
	}

	c, w = newHandlerTestContext(http.MethodPost, "/api/v1/libraries/missing/analyze?force=true", "")
	c.Params = gin.Params{{Key: "id", Value: "missing"}}
	h.Analyze(c)
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", w.Code)
	}

	c, w = newHandlerTestContext(http.MethodPost, "/api/v1/libraries/l1/metadata/refresh", "")
	c.Params = gin.Params{{Key: "id", Value: "l1"}}
	h.RefreshMetadata(c)
	if c.Writer.Status() != http.StatusAccepted {
		t.Fatalf("expected 202, got %d", c.Writer.Status())
	}

	c, w = newHandlerTestContext(http.MethodPost, "/api/v1/libraries/l1/empty-trash", "")
	c.Params = gin.Params{{Key: "id", Value: "l1"}}
	h.EmptyTrash(c)
	if c.Writer.Status() != http.StatusAccepted {
		t.Fatalf("expected 202, got %d", c.Writer.Status())
	}

	c, w = newHandlerTestContext(http.MethodPost, "/api/v1/libraries/l1/clean-single-page-books", "")
	c.Params = gin.Params{{Key: "id", Value: "l1"}}
	h.CleanSinglePageBooks(c)
	if c.Writer.Status() != http.StatusAccepted {
		t.Fatalf("expected 202, got %d", c.Writer.Status())
	}

	c, w = newHandlerTestContext(http.MethodPost, "/api/v1/libraries/clean-single-page-books", "")
	h.CleanAllLibrariesSinglePageBooks(c)
	if c.Writer.Status() != http.StatusAccepted {
		t.Fatalf("expected 202, got %d", c.Writer.Status())
	}
}

func TestLibraryHandler_UpdatePutBranches(t *testing.T) {
	gin.SetMode(gin.TestMode)

	svc := &stubLibraryServiceForHandler{
		findByIDFn: func(ctx context.Context, id string) (*model.Library, error) {
			if id == "missing" {
				return nil, model.ErrLibraryNotFound
			}
			if id == "refetch-fail" {
				return nil, errors.New("refetch failed")
			}
			return &model.Library{ID: id, Name: "old", Root: "/tmp"}, nil
		},
		updateFn: func(ctx context.Context, library *model.Library) error {
			if library.ID == "update-fail" {
				return errors.New("update failed")
			}
			return nil
		},
	}
	h := NewLibraryHandler(svc)

	c, w := newHandlerTestContext(http.MethodPut, "/api/v1/libraries/l1", "{")
	c.Params = gin.Params{{Key: "id", Value: "l1"}}
	h.UpdatePut(c)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}

	c, w = newHandlerTestContext(http.MethodPut, "/api/v1/libraries/missing", `{"name":"n1","root":"/tmp"}`)
	c.Params = gin.Params{{Key: "id", Value: "missing"}}
	h.UpdatePut(c)
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", w.Code)
	}

	c, w = newHandlerTestContext(http.MethodPut, "/api/v1/libraries/update-fail", `{"name":"n1","root":"/tmp"}`)
	c.Params = gin.Params{{Key: "id", Value: "update-fail"}}
	h.UpdatePut(c)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", w.Code)
	}

	c, w = newHandlerTestContext(http.MethodPut, "/api/v1/libraries/refetch-fail", `{"name":"n1","root":"/tmp"}`)
	c.Params = gin.Params{{Key: "id", Value: "refetch-fail"}}
	h.UpdatePut(c)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", w.Code)
	}
}
