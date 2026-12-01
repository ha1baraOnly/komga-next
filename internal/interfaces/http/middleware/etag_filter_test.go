package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func TestNewETagFilter(t *testing.T) {
	filter := NewETagFilter()
	if filter == nil {
		t.Fatal("Expected non-nil filter")
	}
}

func TestETagFilter_GenerateETag(t *testing.T) {
	filter := NewETagFilter()

	data1 := []byte("test content")
	data2 := []byte("test content")
	data3 := []byte("different content")

	etag1 := filter.generateETag(data1)
	etag2 := filter.generateETag(data2)
	etag3 := filter.generateETag(data3)

	// 相同内容应产生相同 ETag
	if etag1 != etag2 {
		t.Error("Same content should produce same ETag")
	}

	// 不同内容应产生不同 ETag
	if etag1 == etag3 {
		t.Error("Different content should produce different ETag")
	}

	// ETag 格式应该包含引号
	if etag1[0] != '"' || etag1[len(etag1)-1] != '"' {
		t.Error("ETag should be quoted")
	}
}

func TestETagFilter_GenerateWeakETag(t *testing.T) {
	filter := NewETagFilter()

	data := []byte("test content")
	weakETag := filter.GenerateWeakETag(data)

	// 弱 ETag 应以 W/" 开头
	if len(weakETag) < 4 || weakETag[:3] != `W/"` {
		t.Error("Weak ETag should start with W/\"")
	}
}

func TestETagFilter_GenerateETagFromModTime(t *testing.T) {
	filter := NewETagFilter()

	modTime := time.Now()
	size := int64(1234)

	etag := filter.GenerateETagFromModTime(modTime, size)

	if etag == "" {
		t.Error("ETag should not be empty")
	}

	// 不同时间应产生不同 ETag
	etag2 := filter.GenerateETagFromModTime(modTime.Add(time.Second), size)
	if etag == etag2 {
		t.Error("Different times should produce different ETags")
	}
}

func TestETagFilter_CheckIfNoneMatch(t *testing.T) {
	filter := NewETagFilter()

	tests := []struct {
		clientETag string
		serverETag string
		expected   bool
	}{
		{`"abc123"`, `"abc123"`, true},
		{`"abc123"`, `"def456"`, false},
		{"", `"abc123"`, false},
	}

	for _, tt := range tests {
		result := filter.CheckIfNoneMatch(tt.clientETag, tt.serverETag)
		if result != tt.expected {
			t.Errorf("CheckIfNoneMatch(%q, %q) = %v, expected %v",
				tt.clientETag, tt.serverETag, result, tt.expected)
		}
	}
}

func TestETagFilter_CheckIfMatch(t *testing.T) {
	filter := NewETagFilter()

	tests := []struct {
		clientETag string
		serverETag string
		expected   bool
	}{
		{`"abc123"`, `"abc123"`, true},
		{`"abc123"`, `"def456"`, false},
		{"", `"abc123"`, true},  // 无条件匹配
		{"*", `"abc123"`, true}, // 通配符
	}

	for _, tt := range tests {
		result := filter.CheckIfMatch(tt.clientETag, tt.serverETag)
		if result != tt.expected {
			t.Errorf("CheckIfMatch(%q, %q) = %v, expected %v",
				tt.clientETag, tt.serverETag, result, tt.expected)
		}
	}
}

func TestETagFilter_GenerateETagForResource(t *testing.T) {
	filter := NewETagFilter()

	data := []byte("test content")
	modTime := time.Now()

	etag := filter.GenerateETagForResource(data, modTime)

	if etag == "" {
		t.Error("ETag should not be empty")
	}

	// 不同修改时间应产生不同 ETag
	etag2 := filter.GenerateETagForResource(data, modTime.Add(time.Second))
	if etag == etag2 {
		t.Error("Different mod times should produce different ETags")
	}
}

func TestETagFilter_SetCacheHeaders(t *testing.T) {
	filter := NewETagFilter()
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/", nil)

	filter.SetCacheHeaders(c, `"etag-1"`, 60, true)
	if got := c.Writer.Header().Get("ETag"); got != `"etag-1"` {
		t.Fatalf("ETag = %q, want %q", got, `"etag-1"`)
	}
	if got := c.Writer.Header().Get("Cache-Control"); got != "private, max-age=60" {
		t.Fatalf("Cache-Control = %q, want %q", got, "private, max-age=60")
	}

	filter.SetCacheHeaders(c, `"etag-2"`, 120, false)
	if got := c.Writer.Header().Get("Cache-Control"); got != "public, max-age=120" {
		t.Fatalf("Cache-Control = %q, want %q", got, "public, max-age=120")
	}
}

func TestETagFilter_Handler_GetFlowAndConditionalRequest(t *testing.T) {
	router := gin.New()
	filter := NewETagFilter()
	router.Use(filter.Handler())
	router.GET("/resource", func(c *gin.Context) {
		c.String(http.StatusOK, "payload")
	})

	first := httptest.NewRecorder()
	firstReq := httptest.NewRequest(http.MethodGet, "/resource", nil)
	router.ServeHTTP(first, firstReq)

	if first.Code != http.StatusOK {
		t.Fatalf("first GET status = %d, want %d", first.Code, http.StatusOK)
	}
	if body := first.Body.String(); body != "payload" {
		t.Fatalf("first GET body = %q, want %q", body, "payload")
	}
	etag := first.Header().Get("ETag")
	if etag == "" {
		t.Fatal("first GET should set ETag")
	}

	second := httptest.NewRecorder()
	secondReq := httptest.NewRequest(http.MethodGet, "/resource", nil)
	secondReq.Header.Set("If-None-Match", etag)
	router.ServeHTTP(second, secondReq)

	if second.Code != http.StatusNotModified {
		t.Fatalf("conditional GET status = %d, want %d", second.Code, http.StatusNotModified)
	}
	if second.Body.Len() != 0 {
		t.Fatalf("conditional GET body should be empty, got %q", second.Body.String())
	}
}

func TestETagFilter_Handler_SkipsNonGETAndNon200ETag(t *testing.T) {
	router := gin.New()
	filter := NewETagFilter()
	router.Use(filter.Handler())
	router.POST("/resource", func(c *gin.Context) {
		c.String(http.StatusOK, "created")
	})
	router.GET("/not-found", func(c *gin.Context) {
		c.String(http.StatusNotFound, "missing")
	})

	postResp := httptest.NewRecorder()
	postReq := httptest.NewRequest(http.MethodPost, "/resource", nil)
	router.ServeHTTP(postResp, postReq)

	if postResp.Code != http.StatusOK {
		t.Fatalf("POST status = %d, want %d", postResp.Code, http.StatusOK)
	}
	if postResp.Header().Get("ETag") != "" {
		t.Fatal("POST should not set ETag")
	}

	notFoundResp := httptest.NewRecorder()
	notFoundReq := httptest.NewRequest(http.MethodGet, "/not-found", nil)
	router.ServeHTTP(notFoundResp, notFoundReq)

	if notFoundResp.Code != http.StatusNotFound {
		t.Fatalf("GET /not-found status = %d, want %d", notFoundResp.Code, http.StatusNotFound)
	}
	if notFoundResp.Header().Get("ETag") != "" {
		t.Fatal("non-200 GET should not set ETag")
	}
}
