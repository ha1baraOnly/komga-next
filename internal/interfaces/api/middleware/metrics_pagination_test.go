package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/observability"
)

func TestMetricsMiddleware(t *testing.T) {
	provider, err := observability.NewMetricsProvider(nil, nil, nil, nil, nil)
	if err != nil {
		t.Fatalf("failed to create metrics provider: %v", err)
	}
	defer func() {
		_ = provider.Shutdown(context.Background())
	}()

	router := gin.New()
	router.Use(MetricsMiddleware(provider))
	router.GET("/known", func(c *gin.Context) {
		c.String(http.StatusCreated, "ok")
	})
	router.NoRoute(func(c *gin.Context) {
		c.Status(http.StatusNotFound)
	})

	req := httptest.NewRequest(http.MethodGet, "/known", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("expected status %d, got %d", http.StatusCreated, w.Code)
	}

	reqUnknown := httptest.NewRequest(http.MethodGet, "/unknown", nil)
	wUnknown := httptest.NewRecorder()
	router.ServeHTTP(wUnknown, reqUnknown)
	if wUnknown.Code != http.StatusNotFound {
		t.Fatalf("expected status %d, got %d", http.StatusNotFound, wUnknown.Code)
	}
}

func TestGetPageRequest(t *testing.T) {
	tests := []struct {
		name     string
		query    string
		wantPage int
		wantSize int
	}{
		{name: "defaults", query: "", wantPage: 0, wantSize: 20},
		{name: "negative page and zero size", query: "?page=-1&size=0", wantPage: 0, wantSize: 20},
		{name: "oversized page size", query: "?page=2&size=2000", wantPage: 2, wantSize: 1000},
		{name: "valid values", query: "?page=3&size=30", wantPage: 3, wantSize: 30},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodGet, "/"+tt.query, nil)

			page, size := GetPageRequest(c)
			if page != tt.wantPage || size != tt.wantSize {
				t.Fatalf("expected page=%d size=%d, got page=%d size=%d", tt.wantPage, tt.wantSize, page, size)
			}
		})
	}
}
