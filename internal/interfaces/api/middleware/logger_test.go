package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func init() {
	gin.SetMode(gin.TestMode)
}

func TestInitLogger(t *testing.T) {
	tests := []struct {
		name   string
		level  string
		format string
	}{
		{"json format info level", "info", "json"},
		{"text format debug level", "debug", "text"},
		{"json format warn level", "warn", "json"},
		{"json format error level", "error", "json"},
		{"unknown level defaults to info", "unknown", "json"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := InitLogger(tt.level, tt.format)
			if err != nil {
				t.Errorf("InitLogger() failed: %v", err)
			}
			if Logger == nil {
				t.Error("Logger should not be nil after initialization")
			}
		})
	}
}

func TestLoggerMiddleware(t *testing.T) {
	// 初始化日志
	err := InitLogger("info", "json")
	if err != nil {
		t.Fatalf("InitLogger() failed: %v", err)
	}

	router := gin.New()
	router.Use(LoggerMiddleware())
	router.GET("/test", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"message": "ok"})
	})

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status %d, got %d", http.StatusOK, w.Code)
	}
}

func TestRecoveryMiddleware(t *testing.T) {
	// 初始化日志
	err := InitLogger("info", "json")
	if err != nil {
		t.Fatalf("InitLogger() failed: %v", err)
	}

	router := gin.New()
	router.Use(RecoveryMiddleware())
	router.GET("/panic", func(c *gin.Context) {
		panic("test panic")
	})

	req := httptest.NewRequest(http.MethodGet, "/panic", nil)
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Errorf("Expected status %d, got %d", http.StatusInternalServerError, w.Code)
	}
}

func TestErrorResponse(t *testing.T) {
	resp := NewErrorResponse(400, "Bad Request")
	if resp.Code != 400 {
		t.Errorf("Code = %d, want 400", resp.Code)
	}
	if resp.Message != "Bad Request" {
		t.Errorf("Message = %s, want Bad Request", resp.Message)
	}
	if resp.Details != nil {
		t.Error("Details should be nil")
	}
}

func TestErrorResponseWithDetails(t *testing.T) {
	details := map[string]string{"field": "email", "error": "invalid format"}
	resp := NewErrorResponseWithDetails(422, "Validation Error", details)

	if resp.Code != 422 {
		t.Errorf("Code = %d, want 422", resp.Code)
	}
	if resp.Details == nil {
		t.Error("Details should not be nil")
	}
}

func TestAbortWithError(t *testing.T) {
	router := gin.New()
	router.GET("/error", func(c *gin.Context) {
		AbortWithError(c, http.StatusBadRequest, "Test error")
	})

	req := httptest.NewRequest(http.MethodGet, "/error", nil)
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected status %d, got %d", http.StatusBadRequest, w.Code)
	}
}
