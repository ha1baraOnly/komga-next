package handler

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"image"
	"io"
	"mime"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/service"
	imageprocessor "github.com/ha1baraOnly/komga-next/internal/infrastructure/image"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/middleware"
	"github.com/stretchr/testify/require"
)

type bookMediaHTTPService struct {
	service.BookService
	book                                                                        *model.Book
	media                                                                       *model.Media
	data                                                                        []byte
	bookCalls, mediaCalls, streamCalls, imageCalls, contentCalls, resourceCalls int
	pageIndex                                                                   int
	format                                                                      string
	streams                                                                     []*pageThumbnailReadCloser
}

type bookMediaHTTPStream struct {
	*pageThumbnailReadCloser
	version string
	size    int64
}

func (s *bookMediaHTTPStream) ContentVersion() string { return s.version }
func (s *bookMediaHTTPStream) ContentSize() int64     { return s.size }

func (s *bookMediaHTTPService) FindByID(context.Context, string) (*model.Book, error) {
	s.bookCalls++
	return s.book, nil
}
func (s *bookMediaHTTPService) GetMedia(context.Context, string) (*model.Media, error) {
	s.mediaCalls++
	return s.media, nil
}
func (s *bookMediaHTTPService) GetPageStream(_ context.Context, _ string, page int) (io.ReadCloser, string, int64, error) {
	s.streamCalls++
	s.pageIndex = page
	stream := &pageThumbnailReadCloser{Reader: bytes.NewReader(s.data)}
	s.streams = append(s.streams, stream)
	return &bookMediaHTTPStream{pageThumbnailReadCloser: stream, version: fmt.Sprintf("%x", sha256.Sum256(s.data)), size: int64(len(s.data))}, "image/png", int64(len(s.data)), nil
}
func (s *bookMediaHTTPService) GetPageImageContent(_ context.Context, _ string, page int, format string) ([]byte, string, error) {
	s.imageCalls++
	s.pageIndex, s.format = page, format
	if format == "png" {
		return s.data, "image/png", nil
	}
	data, err := imageprocessor.NewImageService().ConvertToJPEG(s.data)
	return data, "image/jpeg", err
}
func (s *bookMediaHTTPService) GetPageContent(_ context.Context, _ string, page int) ([]byte, string, error) {
	s.contentCalls++
	s.pageIndex = page
	return []byte("%PDF-1.4 page"), "application/pdf", nil
}
func (s *bookMediaHTTPService) GetResourceContent(context.Context, string, string) ([]byte, string, error) {
	s.resourceCalls++
	return []byte("<html>chapter</html>"), "application/xhtml+xml", nil
}

func newBookMediaHTTPFixture(t *testing.T) (*contentAuthorizationFixture, *bookMediaHTTPService, *BookHandler) {
	t.Helper()
	f := newContentAuthorizationFixture(t)
	modified := time.Date(2024, 3, 5, 12, 30, 40, 123456789, time.UTC)
	s := &bookMediaHTTPService{
		book:  &model.Book{ID: "visible-a", Name: "Example", FileHash: "file-hash", FileLastModified: modified},
		media: &model.Media{BookID: "visible-a", MediaType: string(model.MediaTypeZIP), Status: model.MediaStatusReady, PageCount: 1, UpdatedAt: modified},
		data:  pageThumbnailPNG(t, 12, 20),
	}
	s.book.URL = filepath.Join(t.TempDir(), "chapter \"one\".cbz")
	require.NoError(t, os.WriteFile(s.book.URL, s.data, 0600))
	h := NewBookHandler(s, WithBookUserService(f.users), WithBookDtoRepo(f.books), WithPageThumbnailProcessor(imageprocessor.NewImageService()))
	f.router = gin.New()
	f.router.Use(func(c *gin.Context) { c.Header("Vary", "Origin"); c.Next() })
	f.router.Use(middleware.AuthMiddleware(middleware.AuthConfig{JWTService: f.jwt}))
	h.RegisterRoutes(f.router.Group("/api/v1"))
	f.router.GET("/opds/v2/books/:id/pages/:pageNumber", middleware.RequireRole("PAGE_STREAMING"), h.GetOPDSPage)
	return f, s, h
}

func bookMediaRequest(t *testing.T, f *contentAuthorizationFixture, path, user string, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	return f.serve(t, req, user)
}

func TestBookMediaHTTPConversionAndConditionalRequests(t *testing.T) {
	f, s, _ := newBookMediaHTTPFixture(t)
	path := "/api/v1/books/visible-a/pages/1"
	original := bookMediaRequest(t, f, path, "reader", nil)
	require.Equal(t, http.StatusOK, original.Code)
	require.Equal(t, s.data, original.Body.Bytes())
	etag, modified := original.Header().Get("ETag"), s.media.UpdatedAt.UTC().Format(http.TimeFormat)
	require.NotEmpty(t, etag)
	require.Empty(t, original.Header().Get("Last-Modified"))
	require.Contains(t, original.Header().Get("Cache-Control"), "private")
	for _, token := range []string{"Accept", "Origin", "Cookie", "Authorization"} {
		require.Contains(t, strings.Join(original.Header().Values("Vary"), ","), token)
	}
	require.True(t, s.streams[0].closed)

	for _, headers := range []map[string]string{
		{"If-None-Match": strings.TrimPrefix(etag, "W/"), "Range": "bytes=0-2"},
		{"If-None-Match": "\"unrelated\", " + etag},
		{"If-None-Match": "*"},
	} {
		calls := s.streamCalls
		w := bookMediaRequest(t, f, path, "reader", headers)
		require.Equal(t, http.StatusNotModified, w.Code, w.Body.String())
		require.Empty(t, w.Body.Bytes())
		require.Equal(t, etag, w.Header().Get("ETag"))
		require.Equal(t, calls+1, s.streamCalls, "304 must validate an actually opened entry")
		require.True(t, s.streams[len(s.streams)-1].closed)
	}
	mismatch := bookMediaRequest(t, f, path, "reader", map[string]string{"If-None-Match": "\"different\"", "If-Modified-Since": modified})
	require.Equal(t, http.StatusOK, mismatch.Code, "If-None-Match takes precedence over date validation")
	dateOnly := bookMediaRequest(t, f, path, "reader", map[string]string{"If-Modified-Since": modified})
	require.Equal(t, http.StatusOK, dateOnly.Code, "database dates are not page validators")

	converted := bookMediaRequest(t, f, path+"?convert=jpeg", "reader", map[string]string{"If-None-Match": etag, "If-Modified-Since": modified})
	require.Equal(t, http.StatusOK, converted.Code)
	require.Equal(t, "image/jpeg", converted.Header().Get("Content-Type"))
	require.NotEqual(t, etag, converted.Header().Get("ETag"))
	config, format, err := image.DecodeConfig(bytes.NewReader(converted.Body.Bytes()))
	require.NoError(t, err)
	require.Equal(t, "jpeg", format)
	require.Equal(t, 12, config.Width)
	require.Equal(t, 20, config.Height)
	cached := bookMediaRequest(t, f, path+"?convert=JPEG", "reader", map[string]string{"If-None-Match": converted.Header().Get("ETag")})
	require.Equal(t, http.StatusNotModified, cached.Code)

	raw := bookMediaRequest(t, f, path+"/raw?convert=not-a-format", "reader", map[string]string{"If-None-Match": converted.Header().Get("ETag")})
	require.Equal(t, http.StatusOK, raw.Code)
	require.Equal(t, s.data, raw.Body.Bytes())
	require.Equal(t, "image/png", raw.Header().Get("Content-Type"))
	require.NotEqual(t, converted.Header().Get("ETag"), raw.Header().Get("ETag"))
	calls := s.streamCalls
	for _, bad := range []string{path + "?convert=webp", "/api/v1/books/visible-a/pages/2", "/api/v1/books/visible-a/pages/0"} {
		w := bookMediaRequest(t, f, bad, "reader", map[string]string{"If-None-Match": "*"})
		require.Equal(t, http.StatusBadRequest, w.Code)
		require.Equal(t, calls, s.streamCalls, "invalid representations must not produce 304 or read page bytes")
	}
}

func TestBookMediaHTTPRangesAndFileAliases(t *testing.T) {
	for _, suffix := range []string{"/pages/1", "/pages/1/raw", "/file", "/file/display.cbz", "/file/"} {
		t.Run(suffix, func(t *testing.T) {
			f, s, _ := newBookMediaHTTPFixture(t)
			user := "reader"
			if strings.HasPrefix(suffix, "/file") {
				user = "downloader"
			}
			path := "/api/v1/books/visible-a" + suffix
			full := bookMediaRequest(t, f, path, user, nil)
			require.Equal(t, http.StatusOK, full.Code)
			require.Equal(t, s.data, full.Body.Bytes())
			etag := full.Header().Get("ETag")
			rangeHeaders := map[string]string{"Range": "bytes=2-8", "If-Range": etag}
			if strings.HasPrefix(etag, "W/") {
				weak := bookMediaRequest(t, f, path, user, rangeHeaders)
				require.Equal(t, http.StatusOK, weak.Code, "If-Range requires a strong validator")
				require.Equal(t, s.data, weak.Body.Bytes())
				delete(rangeHeaders, "If-Range")
			}
			ranged := bookMediaRequest(t, f, path, user, rangeHeaders)
			require.Equal(t, http.StatusPartialContent, ranged.Code, ranged.Body.String())
			require.Equal(t, s.data[2:9], ranged.Body.Bytes())
			require.Equal(t, fmt.Sprintf("bytes 2-8/%d", len(s.data)), ranged.Header().Get("Content-Range"))
			require.Equal(t, "7", ranged.Header().Get("Content-Length"))
			require.Contains(t, ranged.Header().Get("Cache-Control"), "private")
			stale := bookMediaRequest(t, f, path, user, map[string]string{"Range": "bytes=2-8", "If-Range": "\"old-representation\""})
			require.Equal(t, http.StatusOK, stale.Code)
			require.Equal(t, s.data, stale.Body.Bytes())
			invalid := bookMediaRequest(t, f, path, user, map[string]string{"Range": "bytes=" + strconv.Itoa(len(s.data)) + "-"})
			require.Equal(t, http.StatusRequestedRangeNotSatisfiable, invalid.Code)
			if strings.HasPrefix(suffix, "/pages") {
				require.Equal(t, "no-store", invalid.Header().Get("Cache-Control"))
				require.Empty(t, invalid.Header().Get("ETag"))
			} else {
				require.Contains(t, invalid.Header().Get("Cache-Control"), "private")
			}
			require.Equal(t, fmt.Sprintf("bytes */%d", len(s.data)), invalid.Header().Get("Content-Range"))
			cached := bookMediaRequest(t, f, path, user, map[string]string{"If-None-Match": etag, "Range": "bytes=2-8"})
			require.Equal(t, http.StatusNotModified, cached.Code)
			for _, stream := range s.streams {
				require.True(t, stream.closed)
			}
			if strings.HasPrefix(suffix, "/file") {
				_, params, err := mime.ParseMediaType(full.Header().Get("Content-Disposition"))
				require.NoError(t, err)
				require.Equal(t, filepath.Base(s.book.URL), params["filename"])
			}
		})
	}
	for _, suffix := range []string{"/file/nested/name.cbz", "/file/name.cbz/", "/file/a%2Fb.cbz", "/file/a%5Cb.cbz", "/file/.."} {
		f, s, _ := newBookMediaHTTPFixture(t)
		w := bookMediaRequest(t, f, "/api/v1/books/visible-a"+suffix, "downloader", map[string]string{"If-None-Match": "*"})
		require.Equal(t, http.StatusNotFound, w.Code, suffix)
		require.Zero(t, s.bookCalls+s.mediaCalls)
	}
}

func TestBookMediaHTTPAuthorizationBeforeValidatorsAndRanges(t *testing.T) {
	for _, tc := range []struct {
		path, user string
		status     int
	}{
		{"/api/v1/books/visible-a/pages/1", "downloader", 403},
		{"/api/v1/books/visible-a/pages/1/raw", "admin", 403},
		{"/api/v1/books/visible-a/file", "reader", 403},
		{"/api/v1/books/hidden/pages/1", "reader", 404},
		{"/api/v1/books/hidden/file/name.cbz", "downloader", 404},
		{"/api/v1/books/hidden/resource/chapter.xhtml", "reader", 404},
		{"/opds/v2/books/hidden/pages/1", "reader", 404},
		{"/api/v1/books/visible-a/pages/1", "", 401},
	} {
		t.Run(tc.path+"/"+tc.user, func(t *testing.T) {
			f, s, _ := newBookMediaHTTPFixture(t)
			w := bookMediaRequest(t, f, tc.path, tc.user, map[string]string{"If-None-Match": "*", "If-Modified-Since": time.Now().UTC().Format(http.TimeFormat), "Range": "bytes=0-3"})
			require.Equal(t, tc.status, w.Code)
			require.Zero(t, s.bookCalls+s.mediaCalls+s.streamCalls+s.resourceCalls)
			require.Empty(t, w.Header().Get("ETag"))
		})
	}
}

func TestBookMediaHTTPPDFNegotiationAndCacheIsolation(t *testing.T) {
	for _, tc := range []struct {
		name, path, accept, wantType string
		image                        bool
	}{
		{"rest default", "/api/v1/books/visible-a/pages/1", "", "image/jpeg", true},
		{"rest image preference", "/api/v1/books/visible-a/pages/1", "application/pdf;q=0.5,image/png;q=0.9", "image/jpeg", true},
		{"rest pdf", "/api/v1/books/visible-a/pages/1", "application/pdf", "application/pdf", false},
		{"rest raw", "/api/v1/books/visible-a/pages/1/raw?convert=png", "image/png", "application/pdf", false},
		{"opds ignores pdf accept", "/opds/v2/books/visible-a/pages/1", "application/pdf", "image/jpeg", true},
		{"opds png", "/opds/v2/books/visible-a/pages/1?convert=png", "application/pdf", "image/png", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, s, _ := newBookMediaHTTPFixture(t)
			s.media.MediaType = string(model.MediaTypePDF)
			w := bookMediaRequest(t, f, tc.path, "reader", map[string]string{"Accept": tc.accept})
			require.Equal(t, http.StatusOK, w.Code, w.Body.String())
			require.Equal(t, tc.wantType, w.Header().Get("Content-Type"))
			require.Equal(t, 0, s.pageIndex)
			if tc.image {
				require.Equal(t, 1, s.imageCalls)
				require.Zero(t, s.contentCalls)
			} else {
				require.Equal(t, 1, s.contentCalls)
				require.Zero(t, s.imageCalls)
			}
		})
	}
	f, s, _ := newBookMediaHTTPFixture(t)
	s.media.MediaType = string(model.MediaTypePDF)
	path := "/api/v1/books/visible-a/pages/1"
	pdf := bookMediaRequest(t, f, path, "reader", map[string]string{"Accept": "application/pdf"})
	img := bookMediaRequest(t, f, path, "reader", map[string]string{"Accept": "image/*", "If-None-Match": pdf.Header().Get("ETag"), "If-Modified-Since": pdf.Header().Get("Last-Modified")})
	require.Equal(t, http.StatusOK, img.Code)
	require.NotEqual(t, pdf.Header().Get("ETag"), img.Header().Get("ETag"))
	require.Equal(t, "image/jpeg", img.Header().Get("Content-Type"))
}

func TestBookMediaHTTPResourceCacheAndRanges(t *testing.T) {
	f, s, _ := newBookMediaHTTPFixture(t)
	s.media.MediaType = string(model.MediaTypeEPUB)
	path := "/api/v1/books/visible-a/resource/Text/chapter.xhtml"
	full := bookMediaRequest(t, f, path, "reader", nil)
	require.Equal(t, http.StatusOK, full.Code)
	require.NotEmpty(t, full.Header().Get("ETag"))
	require.NotEmpty(t, full.Header().Get("Last-Modified"))
	require.Contains(t, full.Header().Get("Content-Security-Policy"), "script-src 'none'")
	cached := bookMediaRequest(t, f, path, "reader", map[string]string{"If-None-Match": full.Header().Get("ETag")})
	require.Equal(t, http.StatusNotModified, cached.Code)
	require.Contains(t, cached.Header().Get("Content-Security-Policy"), "script-src 'none'")
	ranged := bookMediaRequest(t, f, path, "reader", map[string]string{"Range": "bytes=0-5"})
	require.Equal(t, http.StatusPartialContent, ranged.Code)
	require.Equal(t, "<html>", ranged.Body.String())
}

type bookMediaHTTPThumbnails struct {
	service.ThumbnailService
	data  []byte
	calls int
}

func (s *bookMediaHTTPThumbnails) GetBookThumbnail(context.Context, string) ([]byte, string, error) {
	s.calls++
	return s.data, "image/png", nil
}

func TestBookMediaHTTPThumbnailJPEGAndSmall(t *testing.T) {
	f, _, h := newBookMediaHTTPFixture(t)
	thumbs := &bookMediaHTTPThumbnails{data: pageThumbnailPNG(t, 900, 600)}
	h.thumbnailService = thumbs
	f.router.GET("/opds/v2/books/:id/thumbnail", h.GetOPDSThumbnail)
	f.router.GET("/opds/v2/books/:id/thumbnail/small", h.GetOPDSThumbnailSmall)
	path := "/opds/v2/books/visible-a/thumbnail"
	full := bookMediaRequest(t, f, path, "reader", nil)
	small := bookMediaRequest(t, f, path+"/small", "reader", nil)
	for i, w := range []*httptest.ResponseRecorder{full, small} {
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		require.Equal(t, "image/jpeg", w.Header().Get("Content-Type"))
		config, format, err := image.DecodeConfig(bytes.NewReader(w.Body.Bytes()))
		require.NoError(t, err)
		require.Equal(t, "jpeg", format)
		if i == 0 {
			require.Equal(t, 900, config.Width)
			require.Equal(t, 600, config.Height)
		} else {
			require.Equal(t, 300, config.Width)
			require.Equal(t, 200, config.Height)
		}
	}
	require.NotEqual(t, full.Header().Get("ETag"), small.Header().Get("ETag"))
	cached := bookMediaRequest(t, f, path+"/small", "reader", map[string]string{"If-None-Match": small.Header().Get("ETag")})
	require.Equal(t, http.StatusNotModified, cached.Code)
	calls := thumbs.calls
	hidden := bookMediaRequest(t, f, "/opds/v2/books/hidden/thumbnail", "reader", map[string]string{"If-None-Match": "*"})
	require.Equal(t, http.StatusNotFound, hidden.Code)
	require.Equal(t, calls, thumbs.calls)
}

type bookMediaHTTPProgress struct{ service.ReadProgressService }

func (s *bookMediaHTTPProgress) GetProgress(context.Context, string, string) (*model.ReadProgress, error) {
	return &model.ReadProgress{BookID: "visible-a", UserID: "reader", Page: 1, Completed: true}, nil
}

func TestBookMediaHTTPProgressionContentType(t *testing.T) {
	f, _, h := newBookMediaHTTPFixture(t)
	h.progressService = &bookMediaHTTPProgress{}
	w := bookMediaRequest(t, f, "/api/v1/books/visible-a/progression", "reader", nil)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.Equal(t, "application/vnd.readium.progression+json", w.Header().Get("Content-Type"))
}

func TestBookMediaHTTPRESTPageOptions(t *testing.T) {
	for _, tc := range []struct {
		name, path, accept, mediaType string
		index                         int
		raw                           bool
	}{
		{"zero based first", "/api/v1/books/visible-a/pages/0?zero_based=true", "", "image/jpeg", 0, false},
		{"zero based second", "/api/v1/books/visible-a/pages/1?zero_based=true", "", "image/jpeg", 1, false},
		{"explicit one based", "/api/v1/books/visible-a/pages/2?zero_based=false", "", "image/jpeg", 1, false},
		{"reader image override", "/api/v1/books/visible-a/pages/1?contentNegotiation=false", "*/*", "image/jpeg", 0, false},
		{"reader png override", "/api/v1/books/visible-a/pages/1?contentNegotiation=false&convert=png", "application/pdf", "image/png", 0, false},
		{"explicit negotiation", "/api/v1/books/visible-a/pages/1?contentNegotiation=true", "*/*", "application/pdf", 0, true},
		{"empty uses default", "/api/v1/books/visible-a/pages/1?contentNegotiation=", "*/*", "application/pdf", 0, true},
		{"raw ignores REST switches", "/api/v1/books/visible-a/pages/1/raw?zero_based=true&contentNegotiation=invalid", "image/*", "application/pdf", 0, true},
		{"OPDS ignores REST switches", "/opds/v2/books/visible-a/pages/1?zero_based=true&contentNegotiation=invalid", "application/pdf", "image/jpeg", 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, s, _ := newBookMediaHTTPFixture(t)
			s.media.MediaType, s.media.PageCount = string(model.MediaTypePDF), 2
			w := bookMediaRequest(t, f, tc.path, "reader", map[string]string{"Accept": tc.accept})
			require.Equal(t, http.StatusOK, w.Code, w.Body.String())
			require.Equal(t, tc.mediaType, w.Header().Get("Content-Type"))
			require.Equal(t, tc.index, s.pageIndex)
			if tc.raw {
				require.Equal(t, 1, s.contentCalls)
				require.Zero(t, s.imageCalls)
			} else {
				require.Equal(t, 1, s.imageCalls)
				require.Zero(t, s.contentCalls)
			}
		})
	}

	for _, path := range []string{
		"/api/v1/books/visible-a/pages/0",
		"/api/v1/books/visible-a/pages/-1?zero_based=true",
		"/api/v1/books/visible-a/pages/0?zero_based=false",
		"/api/v1/books/visible-a/pages/1?zero_based=invalid",
		"/api/v1/books/visible-a/pages/1?contentNegotiation=invalid",
		"/api/v1/books/visible-a/pages/" + strconv.Itoa(int(^uint(0)>>1)) + "?zero_based=true",
		"/api/v1/books/visible-a/pages/9223372036854775808?zero_based=true",
		"/opds/v2/books/visible-a/pages/0?zero_based=true",
		"/api/v1/books/visible-a/pages/0/raw?zero_based=true",
	} {
		t.Run(path, func(t *testing.T) {
			f, s, _ := newBookMediaHTTPFixture(t)
			w := bookMediaRequest(t, f, path, "reader", map[string]string{"If-None-Match": "*"})
			require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
			require.Zero(t, s.bookCalls+s.mediaCalls+s.imageCalls+s.contentCalls+s.streamCalls)
		})
	}
}

func TestBookMediaHTTPRESTPageOptionValidators(t *testing.T) {
	f, s, _ := newBookMediaHTTPFixture(t)
	s.media.MediaType, s.media.PageCount = string(model.MediaTypePDF), 2
	path := "/api/v1/books/visible-a/pages/"
	pdf := bookMediaRequest(t, f, path+"1", "reader", map[string]string{"Accept": "*/*"})
	require.Equal(t, http.StatusOK, pdf.Code)
	require.Equal(t, "application/pdf", pdf.Header().Get("Content-Type"))

	image := bookMediaRequest(t, f, path+"1?contentNegotiation=false", "reader", map[string]string{
		"Accept": "*/*", "If-None-Match": pdf.Header().Get("ETag"), "If-Modified-Since": pdf.Header().Get("Last-Modified"),
	})
	require.Equal(t, http.StatusOK, image.Code)
	require.Equal(t, "image/jpeg", image.Header().Get("Content-Type"))
	require.NotEqual(t, pdf.Header().Get("ETag"), image.Header().Get("ETag"))
	require.NotContains(t, strings.Join(image.Header().Values("Vary"), ","), "Accept", "disabled negotiation does not vary by Accept")
	require.Contains(t, strings.Join(image.Header().Values("Vary"), ","), "Cookie")

	same := bookMediaRequest(t, f, path+"0?zero_based=true&contentNegotiation=false", "reader", map[string]string{"Accept": "application/pdf"})
	require.Equal(t, http.StatusOK, same.Code)
	require.Equal(t, image.Header().Get("ETag"), same.Header().Get("ETag"), "equivalent page numbering must select the same representation")
	require.Equal(t, image.Body.Bytes(), same.Body.Bytes())

	next := bookMediaRequest(t, f, path+"1?zero_based=true&contentNegotiation=false", "reader", map[string]string{"If-None-Match": image.Header().Get("ETag")})
	require.Equal(t, http.StatusOK, next.Code)
	require.Equal(t, 1, s.pageIndex)
	require.NotEqual(t, image.Header().Get("ETag"), next.Header().Get("ETag"))

	calls := s.imageCalls
	cached := bookMediaRequest(t, f, path+"0?zero_based=true&contentNegotiation=false", "reader", map[string]string{"If-None-Match": image.Header().Get("ETag"), "Accept": "application/pdf"})
	require.Equal(t, http.StatusNotModified, cached.Code)
	require.Equal(t, calls+1, s.imageCalls, "final generated bytes must be known before validating")
}
