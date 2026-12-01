package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/config"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"
)

func newCORSConfiguredApp(t *testing.T, origins string) *App {
	t.Helper()
	root := t.TempDir()
	t.Chdir(root)
	t.Setenv("JWT_SECRET", "cors-test-secret")
	t.Setenv("CORS_ALLOWED_ORIGINS", origins)
	t.Setenv("OIDC_ISSUER_URI", "")
	t.Setenv("LOG_LEVEL", "error")
	t.Setenv("LOG_FORMAT", "json")
	t.Setenv("DATA_DIR", root)
	t.Setenv("THUMBNAILS_DIR", filepath.Join(root, "thumbnails"))
	t.Setenv("FONTS_DATA_DIRECTORY", filepath.Join(root, "fonts"))
	t.Setenv("STATIC_PATH", "")
	cfg, err := config.Load()
	require.NoError(t, err)
	db, err := sqlx.Open("pgx", "host=127.0.0.1 port=1 dbname=cors_test sslmode=disable")
	require.NoError(t, err)
	require.NoError(t, db.Close())
	application := NewApp(cfg, &database.DB{DB: db})
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		require.NoError(t, application.Stop(ctx))
	})
	application.SetupRouter()
	return application
}

func TestAppCORSConfiguration(t *testing.T) {
	type requestCase struct {
		name         string
		origin       string
		forwarded    bool
		preflight    bool
		ordinaryOpts bool
		wantStatus   int
		wantCORS     bool
	}
	for _, origins := range []string{"", " https://client.example, https://second.example "} {
		name := "unconfigured"
		if origins != "" {
			name = "whitelist"
		}
		t.Run(name, func(t *testing.T) {
			application := newCORSConfiguredApp(t, origins)
			tests := []requestCase{
				{name: "absent Origin", wantStatus: http.StatusOK},
				{name: "same origin", origin: "http://api.example", wantStatus: http.StatusOK},
				{name: "Gateway same origin", origin: "https://external.example", forwarded: true, wantStatus: http.StatusOK},
				{name: "Gateway other origin", origin: "https://other.example", forwarded: true, wantStatus: http.StatusForbidden},
				{name: "unlisted origin", origin: "https://unlisted.example", wantStatus: http.StatusForbidden},
				{name: "unlisted preflight", origin: "https://unlisted.example", preflight: true, wantStatus: http.StatusForbidden},
				{name: "ordinary OPTIONS", ordinaryOpts: true, wantStatus: http.StatusNotFound},
				{name: "same origin OPTIONS", origin: "http://api.example", ordinaryOpts: true, wantStatus: http.StatusNotFound},
				{name: "same origin preflight headers", origin: "http://api.example", preflight: true, wantStatus: http.StatusNotFound},
			}
			if origins != "" {
				tests = append(tests,
					requestCase{name: "first allowed origin", origin: "https://client.example", wantStatus: http.StatusOK, wantCORS: true},
					requestCase{name: "second allowed origin", origin: "https://second.example", wantStatus: http.StatusOK, wantCORS: true},
					requestCase{name: "allowed preflight", origin: "https://client.example", preflight: true, wantStatus: http.StatusNoContent, wantCORS: true},
				)
			} else {
				tests = append(tests, requestCase{name: "cross origin denied by default", origin: "https://client.example", wantStatus: http.StatusForbidden})
			}
			for _, tt := range tests {
				t.Run(tt.name, func(t *testing.T) {
					method := http.MethodGet
					path := "/health"
					if tt.preflight || tt.ordinaryOpts {
						method = http.MethodOptions
						path = "/api/v1/books/book-id/read-progress"
					}
					req := httptest.NewRequest(method, "http://api.example"+path, nil)
					req.Header.Set("Origin", tt.origin)
					req.AddCookie(&http.Cookie{Name: "KOMGA-SESSION", Value: "test-token"})
					if tt.forwarded {
						req.Header.Set("X-Forwarded-Proto", "https")
						req.Header.Set("X-Forwarded-Host", "external.example")
					}
					if tt.preflight {
						req.Header.Set("Access-Control-Request-Method", http.MethodPatch)
						req.Header.Set("Access-Control-Request-Headers", "Content-Type, Authorization")
					}
					response := httptest.NewRecorder()
					application.Router.ServeHTTP(response, req)
					require.Equal(t, tt.wantStatus, response.Code)
					require.Contains(t, strings.Join(response.Header().Values("Vary"), ", "), "Origin")
					if !tt.wantCORS {
						require.Empty(t, response.Header().Get("Access-Control-Allow-Origin"))
						require.Empty(t, response.Header().Get("Access-Control-Allow-Credentials"))
						return
					}
					require.Equal(t, tt.origin, response.Header().Get("Access-Control-Allow-Origin"))
					require.Equal(t, "true", response.Header().Get("Access-Control-Allow-Credentials"))
					if tt.preflight {
						require.Contains(t, response.Header().Get("Access-Control-Allow-Methods"), http.MethodPatch)
						require.Contains(t, response.Header().Get("Access-Control-Allow-Headers"), "Authorization")
					}
				})
			}
		})
	}
}
