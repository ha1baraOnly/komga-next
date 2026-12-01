package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/stretchr/testify/mock"
)

// TestAuthMiddleware_XAuthToken_Session verifies that X-Auth-Token is treated as a session token
// when it is NOT a valid API key using the old logic (which would panic or fail).
func TestAuthMiddleware_XAuthToken_Session(t *testing.T) {
	jwtService := newTestJWTService()
	token, _ := jwtService.GenerateToken("user123", "test@example.com", []string{"USER"})

	// Mock user service that returns "Invalid API Key" if AuthenticateByApiKey is called with the token strings
	// In the NEW logic, AuthMiddleware should NOT even call AuthenticateByApiKey with X-Auth-Token value.
	mockUserService := new(MockUserService)
	mockUserService.On("FindByID", mock.Anything, "user123").Return(&model.KomgaUser{ID: "user123", AuthVersion: 0}, nil).Once()

	// We allow AuthenticateByApiKey to be called, but it shouldn't be with the token.
	// But to be safe and simple, we just set up the mock to panic if it IS called with the token as an API Key,
	// or we just don't expect it.
	// Actually, strict mocking is better.
	// mockUserService.On("AuthenticateByApiKey", mock.Anything, token).Return(nil, errors.New("should not be called"))

	router := gin.New()
	router.Use(AuthMiddleware(AuthConfig{
		JWTService:  jwtService,
		UserService: mockUserService,
	}))
	router.GET("/protected", func(c *gin.Context) {
		userID := GetUserID(c)
		c.JSON(http.StatusOK, gin.H{"user_id": userID})
	})

	req := httptest.NewRequest(http.MethodGet, "/protected", nil)
	// Use X-Auth-Token header with a valid JWT
	req.Header.Set("X-Auth-Token", token)
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status %d, got %d", http.StatusOK, w.Code)
	}
}

func TestAuthMiddleware_InvalidApiKey_NoPanic(t *testing.T) {
	mockUserService := new(MockUserService)
	// mock panic fix behavior: return error instead of panic
	mockUserService.On("AuthenticateByApiKey", mock.Anything, "invalid-key").Return(nil, model.ErrInvalidApiKey)

	router := gin.New()
	router.Use(AuthMiddleware(AuthConfig{
		UserService: mockUserService,
		JWTService:  newTestJWTService(),
	}))
	router.GET("/protected", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	req := httptest.NewRequest(http.MethodGet, "/protected", nil)
	req.Header.Set("X-API-Key", "invalid-key")
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	// Should be 401, not 500
	if w.Code != http.StatusUnauthorized {
		t.Errorf("Expected status %d, got %d", http.StatusUnauthorized, w.Code)
	}
}
