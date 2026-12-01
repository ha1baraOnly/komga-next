package handler

import (
	"testing"

	"github.com/gin-gonic/gin"
)

func TestKoboHandler_RegisterRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	NewKoboHandler(nil, nil, nil).RegisterRoutes(router.Group(""))

	assertRouteSetContains(t, router, map[string]string{
		"GET /kobo/:authToken/v1/initialization":             "Kobo initialization",
		"GET /kobo/:authToken/v1/library/sync":               "Kobo sync",
		"POST /kobo/:authToken/v1/library/tags":              "Kobo create tag",
		"DELETE /kobo/:authToken/v1/library/tags/:tagId":     "Kobo delete tag",
		"GET /kobo/:authToken/v1/library/:bookId/metadata":   "Kobo metadata",
		"GET /kobo/:authToken/v1/library/:bookId/state":      "Kobo state",
		"PUT /kobo/:authToken/v1/library/:bookId/state":      "Kobo update state",
		"GET /kobo/:authToken/v1/download/:bookId/*filename": "Kobo download",
	})
}

func TestTransientBooksHandler_RegisterRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	NewTransientBooksHandler(nil, nil).RegisterRoutes(router.Group("/api/v1"))

	assertRouteSetContains(t, router, map[string]string{
		"POST /api/v1/transient-books":                      "transient books scan",
		"DELETE /api/v1/transient-books":                    "transient books delete all",
		"POST /api/v1/transient-books/:id/analyze":          "transient book analyze",
		"GET /api/v1/transient-books/:id/pages/:pageNumber": "transient book page",
	})
}

func assertRouteSetContains(t *testing.T, router *gin.Engine, expected map[string]string) {
	t.Helper()

	routes := make(map[string]struct{}, len(router.Routes()))
	for _, route := range router.Routes() {
		routes[route.Method+" "+route.Path] = struct{}{}
	}

	for route, desc := range expected {
		if _, ok := routes[route]; !ok {
			t.Fatalf("missing route for %s: %s", desc, route)
		}
	}
}
