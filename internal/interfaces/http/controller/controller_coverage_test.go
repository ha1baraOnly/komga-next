package controller

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/gin-gonic/gin"
)

func newControllerTestContext(method, target, body string) (*gin.Context, *httptest.ResponseRecorder) {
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

func TestFontsController_ListAndDownload(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tempDir := t.TempDir()

	if err := os.Mkdir(filepath.Join(tempDir, "sub"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(tempDir, "A.ttf"), []byte("ttf"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	if err := os.WriteFile(filepath.Join(tempDir, "B.woff2"), []byte("woff2"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	if err := os.WriteFile(filepath.Join(tempDir, "C.otf"), []byte("otf"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	if err := os.WriteFile(filepath.Join(tempDir, "D.woff"), []byte("woff"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	if err := os.WriteFile(filepath.Join(tempDir, "ignore.txt"), []byte("x"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}

	h := NewFontsController(tempDir)

	c, w := newControllerTestContext(http.MethodGet, "/api/v1/fonts", "")
	h.ListFonts(c)
	if w.Code != http.StatusOK {
		t.Fatalf("ListFonts code=%d", w.Code)
	}
	var fonts []FontInfo
	if err := json.Unmarshal(w.Body.Bytes(), &fonts); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(fonts) != 4 {
		t.Fatalf("fonts len=%d want 4", len(fonts))
	}

	c, w = newControllerTestContext(http.MethodGet, "/api/v1/fonts/../x.ttf", "")
	c.Params = gin.Params{{Key: "filename", Value: "../x.ttf"}}
	h.DownloadFont(c)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("invalid filename code=%d", w.Code)
	}

	c, w = newControllerTestContext(http.MethodGet, "/api/v1/fonts/missing.ttf", "")
	c.Params = gin.Params{{Key: "filename", Value: "missing.ttf"}}
	h.DownloadFont(c)
	if w.Code != http.StatusNotFound {
		t.Fatalf("missing font code=%d", w.Code)
	}

	c, w = newControllerTestContext(http.MethodGet, "/api/v1/fonts/B.woff2", "")
	c.Params = gin.Params{{Key: "filename", Value: "B.woff2"}}
	h.DownloadFont(c)
	if w.Code != http.StatusOK {
		t.Fatalf("download code=%d", w.Code)
	}
	if got := w.Header().Get("Content-Type"); got != "font/woff2" {
		t.Fatalf("content-type=%q", got)
	}

	for _, tc := range []struct {
		filename    string
		contentType string
	}{
		{filename: "A.ttf", contentType: "font/ttf"},
		{filename: "C.otf", contentType: "font/otf"},
		{filename: "D.woff", contentType: "font/woff"},
	} {
		c, w = newControllerTestContext(http.MethodGet, "/api/v1/fonts/"+tc.filename, "")
		c.Params = gin.Params{{Key: "filename", Value: tc.filename}}
		h.DownloadFont(c)
		if w.Code != http.StatusOK {
			t.Fatalf("download %s code=%d", tc.filename, w.Code)
		}
		if got := w.Header().Get("Content-Type"); got != tc.contentType {
			t.Fatalf("download %s content-type=%q", tc.filename, got)
		}
	}
}

func TestFontsController_ListMissingDirectory(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewFontsController(filepath.Join(t.TempDir(), "missing-fonts-dir"))

	c, w := newControllerTestContext(http.MethodGet, "/api/v1/fonts", "")
	h.ListFonts(c)
	if w.Code != http.StatusOK {
		t.Fatalf("ListFonts missing dir code=%d", w.Code)
	}

	var fonts []FontInfo
	if err := json.Unmarshal(w.Body.Bytes(), &fonts); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(fonts) != 0 {
		t.Fatalf("fonts len=%d want 0", len(fonts))
	}
}

func TestFontsController_RegisterRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tempDir := t.TempDir()
	_ = os.WriteFile(filepath.Join(tempDir, "A.ttf"), []byte("x"), 0o644)

	r := gin.New()
	api := r.Group("/api/v1")
	NewFontsController(tempDir).RegisterRoutes(api)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/fonts", nil)
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("list route code=%d", w.Code)
	}
}

func TestSyncPointController_AllRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSyncPointController()

	c, w := newControllerTestContext(http.MethodPost, "/api/v1/sync-points", "{")
	h.CreateSyncPoint(c)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("create invalid code=%d", w.Code)
	}

	c, w = newControllerTestContext(http.MethodPost, "/api/v1/sync-points?type=KOREADER", `{"bookId":"b1","progress":0.8,"position":"p"}`)
	c.Set("userId", "u1")
	h.CreateSyncPoint(c)
	if w.Code != http.StatusCreated {
		t.Fatalf("create valid code=%d", w.Code)
	}
	var created map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatalf("unmarshal created: %v", err)
	}
	if created["UserID"] != "u1" || created["Type"] != "KOREADER" {
		t.Fatalf("created payload=%v", created)
	}

	c, w = newControllerTestContext(http.MethodPost, "/api/v1/sync-points", `{"bookId":"b2","progress":0.6,"position":"p2"}`)
	h.CreateSyncPoint(c)
	if w.Code != http.StatusCreated {
		t.Fatalf("create default code=%d", w.Code)
	}
	var createdDefault map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &createdDefault); err != nil {
		t.Fatalf("unmarshal default created: %v", err)
	}
	if createdDefault["UserID"] != "anonymous" || createdDefault["Type"] != "KOBO" {
		t.Fatalf("default created payload=%v", createdDefault)
	}

	c, w = newControllerTestContext(http.MethodGet, "/api/v1/sync-points", "")
	h.GetUserSyncPoints(c)
	if w.Code != http.StatusOK {
		t.Fatalf("list code=%d", w.Code)
	}

	c, w = newControllerTestContext(http.MethodPut, "/api/v1/sync-points/s1", "{")
	h.UpdateProgress(c)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("update invalid code=%d", w.Code)
	}

	c, w = newControllerTestContext(http.MethodPut, "/api/v1/sync-points/s1", `{"bookId":"b1","progress":1,"position":"done"}`)
	h.UpdateProgress(c)
	if w.Code != http.StatusOK {
		t.Fatalf("update valid code=%d", w.Code)
	}

	c, w = newControllerTestContext(http.MethodDelete, "/api/v1/sync-points/s1", "")
	h.DeleteSyncPoint(c)
	if w.Code != http.StatusNoContent {
		t.Fatalf("delete code=%d", w.Code)
	}
}

func TestSyncPointController_RegisterRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	api := r.Group("/api/v1")
	NewSyncPointController().RegisterRoutes(api)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/sync-points", nil)
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("registered route code=%d", w.Code)
	}
}
