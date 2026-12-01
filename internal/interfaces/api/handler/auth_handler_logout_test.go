package handler

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/security"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/security/session"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/middleware"
	"github.com/stretchr/testify/require"
)

func TestAuthHandlerLogoutMatchesIssuedCookies(t *testing.T) {
	gin.SetMode(gin.TestMode)
	customConfig := session.NewDefaultConfig()
	customConfig.CookieName = "CUSTOM-SESSION"
	customConfig.HeaderName = "X-CUSTOM-TOKEN"
	customConfig.Path = "/api"
	customConfig.Domain = "komga.example"
	customConfig.Secure = true
	customConfig.SameSite = http.SameSiteStrictMode

	for _, tt := range []struct {
		name   string
		config *session.Config
	}{
		{name: "default", config: session.NewDefaultConfig()},
		{name: "custom", config: customConfig},
	} {
		t.Run(tt.name, func(t *testing.T) {
			jwtService := security.NewJWTService(security.JWTConfig{Secret: "logout-test", Expiration: time.Hour})
			userService := &stubUserServiceForHandlerCoverage{
				authenticateFn: func(context.Context, string, string) (*model.KomgaUser, error) {
					return &model.KomgaUser{ID: "logout-user", Email: "logout@example.com"}, nil
				},
			}
			loginContext, loginResponse := newAuthSystemHandlerTestContext(http.MethodGet, "/api/v2/users/me?remember-me=true", "")
			loginContext.Request.SetBasicAuth("logout@example.com", "secret")
			middleware.AuthMiddleware(middleware.AuthConfig{
				JWTService: jwtService, UserService: userService, SessionConfig: tt.config,
			})(loginContext)
			issuedCookies := loginResponse.Result().Cookies()
			require.Len(t, issuedCookies, 2)
			require.Equal(t, tt.config.CookieName, issuedCookies[0].Name)
			require.Equal(t, "komga-remember-me", issuedCookies[1].Name)
			for _, cookie := range issuedCookies {
				require.NotEmpty(t, cookie.Value)
				require.Positive(t, cookie.MaxAge)
			}

			h := NewAuthHandler(userService, jwtService, nil, tt.config)
			for _, withHeader := range []bool{false, true} {
				name := "cookie"
				if withHeader {
					name = "header_and_cookie"
				}
				t.Run(name, func(t *testing.T) {
					c, w := newAuthSystemHandlerTestContext(http.MethodPost, "/api/v1/logout", "")
					for _, cookie := range issuedCookies {
						c.Request.AddCookie(cookie)
					}
					if withHeader {
						c.Request.Header.Set(tt.config.HeaderName, issuedCookies[0].Value)
					}

					h.Logout(c)

					require.Equal(t, http.StatusNoContent, c.Writer.Status())
					expiredCookies := w.Result().Cookies()
					require.Len(t, expiredCookies, 2)
					for i, expired := range expiredCookies {
						issued := issuedCookies[i]
						require.Equal(t, issued.Name, expired.Name)
						require.Equal(t, issued.Path, expired.Path)
						require.Equal(t, issued.Domain, expired.Domain)
						require.Equal(t, issued.Secure, expired.Secure)
						require.Equal(t, issued.HttpOnly, expired.HttpOnly)
						require.Equal(t, issued.SameSite, expired.SameSite)
						require.Empty(t, expired.Value)
						require.Negative(t, expired.MaxAge)
					}
					require.Empty(t, w.Header().Get(tt.config.HeaderName))
				})
			}
		})
	}
}
