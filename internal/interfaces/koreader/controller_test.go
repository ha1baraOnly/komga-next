package koreader

import (
	"testing"

	"github.com/gin-gonic/gin"
)

func TestKoreaderSyncController_RegisterRouteSplits(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	controller := NewKoreaderSyncController(nil, nil, nil, nil)
	controller.RegisterPublicRoutes(router.Group("/koreader"))
	controller.RegisterProtectedRoutes(router.Group("/koreader"))

	routes := make(map[string]struct{}, len(router.Routes()))
	for _, route := range router.Routes() {
		routes[route.Method+" "+route.Path] = struct{}{}
	}

	expected := []string{
		"POST /koreader/users/create",
		"GET /koreader/users/auth",
		"GET /koreader/syncs/progress/:bookHash",
		"PUT /koreader/syncs/progress",
	}

	for _, route := range expected {
		if _, ok := routes[route]; !ok {
			t.Fatalf("missing route %s", route)
		}
	}
}
