package handler

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/domain/service"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/security"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/dto"
)

func newAuthSystemHandlerTestContext(method, target, body string) (*gin.Context, *httptest.ResponseRecorder) {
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

type stubTaskRepoForHandlerTests struct {
	countByTypeFn           func(ctx context.Context) (map[string]int64, error)
	deleteAllWithoutOwnerFn func(ctx context.Context) (int64, error)
}

func (r *stubTaskRepoForHandlerTests) Create(ctx context.Context, task *model.Task) error { return nil }
func (r *stubTaskRepoForHandlerTests) CreateBatch(ctx context.Context, tasks []*model.Task) error {
	return nil
}
func (r *stubTaskRepoForHandlerTests) Update(ctx context.Context, task *model.Task) error { return nil }
func (r *stubTaskRepoForHandlerTests) Delete(ctx context.Context, id string) error        { return nil }
func (r *stubTaskRepoForHandlerTests) FindByID(ctx context.Context, id string) (*model.Task, error) {
	return nil, nil
}
func (r *stubTaskRepoForHandlerTests) FindPending(ctx context.Context, limit int) ([]*model.Task, error) {
	return nil, nil
}
func (r *stubTaskRepoForHandlerTests) FindByStatus(ctx context.Context, status model.TaskStatus) ([]*model.Task, error) {
	return nil, nil
}
func (r *stubTaskRepoForHandlerTests) FindByGroupID(ctx context.Context, groupID string) ([]*model.Task, error) {
	return nil, nil
}
func (r *stubTaskRepoForHandlerTests) CountByStatus(ctx context.Context) (map[model.TaskStatus]int64, error) {
	return map[model.TaskStatus]int64{}, nil
}
func (r *stubTaskRepoForHandlerTests) CountByType(ctx context.Context) (map[string]int64, error) {
	if r.countByTypeFn != nil {
		return r.countByTypeFn(ctx)
	}
	return map[string]int64{}, nil
}
func (r *stubTaskRepoForHandlerTests) DeleteCompleted(ctx context.Context) (int64, error) {
	return 0, nil
}
func (r *stubTaskRepoForHandlerTests) DeleteAllWithoutOwner(ctx context.Context) (int64, error) {
	if r.deleteAllWithoutOwnerFn != nil {
		return r.deleteAllWithoutOwnerFn(ctx)
	}
	return 0, nil
}
func (r *stubTaskRepoForHandlerTests) ClaimPending(ctx context.Context, ownerID string, limit int) ([]*model.Task, error) {
	return nil, nil
}
func (r *stubTaskRepoForHandlerTests) UpdateHeartbeatBatch(ctx context.Context, taskIDs []string) error {
	return nil
}
func (r *stubTaskRepoForHandlerTests) RecoverStale(ctx context.Context, timeout time.Duration) (int64, error) {
	return 0, nil
}
func (r *stubTaskRepoForHandlerTests) ReleaseByOwner(ctx context.Context, ownerID string) (int64, error) {
	return 0, nil
}
func (r *stubTaskRepoForHandlerTests) HeartbeatLeases(context.Context, []model.TaskLease) ([]model.TaskLease, error) {
	return nil, nil
}
func (r *stubTaskRepoForHandlerTests) FinishLeased(context.Context, model.TaskLease, model.TaskStatus, string) (bool, error) {
	return false, nil
}
func (r *stubTaskRepoForHandlerTests) ReleaseLeased(context.Context, model.TaskLease) (bool, error) {
	return false, nil
}
func (r *stubTaskRepoForHandlerTests) CancelPending(context.Context, string) (bool, error) {
	return false, nil
}

type stubHistoryRepoForHandlerTests struct {
	findAllFn func(ctx context.Context, pageable model.Pageable) (*model.Page[model.HistoricalEventDto], error)
}

func (r *stubHistoryRepoForHandlerTests) FindAll(ctx context.Context, pageable model.Pageable) (*model.Page[model.HistoricalEventDto], error) {
	if r.findAllFn != nil {
		return r.findAllFn(ctx, pageable)
	}
	return &model.Page[model.HistoricalEventDto]{Content: []model.HistoricalEventDto{}}, nil
}

type stubSettingsRepoForHandlerTests struct {
	intValues      map[string]int
	boolValues     map[string]bool
	stringValues   map[string]string
	saveIntErrors  map[string]error
	saveBoolErrors map[string]error
}

func newStubSettingsRepoForHandlerTests() *stubSettingsRepoForHandlerTests {
	return &stubSettingsRepoForHandlerTests{
		intValues:      map[string]int{},
		boolValues:     map[string]bool{},
		stringValues:   map[string]string{},
		saveIntErrors:  map[string]error{},
		saveBoolErrors: map[string]error{},
	}
}

func (s *stubSettingsRepoForHandlerTests) GetSettingByKey(ctx context.Context, key string) (string, error) {
	return s.stringValues[key], nil
}
func (s *stubSettingsRepoForHandlerTests) GetSettingByKeyOrDefault(ctx context.Context, key string, defaultValue string) (string, error) {
	return defaultValue, nil
}
func (s *stubSettingsRepoForHandlerTests) GetBoolSetting(ctx context.Context, key string, defaultValue bool) (bool, error) {
	if v, ok := s.boolValues[key]; ok {
		return v, nil
	}
	return defaultValue, nil
}
func (s *stubSettingsRepoForHandlerTests) GetIntSetting(ctx context.Context, key string, defaultValue int) (int, error) {
	if v, ok := s.intValues[key]; ok {
		return v, nil
	}
	return defaultValue, nil
}
func (s *stubSettingsRepoForHandlerTests) SaveSetting(ctx context.Context, key, value string) error {
	return nil
}
func (s *stubSettingsRepoForHandlerTests) SaveBoolSetting(ctx context.Context, key string, value bool) error {
	if err := s.saveBoolErrors[key]; err != nil {
		return err
	}
	s.boolValues[key] = value
	return nil
}
func (s *stubSettingsRepoForHandlerTests) SaveIntSetting(ctx context.Context, key string, value int) error {
	if err := s.saveIntErrors[key]; err != nil {
		return err
	}
	s.stringValues[key] = strconv.Itoa(value)
	s.intValues[key] = value
	return nil
}
func (s *stubSettingsRepoForHandlerTests) DeleteSetting(ctx context.Context, key string) error {
	return nil
}
func (s *stubSettingsRepoForHandlerTests) DeleteAll(ctx context.Context) error { return nil }
func (s *stubSettingsRepoForHandlerTests) GetAll(ctx context.Context) (map[string]string, error) {
	return map[string]string{}, nil
}

func TestAuthHandler_CoverageScenarios(t *testing.T) {
	gin.SetMode(gin.TestMode)
	jwtService := security.NewJWTService(security.JWTConfig{Secret: "secret", Expiration: time.Hour})

	t.Run("set cookie + logout", func(t *testing.T) {
		h := NewAuthHandler(nil, jwtService, nil, nil)
		c, w := newAuthSystemHandlerTestContext(http.MethodGet, "/api/v1/login/set-cookie", "")
		h.SetCookie(c)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d", w.Code)
		}

		c, w = newAuthSystemHandlerTestContext(http.MethodGet, "/api/v1/login/set-cookie", "")
		c.Request.Header.Set("X-Auth-Token", "token-1")
		h.SetCookie(c)
		if got := c.Writer.Status(); got != http.StatusNoContent {
			t.Fatalf("expected 204, got %d", got)
		}
		if !strings.Contains(w.Header().Get("Set-Cookie"), "KOMGA-SESSION=") {
			t.Fatalf("cookie not set: %s", w.Header().Get("Set-Cookie"))
		}

		c, w = newAuthSystemHandlerTestContext(http.MethodPost, "/api/logout", "")
		h.Logout(c)
		if got := c.Writer.Status(); got != http.StatusNoContent {
			t.Fatalf("logout code=%d", got)
		}
	})

	t.Run("claim status + claim server", func(t *testing.T) {
		countCalls := 0
		userSvc := &stubUserServiceForHandlerCoverage{
			countFn: func(ctx context.Context) (int64, error) {
				countCalls++
				if countCalls == 1 {
					return 0, errors.New("db error")
				}
				if countCalls == 2 {
					return 1, nil
				}
				if countCalls == 3 {
					return 1, nil
				}
				return 0, nil
			},
			createFn: func(ctx context.Context, email, password string, roles []model.UserRole) (*model.KomgaUser, error) {
				if email == "err@example.com" {
					return nil, errors.New("create failed")
				}
				return &model.KomgaUser{ID: "u1", Email: email, Roles: model.UserRoles(roles)}, nil
			},
		}
		h := NewAuthHandler(userSvc, jwtService, nil, nil)

		c, w := newAuthSystemHandlerTestContext(http.MethodGet, "/api/v1/claim", "")
		h.GetClaimStatus(c)
		if w.Code != http.StatusInternalServerError {
			t.Fatalf("claim status error code=%d", w.Code)
		}

		c, w = newAuthSystemHandlerTestContext(http.MethodGet, "/api/v1/claim", "")
		h.GetClaimStatus(c)
		if w.Code != http.StatusOK {
			t.Fatalf("claim status code=%d", w.Code)
		}

		c, w = newAuthSystemHandlerTestContext(http.MethodPost, "/api/v1/claim", `{"email":"a@a.com","password":"123456"}`)
		h.ClaimServer(c)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("already claimed code=%d", w.Code)
		}

		// header-based success
		countCalls = 10
		c, w = newAuthSystemHandlerTestContext(http.MethodPost, "/api/v1/claim", "")
		c.Request.Header.Set("X-Komga-Email", "ok@example.com")
		c.Request.Header.Set("X-Komga-Password", "123456")
		h.ClaimServer(c)
		if w.Code != http.StatusOK {
			t.Fatalf("claim success code=%d body=%s", w.Code, w.Body.String())
		}
		if !strings.Contains(w.Header().Get("Set-Cookie"), "KOMGA-SESSION=") {
			t.Fatalf("expected session cookie")
		}

		countCalls = 10
		c, w = newAuthSystemHandlerTestContext(http.MethodPost, "/api/v1/claim", `{"email":"err@example.com","password":"123456"}`)
		h.ClaimServer(c)
		if w.Code != http.StatusInternalServerError {
			t.Fatalf("claim create error code=%d", w.Code)
		}
	})

	t.Run("register routes", func(t *testing.T) {
		r := gin.New()
		api := r.Group("/api/v1")
		pub := r.Group("/api")
		NewAuthHandler(nil, jwtService, nil, nil).RegisterRoutes(api, pub)

		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/logout", nil)
		r.ServeHTTP(w, req)
		if w.Code != http.StatusNoContent {
			t.Fatalf("logout route code=%d", w.Code)
		}
	})
}

func TestSystemHandlers_CoverageScenarios(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("filesystem", func(t *testing.T) {
		h := NewFileSystemHandler()

		c, w := newAuthSystemHandlerTestContext(http.MethodPost, "/api/v1/filesystem", "{")
		h.GetDirectoryListing(c)
		if w.Code != http.StatusOK {
			t.Fatalf("empty body fallback code=%d", w.Code)
		}

		c, w = newAuthSystemHandlerTestContext(http.MethodPost, "/api/v1/filesystem", `{"path":"relative","showFiles":true}`)
		h.GetDirectoryListing(c)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("relative path code=%d", w.Code)
		}

		c, w = newAuthSystemHandlerTestContext(http.MethodPost, "/api/v1/filesystem", `{"path":"/path/not/exist","showFiles":true}`)
		h.GetDirectoryListing(c)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("missing path code=%d", w.Code)
		}

		dir := t.TempDir()
		_ = os.Mkdir(filepath.Join(dir, "B"), 0o755)
		_ = os.Mkdir(filepath.Join(dir, "A"), 0o755)
		_ = os.WriteFile(filepath.Join(dir, "b.txt"), []byte("b"), 0o644)
		_ = os.WriteFile(filepath.Join(dir, "a.txt"), []byte("a"), 0o644)
		_ = os.WriteFile(filepath.Join(dir, ".hidden"), []byte("h"), 0o644)

		c, w = newAuthSystemHandlerTestContext(http.MethodPost, "/api/v1/filesystem", `{"path":"`+dir+`","showFiles":true}`)
		h.GetDirectoryListing(c)
		if w.Code != http.StatusOK {
			t.Fatalf("list dir code=%d body=%s", w.Code, w.Body.String())
		}
		var list DirectoryListingDTO
		if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil {
			t.Fatalf("unmarshal list: %v", err)
		}
		if len(list.Directories) < 2 || len(list.Files) < 2 {
			t.Fatalf("list=%+v", list)
		}

		if roots := getRootDirectories(); len(roots) == 0 {
			t.Fatalf("roots should not be empty")
		}
		if !isHidden(".abc") || isHidden("abc") {
			t.Fatalf("isHidden failed")
		}
		arr := []PathDTO{{Name: "z"}, {Name: "a"}}
		sortPathDTOs(arr)
		if arr[0].Name != "a" {
			t.Fatalf("sorted=%+v", arr)
		}
	})

	t.Run("fonts handler", func(t *testing.T) {
		fontRoot := t.TempDir()
		familyDir := filepath.Join(fontRoot, "Noto")
		if err := os.Mkdir(familyDir, 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err := os.WriteFile(filepath.Join(familyDir, "Noto-Regular.ttf"), []byte("font"), 0o644); err != nil {
			t.Fatalf("write font: %v", err)
		}

		h := NewFontsHandler(fontRoot)
		c, w := newAuthSystemHandlerTestContext(http.MethodGet, "/api/v1/fonts/families", "")
		h.GetFontFamilies(c)
		if w.Code != http.StatusOK {
			t.Fatalf("families code=%d", w.Code)
		}
		var families []dto.FontFamilyDTO
		if err := json.Unmarshal(w.Body.Bytes(), &families); err != nil {
			t.Fatalf("unmarshal families: %v", err)
		}
		if len(families) == 0 {
			t.Fatalf("expected at least one font family")
		}
		hasNoto := false
		for _, family := range families {
			if family.Name == "" || family.Family == "" {
				t.Fatalf("font family dto fields must be populated: %+v", family)
			}
			if family.Name == "Noto" && family.Family == "Noto" {
				hasNoto = true
			}
		}
		if !hasNoto {
			t.Fatalf("expected Noto family in response, got %+v", families)
		}

		c, w = newAuthSystemHandlerTestContext(http.MethodGet, "/api/v1/fonts/resource/missing/css", "")
		c.Params = gin.Params{{Key: "fontFamily", Value: "missing"}}
		h.GetFontCSS(c)
		if w.Code != http.StatusNotFound {
			t.Fatalf("missing css code=%d", w.Code)
		}

		c, w = newAuthSystemHandlerTestContext(http.MethodGet, "/api/v1/fonts/resource/Noto/css", "")
		c.Params = gin.Params{{Key: "fontFamily", Value: "Noto"}}
		h.GetFontCSS(c)
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "@font-face") {
			t.Fatalf("css code=%d body=%s", w.Code, w.Body.String())
		}

		c, w = newAuthSystemHandlerTestContext(http.MethodGet, "/api/v1/fonts/resource/Noto/missing.ttf", "")
		c.Params = gin.Params{{Key: "fontFamily", Value: "Noto"}, {Key: "fontFile", Value: "missing.ttf"}}
		h.GetFontFile(c)
		if w.Code != http.StatusNotFound {
			t.Fatalf("missing font file code=%d", w.Code)
		}

		c, w = newAuthSystemHandlerTestContext(http.MethodGet, "/api/v1/fonts/resource/Noto/Noto-Regular.ttf", "")
		c.Params = gin.Params{{Key: "fontFamily", Value: "Noto"}, {Key: "fontFile", Value: "Noto-Regular.ttf"}}
		h.GetFontFile(c)
		if w.Code != http.StatusOK {
			t.Fatalf("font file code=%d", w.Code)
		}
		if w.Header().Get("Cache-Control") == "" {
			t.Fatalf("missing cache-control header")
		}
	})

	t.Run("history", func(t *testing.T) {
		repo := &stubHistoryRepoForHandlerTests{}
		h := NewHistoryHandler(repo)
		repo.findAllFn = func(ctx context.Context, pageable model.Pageable) (*model.Page[model.HistoricalEventDto], error) {
			if len(pageable.Sort) == 0 {
				t.Fatalf("expected sort not empty")
			}
			return &model.Page[model.HistoricalEventDto]{Content: []model.HistoricalEventDto{}, TotalElements: 0}, nil
		}
		c, w := newAuthSystemHandlerTestContext(http.MethodGet, "/history?sort=name,desc&sort=created,asc&page=1&size=2", "")
		h.GetHistoricalEvents(c)
		if w.Code != http.StatusOK {
			t.Fatalf("history code=%d", w.Code)
		}

		repo.findAllFn = func(ctx context.Context, pageable model.Pageable) (*model.Page[model.HistoricalEventDto], error) {
			return nil, errors.New("repo err")
		}
		c, w = newAuthSystemHandlerTestContext(http.MethodGet, "/history", "")
		h.GetHistoricalEvents(c)
		if w.Code != http.StatusInternalServerError {
			t.Fatalf("history err code=%d", w.Code)
		}
	})

	t.Run("settings", func(t *testing.T) {
		repo := newStubSettingsRepoForHandlerTests()
		repo.intValues[string(service.SettingsServerPort)] = 9000
		svc := service.NewSettingsService(repo, nil)
		h := NewSettingsHandler(svc)

		c, w := newAuthSystemHandlerTestContext(http.MethodGet, "/settings", "")
		h.GetSettings(c)
		if w.Code != http.StatusOK {
			t.Fatalf("get settings code=%d", w.Code)
		}

		c, w = newAuthSystemHandlerTestContext(http.MethodPatch, "/settings", "{")
		h.UpdateSettings(c)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("invalid patch code=%d", w.Code)
		}

		c, w = newAuthSystemHandlerTestContext(http.MethodPatch, "/settings", `{"taskPoolSize":4,"thumbnailSize":"LARGE","rememberMeDurationDays":14}`)
		h.UpdateSettings(c)
		if w.Code != http.StatusNoContent && w.Code != http.StatusOK {
			t.Fatalf("patch settings code=%d body=%s", w.Code, w.Body.String())
		}

		repo.saveIntErrors[string(service.SettingsTaskPoolSize)] = errors.New("save failed")
		c, w = newAuthSystemHandlerTestContext(http.MethodPatch, "/settings", `{"taskPoolSize":5}`)
		h.UpdateSettings(c)
		if w.Code != http.StatusInternalServerError {
			t.Fatalf("patch error code=%d", w.Code)
		}

		if toThumbnailSizeValue(280) != "DEFAULT" || toThumbnailSizeValue(450) != "LARGE" || fromThumbnailSizeValue("XLARGE") != 800 {
			t.Fatalf("thumbnail conversion helper")
		}
		if ptr := ptrString("x"); ptr == nil || *ptr != "x" {
			t.Fatalf("ptrString helper")
		}
	})

	t.Run("task", func(t *testing.T) {
		repo := &stubTaskRepoForHandlerTests{}
		h := NewTaskHandler(repo)

		repo.countByTypeFn = func(ctx context.Context) (map[string]int64, error) {
			return nil, errors.New("count err")
		}
		c, w := newAuthSystemHandlerTestContext(http.MethodGet, "/tasks", "")
		h.GetTasks(c)
		if w.Code != http.StatusInternalServerError {
			t.Fatalf("get tasks err code=%d", w.Code)
		}

		repo.countByTypeFn = func(ctx context.Context) (map[string]int64, error) {
			return map[string]int64{"SCAN_LIBRARY": 2, "ANALYZE": 3}, nil
		}
		c, w = newAuthSystemHandlerTestContext(http.MethodGet, "/tasks", "")
		h.GetTasks(c)
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"count":5`) {
			t.Fatalf("get tasks code=%d body=%s", w.Code, w.Body.String())
		}

		repo.deleteAllWithoutOwnerFn = func(ctx context.Context) (int64, error) {
			return 0, errors.New("delete err")
		}
		c, w = newAuthSystemHandlerTestContext(http.MethodDelete, "/tasks", "")
		h.EmptyTaskQueue(c)
		if w.Code != http.StatusInternalServerError {
			t.Fatalf("empty tasks err code=%d", w.Code)
		}

		repo.deleteAllWithoutOwnerFn = func(ctx context.Context) (int64, error) {
			return 7, nil
		}
		c, w = newAuthSystemHandlerTestContext(http.MethodDelete, "/tasks", "")
		h.EmptyTaskQueue(c)
		if w.Code != http.StatusOK || strings.TrimSpace(w.Body.String()) != "7" {
			t.Fatalf("empty tasks code=%d body=%s", w.Code, w.Body.String())
		}
	})

	t.Run("web + notfound", func(t *testing.T) {
		staticDir := t.TempDir()
		if err := os.Mkdir(filepath.Join(staticDir, "assets"), 0o755); err != nil {
			t.Fatalf("mkdir assets: %v", err)
		}
		_ = os.WriteFile(filepath.Join(staticDir, "assets", "app.js"), []byte("console.log(1)"), 0o644)
		_ = os.WriteFile(filepath.Join(staticDir, "index.html"), []byte("<html>ok</html>"), 0o644)
		_ = os.WriteFile(filepath.Join(staticDir, "favicon.ico"), []byte("ico"), 0o644)

		h := NewWebResourceHandler(staticDir)
		c, w := newAuthSystemHandlerTestContext(http.MethodGet, "/api/v1/books", "")
		h.IndexHandler(c)
		if w.Code != http.StatusNotFound {
			t.Fatalf("api path code=%d", w.Code)
		}

		c, w = newAuthSystemHandlerTestContext(http.MethodGet, "/assets/app.js", "")
		h.IndexHandler(c)
		if w.Code != http.StatusOK {
			t.Fatalf("asset path code=%d", w.Code)
		}

		c, w = newAuthSystemHandlerTestContext(http.MethodGet, "/spa/route", "")
		h.IndexHandler(c)
		if w.Code != http.StatusOK {
			t.Fatalf("spa route code=%d", w.Code)
		}

		_ = os.Remove(filepath.Join(staticDir, "index.html"))
		c, w = newAuthSystemHandlerTestContext(http.MethodGet, "/spa/missing", "")
		h.IndexHandler(c)
		if w.Code != http.StatusNotFound {
			t.Fatalf("missing index code=%d", w.Code)
		}

		r := gin.New()
		h.RegisterRoutes(r)
		w = httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/any-route", nil)
		r.ServeHTTP(w, req)
		if w.Code != http.StatusNotFound {
			t.Fatalf("registered no route code=%d", w.Code)
		}

		nf := NewNotFoundHandler()
		c, w = newAuthSystemHandlerTestContext(http.MethodGet, "/x/y", "")
		nf.Handle(c)
		if w.Code != http.StatusNotFound || !strings.Contains(w.Body.String(), "Not Found") {
			t.Fatalf("not found handler code=%d body=%s", w.Code, w.Body.String())
		}
	})

	t.Run("referential", func(t *testing.T) {
		for _, tc := range []struct {
			svc  ReferentialService
			code int
		}{
			{nil, http.StatusServiceUnavailable},
			{&stubReferentialService{}, http.StatusOK},
			{&stubReferentialService{failMethod: "GetAllGenres"}, http.StatusInternalServerError},
		} {
			router := newReferentialRouter(tc.svc)
			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/genres", nil))
			if w.Code != tc.code {
				t.Fatalf("referential code=%d want=%d body=%s", w.Code, tc.code, w.Body.String())
			}
		}
	})

	t.Run("opds basics", func(t *testing.T) {
		h := NewOPDSHandler(nil, nil, nil)
		c, w := newAuthSystemHandlerTestContext(http.MethodGet, "/opds/v2/catalog", "")
		c.Request.Host = "example.test"
		h.Catalog(c)
		if w.Code != http.StatusOK {
			t.Fatalf("catalog code=%d body=%s", w.Code, w.Body.String())
		}

		c, w = newAuthSystemHandlerTestContext(http.MethodGet, "/opds/v2/books/keep-reading", "")
		c.Request.Host = "example.test"
		h.KeepReading(c)
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("keep-reading code=%d", w.Code)
		}

		c, w = newAuthSystemHandlerTestContext(http.MethodGet, "/opds/v2/search", "")
		c.Request.Host = "example.test"
		h.Search(c)
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("search empty code=%d", w.Code)
		}

		c, _ = newAuthSystemHandlerTestContext(http.MethodGet, "/x", "")
		c.Request.Host = "h1"
		if getBaseURL(c) != "http://h1" {
			t.Fatalf("base url http")
		}
		c.Request.TLS = &tls.ConnectionState{}
		if getBaseURL(c) != "https://h1" {
			t.Fatalf("base url https")
		}

		if getMimeType("a.epub") == "application/octet-stream" || getMimeType("a.unknown") != "application/octet-stream" {
			t.Fatalf("mime type mapping")
		}
	})
}

func TestAuthHandler_ClaimServerValidationPaths(t *testing.T) {
	gin.SetMode(gin.TestMode)
	jwtService := security.NewJWTService(security.JWTConfig{Secret: "secret", Expiration: time.Hour})

	t.Run("claim status payload true and false", func(t *testing.T) {
		for _, tt := range []struct {
			name     string
			count    int64
			expected bool
		}{
			{name: "not claimed", count: 0, expected: false},
			{name: "claimed", count: 2, expected: true},
		} {
			t.Run(tt.name, func(t *testing.T) {
				h := NewAuthHandler(&stubUserServiceForHandlerCoverage{
					countFn: func(ctx context.Context) (int64, error) { return tt.count, nil },
				}, jwtService, nil, nil)

				c, w := newAuthSystemHandlerTestContext(http.MethodGet, "/api/v1/claim", "")
				h.GetClaimStatus(c)
				if w.Code != http.StatusOK {
					t.Fatalf("GetClaimStatus code=%d", w.Code)
				}

				var body ClaimStatusResponse
				if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
					t.Fatalf("unmarshal claim status: %v", err)
				}
				if body.IsClaimed != tt.expected {
					t.Fatalf("claim status=%v expected=%v", body.IsClaimed, tt.expected)
				}
			})
		}
	})

	t.Run("claim server validates fallback body path", func(t *testing.T) {
		createCalled := false
		h := NewAuthHandler(&stubUserServiceForHandlerCoverage{
			countFn: func(ctx context.Context) (int64, error) { return 0, nil },
			createFn: func(ctx context.Context, email, password string, roles []model.UserRole) (*model.KomgaUser, error) {
				createCalled = true
				return &model.KomgaUser{ID: "u1", Email: email, Roles: model.UserRoles(roles)}, nil
			},
		}, jwtService, nil, nil)

		c, w := newAuthSystemHandlerTestContext(http.MethodPost, "/api/v1/claim", "")
		c.Request.Header.Set("X-Komga-Email", "header@example.com")
		h.ClaimServer(c)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("claim partial header empty body code=%d", w.Code)
		}
		if createCalled {
			t.Fatalf("create should not be called on bad request")
		}

		c, w = newAuthSystemHandlerTestContext(http.MethodPost, "/api/v1/claim", `{"email":"body@example.com","password":"123456"}`)
		c.Request.Header.Set("X-Komga-Password", "header-password")
		h.ClaimServer(c)
		if w.Code != http.StatusOK {
			t.Fatalf("claim body fallback success code=%d body=%s", w.Code, w.Body.String())
		}
		if !createCalled || !strings.Contains(w.Body.String(), "body@example.com") {
			t.Fatalf("claim fallback body not used body=%s", w.Body.String())
		}

		c, w = newAuthSystemHandlerTestContext(http.MethodPost, "/api/v1/claim", `{"email":"bad-email","password":"123456"}`)
		h.ClaimServer(c)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("claim invalid email code=%d", w.Code)
		}

		c, w = newAuthSystemHandlerTestContext(http.MethodPost, "/api/v1/claim", `{"email":"ok@example.com","password":"123"}`)
		h.ClaimServer(c)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("claim short password code=%d", w.Code)
		}
	})
}

func TestAuthHandler_RegisterRoutesPublicPaths(t *testing.T) {
	gin.SetMode(gin.TestMode)
	jwtService := security.NewJWTService(security.JWTConfig{Secret: "secret", Expiration: time.Hour})

	h := NewAuthHandler(&stubUserServiceForHandlerCoverage{
		countFn: func(ctx context.Context) (int64, error) { return 0, nil },
		createFn: func(ctx context.Context, email, password string, roles []model.UserRole) (*model.KomgaUser, error) {
			return &model.KomgaUser{ID: "u1", Email: email, Roles: model.UserRoles(roles)}, nil
		},
	}, jwtService, nil, nil)

	r := gin.New()
	api := r.Group("/api/v1")
	pub := r.Group("/api")
	h.RegisterRoutes(api, pub)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/logout", nil)
	r.ServeHTTP(w, req)
	if w.Code != http.StatusNoContent {
		t.Fatalf("POST /api/logout code=%d", w.Code)
	}

	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/claim", nil)
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "isClaimed") {
		t.Fatalf("GET /api/claim code=%d body=%s", w.Code, w.Body.String())
	}

	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/claim", bytes.NewBufferString(`{"email":"route@example.com","password":"123456"}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "route@example.com") {
		t.Fatalf("POST /api/claim code=%d body=%s", w.Code, w.Body.String())
	}

	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/login/set-cookie", nil)
	r.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("GET /api/v1/login/set-cookie code=%d", w.Code)
	}
}

var _ repository.TaskRepository = (*stubTaskRepoForHandlerTests)(nil)
var _ repository.HistoricalEventDtoRepository = (*stubHistoryRepoForHandlerTests)(nil)
var _ repository.ServerSettingsRepository = (*stubSettingsRepoForHandlerTests)(nil)
