package session

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func TestNewDefaultConfig(t *testing.T) {
	config := NewDefaultConfig()

	if config.CookieName != DefaultCookieName {
		t.Errorf("expected cookie name %s, got %s", DefaultCookieName, config.CookieName)
	}
	if config.HeaderName != DefaultHeaderName {
		t.Errorf("expected header name %s, got %s", DefaultHeaderName, config.HeaderName)
	}
	if config.MaxAge != DefaultMaxAge {
		t.Errorf("expected max age %v, got %v", DefaultMaxAge, config.MaxAge)
	}
	if config.HttpOnly != true {
		t.Error("expected HttpOnly to be true")
	}
	if config.SameSite != http.SameSiteLaxMode {
		t.Errorf("expected SameSite to be Lax, got %v", config.SameSite)
	}
}

func TestSmartSessionIdResolver_ResolveSessionId(t *testing.T) {
	gin.SetMode(gin.TestMode)
	config := NewDefaultConfig()
	resolver := NewSmartSessionIdResolver(config)

	tests := []struct {
		name           string
		setupRequest   func(*http.Request)
		expectedResult string
	}{
		{
			name: "resolve from header",
			setupRequest: func(req *http.Request) {
				req.Header.Set(config.HeaderName, "header-session-id")
			},
			expectedResult: "header-session-id",
		},
		{
			name: "resolve from cookie",
			setupRequest: func(req *http.Request) {
				req.AddCookie(&http.Cookie{
					Name:  config.CookieName,
					Value: "cookie-session-id",
				})
			},
			expectedResult: "cookie-session-id",
		},
		{
			name: "header takes priority over cookie",
			setupRequest: func(req *http.Request) {
				req.Header.Set(config.HeaderName, "header-session-id")
				req.AddCookie(&http.Cookie{
					Name:  config.CookieName,
					Value: "cookie-session-id",
				})
			},
			expectedResult: "header-session-id",
		},
		{
			name:           "no session id",
			setupRequest:   func(req *http.Request) {},
			expectedResult: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			tt.setupRequest(req)

			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = req

			result := resolver.ResolveSessionId(c)
			if result != tt.expectedResult {
				t.Errorf("expected %s, got %s", tt.expectedResult, result)
			}
		})
	}
}

func TestSmartSessionIdResolver_SetSessionId(t *testing.T) {
	gin.SetMode(gin.TestMode)
	config := NewDefaultConfig()
	resolver := NewSmartSessionIdResolver(config)

	t.Run("set via cookie when no header in request", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = req

		resolver.SetSessionId(c, "new-session-id")

		cookies := w.Result().Cookies()
		found := false
		for _, cookie := range cookies {
			if cookie.Name == config.CookieName && cookie.Value == "new-session-id" {
				found = true
				break
			}
		}
		if !found {
			t.Error("expected cookie to be set")
		}
	})

	t.Run("set via header when header in request", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set(config.HeaderName, "old-session-id")
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = req

		resolver.SetSessionId(c, "new-session-id")

		if w.Header().Get(config.HeaderName) != "new-session-id" {
			t.Errorf("expected header to be set, got %s", w.Header().Get(config.HeaderName))
		}
	})
}

func TestSmartSessionIdResolver_ExpireSession(t *testing.T) {
	gin.SetMode(gin.TestMode)
	config := NewDefaultConfig()
	resolver := NewSmartSessionIdResolver(config)

	t.Run("expire via cookie when no header in request", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.AddCookie(&http.Cookie{
			Name:  config.CookieName,
			Value: "session-id",
		})
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = req

		resolver.ExpireSession(c)

		cookies := w.Result().Cookies()
		found := false
		for _, cookie := range cookies {
			if cookie.Name == config.CookieName && cookie.MaxAge < 0 {
				found = true
				break
			}
		}
		if !found {
			t.Error("expected cookie to be expired")
		}
	})
}

func TestSmartSessionIdResolver_NilConfig(t *testing.T) {
	resolver := NewSmartSessionIdResolver(nil)

	if resolver.config == nil {
		t.Error("expected default config to be set")
	}
	if resolver.config.CookieName != DefaultCookieName {
		t.Errorf("expected default cookie name %s, got %s", DefaultCookieName, resolver.config.CookieName)
	}
}

func TestDefaultValues(t *testing.T) {
	if DefaultCookieName != "KOMGA-SESSION" {
		t.Errorf("unexpected default cookie name: %s", DefaultCookieName)
	}
	if DefaultHeaderName != "X-Auth-Token" {
		t.Errorf("unexpected default header name: %s", DefaultHeaderName)
	}
	if DefaultMaxAge != 7*24*time.Hour {
		t.Errorf("unexpected default max age: %v", DefaultMaxAge)
	}
}
