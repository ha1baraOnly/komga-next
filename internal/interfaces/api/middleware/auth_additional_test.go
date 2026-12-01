package middleware

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/security/session"
	"github.com/stretchr/testify/mock"
)

type mockAuthActivityRepo struct {
	created []*model.AuthenticationActivity
}

func (m *mockAuthActivityRepo) Create(_ context.Context, activity *model.AuthenticationActivity) error {
	m.created = append(m.created, activity)
	return nil
}

func (m *mockAuthActivityRepo) FindByUserID(_ context.Context, _ string, _, _ int) ([]*model.AuthenticationActivity, int64, error) {
	return nil, 0, nil
}

func (m *mockAuthActivityRepo) FindLatestByUserID(_ context.Context, _ string) (*model.AuthenticationActivity, error) {
	return nil, nil
}

func (m *mockAuthActivityRepo) FindAll(_ context.Context, _, _ int) ([]*model.AuthenticationActivity, int64, error) {
	return nil, 0, nil
}

func (m *mockAuthActivityRepo) FindRecent(_ context.Context, _ int) ([]*model.AuthenticationActivity, error) {
	return nil, nil
}

func (m *mockAuthActivityRepo) DeleteOlderThan(_ context.Context, _ int) (int64, error) {
	return 0, nil
}

func basicCredentials(email, password string) string {
	return base64.StdEncoding.EncodeToString([]byte(email + ":" + password))
}

func TestAuthenticateBasic(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodGet, "/", nil)

	t.Run("returns empty values when user service is missing", func(t *testing.T) {
		userID, email, roles, authVersion := authenticateBasic(c, AuthConfig{}, basicCredentials("user@example.com", "secret"))
		if userID != "" || email != "" || roles != nil || authVersion != 0 {
			t.Fatalf("expected empty auth result, got userID=%q email=%q roles=%v", userID, email, roles)
		}
	})

	t.Run("returns empty values for invalid base64", func(t *testing.T) {
		userID, email, roles, authVersion := authenticateBasic(c, AuthConfig{UserService: new(MockUserService)}, "***")
		if userID != "" || email != "" || roles != nil || authVersion != 0 {
			t.Fatalf("expected empty auth result, got userID=%q email=%q roles=%v", userID, email, roles)
		}
	})

	t.Run("returns empty values for malformed credentials", func(t *testing.T) {
		encoded := base64.StdEncoding.EncodeToString([]byte("user@example.com"))
		userID, email, roles, authVersion := authenticateBasic(c, AuthConfig{UserService: new(MockUserService)}, encoded)
		if userID != "" || email != "" || roles != nil || authVersion != 0 {
			t.Fatalf("expected empty auth result, got userID=%q email=%q roles=%v", userID, email, roles)
		}
	})

	t.Run("returns empty values when authentication fails", func(t *testing.T) {
		mockUserService := new(MockUserService)
		mockUserService.On("Authenticate", mock.Anything, "user@example.com", "bad").Return(nil, errors.New("bad credentials")).Once()

		userID, email, roles, authVersion := authenticateBasic(c, AuthConfig{UserService: mockUserService}, basicCredentials("user@example.com", "bad"))
		if userID != "" || email != "" || roles != nil || authVersion != 0 {
			t.Fatalf("expected empty auth result, got userID=%q email=%q roles=%v", userID, email, roles)
		}
		mockUserService.AssertExpectations(t)
	})

	t.Run("returns user identity for valid basic auth", func(t *testing.T) {
		mockUser := &model.KomgaUser{
			ID:          "u-1",
			Email:       "user@example.com",
			Roles:       []model.UserRole{"ADMIN", "USER"},
			AuthVersion: 7,
		}
		mockUserService := new(MockUserService)
		mockUserService.On("Authenticate", mock.Anything, "user@example.com", "secret").Return(mockUser, nil).Once()

		userID, email, roles, authVersion := authenticateBasic(c, AuthConfig{UserService: mockUserService}, basicCredentials("user@example.com", "secret"))
		if userID != "u-1" {
			t.Fatalf("expected userID u-1, got %q", userID)
		}
		if email != "user@example.com" {
			t.Fatalf("expected email user@example.com, got %q", email)
		}
		if len(roles) != 2 || roles[0] != "ADMIN" || roles[1] != "USER" {
			t.Fatalf("unexpected roles: %v", roles)
		}
		if authVersion != 7 {
			t.Fatalf("auth version=%d want 7", authVersion)
		}
		mockUserService.AssertExpectations(t)
	})
}

func TestAuthMiddleware_BasicAuth_SetsCookiesHeaderAndActivity(t *testing.T) {
	jwtService := newTestJWTService()
	mockUserService := new(MockUserService)
	activityRepo := &mockAuthActivityRepo{}
	mockUser := &model.KomgaUser{
		ID:    "basic-user",
		Email: "basic@example.com",
		Roles: []model.UserRole{"ADMIN"},
	}
	mockUserService.On("Authenticate", mock.Anything, "basic@example.com", "secret").Return(mockUser, nil).Once()

	router := gin.New()
	router.Use(AuthMiddleware(AuthConfig{
		JWTService:       jwtService,
		UserService:      mockUserService,
		AuthActivityRepo: activityRepo,
	}))
	router.GET("/protected", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"user_id":    GetUserID(c),
			"user_email": GetUserEmail(c),
			"is_admin":   IsAdmin(c),
		})
	})

	req := httptest.NewRequest(http.MethodGet, "/protected?remember-me=true", nil)
	req.Header.Set("Authorization", "Basic "+basicCredentials("basic@example.com", "secret"))
	req.Header.Set("X-Auth-Token", "")
	req.Header.Set("User-Agent", "middleware-test")
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, w.Code)
	}
	if got := w.Header().Get("X-Auth-Token"); got == "" {
		t.Fatal("expected X-Auth-Token response header")
	}

	result := w.Result()
	var hasSessionCookie, hasRememberMeCookie bool
	for _, cookie := range result.Cookies() {
		if cookie.Name == "KOMGA-SESSION" && cookie.Value != "" {
			hasSessionCookie = true
		}
		if cookie.Name == "komga-remember-me" && cookie.Value != "" {
			hasRememberMeCookie = true
		}
	}
	if !hasSessionCookie {
		t.Fatal("expected KOMGA-SESSION cookie to be set")
	}
	if !hasRememberMeCookie {
		t.Fatal("expected komga-remember-me cookie to be set")
	}

	if len(activityRepo.created) != 1 {
		t.Fatalf("expected one auth activity record, got %d", len(activityRepo.created))
	}
	if activityRepo.created[0].UserID == nil || *activityRepo.created[0].UserID != "basic-user" {
		t.Fatalf("unexpected activity user id: %+v", activityRepo.created[0].UserID)
	}

	var payload map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &payload); err != nil {
		t.Fatalf("failed to decode response body: %v", err)
	}
	if payload["user_email"] != "basic@example.com" {
		t.Fatalf("expected user email basic@example.com, got %v", payload["user_email"])
	}
	if payload["is_admin"] != true {
		t.Fatalf("expected is_admin=true, got %v", payload["is_admin"])
	}

	mockUserService.AssertExpectations(t)
}

func TestAuthMiddleware_BasicAuth_UsesCustomSessionConfig(t *testing.T) {
	jwtService := newTestJWTService()
	mockUserService := new(MockUserService)
	mockUser := &model.KomgaUser{
		ID:    "custom-session-user",
		Email: "custom@example.com",
		Roles: []model.UserRole{"USER"},
	}
	mockUserService.On("Authenticate", mock.Anything, "custom@example.com", "secret").Return(mockUser, nil).Once()

	customSessionConfig := &session.Config{
		CookieName: "CUSTOM-SESSION",
		HeaderName: "X-CUSTOM-TOKEN",
		MaxAge:     time.Hour,
		Secure:     true,
		HttpOnly:   true,
		SameSite:   http.SameSiteStrictMode,
		Domain:     "example.com",
		Path:       "/api",
	}

	router := gin.New()
	router.Use(AuthMiddleware(AuthConfig{
		JWTService:    jwtService,
		UserService:   mockUserService,
		SessionConfig: customSessionConfig,
	}))
	router.GET("/protected", func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})

	req := httptest.NewRequest(http.MethodGet, "/protected", nil)
	req.Header.Set("Authorization", "Basic "+basicCredentials("custom@example.com", "secret"))
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	if w.Code != http.StatusNoContent {
		t.Fatalf("expected status %d, got %d", http.StatusNoContent, w.Code)
	}
	if got := w.Header().Get("X-CUSTOM-TOKEN"); got != "" {
		t.Fatalf("expected no response header token, got %q", got)
	}

	result := w.Result()
	var hasCustomSession, hasRememberMe bool
	for _, cookie := range result.Cookies() {
		if cookie.Name == "CUSTOM-SESSION" && cookie.Value != "" {
			hasCustomSession = true
		}
		if cookie.Name == "komga-remember-me" {
			hasRememberMe = true
		}
	}
	if !hasCustomSession {
		t.Fatal("expected CUSTOM-SESSION cookie to be set")
	}
	if hasRememberMe {
		t.Fatal("did not expect remember-me cookie when remember-me query is absent")
	}

	mockUserService.AssertExpectations(t)
}

func TestAuthMiddleware_BasicFailureFallsBackToExistingToken(t *testing.T) {
	jwtService := newTestJWTService()
	token, _ := jwtService.GenerateToken("fallback-user", "fallback@example.com", []string{"USER"})

	mockUserService := new(MockUserService)
	mockUserService.On("Authenticate", mock.Anything, "fallback@example.com", "bad").Return(nil, errors.New("bad credentials")).Once()
	mockUserService.On("FindByID", mock.Anything, "fallback-user").Return(&model.KomgaUser{ID: "fallback-user", AuthVersion: 0}, nil).Once()

	router := gin.New()
	router.Use(AuthMiddleware(AuthConfig{
		JWTService:  jwtService,
		UserService: mockUserService,
	}))
	router.GET("/protected", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"user_id": GetUserID(c)})
	})

	req := httptest.NewRequest(http.MethodGet, "/protected", nil)
	req.Header.Set("Authorization", "Basic "+basicCredentials("fallback@example.com", "bad"))
	req.Header.Set("X-Auth-Token", token)
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, w.Code)
	}
	if !strings.Contains(w.Body.String(), "fallback-user") {
		t.Fatalf("expected response to include fallback user id, body=%q", w.Body.String())
	}

	mockUserService.AssertExpectations(t)
}

func TestAuthMiddleware_UsesCookieTokenFallback(t *testing.T) {
	jwtService := newTestJWTService()
	token, _ := jwtService.GenerateToken("cookie-user", "cookie@example.com", []string{"USER"})

	router := gin.New()
	router.Use(AuthMiddleware(AuthConfig{JWTService: jwtService}))
	router.GET("/protected", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"user_id": GetUserID(c)})
	})

	req := httptest.NewRequest(http.MethodGet, "/protected", nil)
	req.AddCookie(&http.Cookie{Name: "KOMGA-SESSION", Value: token})
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, w.Code)
	}
	if !strings.Contains(w.Body.String(), "cookie-user") {
		t.Fatalf("expected response to include cookie user id, body=%q", w.Body.String())
	}
}

func TestUserContextHelpers_DefaultValues(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())

	if got := GetUserID(c); got != "" {
		t.Fatalf("expected empty user id, got %q", got)
	}
	if got := GetUserEmail(c); got != "" {
		t.Fatalf("expected empty user email, got %q", got)
	}
	if got := GetUserRoles(c); got != nil {
		t.Fatalf("expected nil roles, got %v", got)
	}
	if IsAdmin(c) {
		t.Fatal("expected IsAdmin to be false when no roles are present")
	}
}

func TestRoleMiddlewares_ComplementaryBranches(t *testing.T) {
	t.Run("RequireRole allows request when role is present", func(t *testing.T) {
		router := gin.New()
		router.Use(func(c *gin.Context) {
			c.Set("user_roles", []string{"ADMIN"})
			c.Next()
		})
		router.GET("/admin", RequireRole("ADMIN"), func(c *gin.Context) {
			c.Status(http.StatusNoContent)
		})

		req := httptest.NewRequest(http.MethodGet, "/admin", nil)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)

		if w.Code != http.StatusNoContent {
			t.Fatalf("expected status %d, got %d", http.StatusNoContent, w.Code)
		}
	})

	t.Run("RequireAnyRole blocks request when no role matches", func(t *testing.T) {
		router := gin.New()
		router.Use(func(c *gin.Context) {
			c.Set("user_roles", []string{"USER"})
			c.Next()
		})
		router.GET("/admin", RequireAnyRole("ADMIN", "LIBRARIAN"), func(c *gin.Context) {
			c.Status(http.StatusNoContent)
		})

		req := httptest.NewRequest(http.MethodGet, "/admin", nil)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)

		if w.Code != http.StatusForbidden {
			t.Fatalf("expected status %d, got %d", http.StatusForbidden, w.Code)
		}
	})
}
