package handler

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/sse"
)

type stubClaimUserService struct {
	countFn func(ctx context.Context) (int64, error)
}

func (s *stubClaimUserService) Create(ctx context.Context, email, password string, roles []model.UserRole) (*model.KomgaUser, error) {
	return nil, nil
}

func (s *stubClaimUserService) Update(ctx context.Context, user *model.KomgaUser) error {
	return nil
}

func (s *stubClaimUserService) Delete(ctx context.Context, id string) error {
	return nil
}

func (s *stubClaimUserService) FindByID(ctx context.Context, id string) (*model.KomgaUser, error) {
	return nil, nil
}

func (s *stubClaimUserService) FindByEmail(ctx context.Context, email string) (*model.KomgaUser, error) {
	return nil, nil
}

func (s *stubClaimUserService) FindAll(ctx context.Context) ([]*model.KomgaUser, error) {
	return nil, nil
}

func (s *stubClaimUserService) Authenticate(ctx context.Context, email, password string) (*model.KomgaUser, error) {
	return nil, nil
}

func (s *stubClaimUserService) ChangePassword(ctx context.Context, userID, oldPassword, newPassword string) error {
	return nil
}

func (s *stubClaimUserService) SetPassword(ctx context.Context, userID, newPassword string) error {
	return nil
}

func (s *stubClaimUserService) Count(ctx context.Context) (int64, error) {
	if s.countFn != nil {
		return s.countFn(ctx)
	}
	return 0, nil
}

func (s *stubClaimUserService) CreateApiKey(ctx context.Context, userID, comment string) (*model.ApiKey, error) {
	return nil, nil
}

func (s *stubClaimUserService) DeleteApiKey(ctx context.Context, apiKeyID string) error {
	return nil
}

func (s *stubClaimUserService) GetApiKeys(ctx context.Context, userID string) ([]*model.ApiKey, error) {
	return nil, nil
}

func (s *stubClaimUserService) AuthenticateByApiKey(ctx context.Context, apiKey string) (*model.KomgaUser, error) {
	return nil, nil
}

func TestHealthAndClaimInfoHandlers_ReadPaths(t *testing.T) {
	gin.SetMode(gin.TestMode)

	oldVersion, oldCommit, oldBranch, oldBuild := Version, GitCommit, GitBranch, BuildTime
	t.Cleanup(func() {
		Version, GitCommit, GitBranch, BuildTime = oldVersion, oldCommit, oldBranch, oldBuild
	})
	Version = "1.2.3"
	GitCommit = "abc123"
	GitBranch = "main"
	BuildTime = "2026-02-14T10:00:00Z"

	router := gin.New()
	healthHandler := NewHealthHandler()
	healthHandler.RegisterRoutes(router)

	successClaim := NewClaimInfoHandler(&stubClaimUserService{countFn: func(ctx context.Context) (int64, error) {
		return 2, nil
	}})
	router.GET("/claim/success", successClaim.ClaimStatus)

	errorClaim := NewClaimInfoHandler(&stubClaimUserService{countFn: func(ctx context.Context) (int64, error) {
		return 0, errors.New("count failed")
	}})
	router.GET("/claim/error", errorClaim.ClaimStatus)

	successClaim.RegisterRoutes(router.Group("/api/v1"))

	tests := []struct {
		name       string
		path       string
		wantStatus int
		contains   string
	}{
		{name: "health endpoint", path: "/health", wantStatus: http.StatusOK, contains: "\"status\":\"UP\""},
		{name: "actuator health endpoint", path: "/actuator/health", wantStatus: http.StatusOK, contains: "\"status\":\"UP\""},
		{name: "actuator info endpoint", path: "/actuator/info", wantStatus: http.StatusOK, contains: "\"version\":\"1.2.3\""},
		{name: "claim status route registration", path: "/api/v1/claim-status", wantStatus: http.StatusOK, contains: "\"isClaimed\":true"},
		{name: "claim success", path: "/claim/success", wantStatus: http.StatusOK, contains: "\"isClaimed\":true"},
		{name: "claim error", path: "/claim/error", wantStatus: http.StatusInternalServerError, contains: "count failed"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tt.path, nil)
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)

			if w.Code != tt.wantStatus {
				t.Fatalf("expected status %d, got %d", tt.wantStatus, w.Code)
			}
			if tt.contains != "" && !strings.Contains(w.Body.String(), tt.contains) {
				t.Fatalf("expected response body to contain %q, got %q", tt.contains, w.Body.String())
			}
		})
	}
}

func TestStreamHandler_WritesPayload(t *testing.T) {
	gin.SetMode(gin.TestMode)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/stream", nil)

	StreamHandler(strings.NewReader("payload"), "text/plain", c)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, w.Code)
	}
	if got := w.Header().Get("Content-Type"); got != "text/plain" {
		t.Fatalf("expected content type text/plain, got %q", got)
	}
	if w.Body.String() != "payload" {
		t.Fatalf("expected body payload, got %q", w.Body.String())
	}
}

func TestSSEHandler_Stream_ConnectAndBroadcast(t *testing.T) {
	gin.SetMode(gin.TestMode)

	broker := sse.NewBroker()
	go broker.Run()

	h := NewSSEHandler(broker)
	router := gin.New()
	h.RegisterRoutes(router.Group(""))

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	req := httptest.NewRequest(http.MethodGet, "/sse/v1/events", nil).WithContext(ctx)
	w := httptest.NewRecorder()

	done := make(chan struct{})
	go func() {
		router.ServeHTTP(w, req)
		close(done)
	}()

	deadline := time.Now().Add(1 * time.Second)
	for broker.ClientCount() == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if broker.ClientCount() == 0 {
		t.Fatal("expected client to register with SSE broker")
	}

	broker.Broadcast(sse.NewEvent("BookChanged", gin.H{"id": "book-1"}))
	time.Sleep(20 * time.Millisecond)
	cancel()

	select {
	case <-done:
	case <-time.After(1 * time.Second):
		t.Fatal("stream handler did not return after request context cancellation")
	}

	body := w.Body.String()
	if !strings.Contains(body, "event: connected") {
		t.Fatalf("expected SSE response to include initial connected event, got %q", body)
	}
	if !strings.Contains(body, "event: BookChanged") {
		t.Fatalf("expected SSE response to include broadcast event, got %q", body)
	}
}
