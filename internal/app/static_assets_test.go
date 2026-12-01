package app

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/andybalholm/brotli"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

const staticTestAsset = "assets/app-AbCd1234.js"

type staticFixture struct {
	router *gin.Engine
	dir    string
	files  map[string][]byte
}

func newStaticFixture(t *testing.T, local bool) staticFixture {
	t.Helper()
	gin.SetMode(gin.TestMode)
	files := map[string][]byte{
		"index.html":        []byte("<html>production application</html>"),
		staticTestAsset:     []byte(strings.Repeat("console.log('application');\n", 100)),
		"assets/runtime.js": []byte("runtime"),
		"assets/ReadiumCSS-before.css-AbCd1234.resource": []byte(strings.Repeat("body { color: black; }\n", 100)),
		"manifest.json":                []byte("{}"),
		"assets/folder/child.js":       []byte("child"),
		"assets/orphan-AbCd1234.js.gz": []byte("orphan"),
	}
	for _, name := range []string{"index.html", staticTestAsset, "assets/ReadiumCSS-before.css-AbCd1234.resource"} {
		var gz, br bytes.Buffer
		gzipWriter := gzip.NewWriter(&gz)
		_, err := gzipWriter.Write(files[name])
		require.NoError(t, err)
		require.NoError(t, gzipWriter.Close())
		brotliWriter := brotli.NewWriter(&br)
		_, err = brotliWriter.Write(files[name])
		require.NoError(t, err)
		require.NoError(t, brotliWriter.Close())
		files[name+".gz"] = gz.Bytes()
		files[name+".br"] = br.Bytes()
	}
	router := gin.New()
	router.Use(func(c *gin.Context) { c.Header("Vary", "Origin") })
	fixture := staticFixture{router: router, files: files}
	if local {
		fixture.dir = t.TempDir()
		modified := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
		for name, data := range files {
			file := filepath.Join(fixture.dir, filepath.FromSlash(name))
			require.NoError(t, os.MkdirAll(filepath.Dir(file), 0o755))
			require.NoError(t, os.WriteFile(file, data, 0o644))
			require.NoError(t, os.Chtimes(file, modified, modified))
		}
		(&App{}).setupLocalStaticFileServing(router, fixture.dir)
	} else {
		embedded := fstest.MapFS{}
		for name, data := range files {
			embedded[name] = &fstest.MapFile{Data: data}
		}
		router.NoRoute(newStaticAssetServer(http.FS(embedded), true).serveSPA)
	}
	return fixture
}

func staticRequest(router *gin.Engine, method, target string, headers http.Header) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, target, nil)
	for name, values := range headers {
		request.Header[name] = values
	}
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	return response
}

func TestStaticEncodingNegotiation(t *testing.T) {
	tests := []struct {
		name     string
		accept   []string
		encoding string
		status   int
	}{
		{"absent", nil, "", 200},
		{"empty", []string{""}, "", 200},
		{"gzip", []string{"gzip"}, "gzip", 200},
		{"brotli preferred on tie", []string{"gzip, br"}, "br", 200},
		{"weighted", []string{"br;q=0.2, gzip;q=0.8"}, "gzip", 200},
		{"explicit zero beats wildcard", []string{"br;q=0, *;q=0.5"}, "gzip", 200},
		{"identity preference", []string{"identity;q=1, gzip;q=0.5"}, "", 200},
		{"unknown coding", []string{"compress"}, "", 200},
		{"wildcard excluded", []string{"*;q=0"}, "", 406},
		{"all excluded", []string{"identity;q=0, br;q=0, gzip;q=0"}, "", 406},
		{"explicit identity beats wildcard exclusion", []string{"*;q=0, identity;q=1"}, "", 200},
		{"unknown only with identity excluded", []string{"deflate, identity;q=0"}, "", 406},
		{"multiple field lines", []string{"gzip;q=0.5", "br;q=1"}, "br", 200},
		{"malformed weight", []string{"br;q=NaN, gzip;q=0.5"}, "gzip", 200},
		{"out of bounds weight", []string{"br;q=2, gzip;q=0.5"}, "gzip", 200},
		{"duplicate exclusion", []string{"br;q=0, br;q=1, gzip"}, "gzip", 200},
	}
	for _, local := range []bool{false, true} {
		t.Run(map[bool]string{false: "embedded", true: "local"}[local], func(t *testing.T) {
			fixture := newStaticFixture(t, local)
			for _, test := range tests {
				t.Run(test.name, func(t *testing.T) {
					response := staticRequest(fixture.router, http.MethodGet, "/"+staticTestAsset, http.Header{"Accept-Encoding": test.accept})
					require.Equal(t, test.status, response.Code)
					require.Equal(t, test.encoding, response.Header().Get("Content-Encoding"))
					vary := strings.Join(response.Header().Values("Vary"), ",")
					require.Contains(t, vary, "Origin")
					require.Contains(t, vary, "Accept-Encoding")
					if response.Code != http.StatusOK {
						require.Empty(t, response.Body.Bytes())
						return
					}
					var body io.Reader = response.Body
					if test.encoding == "gzip" {
						reader, err := gzip.NewReader(body)
						require.NoError(t, err)
						defer reader.Close()
						body = reader
					} else if test.encoding == "br" {
						body = brotli.NewReader(body)
					}
					decoded, err := io.ReadAll(body)
					require.NoError(t, err)
					require.Equal(t, fixture.files[staticTestAsset], decoded)
					require.Contains(t, response.Header().Get("Content-Type"), "javascript")
				})
			}
			missing := staticRequest(fixture.router, http.MethodGet, "/assets/runtime.js", http.Header{"Accept-Encoding": {"br, gzip"}})
			require.Equal(t, 200, missing.Code)
			require.Empty(t, missing.Header().Get("Content-Encoding"))
			refused := staticRequest(fixture.router, http.MethodGet, "/assets/runtime.js", http.Header{"Accept-Encoding": {"gzip, identity;q=0"}})
			require.Equal(t, 406, refused.Code)
		})
	}
}

func TestStaticCacheValidatorsAndRoutes(t *testing.T) {
	for _, local := range []bool{false, true} {
		t.Run(map[bool]string{false: "embedded", true: "local"}[local], func(t *testing.T) {
			fixture := newStaticFixture(t, local)
			for _, target := range []string{"/" + staticTestAsset, "/libraries/one/" + staticTestAsset, "/assets/ReadiumCSS-before.css-AbCd1234.resource"} {
				response := staticRequest(fixture.router, http.MethodGet, target, nil)
				require.Equal(t, 200, response.Code)
				require.Equal(t, "public, max-age=31536000, immutable", response.Header().Get("Cache-Control"))
			}
			for _, target := range []string{"/", "/index.html", "/series/abc", "/assets/runtime.js", "/manifest.json"} {
				response := staticRequest(fixture.router, http.MethodGet, target, nil)
				require.Equal(t, 200, response.Code)
				require.Equal(t, "no-cache", response.Header().Get("Cache-Control"))
				require.NotEmpty(t, response.Header().Get("ETag"))
				if local {
					require.NotEmpty(t, response.Header().Get("Last-Modified"))
				} else {
					require.Empty(t, response.Header().Get("Last-Modified"))
				}
			}
			tags := map[string]string{}
			for _, encoding := range []string{"identity", "gzip", "br"} {
				headers := http.Header{"Accept-Encoding": {encoding}}
				first := staticRequest(fixture.router, http.MethodGet, "/series/abc", headers)
				require.Equal(t, 200, first.Code)
				tag := first.Header().Get("ETag")
				for _, previous := range tags {
					require.NotEqual(t, previous, tag)
				}
				tags[encoding] = tag
				headers.Set("If-None-Match", tag)
				cached := staticRequest(fixture.router, http.MethodGet, "/series/abc", headers)
				require.Equal(t, 304, cached.Code)
				require.Empty(t, cached.Body.Bytes())
				require.Empty(t, cached.Header().Get("Content-Length"))
				require.Equal(t, tag, cached.Header().Get("ETag"))
				require.Equal(t, "no-cache", cached.Header().Get("Cache-Control"))
				require.Contains(t, strings.Join(cached.Header().Values("Vary"), ","), "Accept-Encoding")
			}
			changedEncoding := staticRequest(fixture.router, http.MethodGet, "/", http.Header{
				"Accept-Encoding": {"br"}, "If-None-Match": {tags["identity"]},
			})
			require.Equal(t, 200, changedEncoding.Code)
			css := staticRequest(fixture.router, http.MethodGet, "/reader/assets/ReadiumCSS-before.css-AbCd1234.resource", http.Header{"Accept-Encoding": {"br"}})
			require.Equal(t, 200, css.Code)
			require.Equal(t, "text/css; charset=utf-8", css.Header().Get("Content-Type"))
		})
	}
}

func TestStaticHEADRangeAndPreconditions(t *testing.T) {
	for _, local := range []bool{false, true} {
		t.Run(map[bool]string{false: "embedded", true: "local"}[local], func(t *testing.T) {
			fixture := newStaticFixture(t, local)
			target := "/" + staticTestAsset
			for _, method := range []string{http.MethodGet, http.MethodHead} {
				response := staticRequest(fixture.router, method, target, http.Header{"Accept-Encoding": {"gzip"}})
				require.Equal(t, 200, response.Code)
				require.Equal(t, strconv.Itoa(len(fixture.files[staticTestAsset+".gz"])), response.Header().Get("Content-Length"))
				if method == http.MethodHead {
					require.Empty(t, response.Body.Bytes())
				}
			}
			failed := staticRequest(fixture.router, http.MethodGet, target, http.Header{
				"Accept-Encoding": {"gzip"}, "If-Match": {"\"wrong\""},
			})
			require.Equal(t, 412, failed.Code)
			require.Empty(t, failed.Body.Bytes())
			require.Empty(t, failed.Header().Get("Content-Length"))
			require.Empty(t, failed.Header().Get("Content-Encoding"))

			partial := staticRequest(fixture.router, http.MethodGet, target, http.Header{
				"Accept-Encoding": {"br, gzip"}, "Range": {"bytes=0-3"},
			})
			require.Equal(t, 206, partial.Code)
			require.Empty(t, partial.Header().Get("Content-Encoding"))
			require.Equal(t, fixture.files[staticTestAsset][:4], partial.Body.Bytes())
			multipart := staticRequest(fixture.router, http.MethodGet, target, http.Header{
				"Accept-Encoding": {"gzip"}, "Range": {"bytes=0-3,10-13"},
			})
			require.Equal(t, 206, multipart.Code)
			require.Contains(t, multipart.Header().Get("Content-Type"), "multipart/byteranges")
			require.Empty(t, multipart.Header().Get("Content-Encoding"))
			encodedRange := staticRequest(fixture.router, http.MethodGet, target, http.Header{
				"Accept-Encoding": {"gzip, identity;q=0"}, "Range": {"bytes=0-3"},
			})
			require.Equal(t, 200, encodedRange.Code)
			require.Equal(t, fixture.files[staticTestAsset+".gz"], encodedRange.Body.Bytes())
			headRange := staticRequest(fixture.router, http.MethodHead, target, http.Header{
				"Accept-Encoding": {"gzip"}, "Range": {"bytes=0-3"},
			})
			require.Equal(t, 200, headRange.Code)
			require.Empty(t, headRange.Body.Bytes())
			require.Equal(t, strconv.Itoa(len(fixture.files[staticTestAsset+".gz"])), headRange.Header().Get("Content-Length"))
			ifRange := staticRequest(fixture.router, http.MethodGet, target, http.Header{
				"Range": {"bytes=0-3"}, "If-Range": {"\"outdated\""},
			})
			require.Equal(t, 200, ifRange.Code)
			require.Equal(t, fixture.files[staticTestAsset], ifRange.Body.Bytes())
		})
	}
}

func TestStaticRejectsMissingAssetsDirectoriesAndTraversal(t *testing.T) {
	for _, local := range []bool{false, true} {
		t.Run(map[bool]string{false: "embedded", true: "local"}[local], func(t *testing.T) {
			fixture := newStaticFixture(t, local)
			for _, target := range []string{
				"/assets/missing.js", "/series/assets/missing.resource", "/favicon.ico",
				"/assets/orphan-AbCd1234.js", "/assets", "/assets/folder/",
				"/assets/../index.html", "/assets/%2e%2e/index.html", "/assets/%5cindex.html", "/.env",
				"/api", "/api/v1/missing", "/sse", "/sse/v1/events", "/opds/v2", "/swagger/index.html",
			} {
				response := staticRequest(fixture.router, http.MethodGet, target, http.Header{"Accept-Encoding": {"br"}})
				require.Equal(t, 404, response.Code, target)
				require.NotContains(t, response.Body.String(), "<html>", target)
				require.Empty(t, response.Header().Get("Content-Encoding"), target)
			}
			post := staticRequest(fixture.router, http.MethodPost, "/"+staticTestAsset, nil)
			require.Equal(t, 405, post.Code)
			require.Equal(t, "GET, HEAD", post.Header().Get("Allow"))
		})
	}
}

func TestLocalStaticRevalidatesReusedMetadataAndSkipsStaleSidecars(t *testing.T) {
	fixture := newStaticFixture(t, true)
	target := "/" + staticTestAsset
	first := staticRequest(fixture.router, http.MethodGet, target, nil)
	file := filepath.Join(fixture.dir, filepath.FromSlash(staticTestAsset))
	info, err := os.Stat(file)
	require.NoError(t, err)
	replacement := bytes.Repeat([]byte("x"), len(fixture.files[staticTestAsset]))
	require.NoError(t, os.WriteFile(file, replacement, 0o644))
	require.NoError(t, os.Chtimes(file, info.ModTime(), info.ModTime()))
	second := staticRequest(fixture.router, http.MethodGet, target, http.Header{"If-None-Match": {first.Header().Get("ETag")}})
	require.Equal(t, 200, second.Code)
	require.NotEqual(t, first.Header().Get("ETag"), second.Header().Get("ETag"))
	require.Equal(t, replacement, second.Body.Bytes())

	newer := info.ModTime().Add(time.Minute)
	require.NoError(t, os.Chtimes(file, newer, newer))
	stale := staticRequest(fixture.router, http.MethodGet, target, http.Header{"Accept-Encoding": {"br, gzip"}})
	require.Equal(t, 200, stale.Code)
	require.Empty(t, stale.Header().Get("Content-Encoding"))
	require.Equal(t, replacement, stale.Body.Bytes())
}

func TestStaticUnavailableBuildReturnsNotFound(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.NoRoute(newStaticAssetServer(nil, true).serveSPA)
	response := staticRequest(router, http.MethodGet, "/", nil)
	require.Equal(t, 404, response.Code)
}
