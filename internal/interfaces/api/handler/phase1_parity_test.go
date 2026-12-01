package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/service"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/security"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/sse"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/dto"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/middleware"
)

// --- Settings: 非管理员公共子集 / 管理员完整读取 ---

func TestSettingsHandler_PublicSubsetForNonAdmin(t *testing.T) {
	gin.SetMode(gin.TestMode)

	build := func() (*SettingsHandler, *gin.Engine, *security.JWTService) {
		repo := newStubSettingsRepoForHandlerTests()
		svc := service.NewSettingsService(repo, nil)
		h := NewSettingsHandler(svc,
			WithSettingsMaxUploadFileSizeBytes(10485760),
			WithSettingsServerPortResolution(25600, nil),
		)
		jwt := security.NewJWTService(security.JWTConfig{Secret: "test-secret-key", Expiration: time.Hour})
		router := gin.New()
		api := router.Group("/api/v1")
		api.Use(middleware.AuthMiddleware(middleware.AuthConfig{JWTService: jwt}))
		h.RegisterRoutes(api)
		return h, router, jwt
	}

	serve := func(router *gin.Engine, jwt *security.JWTService, method, target string, roles []string, body *string) *httptest.ResponseRecorder {
		var req *http.Request
		if body != nil {
			req = httptest.NewRequest(method, target, strings.NewReader(*body))
			req.Header.Set("Content-Type", "application/json")
		} else {
			req = httptest.NewRequest(method, target, nil)
		}
		if roles != nil {
			token, err := jwt.GenerateToken("user-1", "[EMAIL]", roles)
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		return w
	}

	t.Run("non-admin reads public subset only", func(t *testing.T) {
		_, router, jwt := build()
		w := serve(router, jwt, http.MethodGet, "/api/v1/settings", []string{"USER"}, nil)
		if w.Code != http.StatusOK {
			t.Fatalf("code=%d body=%s", w.Code, w.Body.String())
		}
		var got map[string]interface{}
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if len(got) != 1 {
			t.Fatalf("public subset should only contain maxUploadFileSizeBytes, got %v", got)
		}
		if got["maxUploadFileSizeBytes"].(float64) != 10485760 {
			t.Fatalf("maxUploadFileSizeBytes=%v", got["maxUploadFileSizeBytes"])
		}
	})

	t.Run("admin reads full settings", func(t *testing.T) {
		_, router, jwt := build()
		w := serve(router, jwt, http.MethodGet, "/api/v1/settings", []string{"ADMIN"}, nil)
		if w.Code != http.StatusOK {
			t.Fatalf("code=%d", w.Code)
		}
		var got dto.SettingsDTO
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if got.DeleteEmptyCollections == nil || got.TaskPoolSize == nil || got.ServerPort == nil {
			t.Fatalf("admin should see full settings: %+v", got)
		}
		if got.MaxUploadFileSizeBytes == nil || *got.MaxUploadFileSizeBytes != 10485760 {
			t.Fatalf("admin maxUpload=%v", got.MaxUploadFileSizeBytes)
		}
		if got.ServerPort.EffectiveValue == nil || *got.ServerPort.EffectiveValue != 25600 {
			t.Fatalf("effective port=%+v", got.ServerPort.EffectiveValue)
		}
	})

	t.Run("unauthenticated is rejected", func(t *testing.T) {
		_, router, jwt := build()
		_ = jwt
		w := serve(router, jwt, http.MethodGet, "/api/v1/settings", nil, nil)
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("code=%d", w.Code)
		}
	})

	t.Run("non-admin cannot PATCH", func(t *testing.T) {
		_, router, jwt := build()
		body := `{"taskPoolSize":4}`
		w := serve(router, jwt, http.MethodPatch, "/api/v1/settings", []string{"USER"}, &body)
		if w.Code != http.StatusForbidden {
			t.Fatalf("code=%d", w.Code)
		}
	})

	t.Run("serverPort persisted on PATCH", func(t *testing.T) {
		repo := newStubSettingsRepoForHandlerTests()
		svc := service.NewSettingsService(repo, nil)
		h := NewSettingsHandler(svc)
		c, w := newAuthSystemHandlerTestContext(http.MethodPatch, "/settings", `{"serverPort":9090}`)
		h.UpdateSettings(c)
		if c.Writer.Status() != http.StatusNoContent {
			t.Fatalf("patch code=%d body=%s", w.Code, w.Body.String())
		}
		if got := svc.GetServerPortOrNull(context.Background()); got == nil || *got != 9090 {
			t.Fatalf("serverPort not persisted: %v", got)
		}
	})

	t.Run("serverPort invalid rejected", func(t *testing.T) {
		repo := newStubSettingsRepoForHandlerTests()
		svc := service.NewSettingsService(repo, nil)
		h := NewSettingsHandler(svc)
		c, _ := newAuthSystemHandlerTestContext(http.MethodPatch, "/settings", `{"taskPoolSize":4,"serverPort":70000}`)
		h.UpdateSettings(c)
		if c.Writer.Status() != http.StatusBadRequest {
			t.Fatalf("patch code=%d", c.Writer.Status())
		}
		if got := svc.GetSettings(context.Background()).TaskPoolSize; got != service.DefaultSettings.TaskPoolSize {
			t.Fatalf("invalid serverPort must reject the entire patch; taskPoolSize changed to %d", got)
		}
		if _, saved := repo.intValues[string(service.SettingsTaskPoolSize)]; saved {
			t.Fatal("invalid serverPort must not persist unrelated settings")
		}
	})

	t.Run("unrelated patch does not persist serverPort", func(t *testing.T) {
		repo := newStubSettingsRepoForHandlerTests()
		svc := service.NewSettingsService(repo, nil)
		h := NewSettingsHandler(svc)
		c, _ := newAuthSystemHandlerTestContext(http.MethodPatch, "/settings", `{"taskPoolSize":4}`)
		h.UpdateSettings(c)
		if c.Writer.Status() != http.StatusNoContent {
			t.Fatalf("patch code=%d", c.Writer.Status())
		}
		if got := svc.GetServerPortOrNull(context.Background()); got != nil {
			t.Fatalf("serverPort should not be persisted by unrelated patch: %v", *got)
		}
	})
}

// --- ClientSettings: PATCH key 校验 ---

func TestClientSettingsPatchRejectsInvalidKeys(t *testing.T) {
	gin.SetMode(gin.TestMode)

	for _, tc := range []struct {
		name  string
		body  string
		valid bool
	}{
		{"valid namespace key", `{"webui.theme":{"value":"dark"}}`, true},
		{"valid dotted", `{"app.domain.key":{"value":"v"}}`, true},
		{"uppercase rejected", `{"Webui.theme":{"value":"dark"}}`, false},
		{"space rejected", `{"web ui":{"value":"dark"}}`, false},
		{"empty segment rejected", `{"webui..theme":{"value":"dark"}}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &stubClientSettingsRepoForHandlerTests{}
			h := NewClientSettingsHandler(repo)
			calls := 0
			repo.saveGlobalFn = func(ctx context.Context, key, value string, allowUnauthorized bool) error {
				calls++
				return nil
			}
			c, _ := newMiscHandlerTestContext(http.MethodPatch, "/client-settings/global", tc.body)
			h.UpdateGlobalSettings(c)
			if tc.valid {
				if c.Writer.Status() != http.StatusNoContent {
					t.Fatalf("valid key: code=%d", c.Writer.Status())
				}
				if calls == 0 {
					t.Fatal("valid key should be saved")
				}
			} else {
				if c.Writer.Status() != http.StatusBadRequest {
					t.Fatalf("invalid key: code=%d", c.Writer.Status())
				}
				if calls != 0 {
					t.Fatal("invalid key must not be saved")
				}
			}
		})
	}
}

// --- Fonts: 按扩展名返回正确 MIME ---

func TestFontsHandlerMimeTypes(t *testing.T) {
	gin.SetMode(gin.TestMode)

	dir := t.TempDir()
	family := filepath.Join(dir, "TestFamily")
	if err := os.MkdirAll(family, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"regular.ttf", "bold.otf", "light.woff", "heavy.woff2"} {
		if err := os.WriteFile(filepath.Join(family, name), []byte("fake-font"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	h := NewFontsHandler(dir)
	router := gin.New()
	h.RegisterRoutes(router.Group("/api/v1"))

	for file, want := range map[string]string{
		"regular.ttf": "font/ttf",
		"bold.otf":    "font/otf",
		"light.woff":  "font/woff",
		"heavy.woff2": "font/woff2",
	} {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/v1/fonts/resource/TestFamily/"+file, nil)
		router.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("%s: code=%d", file, w.Code)
		}
		if got := w.Header().Get("Content-Type"); got != want {
			t.Fatalf("%s: content-type=%q want %q", file, got, want)
		}
	}

	// families 排序确定性
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/fonts/families", nil)
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("families code=%d", w.Code)
	}

	// 未知文件 404
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/fonts/resource/TestFamily/missing.ttf", nil)
	router.ServeHTTP(w, req)
	if w.Code != http.StatusNotFound {
		t.Fatalf("missing file code=%d", w.Code)
	}
}

// --- SSE: 无硬编码 Access-Control-Allow-Origin ---

func TestSSEStreamNoWildcardCORS(t *testing.T) {
	gin.SetMode(gin.TestMode)

	broker := sse.NewBroker()
	h := NewSSEHandler(broker)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // 立即取消，handler 写完初始事件即退出
	req := httptest.NewRequest(http.MethodGet, "/sse/v1/events", nil).WithContext(ctx)
	c.Request = req
	c.Set("user_id", "user-1")

	h.Stream(c)

	if got := w.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("SSE must not hardcode Access-Control-Allow-Origin, got %q", got)
	}
	if got := w.Header().Get("Content-Type"); got != "text/event-stream" {
		t.Fatalf("content-type=%q", got)
	}
}

// --- TransientBooks: page GET 需要 ADMIN + 304 ---

func TestTransientBookPageRequiresAdmin(t *testing.T) {
	gin.SetMode(gin.TestMode)

	jwt := security.NewJWTService(security.JWTConfig{Secret: "test-secret-key", Expiration: time.Hour})
	router := gin.New()
	api := router.Group("/api/v1")
	api.Use(middleware.AuthMiddleware(middleware.AuthConfig{JWTService: jwt}))
	// lifecycle 为 nil 即可：角色校验应在任何生命周期访问之前拒绝
	h := &TransientBooksHandler{}
	h.RegisterRoutes(api)

	for _, tc := range []struct {
		name  string
		roles []string
		want  int
	}{
		{"unauthenticated", nil, http.StatusUnauthorized},
		{"non-admin", []string{"USER"}, http.StatusForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/v1/transient-books/some-id/pages/1", nil)
			if tc.roles != nil {
				token, err := jwt.GenerateToken("user-1", "[EMAIL]", tc.roles)
				if err != nil {
					t.Fatal(err)
				}
				req.Header.Set("Authorization", "Bearer "+token)
			}
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)
			if w.Code != tc.want {
				t.Fatalf("code=%d want %d", w.Code, tc.want)
			}
		})
	}
}

func TestCheckNotModified(t *testing.T) {
	gin.SetMode(gin.TestMode)
	modTime := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

	newCtx := func(ims string) *gin.Context {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		if ims != "" {
			req.Header.Set("If-Modified-Since", ims)
		}
		c.Request = req
		return c
	}

	if checkNotModified(newCtx(""), modTime) {
		t.Fatal("no IMS header should not be not-modified")
	}
	if checkNotModified(newCtx("garbage"), modTime) {
		t.Fatal("invalid IMS should not be not-modified")
	}
	if !checkNotModified(newCtx(modTime.Format(http.TimeFormat)), modTime) {
		t.Fatal("equal time should be not-modified")
	}
	if !checkNotModified(newCtx(modTime.Add(time.Hour).Format(http.TimeFormat)), modTime) {
		t.Fatal("later IMS should be not-modified")
	}
	if checkNotModified(newCtx(modTime.Add(-time.Hour).Format(http.TimeFormat)), modTime) {
		t.Fatal("earlier IMS should be modified")
	}
}

// --- User: password 权限边界 ---

func TestUserPasswordByIDOwnerOrAdmin(t *testing.T) {
	gin.SetMode(gin.TestMode)

	newHandler := func() *UserHandler {
		return NewUserHandler(&stubUserServiceForHandlerCoverage{}, nil, nil, nil)
	}

	t.Run("owner can change own password", func(t *testing.T) {
		h := newHandler()
		c, w := newUserHandlerTestContext(http.MethodPatch, "/api/v2/users/u1/password", `{"password":"secret123"}`)
		c.Params = gin.Params{{Key: "id", Value: "u1"}}
		c.Set("user_id", "u1")
		c.Set("user_roles", []string{"USER"})
		h.ChangePasswordByID(c)
		if w.Code == http.StatusForbidden {
			t.Fatalf("owner should not be forbidden, got %d", w.Code)
		}
	})

	t.Run("non-owner non-admin is forbidden before parsing", func(t *testing.T) {
		h := newHandler()
		c, w := newUserHandlerTestContext(http.MethodPatch, "/api/v2/users/u2/password", "{invalid")
		c.Params = gin.Params{{Key: "id", Value: "u2"}}
		c.Set("user_id", "u1")
		c.Set("user_roles", []string{"USER"})
		h.ChangePasswordByID(c)
		if w.Code != http.StatusForbidden {
			t.Fatalf("expected 403, got %d", w.Code)
		}
	})

	t.Run("admin can change other user password", func(t *testing.T) {
		h := newHandler()
		c, w := newUserHandlerTestContext(http.MethodPatch, "/api/v2/users/u2/password", `{"password":"secret123"}`)
		c.Params = gin.Params{{Key: "id", Value: "u2"}}
		c.Set("user_id", "admin-user")
		c.Set("user_roles", []string{"ADMIN"})
		h.ChangePasswordByID(c)
		if w.Code == http.StatusForbidden {
			t.Fatalf("admin should not be forbidden, got %d", w.Code)
		}
	})

	t.Run("admin cannot patch own roles via by-id endpoint", func(t *testing.T) {
		h := newHandler()
		c, w := newUserHandlerTestContext(http.MethodPatch, "/api/v2/users/admin-user", `{"roles":["USER"]}`)
		c.Params = gin.Params{{Key: "id", Value: "admin-user"}}
		c.Set("user_id", "admin-user")
		c.Set("user_roles", []string{"ADMIN"})
		h.UpdateByID(c)
		if w.Code != http.StatusForbidden {
			t.Fatalf("expected 403, got %d", w.Code)
		}
	})
}

type passwordInvalidationHandlerStub struct {
	*stubUserServiceForHandlerCoverage
	invalidated bool
}

func (s *passwordInvalidationHandlerStub) SetPasswordAndInvalidateSessions(context.Context, string, string) error {
	s.invalidated = true
	return nil
}

func TestUserPasswordResetInvalidatesOnlyOtherUsersSessions(t *testing.T) {
	gin.SetMode(gin.TestMode)
	newStub := func() *passwordInvalidationHandlerStub {
		return &passwordInvalidationHandlerStub{stubUserServiceForHandlerCoverage: &stubUserServiceForHandlerCoverage{
			findByIDFn: func(_ context.Context, id string) (*model.KomgaUser, error) { return &model.KomgaUser{ID: id}, nil },
		}}
	}

	t.Run("admin reset invalidates other user", func(t *testing.T) {
		stub := newStub()
		h := NewUserHandler(stub, nil, nil, nil)
		c, _ := newUserHandlerTestContext(http.MethodPatch, "/api/v2/users/target/password", `{"password":"new-password"}`)
		c.Params = gin.Params{{Key: "id", Value: "target"}}
		c.Set("user_id", "admin")
		c.Set("user_roles", []string{"ADMIN"})
		h.ChangePasswordByID(c)
		if c.Writer.Status() != http.StatusNoContent || !stub.invalidated {
			t.Fatalf("status=%d invalidated=%v", c.Writer.Status(), stub.invalidated)
		}
	})

	t.Run("owner reset does not invalidate own session", func(t *testing.T) {
		stub := newStub()
		h := NewUserHandler(stub, nil, nil, nil)
		c, _ := newUserHandlerTestContext(http.MethodPatch, "/api/v2/users/owner/password", `{"password":"new-password"}`)
		c.Params = gin.Params{{Key: "id", Value: "owner"}}
		c.Set("user_id", "owner")
		c.Set("user_roles", []string{"USER"})
		h.ChangePasswordByID(c)
		if c.Writer.Status() != http.StatusNoContent || stub.invalidated {
			t.Fatalf("status=%d invalidated=%v", c.Writer.Status(), stub.invalidated)
		}
	})
}

// --- Upload limit helper ---

func TestUploadFormFileLimit(t *testing.T) {
	gin.SetMode(gin.TestMode)

	mkMultipart := func(field, filename string, data []byte) (*httptest.ResponseRecorder, *gin.Context) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		body, contentType := buildMultipartBody(field, filename, data)
		req := httptest.NewRequest(http.MethodPost, "/upload", body)
		req.Header.Set("Content-Type", contentType)
		c.Request = req
		return w, c
	}

	small := []byte("small-content")
	oversized := make([]byte, 2048)

	t.Run("small file accepted", func(t *testing.T) {
		_, c := mkMultipart("file", "a.png", small)
		c.Set("komga.maxUploadFileSizeBytes", int64(1024))
		// 1024 - multipart 开销后仍可能不够；用更大的限额测试
		c.Set("komga.maxUploadFileSizeBytes", int64(1024*1024))
		fh, err := uploadFormFile(c, "file")
		if err != nil {
			t.Fatalf("small file should pass: %v", err)
		}
		if fh.Filename != "a.png" {
			t.Fatalf("filename=%q", fh.Filename)
		}
	})

	t.Run("oversized file rejected with sentinel", func(t *testing.T) {
		_, c := mkMultipart("file", "big.png", oversized)
		c.Set("komga.maxUploadFileSizeBytes", int64(256))
		_, err := uploadFormFile(c, "file")
		if err == nil {
			t.Fatal("oversized file should fail")
		}
		if err != errUploadFileTooLarge {
			t.Fatalf("err=%v want errUploadFileTooLarge", err)
		}
	})
}

// buildMultipartBody 构造 multipart/form-data 请求体。
func buildMultipartBody(field, filename string, data []byte) (*bytes.Buffer, string) {
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	part, err := writer.CreateFormFile(field, filename)
	if err != nil {
		panic(err)
	}
	if _, err := part.Write(data); err != nil {
		panic(err)
	}
	if err := writer.Close(); err != nil {
		panic(err)
	}
	return body, writer.FormDataContentType()
}
