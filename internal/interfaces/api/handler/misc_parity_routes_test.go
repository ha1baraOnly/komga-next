package handler

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/security"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/middleware"
	"github.com/stretchr/testify/require"
)

type miscParityRequestContextKey struct{}

type miscParityBodyProbe struct {
	reader *strings.Reader
	reads  int
}

func (b *miscParityBodyProbe) Read(p []byte) (int, error) {
	b.reads++
	return b.reader.Read(p)
}

func (b *miscParityBodyProbe) Close() error { return nil }

func newMiscParityRouter(clientRepo repository.ClientSettingsRepository, hashRepo repository.PageHashRepository) (*gin.Engine, *security.JWTService) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	jwt := security.NewJWTService(security.JWTConfig{Secret: "misc-parity-route-test", Expiration: time.Hour})
	config := middleware.AuthConfig{JWTService: jwt}
	if clientRepo != nil {
		api := router.Group("/api/v1")
		NewClientSettingsHandler(clientRepo).RegisterRoutes(api, api, middleware.AuthMiddleware(config), middleware.OptionalAuthMiddleware(config))
	}
	if hashRepo != nil {
		api := router.Group("/api/v1")
		api.Use(middleware.AuthMiddleware(config))
		NewPageHashHandler(hashRepo, nil, nil, nil).RegisterRoutes(api)
	}
	return router, jwt
}

func serveMiscParityRequest(t *testing.T, router *gin.Engine, jwt *security.JWTService, method, target, userID string, body io.Reader) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, target, body)
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(context.WithValue(req.Context(), miscParityRequestContextKey{}, "http-boundary"))
	if userID != "" {
		roles := []string{"PAGE_STREAMING"}
		if userID == "admin" {
			roles = []string{"ADMIN"}
		}
		token, err := jwt.GenerateToken(userID, "test@example.invalid", roles)
		require.NoError(t, err)
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w
}

func TestClientSettingsRoutes_GlobalMutationsRequireAdmin(t *testing.T) {
	calls := 0
	repo := &stubClientSettingsRepoForHandlerTests{
		findAllGlobalFn:      func(context.Context, bool) (map[string]model.ClientSettingDto, error) { calls++; return nil, nil },
		saveGlobalFn:         func(context.Context, string, string, bool) error { calls++; return nil },
		deleteAllFn:          func(context.Context) error { calls++; return nil },
		deleteGlobalByKeysFn: func(context.Context, []string) error { calls++; return nil },
	}
	router, jwt := newMiscParityRouter(repo, nil)
	for _, userID := range []string{"", "reader"} {
		for _, method := range []string{http.MethodPatch, http.MethodDelete} {
			body := &miscParityBodyProbe{reader: strings.NewReader("{")}
			w := serveMiscParityRequest(t, router, jwt, method, "/api/v1/client-settings/global", userID, body)
			status := http.StatusForbidden
			if userID == "" {
				status = http.StatusUnauthorized
			}
			require.Equal(t, status, w.Code, "%s as %q: %s", method, userID, w.Body.String())
			require.Zero(t, calls)
			require.Zero(t, body.reads)
		}
	}
	repo.saveGlobalFn = func(ctx context.Context, key, value string, allowUnauthorized bool) error {
		require.Equal(t, "http-boundary", ctx.Value(miscParityRequestContextKey{}))
		require.Equal(t, "webui.theme", key)
		require.Equal(t, "mocha", value)
		require.True(t, allowUnauthorized)
		calls++
		return nil
	}
	w := serveMiscParityRequest(t, router, jwt, http.MethodPatch, "/api/v1/client-settings/global", "admin",
		strings.NewReader(`{"webui.theme":{"value":"mocha","allowUnauthorized":true}}`))
	require.Equal(t, http.StatusNoContent, w.Code)
	require.Equal(t, 1, calls)
}

func TestClientSettingsRoutes_DeleteKeySubsets(t *testing.T) {
	for _, scope := range []string{"global", "user"} {
		for _, body := range []string{`["webui.theme","app.1","app.a-b_2"]`, `[]`} {
			t.Run(scope+body, func(t *testing.T) {
				keys := []string{"webui.theme", "app.1", "app.a-b_2"}
				if body == `[]` {
					keys = []string{}
				}
				calls := 0
				checkKeys := func(ctx context.Context, actual []string) error {
					require.Equal(t, "http-boundary", ctx.Value(miscParityRequestContextKey{}))
					require.Equal(t, keys, actual)
					calls++
					return nil
				}
				repo := &stubClientSettingsRepoForHandlerTests{
					deleteAllFn:      func(context.Context) error { t.Fatal("must not clear all client settings"); return nil },
					deleteByUserIDFn: func(context.Context, string) error { t.Fatal("must not clear all user settings"); return nil },
					deleteGlobalByKeysFn: func(ctx context.Context, actual []string) error {
						require.Equal(t, "global", scope)
						return checkKeys(ctx, actual)
					},
					deleteUserKeysFn: func(ctx context.Context, userID string, actual []string) error {
						require.Equal(t, "user", scope)
						require.Equal(t, "reader", userID)
						return checkKeys(ctx, actual)
					},
				}
				router, jwt := newMiscParityRouter(repo, nil)
				userID := "admin"
				if scope == "user" {
					userID = "reader"
				}
				w := serveMiscParityRequest(t, router, jwt, http.MethodDelete, "/api/v1/client-settings/"+scope+"?userId=other", userID, strings.NewReader(body))
				require.Equal(t, http.StatusNoContent, w.Code, w.Body.String())
				require.Empty(t, w.Body.String())
				require.Equal(t, 1, calls)
			})
		}
	}
}

func TestClientSettingsRoutes_DeleteRejectsInvalidInput(t *testing.T) {
	for _, scope := range []string{"global", "user"} {
		t.Run(scope, func(t *testing.T) {
			calls := 0
			repo := &stubClientSettingsRepoForHandlerTests{
				deleteAllFn:          func(context.Context) error { calls++; return nil },
				deleteByUserIDFn:     func(context.Context, string) error { calls++; return nil },
				deleteGlobalByKeysFn: func(context.Context, []string) error { calls++; return nil },
				deleteUserKeysFn:     func(context.Context, string, []string) error { calls++; return nil },
			}
			router, jwt := newMiscParityRouter(repo, nil)
			userID := "admin"
			if scope == "user" {
				userID = "reader"
			}
			for _, body := range []string{"", "{", `null`, `{}`, `"webui.theme"`, `[123]`, `["webui.theme",null]`, `["webui.theme",""]`, `["Uppercase"]`, `["webui."]`, `["webui..theme"]`} {
				w := serveMiscParityRequest(t, router, jwt, http.MethodDelete, "/api/v1/client-settings/"+scope, userID, strings.NewReader(body))
				require.Equal(t, http.StatusBadRequest, w.Code, "body=%q response=%s", body, w.Body.String())
				require.Zero(t, calls)
			}
			body := &miscParityBodyProbe{reader: strings.NewReader("{")}
			w := serveMiscParityRequest(t, router, jwt, http.MethodDelete, "/api/v1/client-settings/"+scope, "", body)
			require.Equal(t, http.StatusUnauthorized, w.Code)
			require.Zero(t, body.reads)
			require.Zero(t, calls)
		})
	}
}

func TestClientSettingsRoutes_DeleteFailures(t *testing.T) {
	repo := &stubClientSettingsRepoForHandlerTests{
		deleteGlobalByKeysFn: func(context.Context, []string) error { return errors.New("private SQL failure") },
		deleteUserKeysFn:     func(context.Context, string, []string) error { return errors.New("private SQL failure") },
	}
	router, jwt := newMiscParityRouter(repo, nil)
	for _, scope := range []string{"global", "user"} {
		w := serveMiscParityRequest(t, router, jwt, http.MethodDelete, "/api/v1/client-settings/"+scope, "admin", strings.NewReader(`["webui.theme"]`))
		require.Equal(t, http.StatusInternalServerError, w.Code)
		require.NotContains(t, w.Body.String(), "private SQL failure")
	}
}

func TestPageHashRoutes_RequireAdmin(t *testing.T) {
	calls := 0
	repo := &stubPageHashRepoForHandlerTests{
		findKnownByHashFn: func(context.Context, string) (*model.PageHashKnown, error) { calls++; return nil, nil },
		createKnownFn:     func(context.Context, *model.PageHashKnown) error { calls++; return nil },
		updateKnownFn:     func(context.Context, *model.PageHashKnown) error { calls++; return nil },
	}
	router, jwt := newMiscParityRouter(nil, repo)
	routes := []struct{ method, path string }{
		{http.MethodGet, ""}, {http.MethodPost, ""}, {http.MethodPut, ""},
		{http.MethodGet, "/hash"}, {http.MethodPut, "/hash"}, {http.MethodGet, "/hash/thumbnail"},
		{http.MethodPost, "/hash/delete-all"}, {http.MethodPost, "/hash/delete-match"},
		{http.MethodGet, "/unknown"}, {http.MethodGet, "/unknown/hash/thumbnail"},
	}
	for _, userID := range []string{"", "reader"} {
		for _, route := range routes {
			body := &miscParityBodyProbe{reader: strings.NewReader("{")}
			w := serveMiscParityRequest(t, router, jwt, route.method, "/api/v1/page-hashes"+route.path, userID, body)
			status := http.StatusForbidden
			if userID == "" {
				status = http.StatusUnauthorized
			}
			require.Equal(t, status, w.Code, "%s %s as %q", route.method, route.path, userID)
			require.Zero(t, calls)
			require.Zero(t, body.reads)
		}
	}
	repo.createKnownFn = func(ctx context.Context, hash *model.PageHashKnown) error {
		require.Equal(t, "http-boundary", ctx.Value(miscParityRequestContextKey{}))
		require.Equal(t, "hash", hash.Hash)
		require.Equal(t, model.PageHashActionIgnore, hash.Action)
		calls++
		return nil
	}
	w := serveMiscParityRequest(t, router, jwt, http.MethodPut, "/api/v1/page-hashes", "admin", strings.NewReader(`{"hash":"hash","action":"IGNORE"}`))
	require.Equal(t, http.StatusAccepted, w.Code)
	require.Equal(t, 2, calls)
}
