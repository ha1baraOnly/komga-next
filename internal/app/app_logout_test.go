package app

import (
	"context"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/config"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/security"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/security/session"
	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"
)

func TestAppLogoutClearsLocalCookies(t *testing.T) {
	db, err := sqlx.Open("pgx", "postgres://fixture:fixture@127.0.0.1:1/unused?sslmode=disable")
	require.NoError(t, err)
	// The router needs repository wiring; a closed handle prevents database access.
	require.NoError(t, db.Close())
	root := t.TempDir()
	cfg := &config.Config{
		JWT:     config.JWTConfig{Secret: "app-logout-test", Expiration: time.Hour},
		Log:     config.LogConfig{Level: "error", Format: "json"},
		Storage: config.StorageConfig{ThumbnailsDir: root, DataDir: root},
		Fonts:   config.FontsConfig{DataDirectory: root},
		Tasks:   config.TasksConfig{PoolSize: 1, PollingInterval: time.Hour},
	}
	application := NewApp(cfg, &database.DB{DB: db})
	application.SetupRouter()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		require.NoError(t, application.Stop(ctx))
	})
	jwtService := security.NewJWTService(security.JWTConfig{Secret: cfg.JWT.Secret, Expiration: cfg.JWT.Expiration})
	token, err := jwtService.GenerateToken("logout-user", "logout@example.com", nil)
	require.NoError(t, err)
	rememberToken, err := jwtService.GenerateRememberMeToken("logout-user", "logout@example.com", nil)
	require.NoError(t, err)

	issueRequest := httptest.NewRequest(http.MethodGet, "/api/v1/login/set-cookie", nil)
	issueRequest.Header.Set(session.DefaultHeaderName, token)
	issueResponse := httptest.NewRecorder()
	application.Router.ServeHTTP(issueResponse, issueRequest)
	require.Equal(t, http.StatusNoContent, issueResponse.Code)
	issuedCookies := issueResponse.Result().Cookies()
	require.Len(t, issuedCookies, 1)
	issued := issuedCookies[0]
	require.Equal(t, session.DefaultCookieName, issued.Name)
	require.Equal(t, "/", issued.Path)
	require.Empty(t, issued.Domain)
	rememberCookie := *issued
	rememberCookie.Name = "komga-remember-me"
	rememberCookie.Value = rememberToken
	rememberCookie.MaxAge = int((365 * 24 * time.Hour).Seconds())
	logoutURL, err := url.Parse("http://komga.example/api/v1/logout")
	require.NoError(t, err)

	for _, withHeader := range []bool{false, true} {
		name := "cookie"
		if withHeader {
			name = "header_and_cookie"
		}
		t.Run(name, func(t *testing.T) {
			jar, err := cookiejar.New(nil)
			require.NoError(t, err)
			jar.SetCookies(logoutURL, []*http.Cookie{issued, &rememberCookie, {Name: "authelia_session", Value: "unchanged", Path: "/"}})
			probe := func() int {
				request := httptest.NewRequest(http.MethodGet, "/api/v1/login/set-cookie", nil)
				for _, cookie := range jar.Cookies(logoutURL) {
					request.AddCookie(cookie)
				}
				response := httptest.NewRecorder()
				application.Router.ServeHTTP(response, request)
				return response.Code
			}
			// Auth succeeds, then SetCookie rejects the missing header.
			require.Equal(t, http.StatusBadRequest, probe())
			request := httptest.NewRequest(http.MethodPost, logoutURL.String(), nil)
			for _, cookie := range jar.Cookies(logoutURL) {
				request.AddCookie(cookie)
			}
			if withHeader {
				request.Header.Set(session.DefaultHeaderName, token)
			}
			response := httptest.NewRecorder()
			application.Router.ServeHTTP(response, request)

			require.Equal(t, http.StatusNoContent, response.Code)
			require.Empty(t, response.Body.String())
			require.Empty(t, response.Header().Get("Location"))
			expiredCookies := response.Result().Cookies()
			require.Len(t, expiredCookies, 2)
			for i, expected := range []*http.Cookie{issued, &rememberCookie} {
				expired := expiredCookies[i]
				require.Equal(t, expected.Name, expired.Name)
				require.Equal(t, expected.Path, expired.Path)
				require.Equal(t, expected.Domain, expired.Domain)
				require.Empty(t, expired.Value)
				require.Negative(t, expired.MaxAge)
			}
			jar.SetCookies(logoutURL, expiredCookies)
			require.Equal(t, []*http.Cookie{{Name: "authelia_session", Value: "unchanged"}}, jar.Cookies(logoutURL))
			require.Equal(t, http.StatusUnauthorized, probe())
		})
	}

	response := httptest.NewRecorder()
	application.Router.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/api/logout", nil))
	require.Equal(t, http.StatusNotFound, response.Code)
	require.Empty(t, response.Result().Cookies())
}
