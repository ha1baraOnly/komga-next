package middleware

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
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/security"
	"github.com/stretchr/testify/mock"
)

// MockUserService 模拟用户服务
type MockUserService struct {
	mock.Mock
}

func (m *MockUserService) Create(ctx context.Context, email, password string, roles []model.UserRole) (*model.KomgaUser, error) {
	args := m.Called(ctx, email, password, roles)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.KomgaUser), args.Error(1)
}

func (m *MockUserService) Update(ctx context.Context, user *model.KomgaUser) error {
	args := m.Called(ctx, user)
	return args.Error(0)
}

func (m *MockUserService) Delete(ctx context.Context, id string) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

func (m *MockUserService) FindByID(ctx context.Context, id string) (*model.KomgaUser, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.KomgaUser), args.Error(1)
}

func (m *MockUserService) FindByEmail(ctx context.Context, email string) (*model.KomgaUser, error) {
	args := m.Called(ctx, email)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.KomgaUser), args.Error(1)
}

func (m *MockUserService) FindAll(ctx context.Context) ([]*model.KomgaUser, error) {
	args := m.Called(ctx)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*model.KomgaUser), args.Error(1)
}

func (m *MockUserService) Authenticate(ctx context.Context, email, password string) (*model.KomgaUser, error) {
	args := m.Called(ctx, email, password)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.KomgaUser), args.Error(1)
}

func (m *MockUserService) ChangePassword(ctx context.Context, userID, oldPassword, newPassword string) error {
	args := m.Called(ctx, userID, oldPassword, newPassword)
	return args.Error(0)
}

func (m *MockUserService) SetPassword(ctx context.Context, userID, newPassword string) error {
	args := m.Called(ctx, userID, newPassword)
	return args.Error(0)
}

func (m *MockUserService) Count(ctx context.Context) (int64, error) {
	args := m.Called(ctx)
	return args.Get(0).(int64), args.Error(1)
}

func (m *MockUserService) CreateApiKey(ctx context.Context, userID, comment string) (*model.ApiKey, error) {
	args := m.Called(ctx, userID, comment)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.ApiKey), args.Error(1)
}

func (m *MockUserService) DeleteApiKey(ctx context.Context, apiKeyID string) error {
	args := m.Called(ctx, apiKeyID)
	return args.Error(0)
}

func (m *MockUserService) GetApiKeys(ctx context.Context, userID string) ([]*model.ApiKey, error) {
	args := m.Called(ctx, userID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*model.ApiKey), args.Error(1)
}

func (m *MockUserService) AuthenticateByApiKey(ctx context.Context, apiKey string) (*model.KomgaUser, error) {
	args := m.Called(ctx, apiKey)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.KomgaUser), args.Error(1)
}

func newTestJWTService() *security.JWTService {
	return security.NewJWTService(security.JWTConfig{
		Secret:     "test-secret-key",
		Expiration: time.Hour,
		Issuer:     "test",
	})
}

func TestAuthMiddleware_RejectsRevokedAuthVersion(t *testing.T) {
	jwtService := newTestJWTService()
	userService := new(MockUserService)
	userService.On("FindByID", mock.Anything, "versioned-user").Return(&model.KomgaUser{ID: "versioned-user", AuthVersion: 3}, nil).Twice()

	router := gin.New()
	router.Use(AuthMiddleware(AuthConfig{JWTService: jwtService, UserService: userService}))
	router.GET("/protected", func(c *gin.Context) { c.Status(http.StatusNoContent) })

	for _, tc := range []struct {
		name    string
		version int
		want    int
	}{
		{name: "current token", version: 3, want: http.StatusNoContent},
		{name: "revoked token", version: 2, want: http.StatusUnauthorized},
	} {
		t.Run(tc.name, func(t *testing.T) {
			token, err := jwtService.GenerateTokenWithVersion("versioned-user", "user@example.com", []string{"USER"}, tc.version)
			if err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest(http.MethodGet, "/protected", nil)
			req.Header.Set("Authorization", "Bearer "+token)
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)
			if w.Code != tc.want {
				t.Fatalf("status=%d want=%d", w.Code, tc.want)
			}
		})
	}
	userService.AssertExpectations(t)
}

func TestAuthMiddleware_ValidToken(t *testing.T) {
	jwtService := newTestJWTService()
	token, _ := jwtService.GenerateToken("user123", "test@example.com", []string{"ADMIN"})

	router := gin.New()
	router.Use(AuthMiddleware(AuthConfig{
		JWTService: jwtService,
	}))
	router.GET("/protected", func(c *gin.Context) {
		userID := GetUserID(c)
		c.JSON(http.StatusOK, gin.H{"user_id": userID})
	})

	req := httptest.NewRequest(http.MethodGet, "/protected", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status %d, got %d", http.StatusOK, w.Code)
	}
}

func TestAuthMiddleware_MissingToken(t *testing.T) {
	jwtService := newTestJWTService()

	router := gin.New()
	router.Use(AuthMiddleware(AuthConfig{
		JWTService: jwtService,
	}))
	router.GET("/protected", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"message": "ok"})
	})

	req := httptest.NewRequest(http.MethodGet, "/protected", nil)
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("Expected status %d, got %d", http.StatusUnauthorized, w.Code)
	}
}

func TestAuthMiddleware_InvalidToken(t *testing.T) {
	jwtService := newTestJWTService()

	router := gin.New()
	router.Use(AuthMiddleware(AuthConfig{
		JWTService: jwtService,
	}))
	router.GET("/protected", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"message": "ok"})
	})

	req := httptest.NewRequest(http.MethodGet, "/protected", nil)
	req.Header.Set("Authorization", "Bearer invalid-token")
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("Expected status %d, got %d", http.StatusUnauthorized, w.Code)
	}
}

func TestAuthMiddleware_SkipPaths(t *testing.T) {
	jwtService := newTestJWTService()

	router := gin.New()
	router.Use(AuthMiddleware(AuthConfig{
		JWTService: jwtService,
		SkipPaths:  []string{"/public"},
	}))
	router.GET("/public", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"message": "ok"})
	})

	req := httptest.NewRequest(http.MethodGet, "/public", nil)
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	// 跳过的路径不需要认证
	if w.Code != http.StatusOK {
		t.Errorf("Expected status %d, got %d", http.StatusOK, w.Code)
	}
}

func TestAuthMiddleware_SkipPrefixes(t *testing.T) {
	jwtService := newTestJWTService()

	router := gin.New()
	router.Use(AuthMiddleware(AuthConfig{
		JWTService:   jwtService,
		SkipPrefixes: []string{"/api/public"},
	}))
	router.GET("/api/public/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "healthy"})
	})

	req := httptest.NewRequest(http.MethodGet, "/api/public/health", nil)
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status %d, got %d", http.StatusOK, w.Code)
	}
}

func TestGetUserID(t *testing.T) {
	jwtService := newTestJWTService()
	token, _ := jwtService.GenerateToken("user456", "test@example.com", []string{})

	router := gin.New()
	router.Use(AuthMiddleware(AuthConfig{
		JWTService: jwtService,
	}))
	router.GET("/me", func(c *gin.Context) {
		userID := GetUserID(c)
		if userID != "user456" {
			t.Errorf("GetUserID() = %s, want user456", userID)
		}
		c.JSON(http.StatusOK, gin.H{"user_id": userID})
	})

	req := httptest.NewRequest(http.MethodGet, "/me", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)
}

func TestHasRole(t *testing.T) {
	jwtService := newTestJWTService()
	token, _ := jwtService.GenerateToken("user123", "test@example.com", []string{"ADMIN", "USER"})

	router := gin.New()
	router.Use(AuthMiddleware(AuthConfig{
		JWTService: jwtService,
	}))
	router.GET("/check-role", func(c *gin.Context) {
		hasAdmin := HasRole(c, "ADMIN")
		hasUser := HasRole(c, "USER")
		hasGuest := HasRole(c, "GUEST")

		if !hasAdmin {
			t.Error("HasRole(ADMIN) should return true")
		}
		if !hasUser {
			t.Error("HasRole(USER) should return true")
		}
		if hasGuest {
			t.Error("HasRole(GUEST) should return false")
		}

		c.JSON(http.StatusOK, gin.H{"ok": true})
	})

	req := httptest.NewRequest(http.MethodGet, "/check-role", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)
}

func TestRequireRole(t *testing.T) {
	jwtService := newTestJWTService()
	token, _ := jwtService.GenerateToken("user123", "test@example.com", []string{"USER"})

	router := gin.New()
	router.Use(AuthMiddleware(AuthConfig{
		JWTService: jwtService,
	}))
	router.GET("/admin", RequireRole("ADMIN"), func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"message": "admin only"})
	})

	req := httptest.NewRequest(http.MethodGet, "/admin", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	// 用户没有 ADMIN 角色，应该返回 403
	if w.Code != http.StatusForbidden {
		t.Errorf("Expected status %d, got %d", http.StatusForbidden, w.Code)
	}
}

func TestRequireAnyRole(t *testing.T) {
	jwtService := newTestJWTService()
	token, _ := jwtService.GenerateToken("user123", "test@example.com", []string{"USER"})

	router := gin.New()
	router.Use(AuthMiddleware(AuthConfig{
		JWTService: jwtService,
	}))
	router.GET("/any-role", RequireAnyRole("ADMIN", "USER"), func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"message": "ok"})
	})

	req := httptest.NewRequest(http.MethodGet, "/any-role", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	// 用户有 USER 角色，应该成功
	if w.Code != http.StatusOK {
		t.Errorf("Expected status %d, got %d", http.StatusOK, w.Code)
	}
}

func TestAuthMiddleware_ApiKey_Header(t *testing.T) {
	mockUser := &model.KomgaUser{
		ID:    "user123",
		Email: "test@example.com",
		Roles: []model.UserRole{"ADMIN"},
	}

	mockUserService := new(MockUserService)
	mockUserService.On("AuthenticateByApiKey", mock.Anything, "valid-api-key").Return(mockUser, nil)

	router := gin.New()
	router.Use(AuthMiddleware(AuthConfig{
		UserService: mockUserService,
	}))
	router.GET("/protected", func(c *gin.Context) {
		userID := GetUserID(c)
		c.JSON(http.StatusOK, gin.H{"user_id": userID})
	})

	req := httptest.NewRequest(http.MethodGet, "/protected", nil)
	req.Header.Set("X-API-Key", "valid-api-key")
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status %d, got %d", http.StatusOK, w.Code)
	}
}

func TestAuthMiddleware_ApiKey_Header_Invalid(t *testing.T) {
	mockUserService := new(MockUserService)
	mockUserService.On("AuthenticateByApiKey", mock.Anything, "invalid-api-key").Return(nil, errors.New("invalid key"))

	router := gin.New()
	router.Use(AuthMiddleware(AuthConfig{
		UserService: mockUserService,
		JWTService:  newTestJWTService(), // Provide generic JWT service for token fallback check
	}))
	router.GET("/protected", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"message": "ok"})
	})

	req := httptest.NewRequest(http.MethodGet, "/protected", nil)
	req.Header.Set("X-API-Key", "invalid-api-key")
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("Expected status %d, got %d", http.StatusUnauthorized, w.Code)
	}
}

func TestAuthMiddleware_ApiKey_QueryParamRejected(t *testing.T) {
	mockUserService := new(MockUserService)
	// Query ?apikey= must not trigger AuthenticateByApiKey.
	mockUserService.On("AuthenticateByApiKey", mock.Anything, mock.Anything).
		Return(nil, errors.New("should not authenticate via query apikey")).Maybe()

	router := gin.New()
	router.Use(AuthMiddleware(AuthConfig{
		UserService: mockUserService,
		JWTService:  newTestJWTService(),
	}))
	router.GET("/protected", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"user_id": GetUserID(c)})
	})

	req := httptest.NewRequest(http.MethodGet, "/protected?apikey=valid-api-key", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Fatalf("Expected status %d for query apikey, got %d body=%s", http.StatusUnauthorized, w.Code, w.Body.String())
	}
	mockUserService.AssertNotCalled(t, "AuthenticateByApiKey", mock.Anything, "valid-api-key")
}

func TestOptionalAuthMiddleware_AllowsAnonymous(t *testing.T) {
	jwtService := newTestJWTService()

	router := gin.New()
	router.Use(OptionalAuthMiddleware(AuthConfig{JWTService: jwtService}))
	router.GET("/optional", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"user_id": GetUserID(c)})
	})

	req := httptest.NewRequest(http.MethodGet, "/optional", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("Expected status %d, got %d", http.StatusOK, w.Code)
	}
}

func TestOptionalAuthMiddleware_ValidSessionCookieSetsContext(t *testing.T) {
	jwtService := newTestJWTService()
	token, _ := jwtService.GenerateToken("user789", "test@example.com", []string{"ADMIN"})

	router := gin.New()
	router.Use(OptionalAuthMiddleware(AuthConfig{JWTService: jwtService}))
	router.GET("/optional", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"user_id": GetUserID(c)})
	})

	req := httptest.NewRequest(http.MethodGet, "/optional", nil)
	req.AddCookie(&http.Cookie{Name: "KOMGA-SESSION", Value: token})
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("Expected status %d, got %d", http.StatusOK, w.Code)
	}
	if body := w.Body.String(); !strings.Contains(body, "user789") {
		t.Fatalf("expected authenticated user_id in body, got %s", body)
	}
}

func TestOptionalAuthMiddleware_InvalidTokenFallsBackToAnonymous(t *testing.T) {
	jwtService := newTestJWTService()

	router := gin.New()
	router.Use(OptionalAuthMiddleware(AuthConfig{JWTService: jwtService}))
	router.GET("/optional", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"user_id": GetUserID(c)})
	})

	req := httptest.NewRequest(http.MethodGet, "/optional", nil)
	req.Header.Set("Authorization", "Bearer invalid-token")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("Expected status %d, got %d", http.StatusOK, w.Code)
	}
	if body := w.Body.String(); strings.Contains(body, "\"user_id\":\"user") {
		t.Fatalf("expected anonymous response body, got %s", body)
	}
}
