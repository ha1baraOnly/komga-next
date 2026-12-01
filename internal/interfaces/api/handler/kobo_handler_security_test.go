package handler

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/service"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/middleware"
	"github.com/stretchr/testify/require"
)

type koboDisabledUsers struct {
	service.UserService
}

func (*koboDisabledUsers) AuthenticateByApiKey(ctx context.Context, key string) (*model.KomgaUser, error) {
	switch key {
	case "kobo":
		return &model.KomgaUser{ID: "reader", Roles: []model.UserRole{model.UserRoleKoboSync}}, nil
	case "admin":
		return &model.KomgaUser{ID: "admin", Roles: []model.UserRole{model.UserRoleAdmin, model.UserRoleKoboSync, model.UserRoleFileDownload}}, nil
	case "reader":
		return &model.KomgaUser{ID: "reader"}, nil
	default:
		return nil, errors.New("invalid key")
	}
}

// Nil service dependencies deliberately panic if any retained experimental
// handler reaches a content read, raw file or mutation after the route gate.
func TestKoboSafety_UnsupportedRoutesStopBeforeContentAccess(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	api := router.Group("")
	api.Use(
		middleware.InjectAPIKeyFromPathParam("authToken"),
		middleware.AuthMiddleware(middleware.AuthConfig{UserService: &koboDisabledUsers{}}),
		middleware.RequireRole(string(model.UserRoleKoboSync)),
	)
	NewKoboHandlerWithOptions(nil, nil, nil).RegisterRoutes(api)
	routes := []struct{ method, path string }{
		{http.MethodGet, "/v1/initialization"},
		{http.MethodGet, "/v1/library/sync"},
		{http.MethodPost, "/v1/library/tags"},
		{http.MethodDelete, "/v1/library/tags/private-list"},
		{http.MethodGet, "/v1/library/private-book/metadata"},
		{http.MethodGet, "/v1/library/private-book/state"},
		{http.MethodPut, "/v1/library/private-book/state"},
		{http.MethodGet, "/v1/download/private-book/private-file.epub"},
	}
	for _, key := range []string{"kobo", "admin"} {
		for _, route := range routes {
			t.Run(key+" "+route.method+" "+route.path, func(t *testing.T) {
				request := httptest.NewRequest(route.method, "/kobo/"+key+route.path, strings.NewReader("{invalid body"))
				request.Header.Set("Content-Type", "application/json")
				response := httptest.NewRecorder()
				router.ServeHTTP(response, request)
				require.Equal(t, http.StatusServiceUnavailable, response.Code)
				require.Contains(t, response.Body.String(), "Kobo synchronization is not supported")
				require.Equal(t, "no-store", response.Header().Get("Cache-Control"))
				require.Empty(t, response.Header().Get("Content-Disposition"))
				require.Empty(t, response.Header().Get("x-kobo-sync-token"))
				require.NotContains(t, response.Body.String(), "private-book")
				require.NotContains(t, response.Body.String(), "private-file")
			})
		}
	}
	for _, tc := range []struct {
		key    string
		status int
	}{{"invalid", http.StatusUnauthorized}, {"reader", http.StatusForbidden}} {
		request := httptest.NewRequest(http.MethodGet, "/kobo/"+tc.key+"/v1/download/private-book/private-file.epub", nil)
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		require.Equal(t, tc.status, response.Code)
		require.Empty(t, response.Header().Get("Content-Disposition"))
	}
}

func TestKoboSafety_RegistrationFailsClosedWithoutOuterAuthentication(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	NewKoboHandler(nil, nil, nil).RegisterRoutes(router.Group(""))
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/kobo/arbitrary/v1/download/private-book/file.epub", nil))
	require.Equal(t, http.StatusServiceUnavailable, response.Code)
	require.Contains(t, response.Body.String(), "Kobo synchronization is not supported")
}
