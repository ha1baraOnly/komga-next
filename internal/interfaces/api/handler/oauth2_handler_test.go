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
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/security"
)

type stubOIDCAuthenticator struct {
	providers        []security.OIDCProviderInfo
	authorizationURL string
	authorizationErr error
	identity         *security.OIDCIdentity
	authenticateErr  error

	lastAuthorizationRegistrationID string
	lastAuthorizationRedirectURI    string
	lastAuthenticateRegistrationID  string
	lastAuthenticateRedirectURI     string
}

func (s *stubOIDCAuthenticator) ListProviders() []security.OIDCProviderInfo {
	return s.providers
}

func (s *stubOIDCAuthenticator) AuthorizationURL(ctx context.Context, registrationID, redirectURI string) (string, error) {
	s.lastAuthorizationRegistrationID = registrationID
	s.lastAuthorizationRedirectURI = redirectURI
	if s.authorizationErr != nil {
		return "", s.authorizationErr
	}
	return s.authorizationURL, nil
}

func (s *stubOIDCAuthenticator) Authenticate(ctx context.Context, registrationID, state, code, redirectURI string) (*security.OIDCIdentity, error) {
	s.lastAuthenticateRegistrationID = registrationID
	s.lastAuthenticateRedirectURI = redirectURI
	if s.authenticateErr != nil {
		return nil, s.authenticateErr
	}
	return s.identity, nil
}

func newOAuth2HandlerTestRouter(h *OAuth2Handler) *gin.Engine {
	r := gin.New()
	api := r.Group("/api/v1")
	h.RegisterRoutes(api, r)
	return r
}

func TestOAuth2Handler_GetProviders(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewOAuth2HandlerWithDependencies(
		nil,
		nil,
		&stubOIDCAuthenticator{providers: []security.OIDCProviderInfo{{Name: "Authelia", RegistrationID: "authelia"}}},
		nil,
		false,
		true,
		nil,
	)
	r := newOAuth2HandlerTestRouter(h)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/oauth2/providers", nil)
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), `"registrationId":"authelia"`) {
		t.Fatalf("unexpected body: %s", w.Body.String())
	}
}

func TestOAuth2Handler_StartLogin_RedirectsToProvider(t *testing.T) {
	gin.SetMode(gin.TestMode)
	oidc := &stubOIDCAuthenticator{authorizationURL: "https://auth.example.com/oauth2/authorize?state=test"}
	h := NewOAuth2HandlerWithDependencies(
		nil,
		nil,
		oidc,
		nil,
		false,
		true,
		nil,
	)
	r := newOAuth2HandlerTestRouter(h)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/oauth2/authorization/authelia", nil)
	r.ServeHTTP(w, req)
	if w.Code != http.StatusFound {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
	if got := w.Header().Get("Location"); got != "https://auth.example.com/oauth2/authorize?state=test" {
		t.Fatalf("location=%q", got)
	}
	if oidc.lastAuthorizationRegistrationID != "authelia" {
		t.Fatalf("registrationID=%q", oidc.lastAuthorizationRegistrationID)
	}
	if oidc.lastAuthorizationRedirectURI != "http://example.com/login/oauth2/code/authelia" {
		t.Fatalf("redirectURI=%q", oidc.lastAuthorizationRedirectURI)
	}
}

func TestOAuth2Handler_StartLogin_UsesForwardedHostForCallbackURL(t *testing.T) {
	gin.SetMode(gin.TestMode)
	oidc := &stubOIDCAuthenticator{authorizationURL: "https://auth.example.com/oauth2/authorize?state=test"}
	h := NewOAuth2HandlerWithDependencies(
		nil,
		nil,
		oidc,
		nil,
		false,
		true,
		nil,
	)
	r := newOAuth2HandlerTestRouter(h)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/oauth2/authorization/authelia", nil)
	req.Host = "komga.internal.example.com"
	req.Header.Set("X-Forwarded-Proto", "https")
	req.Header.Set("X-Forwarded-Host", "komga.external.example.com")
	r.ServeHTTP(w, req)
	if w.Code != http.StatusFound {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
	if oidc.lastAuthorizationRedirectURI != "https://komga.external.example.com/login/oauth2/code/authelia" {
		t.Fatalf("redirectURI=%q", oidc.lastAuthorizationRedirectURI)
	}
}

func TestOAuth2Handler_HandleCallback_SetsSessionCookieAndRedirects(t *testing.T) {
	gin.SetMode(gin.TestMode)
	verified := true
	jwtService := security.NewJWTService(security.JWTConfig{Secret: "secret", Expiration: time.Hour})
	oidc := &stubOIDCAuthenticator{identity: &security.OIDCIdentity{Email: "reader@example.com", EmailVerified: &verified}}
	userSvc := &stubUserServiceForHandlerCoverage{
		findByEmailFn: func(ctx context.Context, email string) (*model.KomgaUser, error) {
			return &model.KomgaUser{
				ID:    "u1",
				Email: email,
				Roles: model.UserRoles{model.UserRoleFileDownload, model.UserRolePageStreaming},
			}, nil
		},
	}
	h := NewOAuth2HandlerWithDependencies(
		userSvc,
		jwtService,
		oidc,
		nil,
		false,
		true,
		nil,
	)
	r := newOAuth2HandlerTestRouter(h)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/login/oauth2/code/authelia?state=ok&code=ok", nil)
	r.ServeHTTP(w, req)
	if w.Code != http.StatusFound {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
	if got := w.Header().Get("Location"); got != oauth2SuccessRedirect {
		t.Fatalf("location=%q", got)
	}
	if !strings.Contains(w.Header().Get("Set-Cookie"), "KOMGA-SESSION=") {
		t.Fatalf("expected session cookie, got %q", w.Header().Get("Set-Cookie"))
	}
	if oidc.lastAuthenticateRedirectURI != "http://example.com/login/oauth2/code/authelia" {
		t.Fatalf("redirectURI=%q", oidc.lastAuthenticateRedirectURI)
	}
}

func TestOAuth2Handler_HandleCallback_MissingLocalUserWithoutAutocreate(t *testing.T) {
	gin.SetMode(gin.TestMode)
	verified := true
	jwtService := security.NewJWTService(security.JWTConfig{Secret: "secret", Expiration: time.Hour})
	userSvc := &stubUserServiceForHandlerCoverage{
		findByEmailFn: func(ctx context.Context, email string) (*model.KomgaUser, error) {
			return nil, model.ErrUserNotFound
		},
	}
	h := NewOAuth2HandlerWithDependencies(
		userSvc,
		jwtService,
		&stubOIDCAuthenticator{identity: &security.OIDCIdentity{Email: "reader@example.com", EmailVerified: &verified}},
		nil,
		false,
		true,
		nil,
	)
	r := newOAuth2HandlerTestRouter(h)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/login/oauth2/code/authelia?state=ok&code=ok", nil)
	r.ServeHTTP(w, req)
	if w.Code != http.StatusFound {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
	if got := w.Header().Get("Location"); !strings.Contains(got, "ERR_1025") {
		t.Fatalf("location=%q", got)
	}
}

func TestOAuth2Handler_HandleCallback_AutocreatesUser(t *testing.T) {
	gin.SetMode(gin.TestMode)
	verified := true
	jwtService := security.NewJWTService(security.JWTConfig{Secret: "secret", Expiration: time.Hour})
	created := false
	userSvc := &stubUserServiceForHandlerCoverage{
		findByEmailFn: func(ctx context.Context, email string) (*model.KomgaUser, error) {
			return nil, model.ErrUserNotFound
		},
		createFn: func(ctx context.Context, email, password string, roles []model.UserRole) (*model.KomgaUser, error) {
			created = true
			if len(roles) != 2 || roles[0] != model.UserRoleFileDownload || roles[1] != model.UserRolePageStreaming {
				t.Fatalf("unexpected roles: %+v", roles)
			}
			return &model.KomgaUser{ID: "u2", Email: email, Roles: model.UserRoles(roles)}, nil
		},
	}
	h := NewOAuth2HandlerWithDependencies(
		userSvc,
		jwtService,
		&stubOIDCAuthenticator{identity: &security.OIDCIdentity{Email: "new@example.com", EmailVerified: &verified}},
		nil,
		true,
		true,
		nil,
	)
	r := newOAuth2HandlerTestRouter(h)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/login/oauth2/code/authelia?state=ok&code=ok", nil)
	r.ServeHTTP(w, req)
	if w.Code != http.StatusFound {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
	if !created {
		t.Fatal("expected user auto-creation")
	}
	if got := w.Header().Get("Location"); got != oauth2SuccessRedirect {
		t.Fatalf("location=%q", got)
	}
}

func TestOAuth2Handler_HandleCallback_EmailVerificationFailures(t *testing.T) {
	gin.SetMode(gin.TestMode)
	jwtService := security.NewJWTService(security.JWTConfig{Secret: "secret", Expiration: time.Hour})

	t.Run("missing email_verified", func(t *testing.T) {
		h := NewOAuth2HandlerWithDependencies(
			&stubUserServiceForHandlerCoverage{},
			jwtService,
			&stubOIDCAuthenticator{identity: &security.OIDCIdentity{Email: "reader@example.com", EmailVerified: nil}},
			nil,
			false,
			true,
			nil,
		)
		r := newOAuth2HandlerTestRouter(h)
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/login/oauth2/code/authelia?state=ok&code=ok", nil)
		r.ServeHTTP(w, req)
		if got := w.Header().Get("Location"); !strings.Contains(got, "ERR_1027") {
			t.Fatalf("location=%q", got)
		}
	})

	t.Run("email not verified", func(t *testing.T) {
		verified := false
		h := NewOAuth2HandlerWithDependencies(
			&stubUserServiceForHandlerCoverage{},
			jwtService,
			&stubOIDCAuthenticator{identity: &security.OIDCIdentity{Email: "reader@example.com", EmailVerified: &verified}},
			nil,
			false,
			true,
			nil,
		)
		r := newOAuth2HandlerTestRouter(h)
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/login/oauth2/code/authelia?state=ok&code=ok", nil)
		r.ServeHTTP(w, req)
		if got := w.Header().Get("Location"); !strings.Contains(got, "ERR_1026") {
			t.Fatalf("location=%q", got)
		}
	})
}

func TestOAuth2ErrorCode(t *testing.T) {
	if got := oauth2ErrorCode(model.NewCodedException("boom", "ERR_1028")); got != "ERR_1028" {
		t.Fatalf("coded error=%q", got)
	}
	if got := oauth2ErrorCode(errors.New("plain")); got != "oidc_authentication_error" {
		t.Fatalf("plain error=%q", got)
	}
}
