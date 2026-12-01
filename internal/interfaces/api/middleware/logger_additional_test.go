package middleware

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

func TestLoggerMiddleware_AdditionalBranches(t *testing.T) {
	Logger = zap.NewNop()

	tests := []struct {
		name   string
		status int
		addErr bool
	}{
		{name: "server error branch", status: http.StatusInternalServerError},
		{name: "unauthorized branch", status: http.StatusUnauthorized},
		{name: "client error branch", status: http.StatusBadRequest},
		{name: "request with gin errors", status: http.StatusOK, addErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			router := gin.New()
			router.Use(LoggerMiddleware())
			router.GET("/test", func(c *gin.Context) {
				if tt.addErr {
					_ = c.Error(errors.New("handler error"))
				}
				c.Status(tt.status)
			})

			req := httptest.NewRequest(http.MethodGet, "/test", nil)
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)

			if w.Code != tt.status {
				t.Fatalf("expected status %d, got %d", tt.status, w.Code)
			}
		})
	}
}

func TestAbortWithErrorDetails(t *testing.T) {
	router := gin.New()
	router.GET("/error", func(c *gin.Context) {
		AbortWithErrorDetails(c, http.StatusUnprocessableEntity, "Validation failed", gin.H{
			"field": "email",
		})
	})

	req := httptest.NewRequest(http.MethodGet, "/error", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected status %d, got %d", http.StatusUnprocessableEntity, w.Code)
	}

	var resp ErrorResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to decode error response: %v", err)
	}
	if resp.Message != "Validation failed" {
		t.Fatalf("expected message Validation failed, got %q", resp.Message)
	}
	if resp.Details == nil {
		t.Fatal("expected details field to be populated")
	}
}
