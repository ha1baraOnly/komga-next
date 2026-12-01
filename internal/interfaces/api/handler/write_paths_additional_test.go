package handler

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/service"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/security"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/security/session"
)

type stubCollectionThumbnailService struct {
	service.ThumbnailService

	addCollectionThumbnailFn         func(ctx context.Context, thumbnail *model.ThumbnailCollection, selected bool) (*model.ThumbnailCollection, error)
	getCollectionThumbnailFn         func(ctx context.Context, collectionID string) ([]byte, string, error)
	getCollectionThumbnailsFn        func(ctx context.Context, collectionID string) ([]*model.ThumbnailCollection, error)
	getCollectionThumbnailByIDFn     func(ctx context.Context, collectionID, thumbnailID string) ([]byte, string, error)
	deleteCollectionThumbnailFn      func(ctx context.Context, collectionID, thumbnailID string) error
	setCollectionThumbnailSelectedFn func(ctx context.Context, collectionID, thumbnailID string) error
}

func (s *stubCollectionThumbnailService) AddCollectionThumbnail(ctx context.Context, thumbnail *model.ThumbnailCollection, selected bool) (*model.ThumbnailCollection, error) {
	if s.addCollectionThumbnailFn != nil {
		return s.addCollectionThumbnailFn(ctx, thumbnail, selected)
	}
	return &model.ThumbnailCollection{ID: "default", CollectionID: thumbnail.CollectionID, Selected: selected}, nil
}

func (s *stubCollectionThumbnailService) GetCollectionThumbnail(ctx context.Context, visible *model.SeriesCollection, userID string) ([]byte, string, error) {
	if s.getCollectionThumbnailFn != nil {
		return s.getCollectionThumbnailFn(ctx, visible.ID)
	}
	return []byte("img"), "image/jpeg", nil
}

func (s *stubCollectionThumbnailService) GetCollectionThumbnails(ctx context.Context, collectionID string) ([]*model.ThumbnailCollection, error) {
	if s.getCollectionThumbnailsFn != nil {
		return s.getCollectionThumbnailsFn(ctx, collectionID)
	}
	return []*model.ThumbnailCollection{}, nil
}

func (s *stubCollectionThumbnailService) GetCollectionThumbnailByID(ctx context.Context, collectionID, thumbnailID string) ([]byte, string, error) {
	if s.getCollectionThumbnailByIDFn != nil {
		return s.getCollectionThumbnailByIDFn(ctx, collectionID, thumbnailID)
	}
	return []byte("img"), "image/jpeg", nil
}

func (s *stubCollectionThumbnailService) DeleteCollectionThumbnail(ctx context.Context, collectionID, thumbnailID string) error {
	if s.deleteCollectionThumbnailFn != nil {
		return s.deleteCollectionThumbnailFn(ctx, collectionID, thumbnailID)
	}
	return nil
}

func (s *stubCollectionThumbnailService) SetCollectionThumbnailSelected(ctx context.Context, collectionID, thumbnailID string) error {
	if s.setCollectionThumbnailSelectedFn != nil {
		return s.setCollectionThumbnailSelectedFn(ctx, collectionID, thumbnailID)
	}
	return nil
}

func newMultipartHandlerContext(t *testing.T, method, target, fileField string, fileContent []byte, fileContentType string, formValues map[string]string) (*gin.Context, *httptest.ResponseRecorder) {
	t.Helper()

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for k, v := range formValues {
		if err := writer.WriteField(k, v); err != nil {
			t.Fatalf("write form field: %v", err)
		}
	}
	if fileContent != nil {
		header := make(textproto.MIMEHeader)
		header.Set("Content-Disposition", fmt.Sprintf(`form-data; name="%s"; filename="thumb.jpg"`, fileField))
		if fileContentType != "" {
			header.Set("Content-Type", fileContentType)
		}
		part, err := writer.CreatePart(header)
		if err != nil {
			t.Fatalf("create multipart part: %v", err)
		}
		if _, err := part.Write(fileContent); err != nil {
			t.Fatalf("write multipart file: %v", err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(method, target, &body)
	c.Request.Header.Set("Content-Type", writer.FormDataContentType())
	return c, w
}

func newCollectionMultipartHandlerContext(t *testing.T, method, target, fileField string, fileContent []byte, fileContentType string, formValues map[string]string) (*gin.Context, *httptest.ResponseRecorder) {
	t.Helper()
	c, w := newMultipartHandlerContext(t, method, target, fileField, fileContent, fileContentType, formValues)
	c.Set("user_id", "collection-test")
	c.Set("user_roles", []string{"ADMIN"})
	return c, w
}

func TestCollectionHandler_WriteThumbnailBranchesAndRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)

	var capturedSelected []bool
	var capturedMediaTypes []string

	collectionSvc := &stubCollectionServiceForHandler{
		findByIDFn: func(ctx context.Context, id string) (*model.SeriesCollection, error) {
			switch id {
			case "missing":
				return nil, model.ErrCollectionNotFound
			case "db-fail":
				return nil, errors.New("db fail")
			default:
				return &model.SeriesCollection{ID: id, Name: "ok"}, nil
			}
		},
	}

	thumbnailSvc := &stubCollectionThumbnailService{
		addCollectionThumbnailFn: func(ctx context.Context, thumbnail *model.ThumbnailCollection, selected bool) (*model.ThumbnailCollection, error) {
			capturedSelected = append(capturedSelected, selected)
			capturedMediaTypes = append(capturedMediaTypes, thumbnail.MediaType)
			if thumbnail.CollectionID == "add-fail" {
				return nil, errors.New("add failed")
			}
			return &model.ThumbnailCollection{
				ID:           "thumb-" + thumbnail.CollectionID,
				CollectionID: thumbnail.CollectionID,
				Type:         thumbnail.Type,
				Selected:     thumbnail.Selected,
				MediaType:    thumbnail.MediaType,
				FileSize:     thumbnail.FileSize,
			}, nil
		},
		getCollectionThumbnailFn: func(ctx context.Context, collectionID string) ([]byte, string, error) {
			switch collectionID {
			case "thumb-missing":
				return nil, "", model.ErrThumbnailNotFound
			case "thumb-error":
				return nil, "", errors.New("thumb error")
			default:
				return []byte("img"), "", nil
			}
		},
		getCollectionThumbnailsFn: func(ctx context.Context, collectionID string) ([]*model.ThumbnailCollection, error) {
			if collectionID == "list-fail" {
				return nil, errors.New("list failed")
			}
			return []*model.ThumbnailCollection{{ID: "thumb-1", CollectionID: collectionID, MediaType: "image/png"}}, nil
		},
		getCollectionThumbnailByIDFn: func(ctx context.Context, collectionID, thumbnailID string) ([]byte, string, error) {
			switch thumbnailID {
			case "thumb-missing":
				return nil, "", model.ErrThumbnailNotFound
			case "thumb-error":
				return nil, "", errors.New("thumb by id failed")
			default:
				return []byte("img-by-id"), "image/png", nil
			}
		},
		deleteCollectionThumbnailFn: func(ctx context.Context, collectionID, thumbnailID string) error {
			switch thumbnailID {
			case "thumb-missing":
				return model.ErrThumbnailNotFound
			case "thumb-error":
				return errors.New("delete failed")
			default:
				return nil
			}
		},
		setCollectionThumbnailSelectedFn: func(ctx context.Context, collectionID, thumbnailID string) error {
			switch thumbnailID {
			case "thumb-missing":
				return model.ErrThumbnailNotFound
			case "thumb-error":
				return errors.New("set selected failed")
			default:
				return nil
			}
		},
	}

	collectionSvc.visibleByIDFn = func(ctx context.Context, id string, sc model.SearchContext) (*model.SeriesCollection, error) {
		return collectionSvc.findByIDFn(ctx, id)
	}
	h := NewCollectionHandlerWithThumbnail(collectionSvc, nil, thumbnailSvc, WithCollectionUserService(collectionHandlerTestUsers()))

	router := gin.New()
	h.RegisterRoutes(router.Group("/api/v1"))
	if len(router.Routes()) < 10 {
		t.Fatalf("expected collection routes to be registered")
	}

	c, w := newCollectionMultipartHandlerContext(t, http.MethodPut, "/api/v1/collections/c1/thumbnail", "file", nil, "", nil)
	c.Params = gin.Params{{Key: "id", Value: "c1"}}
	h.PutThumbnail(c)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("put thumbnail missing file: expected 400, got %d", w.Code)
	}

	c, w = newCollectionMultipartHandlerContext(t, http.MethodPut, "/api/v1/collections/missing/thumbnail", "file", []byte("png"), "image/png", nil)
	c.Params = gin.Params{{Key: "id", Value: "missing"}}
	h.PutThumbnail(c)
	if w.Code != http.StatusNotFound {
		t.Fatalf("put thumbnail missing collection: expected 404, got %d", w.Code)
	}

	c, w = newCollectionMultipartHandlerContext(t, http.MethodPut, "/api/v1/collections/c1/thumbnail", "file", []byte("png"), "image/png", nil)
	c.Params = gin.Params{{Key: "id", Value: "c1"}}
	h.PutThumbnail(c)
	if w.Code != http.StatusOK {
		t.Fatalf("put thumbnail success: expected 200, got %d", w.Code)
	}

	c, w = newCollectionMultipartHandlerContext(t, http.MethodPost, "/api/v1/collections/c1/thumbnails", "file", []byte("jpeg"), "", map[string]string{"selected": "false"})
	c.Params = gin.Params{{Key: "id", Value: "c1"}}
	h.UploadThumbnail(c)
	if w.Code != http.StatusOK {
		t.Fatalf("upload thumbnail selected=false: expected 200, got %d", w.Code)
	}

	c, w = newCollectionMultipartHandlerContext(t, http.MethodPost, "/api/v1/collections/add-fail/thumbnails", "file", []byte("jpeg"), "image/jpeg", nil)
	c.Params = gin.Params{{Key: "id", Value: "add-fail"}}
	h.UploadThumbnail(c)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("upload thumbnail add fail: expected 500, got %d", w.Code)
	}

	c, w = newCollectionHandlerTestContext(http.MethodGet, "/api/v1/collections/thumb-missing/thumbnail", "")
	c.Params = gin.Params{{Key: "id", Value: "thumb-missing"}}
	h.GetThumbnail(c)
	if w.Code != http.StatusNotFound {
		t.Fatalf("get thumbnail missing: expected 404, got %d", w.Code)
	}

	c, w = newCollectionHandlerTestContext(http.MethodGet, "/api/v1/collections/thumb-error/thumbnail", "")
	c.Params = gin.Params{{Key: "id", Value: "thumb-error"}}
	h.GetThumbnail(c)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("get thumbnail error: expected 500, got %d", w.Code)
	}

	c, w = newCollectionHandlerTestContext(http.MethodGet, "/api/v1/collections/c1/thumbnail", "")
	c.Params = gin.Params{{Key: "id", Value: "c1"}}
	h.GetThumbnail(c)
	if w.Code != http.StatusOK {
		t.Fatalf("get thumbnail success: expected 200, got %d", w.Code)
	}

	c, w = newCollectionHandlerTestContext(http.MethodGet, "/api/v1/collections/list-fail/thumbnails", "")
	c.Params = gin.Params{{Key: "id", Value: "list-fail"}}
	h.GetThumbnails(c)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("get thumbnails error: expected 500, got %d", w.Code)
	}

	c, w = newCollectionHandlerTestContext(http.MethodGet, "/api/v1/collections/c1/thumbnails", "")
	c.Params = gin.Params{{Key: "id", Value: "c1"}}
	h.GetThumbnails(c)
	if w.Code != http.StatusOK {
		t.Fatalf("get thumbnails success: expected 200, got %d", w.Code)
	}

	c, w = newCollectionHandlerTestContext(http.MethodGet, "/api/v1/collections/c1/thumbnails/thumb-missing", "")
	c.Params = gin.Params{{Key: "id", Value: "c1"}, {Key: "thumbnailId", Value: "thumb-missing"}}
	h.GetThumbnailByID(c)
	if w.Code != http.StatusNotFound {
		t.Fatalf("get thumbnail by id missing: expected 404, got %d", w.Code)
	}

	c, w = newCollectionHandlerTestContext(http.MethodGet, "/api/v1/collections/c1/thumbnails/thumb-error", "")
	c.Params = gin.Params{{Key: "id", Value: "c1"}, {Key: "thumbnailId", Value: "thumb-error"}}
	h.GetThumbnailByID(c)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("get thumbnail by id error: expected 500, got %d", w.Code)
	}

	c, w = newCollectionHandlerTestContext(http.MethodGet, "/api/v1/collections/c1/thumbnails/thumb-1", "")
	c.Params = gin.Params{{Key: "id", Value: "c1"}, {Key: "thumbnailId", Value: "thumb-1"}}
	h.GetThumbnailByID(c)
	if w.Code != http.StatusOK {
		t.Fatalf("get thumbnail by id success: expected 200, got %d", w.Code)
	}

	c, w = newCollectionHandlerTestContext(http.MethodDelete, "/api/v1/collections/c1/thumbnails/thumb-missing", "")
	c.Params = gin.Params{{Key: "id", Value: "c1"}, {Key: "thumbnailId", Value: "thumb-missing"}}
	h.DeleteThumbnailByID(c)
	if w.Code != http.StatusNotFound {
		t.Fatalf("delete thumbnail by id missing: expected 404, got %d", w.Code)
	}

	c, w = newCollectionHandlerTestContext(http.MethodDelete, "/api/v1/collections/c1/thumbnails/thumb-error", "")
	c.Params = gin.Params{{Key: "id", Value: "c1"}, {Key: "thumbnailId", Value: "thumb-error"}}
	h.DeleteThumbnailByID(c)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("delete thumbnail by id error: expected 500, got %d", w.Code)
	}

	c, w = newCollectionHandlerTestContext(http.MethodDelete, "/api/v1/collections/c1/thumbnails/thumb-1", "")
	c.Params = gin.Params{{Key: "id", Value: "c1"}, {Key: "thumbnailId", Value: "thumb-1"}}
	h.DeleteThumbnailByID(c)
	if c.Writer.Status() != http.StatusAccepted {
		t.Fatalf("delete thumbnail by id success: expected 202, got %d", c.Writer.Status())
	}

	c, w = newCollectionHandlerTestContext(http.MethodPut, "/api/v1/collections/c1/thumbnails/thumb-missing/selected", "")
	c.Params = gin.Params{{Key: "id", Value: "c1"}, {Key: "thumbnailId", Value: "thumb-missing"}}
	h.SetThumbnailSelected(c)
	if w.Code != http.StatusNotFound {
		t.Fatalf("set selected missing: expected 404, got %d", w.Code)
	}

	c, w = newCollectionHandlerTestContext(http.MethodPut, "/api/v1/collections/c1/thumbnails/thumb-error/selected", "")
	c.Params = gin.Params{{Key: "id", Value: "c1"}, {Key: "thumbnailId", Value: "thumb-error"}}
	h.SetThumbnailSelected(c)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("set selected error: expected 500, got %d", w.Code)
	}

	c, w = newCollectionHandlerTestContext(http.MethodPut, "/api/v1/collections/c1/thumbnails/thumb-1/selected", "")
	c.Params = gin.Params{{Key: "id", Value: "c1"}, {Key: "thumbnailId", Value: "thumb-1"}}
	h.SetThumbnailSelected(c)
	if c.Writer.Status() != http.StatusAccepted {
		t.Fatalf("set selected success: expected 202, got %d", c.Writer.Status())
	}

	if len(capturedSelected) < 2 {
		t.Fatalf("expected thumbnail add calls to be captured")
	}

	hasTrue := false
	hasFalse := false
	hasJPEG := false
	hasPNG := false
	for _, selected := range capturedSelected {
		if selected {
			hasTrue = true
		} else {
			hasFalse = true
		}
	}
	for _, mediaType := range capturedMediaTypes {
		if mediaType == "image/jpeg" {
			hasJPEG = true
		}
		if mediaType == "image/png" {
			hasPNG = true
		}
	}
	if !hasTrue || !hasFalse || !hasJPEG || !hasPNG {
		t.Fatalf("expected mixed selected/mediaType coverage: true=%v false=%v jpeg=%v png=%v", hasTrue, hasFalse, hasJPEG, hasPNG)
	}
}

func TestLibraryHandler_WriteAdditionalBranchesAndRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)

	stored := &model.Library{ID: "ok", Name: "old", Root: "/old"}
	svc := &stubLibraryServiceForHandler{
		createFn: func(ctx context.Context, library *model.Library) error {
			if library.Name == "boom" {
				return errors.New("create boom")
			}
			return nil
		},
		findByIDFn: func(ctx context.Context, id string) (*model.Library, error) {
			switch id {
			case "missing":
				return nil, model.ErrLibraryNotFound
			case "boom":
				return nil, errors.New("find boom")
			case "ok":
				return &model.Library{ID: stored.ID, Name: stored.Name, Root: stored.Root}, nil
			default:
				return &model.Library{ID: id, Name: "name", Root: "/tmp"}, nil
			}
		},
		updateFn: func(ctx context.Context, library *model.Library) error {
			if library.ID == "update-boom" {
				return errors.New("update boom")
			}
			if library.ID == stored.ID {
				stored.Name = library.Name
				stored.Root = library.Root
			}
			return nil
		},
		deleteFn: func(ctx context.Context, id string) error {
			if id == "boom" {
				return errors.New("delete boom")
			}
			return nil
		},
		scanFn: func(ctx context.Context, libraryID string, deep bool, forceAnalyze bool) error {
			if libraryID == "boom" {
				return errors.New("scan boom")
			}
			return nil
		},
		analyzeFn: func(ctx context.Context, libraryID string, force bool) error {
			if libraryID == "boom" {
				return errors.New("analyze boom")
			}
			return nil
		},
		refreshMetadataFn: func(ctx context.Context, libraryID string) error {
			if libraryID == "boom" {
				return errors.New("refresh boom")
			}
			return nil
		},
		emptyTrashFn: func(ctx context.Context, libraryID string) error {
			if libraryID == "boom" {
				return errors.New("empty boom")
			}
			return nil
		},
		cleanSinglePageBooksFn: func(ctx context.Context, libraryID string) error {
			if libraryID == "boom" {
				return errors.New("clean single boom")
			}
			return nil
		},
		cleanAllLibrariesSinglePageBooks: func(ctx context.Context) error {
			return errors.New("clean all boom")
		},
	}

	h := NewLibraryHandler(svc)
	router := gin.New()
	h.RegisterRoutes(router.Group("/api/v1"))
	if len(router.Routes()) < 10 {
		t.Fatalf("expected library routes to be registered")
	}

	c, w := newHandlerTestContext(http.MethodPost, "/api/v1/libraries", `{"name":"boom","root":"/tmp"}`)
	h.Create(c)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("create generic error: expected 500, got %d", w.Code)
	}

	c, w = newHandlerTestContext(http.MethodPatch, "/api/v1/libraries/boom", `{"name":"new","root":"/tmp"}`)
	c.Params = gin.Params{{Key: "id", Value: "boom"}}
	h.Update(c)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("update find error: expected 500, got %d", w.Code)
	}

	c, w = newHandlerTestContext(http.MethodDelete, "/api/v1/libraries/boom", "")
	c.Params = gin.Params{{Key: "id", Value: "boom"}}
	h.Delete(c)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("delete generic error: expected 500, got %d", w.Code)
	}

	c, w = newHandlerTestContext(http.MethodPost, "/api/v1/libraries/boom/scan?deep=true&forceAnalyze=true", "")
	c.Params = gin.Params{{Key: "id", Value: "boom"}}
	h.Scan(c)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("scan generic error: expected 500, got %d", w.Code)
	}

	c, w = newHandlerTestContext(http.MethodPost, "/api/v1/libraries/boom/analyze?force=true", "")
	c.Params = gin.Params{{Key: "id", Value: "boom"}}
	h.Analyze(c)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("analyze generic error: expected 500, got %d", w.Code)
	}

	c, w = newHandlerTestContext(http.MethodPost, "/api/v1/libraries/boom/metadata/refresh", "")
	c.Params = gin.Params{{Key: "id", Value: "boom"}}
	h.RefreshMetadata(c)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("refresh metadata generic error: expected 500, got %d", w.Code)
	}

	c, w = newHandlerTestContext(http.MethodPost, "/api/v1/libraries/boom/empty-trash", "")
	c.Params = gin.Params{{Key: "id", Value: "boom"}}
	h.EmptyTrash(c)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("empty trash generic error: expected 500, got %d", w.Code)
	}

	c, w = newHandlerTestContext(http.MethodPost, "/api/v1/libraries/boom/clean-single-page-books", "")
	c.Params = gin.Params{{Key: "id", Value: "boom"}}
	h.CleanSinglePageBooks(c)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("clean single page generic error: expected 500, got %d", w.Code)
	}

	c, w = newHandlerTestContext(http.MethodPost, "/api/v1/libraries/clean-single-page-books", "")
	h.CleanAllLibrariesSinglePageBooks(c)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("clean all libraries generic error: expected 500, got %d", w.Code)
	}

	c, w = newHandlerTestContext(http.MethodPut, "/api/v1/libraries/ok", `{"name":"new","root":"/new"}`)
	c.Params = gin.Params{{Key: "id", Value: "ok"}}
	h.UpdatePut(c)
	if w.Code != http.StatusOK {
		t.Fatalf("update put success: expected 200, got %d", w.Code)
	}
	if stored.Name != "new" || stored.Root != "/new" {
		t.Fatalf("expected stored library to be replaced, got %+v", stored)
	}
}

func TestSettingsTaskAndUserWriteRouteCoverage(t *testing.T) {
	gin.SetMode(gin.TestMode)

	settingsRepo := newStubSettingsRepoForHandlerTests()
	settingsService := service.NewSettingsService(settingsRepo, nil)
	settingsHandler := NewSettingsHandler(settingsService)
	settingsRouter := gin.New()
	settingsHandler.RegisterRoutes(settingsRouter.Group("/api/v1"))
	if len(settingsRouter.Routes()) < 2 {
		t.Fatalf("expected settings routes to be registered")
	}

	if got := toThumbnailSizeValue(200); got != "DEFAULT" {
		t.Fatalf("toThumbnailSizeValue default: expected DEFAULT, got %s", got)
	}
	if got := toThumbnailSizeValue(350); got != "MEDIUM" {
		t.Fatalf("toThumbnailSizeValue medium: expected MEDIUM, got %s", got)
	}
	if got := toThumbnailSizeValue(500); got != "LARGE" {
		t.Fatalf("toThumbnailSizeValue large: expected LARGE, got %s", got)
	}
	if got := toThumbnailSizeValue(900); got != "XLARGE" {
		t.Fatalf("toThumbnailSizeValue xlarge: expected XLARGE, got %s", got)
	}
	if got := fromThumbnailSizeValue("DEFAULT"); got != 300 {
		t.Fatalf("fromThumbnailSizeValue DEFAULT: expected 300, got %d", got)
	}
	if got := fromThumbnailSizeValue("MEDIUM"); got != 400 {
		t.Fatalf("fromThumbnailSizeValue MEDIUM: expected 400, got %d", got)
	}
	if got := fromThumbnailSizeValue("LARGE"); got != 600 {
		t.Fatalf("fromThumbnailSizeValue LARGE: expected 600, got %d", got)
	}
	if got := fromThumbnailSizeValue("XLARGE"); got != 800 {
		t.Fatalf("fromThumbnailSizeValue XLARGE: expected 800, got %d", got)
	}
	if got := fromThumbnailSizeValue("UNKNOWN"); got != 300 {
		t.Fatalf("fromThumbnailSizeValue fallback: expected 300, got %d", got)
	}

	taskHandler := NewTaskHandler(&stubTaskRepoForHandlerTests{})
	taskRouter := gin.New()
	taskHandler.RegisterRoutes(taskRouter.Group("/api/v1"))
	if len(taskRouter.Routes()) < 2 {
		t.Fatalf("expected task routes to be registered")
	}

	capturedShared := false
	capturedAge := 0
	capturedExclude := 0
	userService := &stubUserServiceForHandlerCoverage{
		findByIDFn: func(ctx context.Context, id string) (*model.KomgaUser, error) {
			switch id {
			case "missing":
				return nil, model.ErrUserNotFound
			case "boom":
				return nil, errors.New("find boom")
			default:
				return &model.KomgaUser{ID: id, Email: id + "@example.com", Roles: []model.UserRole{model.UserRoleFileDownload}}, nil
			}
		},
		updateFn: func(ctx context.Context, user *model.KomgaUser) error {
			if user.SharedAllLibraries != nil {
				capturedShared = *user.SharedAllLibraries
			}
			if user.AgeRestriction != nil {
				capturedAge = *user.AgeRestriction
			}
			capturedExclude = len(user.LabelsExclude)
			return nil
		},
		createFn: func(ctx context.Context, email, password string, roles []model.UserRole) (*model.KomgaUser, error) {
			if email == "err@example.com" {
				return nil, errors.New("create boom")
			}
			return &model.KomgaUser{ID: "new", Email: email, Roles: roles}, nil
		},
		deleteFn: func(ctx context.Context, id string) error {
			if id == "delete-fail" {
				return errors.New("delete boom")
			}
			return nil
		},
	}

	userHandler := NewUserHandler(
		userService,
		security.NewJWTService(security.JWTConfig{Secret: "test-secret"}),
		session.NewDefaultConfig(),
		nil,
	)

	userRouter := gin.New()
	userHandler.RegisterRoutes(userRouter.Group("/api/v1"), userRouter.Group("/api/v1"))
	userHandler.RegisterRoutesV2(userRouter.Group("/api/v2"))
	if len(userRouter.Routes()) < 10 {
		t.Fatalf("expected user routes to be registered")
	}

	c, w := newUserHandlerTestContext(http.MethodPatch, "/api/v2/users/me", `{"labelsExclude":["hide"],"ageRestriction":18}`)
	c.Set("user_id", "u1")
	userHandler.UpdateMe(c)
	if w.Code != http.StatusOK {
		t.Fatalf("update me additional fields: expected 200, got %d", w.Code)
	}

	c, w = newUserHandlerTestContext(http.MethodPatch, "/api/v2/users/u2", `{"sharedAllLibraries":true,"sharedLibrariesIds":["lib-1"],"labelsExclude":["hide"],"ageRestriction":21}`)
	c.Params = gin.Params{{Key: "id", Value: "u2"}}
	userHandler.UpdateByID(c)
	if w.Code != http.StatusOK {
		t.Fatalf("update by id additional fields: expected 200, got %d", w.Code)
	}

	if !capturedShared || capturedAge == 0 || capturedExclude == 0 {
		t.Fatalf("expected update payload fields to be applied, shared=%v age=%d exclude=%d", capturedShared, capturedAge, capturedExclude)
	}

	c, w = newUserHandlerTestContext(http.MethodPatch, "/api/v2/users/boom", `{"labelsAllow":["x"]}`)
	c.Params = gin.Params{{Key: "id", Value: "boom"}}
	userHandler.UpdateByID(c)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("update by id find error: expected 500, got %d", w.Code)
	}

	c, w = newUserHandlerTestContext(http.MethodPost, "/api/v2/users", `{"email":"err@example.com","password":"secret123"}`)
	userHandler.Create(c)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("create generic error: expected 500, got %d", w.Code)
	}

	c, w = newUserHandlerTestContext(http.MethodDelete, "/api/v2/users/delete-fail", "")
	c.Params = gin.Params{{Key: "id", Value: "delete-fail"}}
	c.Set("user_id", "admin")
	userHandler.Delete(c)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("delete generic error: expected 500, got %d", w.Code)
	}

	c, w = newUserHandlerTestContext(http.MethodPatch, "/api/v2/users/boom/password", `{"password":"secret123"}`)
	c.Params = gin.Params{{Key: "id", Value: "boom"}}
	c.Set("user_id", "admin-user")
	c.Set("user_roles", []string{"ADMIN"})
	userHandler.ChangePasswordByID(c)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("change password by id find error: expected 500, got %d", w.Code)
	}
}
