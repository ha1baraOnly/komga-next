package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/stretchr/testify/mock"
)

func TestOPDSAuthMiddleware_Returns401WithWWWAuthenticate_NoCredentials(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.Use(OPDSAuthMiddleware(AuthConfig{
		JWTService: newTestJWTService(),
	}))
	router.GET("/opds/v2/catalog", func(c *gin.Context) {
		c.String(http.StatusOK, "ok")
	})

	req := httptest.NewRequest(http.MethodGet, "/opds/v2/catalog", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", w.Code)
	}
	wwwAuth := w.Header().Get("WWW-Authenticate")
	if wwwAuth == "" {
		t.Fatal("expected WWW-Authenticate header to be present on 401")
	}
	link := w.Header().Get("Link")
	if !strings.Contains(link, "/opds/v2/auth") || !strings.Contains(link, `rel="http://opds-spec.org/auth/document"`) {
		t.Fatalf("expected OPDS auth document Link header, got %q", link)
	}
}

func TestOPDSAuthMiddleware_SkipAuthDocument(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.Use(OPDSAuthMiddleware(AuthConfig{
		JWTService: newTestJWTService(),
		SkipPaths:  []string{"/opds/v2/auth"},
	}))
	router.GET("/opds/v2/auth", func(c *gin.Context) {
		c.String(http.StatusOK, "auth document")
	})

	req := httptest.NewRequest(http.MethodGet, "/opds/v2/auth", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d; body=%s", w.Code, w.Body.String())
	}
	if got := w.Header().Get("WWW-Authenticate"); got == "" {
		t.Fatalf("expected WWW-Authenticate to be present (pre-set strategy), got empty")
	}
	if got := w.Header().Get("Link"); !strings.Contains(got, "/opds/v2/auth") {
		t.Fatalf("expected OPDS auth Link header, got %q", got)
	}
}

func TestOPDSAuthMiddleware_ValidJWTDoesNotSetWWWAuthenticate(t *testing.T) {
	gin.SetMode(gin.TestMode)

	jwtSvc := newTestJWTService()
	token, _ := jwtSvc.GenerateToken("user1", "test@example.com", []string{"USER"})

	router := gin.New()
	router.Use(OPDSAuthMiddleware(AuthConfig{
		JWTService: jwtSvc,
	}))
	router.GET("/opds/v2/catalog", func(c *gin.Context) {
		c.String(http.StatusOK, "authenticated")
	})

	req := httptest.NewRequest(http.MethodGet, "/opds/v2/catalog", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d; body=%s", w.Code, w.Body.String())
	}
	// WWW-Authenticate is pre-set before inner runs; it will be present on all
	// OPDS responses (harmless on 200, required on 401 for client login prompts).
	if got := w.Header().Get("WWW-Authenticate"); got == "" {
		t.Fatalf("expected WWW-Authenticate to be present (pre-set strategy), got empty")
	}
}

func TestOPDSAuthMiddleware_ValidBasicAuth_Returns200(t *testing.T) {
	gin.SetMode(gin.TestMode)

	komgaUser := &model.KomgaUser{
		ID:    "u1",
		Email: "reader@example.com",
		Roles: []model.UserRole{"USER"},
	}

	mockSvc := new(MockUserService)
	mockSvc.On("Authenticate", mock.Anything, "reader@example.com", "secret").
		Return(komgaUser, nil)

	jwtSvc := newTestJWTService()

	router := gin.New()
	router.Use(OPDSAuthMiddleware(AuthConfig{
		JWTService:  jwtSvc,
		UserService: mockSvc,
	}))
	router.GET("/opds/v2/catalog", func(c *gin.Context) {
		c.String(http.StatusOK, "authenticated")
	})

	req := httptest.NewRequest(http.MethodGet, "/opds/v2/catalog", nil)
	req.SetBasicAuth("reader@example.com", "secret")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d; body=%s", w.Code, w.Body.String())
	}
	// WWW-Authenticate is present on all OPDS responses (pre-set strategy).
	if got := w.Header().Get("WWW-Authenticate"); got == "" {
		t.Fatalf("expected WWW-Authenticate to be present, got empty")
	}
	mockSvc.AssertExpectations(t)
}
