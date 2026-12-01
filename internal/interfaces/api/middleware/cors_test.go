package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestDefaultCORSConfig(t *testing.T) {
	config := DefaultCORSConfig()
	require.Empty(t, config.AllowedOrigins)
	require.True(t, config.AllowCredentials)
	require.Equal(t, []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"}, config.AllowedMethods)
	require.Equal(t, []string{"Origin", "Content-Type", "Accept", "Authorization", "X-Requested-With"}, config.AllowedHeaders)
	require.Equal(t, []string{"Content-Length", "Content-Disposition"}, config.ExposedHeaders)
	require.Equal(t, 86400, config.MaxAge)
}

func TestCORSMiddleware(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tests := []struct {
		name               string
		origins            []string
		url                string
		origin             string
		method             string
		forwardedProto     string
		forwardedHost      string
		preflight          bool
		disableCredentials bool
		wantStatus         int
		wantCORS           bool
	}{
		{name: "absent Origin", wantStatus: http.StatusOK},
		{name: "same HTTP origin", origin: "http://api.example", wantStatus: http.StatusOK},
		{name: "same HTTPS origin", url: "https://api.example/test", origin: "https://api.example", wantStatus: http.StatusOK},
		{name: "HTTP default port", url: "http://api.example:80/test", origin: "http://api.example", wantStatus: http.StatusOK},
		{name: "HTTPS default port", url: "https://api.example:443/test", origin: "https://api.example", wantStatus: http.StatusOK},
		{name: "hostname case", url: "http://API.example/test", origin: "http://api.example", wantStatus: http.StatusOK},
		{name: "origin with user info", origin: "http://user@api.example", wantStatus: http.StatusForbidden},
		{name: "origin with path", origin: "http://api.example/path", wantStatus: http.StatusForbidden},
		{name: "invalid origin", origin: "http://api.example:invalid", wantStatus: http.StatusForbidden},
		{name: "same origin outside whitelist", origins: []string{"http://client.example"}, origin: "http://api.example", wantStatus: http.StatusOK},
		{name: "Gateway same origin", origin: "https://external.example", forwardedProto: "https", forwardedHost: "external.example", wantStatus: http.StatusOK},
		{name: "Gateway forwarded scheme only", origin: "https://api.example", forwardedProto: "https", wantStatus: http.StatusOK},
		{name: "Gateway first forwarded values", origin: "https://external.example", forwardedProto: " https, http", forwardedHost: " external.example, internal.example", wantStatus: http.StatusOK},
		{name: "different scheme", origin: "https://api.example", wantStatus: http.StatusForbidden},
		{name: "different port", origin: "http://api.example:8080", wantStatus: http.StatusForbidden},
		{name: "default rejects cross origin", origin: "http://client.example", wantStatus: http.StatusForbidden},
		{name: "default rejects cross origin preflight", origin: "http://client.example", preflight: true, wantStatus: http.StatusForbidden},
		{name: "wildcard grants no access", origins: []string{"*"}, origin: "http://client.example", wantStatus: http.StatusForbidden},
		{name: "first whitelisted origin", origins: []string{"http://client.example", "https://second.example"}, origin: "http://client.example", wantStatus: http.StatusOK, wantCORS: true},
		{name: "second whitelisted origin", origins: []string{"http://client.example", "https://second.example"}, origin: "https://second.example", wantStatus: http.StatusOK, wantCORS: true},
		{name: "unlisted origin", origins: []string{"http://client.example"}, origin: "http://unlisted.example", wantStatus: http.StatusForbidden},
		{name: "origin suffix does not match", origins: []string{"http://client.example"}, origin: "http://client.example.evil", wantStatus: http.StatusForbidden},
		{name: "whitelist scheme does not match", origins: []string{"http://client.example"}, origin: "https://client.example", wantStatus: http.StatusForbidden},
		{name: "whitelist hostname case must match", origins: []string{"http://client.example"}, origin: "http://CLIENT.example", wantStatus: http.StatusForbidden},
		{name: "allowed preflight", origins: []string{"http://client.example"}, origin: "http://client.example", preflight: true, wantStatus: http.StatusNoContent, wantCORS: true},
		{name: "denied preflight", origins: []string{"http://client.example"}, origin: "http://unlisted.example", preflight: true, wantStatus: http.StatusForbidden},
		{name: "absent Origin OPTIONS", method: http.MethodOptions, wantStatus: http.StatusOK},
		{name: "same origin OPTIONS", method: http.MethodOptions, origin: "http://api.example", wantStatus: http.StatusOK},
		{name: "allowed ordinary OPTIONS", method: http.MethodOptions, origins: []string{"http://client.example"}, origin: "http://client.example", wantStatus: http.StatusOK, wantCORS: true},
		{name: "credentials disabled", origins: []string{"http://client.example"}, origin: "http://client.example", disableCredentials: true, wantStatus: http.StatusOK, wantCORS: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			config := DefaultCORSConfig()
			config.AllowedOrigins = tt.origins
			config.AllowCredentials = !tt.disableCredentials
			called := false
			router := gin.New()
			router.Use(func(c *gin.Context) { c.Header("Vary", "Accept-Encoding") })
			router.Use(CORSMiddleware(config))
			router.Any("/test", func(c *gin.Context) {
				called = true
				c.Status(http.StatusOK)
			})
			if tt.url == "" {
				tt.url = "http://api.example/test"
			}
			if tt.method == "" {
				tt.method = http.MethodGet
			}
			if tt.preflight {
				tt.method = http.MethodOptions
			}
			req := httptest.NewRequest(tt.method, tt.url, nil)
			req.Header.Set("Origin", tt.origin)
			req.Header.Set("X-Forwarded-Proto", tt.forwardedProto)
			req.Header.Set("X-Forwarded-Host", tt.forwardedHost)
			req.AddCookie(&http.Cookie{Name: "KOMGA-SESSION", Value: "test-token"})
			if tt.preflight {
				req.Header.Set("Access-Control-Request-Method", http.MethodPatch)
				req.Header.Set("Access-Control-Request-Headers", "Authorization, Content-Type")
			}
			response := httptest.NewRecorder()
			router.ServeHTTP(response, req)
			require.Equal(t, tt.wantStatus, response.Code)
			require.Equal(t, tt.wantStatus == http.StatusOK, called)
			vary := strings.Join(response.Header().Values("Vary"), ", ")
			require.Contains(t, vary, "Origin")
			require.Contains(t, vary, "Accept-Encoding")
			if !tt.wantCORS {
				for header := range response.Header() {
					require.False(t, strings.HasPrefix(header, "Access-Control-"), "unexpected CORS header %s", header)
				}
				return
			}
			require.Equal(t, tt.origin, response.Header().Get("Access-Control-Allow-Origin"))
			if tt.disableCredentials {
				require.Empty(t, response.Header().Get("Access-Control-Allow-Credentials"))
			} else {
				require.Equal(t, "true", response.Header().Get("Access-Control-Allow-Credentials"))
			}
			require.Equal(t, "Content-Length, Content-Disposition", response.Header().Get("Access-Control-Expose-Headers"))
			if tt.preflight {
				require.Equal(t, strings.Join(config.AllowedMethods, ", "), response.Header().Get("Access-Control-Allow-Methods"))
				require.Equal(t, strings.Join(config.AllowedHeaders, ", "), response.Header().Get("Access-Control-Allow-Headers"))
				require.Equal(t, "86400", response.Header().Get("Access-Control-Max-Age"))
				require.Contains(t, vary, "Access-Control-Request-Method")
				require.Contains(t, vary, "Access-Control-Request-Headers")
			} else {
				require.Empty(t, response.Header().Get("Access-Control-Allow-Methods"))
				require.Empty(t, response.Header().Get("Access-Control-Allow-Headers"))
				require.Empty(t, response.Header().Get("Access-Control-Max-Age"))
			}
		})
	}
}

func TestCORSMiddlewareWithOrigins(t *testing.T) {
	router := gin.New()
	router.Use(CORSMiddlewareWithOrigins([]string{"https://client.example"}))
	router.GET("/test", func(c *gin.Context) { c.Status(http.StatusOK) })
	req := httptest.NewRequest(http.MethodGet, "http://api.example/test", nil)
	req.Header.Set("Origin", "https://client.example")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, req)
	require.Equal(t, http.StatusOK, response.Code)
	require.Equal(t, "https://client.example", response.Header().Get("Access-Control-Allow-Origin"))
	require.Equal(t, "true", response.Header().Get("Access-Control-Allow-Credentials"))
}
