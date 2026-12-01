package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/stretchr/testify/mock"
)

func TestInjectAPIKeyFromPathParam_AuthenticatesKoboStyleRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)

	mockUserService := &MockUserService{}
	mockUserService.On("AuthenticateByApiKey", mock.Anything, "path-api-key").Return(&model.KomgaUser{
		ID:    "user-1",
		Email: "reader@example.com",
		Roles: []model.UserRole{model.UserRoleKoboSync},
	}, nil).Once()

	router := gin.New()
	router.Use(InjectAPIKeyFromPathParam("authToken"))
	router.Use(AuthMiddleware(AuthConfig{UserService: mockUserService}))
	router.GET("/kobo/:authToken/v1/initialization", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"user_id": GetUserID(c)})
	})

	req := httptest.NewRequest(http.MethodGet, "/kobo/path-api-key/v1/initialization", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", w.Code)
	}
	if body := w.Body.String(); body != "{\"user_id\":\"user-1\"}" {
		t.Fatalf("unexpected body: %s", body)
	}

	mockUserService.AssertExpectations(t)
}

func TestInjectAPIKeyFromHeader_AuthenticatesKoreaderStyleRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)

	mockUserService := &MockUserService{}
	mockUserService.On("AuthenticateByApiKey", mock.Anything, "koreader-api-key").Return(&model.KomgaUser{
		ID:    "user-koreader",
		Email: "[EMAIL]",
		Roles: []model.UserRole{model.UserRoleKoreaderSync},
	}, nil).Once()

	router := gin.New()
	router.Use(InjectAPIKeyFromHeader("X-Auth-User"))
	router.Use(AuthMiddleware(AuthConfig{UserService: mockUserService}))
	router.GET("/koreader/users/auth", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"user_id": GetUserID(c)})
	})

	req := httptest.NewRequest(http.MethodGet, "/koreader/users/auth", nil)
	req.Header.Set("X-Auth-User", "koreader-api-key")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", w.Code)
	}
	if body := w.Body.String(); body != "{\"user_id\":\"user-koreader\"}" {
		t.Fatalf("unexpected body: %s", body)
	}

	mockUserService.AssertExpectations(t)
}

func TestInjectAPIKeyFromHeader_DoesNotOverrideExplicitAPIKey(t *testing.T) {
	gin.SetMode(gin.TestMode)

	mockUserService := &MockUserService{}
	mockUserService.On("AuthenticateByApiKey", mock.Anything, "explicit-api-key").Return(&model.KomgaUser{
		ID:    "user-explicit",
		Email: "[EMAIL]",
		Roles: []model.UserRole{model.UserRoleKoreaderSync},
	}, nil).Once()

	router := gin.New()
	router.Use(InjectAPIKeyFromHeader("X-Auth-User"))
	router.Use(AuthMiddleware(AuthConfig{UserService: mockUserService}))
	router.GET("/koreader/users/auth", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"user_id": GetUserID(c)})
	})

	req := httptest.NewRequest(http.MethodGet, "/koreader/users/auth", nil)
	req.Header.Set("X-Auth-User", "koreader-api-key")
	req.Header.Set("X-API-Key", "explicit-api-key")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", w.Code)
	}
	if body := w.Body.String(); body != "{\"user_id\":\"user-explicit\"}" {
		t.Fatalf("unexpected body: %s", body)
	}

	mockUserService.AssertExpectations(t)
}

func TestInjectAPIKeyFromPathParam_DoesNotOverrideExplicitHeader(t *testing.T) {
	gin.SetMode(gin.TestMode)

	mockUserService := &MockUserService{}
	mockUserService.On("AuthenticateByApiKey", mock.Anything, "header-api-key").Return(&model.KomgaUser{
		ID:    "user-2",
		Email: "reader@example.com",
		Roles: []model.UserRole{model.UserRoleKoboSync},
	}, nil).Once()

	router := gin.New()
	router.Use(InjectAPIKeyFromPathParam("authToken"))
	router.Use(AuthMiddleware(AuthConfig{UserService: mockUserService}))
	router.GET("/kobo/:authToken/v1/initialization", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"user_id": GetUserID(c)})
	})

	req := httptest.NewRequest(http.MethodGet, "/kobo/path-api-key/v1/initialization", nil)
	req.Header.Set("X-API-Key", "header-api-key")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", w.Code)
	}
	if body := w.Body.String(); body != "{\"user_id\":\"user-2\"}" {
		t.Fatalf("unexpected body: %s", body)
	}

	mockUserService.AssertExpectations(t)
}
