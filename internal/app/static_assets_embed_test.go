//go:build embed_ui

package app

import (
	"compress/gzip"
	"io"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/andybalholm/brotli"
	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/webui"
	"github.com/stretchr/testify/require"
)

// Exercise the real generated files included by go:embed, not only test fixtures.
func TestBuiltEmbeddedUIDeliversCompressedAssets(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	(&App{}).setupEmbeddedStaticFileServing(router)
	index := staticRequest(router, http.MethodGet, "/", http.Header{"Accept-Encoding": {"br"}})
	require.Equal(t, 200, index.Code)
	require.Equal(t, "br", index.Header().Get("Content-Encoding"))
	require.Equal(t, "no-cache", index.Header().Get("Cache-Control"))
	html, err := io.ReadAll(brotli.NewReader(index.Body))
	require.NoError(t, err)
	entry := regexp.MustCompile("<script[^>]+src=\"([^\"]+)\"").FindSubmatch(html)
	require.Len(t, entry, 2)
	entryPath := strings.TrimPrefix(string(entry[1]), ".")
	response := staticRequest(router, http.MethodGet, "/series/test"+entryPath, http.Header{"Accept-Encoding": {"gzip"}})
	require.Equal(t, 200, response.Code)
	require.Equal(t, "gzip", response.Header().Get("Content-Encoding"))
	require.Equal(t, "public, max-age=31536000, immutable", response.Header().Get("Cache-Control"))
	decoder, err := gzip.NewReader(response.Body)
	require.NoError(t, err)
	defer decoder.Close()
	delivered, err := io.ReadAll(decoder)
	require.NoError(t, err)
	original, err := webui.GetFileSystem().Open(strings.TrimPrefix(entryPath, "/"))
	require.NoError(t, err)
	defer original.Close()
	expected, err := io.ReadAll(original)
	require.NoError(t, err)
	require.Equal(t, expected, delivered)
	cached := staticRequest(router, http.MethodGet, entryPath, http.Header{
		"Accept-Encoding": {"gzip"}, "If-None-Match": {response.Header().Get("ETag")},
	})
	require.Equal(t, 304, cached.Code)
	require.Empty(t, cached.Body.Bytes())
}
