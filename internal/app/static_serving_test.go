package app

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func newSPATestRouter(t *testing.T) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	mapFS := fstest.MapFS{
		"index.html":              {Data: []byte("<html>spa</html>")},
		"favicon.ico":             {Data: []byte("icon")},
		"assets/index-a1.js":      {Data: []byte("bundler-js")},
		"assets/index-a1.css":     {Data: []byte("bundler-css")},
		"assets/font-w2.woff2":    {Data: []byte("font")},
		"js/legacy-a1.js":         {Data: []byte("legacy-js")},
		"img/logo-a1.png":         {Data: []byte("logo")},
		"readium/inject-a1.js":    {Data: []byte("readium")},
		"fonts/user-font-a1.woff": {Data: []byte("user-font")},
	}
	router := gin.New()
	router.NoRoute(newStaticAssetServer(http.FS(mapFS), true).serveSPA)
	return router
}

func spaGet(t *testing.T, router *gin.Engine, path string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w
}

func TestEmbeddedSPAServesViteAssetsAtRootAndDeepLinks(t *testing.T) {
	router := newSPATestRouter(t)
	for _, path := range []string{
		"/assets/index-a1.js",
		"/series/assets/index-a1.js",
		"/libraries/lib-1/books/assets/index-a1.js",
	} {
		t.Run(path, func(t *testing.T) {
			w := spaGet(t, router, path)
			require.Equal(t, http.StatusOK, w.Code)
			require.Equal(t, "bundler-js", w.Body.String())
		})
	}
}

func TestEmbeddedSPAServesLegacyPrefixedAssetsOnDeepLinks(t *testing.T) {
	router := newSPATestRouter(t)
	for path, body := range map[string]string{
		"/series/js/legacy-a1.js":         "legacy-js",
		"/series/img/logo-a1.png":         "logo",
		"/series/fonts/user-font-a1.woff": "user-font",
	} {
		t.Run(path, func(t *testing.T) {
			w := spaGet(t, router, path)
			require.Equal(t, http.StatusOK, w.Code)
			require.Equal(t, body, w.Body.String())
		})
	}
}

func TestEmbeddedSPAFallsBackToIndexForClientRoutes(t *testing.T) {
	router := newSPATestRouter(t)
	for _, path := range []string{"/", "/series/123", "/libraries", "/book/abc/epub"} {
		t.Run(path, func(t *testing.T) {
			w := spaGet(t, router, path)
			require.Equal(t, http.StatusOK, w.Code)
			require.Equal(t, "<html>spa</html>", w.Body.String())
		})
	}
}

func TestEmbeddedSPAServesRootLevelStaticFiles(t *testing.T) {
	router := newSPATestRouter(t)
	w := spaGet(t, router, "/favicon.ico")
	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, "icon", w.Body.String())
	w = spaGet(t, router, "/readium/inject-a1.js")
	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, "readium", w.Body.String())
}

func TestEmbeddedSPABypassesAPIAndMissingAssets(t *testing.T) {
	router := newSPATestRouter(t)
	for _, path := range []string{"/api/v1/books", "/sse/v1/events", "/opds/v1.2/catalog", "/swagger/index.html"} {
		t.Run(path, func(t *testing.T) {
			w := spaGet(t, router, path)
			require.Equal(t, http.StatusNotFound, w.Code)
		})
	}
	w := spaGet(t, router, "/series/assets/missing-ff99.js")
	require.Equal(t, http.StatusNotFound, w.Code)
	require.NotContains(t, w.Body.String(), "<html>")
}

func TestLocalStaticServingServesViteAssetsAndFallsBackToIndex(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "assets"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "assets", "index-a1.js"), []byte("bundler-js"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "index.html"), []byte("<html>spa</html>"), 0o644))

	gin.SetMode(gin.TestMode)
	router := gin.New()
	(&App{}).setupLocalStaticFileServing(router, dir)

	w := spaGet(t, router, "/assets/index-a1.js")
	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, "bundler-js", w.Body.String())

	w = spaGet(t, router, "/libraries/lib-1/books")
	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, "<html>spa</html>", w.Body.String())

	w = spaGet(t, router, "/api/v1/books")
	require.Equal(t, http.StatusNotFound, w.Code)
}
