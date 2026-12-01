package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/domain/service"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/middleware"
)

func TestAbortTransientBookError(t *testing.T) {
	tests := []struct {
		name    string
		err     error
		status  int
		message string
	}{
		{"capacity", repository.ErrTransientCacheCapacity, http.StatusServiceUnavailable, "TRANSIENT_CACHE_CAPACITY"},
		{"stopped", repository.ErrTransientCacheStopped, http.StatusServiceUnavailable, "Transient book cache unavailable"},
		{"changed", repository.ErrTransientFileChanged, http.StatusConflict, "Transient book changed; scan again"},
		{"stale", repository.ErrTransientLeaseStale, http.StatusConflict, "Transient book changed; scan again"},
		{"missing", service.ErrTransientBookNotFound, http.StatusNotFound, "Transient book not found"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			ctx, _ := gin.CreateTestContext(recorder)
			ctx.Request = httptest.NewRequest(http.MethodGet, "/api/v1/transient-books/id", nil)
			if !abortTransientBookError(ctx, fmt.Errorf("wrapped: %w", tc.err)) {
				t.Fatal("expected handled error")
			}
			if recorder.Code != tc.status {
				t.Fatalf("status = %d, want %d", recorder.Code, tc.status)
			}
			var response middleware.ErrorResponse
			if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
				t.Fatal(err)
			}
			if response.Message != tc.message {
				t.Fatalf("message = %q, want %q", response.Message, tc.message)
			}
		})
	}

	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	if abortTransientBookError(ctx, errors.New("unrelated")) {
		t.Fatal("unexpectedly handled unrelated error")
	}
}
