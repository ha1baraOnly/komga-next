package handler

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	imageprocessor "github.com/ha1baraOnly/komga-next/internal/infrastructure/image"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

type pageCacheStream struct {
	reader        io.Reader
	version       string
	size          int64
	reads, closes int
}

func (s *pageCacheStream) ContentVersion() string     { return s.version }
func (s *pageCacheStream) ContentSize() int64         { return s.size }
func (s *pageCacheStream) Read(p []byte) (int, error) { s.reads++; return s.reader.Read(p) }
func (s *pageCacheStream) Close() error               { s.closes++; return nil }

func TestBookPageCacheConditionalRequests(t *testing.T) {
	f := newContentAuthorizationFixture(t)
	book := new(MockBookService)
	book.On("FindByID", mock.Anything, "visible-a").Return(&model.Book{ID: "visible-a"}, nil)
	book.On("GetMedia", mock.Anything, "visible-a").Return(&model.Media{MediaType: "application/zip"}, nil)
	registerReaderContentRoutes(f, book)
	serve := func(target, version string, headers map[string]string) (*httptest.ResponseRecorder, *pageCacheStream) {
		stream := &pageCacheStream{reader: strings.NewReader("page bytes"), version: version, size: int64(len("page bytes"))}
		book.On("GetPageStream", mock.Anything, "visible-a", 0).
			Return(stream, "image/jpeg", int64(1), nil).Once() // stale DB size must not win.
		req := httptest.NewRequest(http.MethodGet, target, nil)
		for key, value := range headers {
			req.Header.Set(key, value)
		}
		return f.serve(t, req, "reader"), stream
	}
	target := "/api/v1/books/visible-a/pages/1"
	first, stream := serve(target, "generation:one.jpg", nil)
	require.Equal(t, 200, first.Code)
	require.Equal(t, "page bytes", first.Body.String())
	require.Equal(t, "10", first.Header().Get("Content-Length"))
	require.Equal(t, "private, no-cache", first.Header().Get("Cache-Control"))
	require.Contains(t, strings.Join(first.Header().Values("Vary"), ","), "Cookie")
	require.Contains(t, strings.Join(first.Header().Values("Vary"), ","), "Authorization")
	require.Empty(t, first.Header().Get("Last-Modified"))
	tag := first.Header().Get("ETag")
	require.True(t, strings.HasPrefix(tag, "W/\""))
	require.Positive(t, stream.reads)
	require.Equal(t, 1, stream.closes)

	for _, tc := range []struct {
		name    string
		headers map[string]string
		status  int
	}{
		{"same", map[string]string{"If-None-Match": tag}, 304},
		{"strong input uses weak comparison", map[string]string{"If-None-Match": strings.TrimPrefix(tag, "W/")}, 304},
		{"list", map[string]string{"If-None-Match": "\"another,tag\", " + tag}, 304},
		{"wildcard", map[string]string{"If-None-Match": "*"}, 304},
		{"mismatch", map[string]string{"If-None-Match": "\"old\""}, 200},
		{"malformed suffix", map[string]string{"If-None-Match": tag + " broken"}, 200},
		{"malformed quote", map[string]string{"If-None-Match": "\"unterminated"}, 200},
		{"date does not override mismatch", map[string]string{"If-None-Match": "\"old\"", "If-Modified-Since": "Wed, 31 Dec 2036 23:59:59 GMT"}, 200},
		{"no date validator", map[string]string{"If-Modified-Since": "Wed, 31 Dec 2036 23:59:59 GMT"}, 200},
		{"weak If-Match fails", map[string]string{"If-Match": tag}, 412},
		{"If-Match takes precedence", map[string]string{"If-Match": "\"old\"", "If-None-Match": tag}, 412},
		{"exists then not modified", map[string]string{"If-Match": "*", "If-None-Match": tag}, 304},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, stream := serve(target, "generation:one.jpg", tc.headers)
			require.Equal(t, tc.status, w.Code, w.Body.String())
			require.Equal(t, 1, stream.closes)
			if tc.status != 200 {
				require.Empty(t, w.Body.Bytes())
				require.Zero(t, stream.reads, "conditional response must not read the page body")
				require.Empty(t, w.Header().Get("Content-Length"))
			}
			if tc.status == 304 {
				require.Equal(t, tag, w.Header().Get("ETag"))
			}
			if tc.status == 412 {
				require.Equal(t, "no-store", w.Header().Get("Cache-Control"))
				require.Empty(t, w.Header().Get("ETag"))
			}
		})
	}
	for _, tc := range []struct{ target, version string }{
		{target, "new generation:one.jpg"},
		{target, "generation:two.jpg"},
		{target + "/raw", "generation:one.jpg"},
	} {
		w, _ := serve(tc.target, tc.version, map[string]string{"If-None-Match": tag})
		require.Equal(t, 200, w.Code)
		require.NotEqual(t, tag, w.Header().Get("ETag"))
	}
	unversioned, _ := serve(target, "", map[string]string{"If-None-Match": tag})
	require.Equal(t, 200, unversioned.Code)
	require.Empty(t, unversioned.Header().Get("ETag"))
	require.Equal(t, "private, no-store", unversioned.Header().Get("Cache-Control"))
	book.AssertExpectations(t)
}

func TestBookPageCacheAuthorizationAndErrorsPrecedeConditions(t *testing.T) {
	for _, suffix := range []string{"/pages/1", "/pages/1/raw", "/pages/1/thumbnail"} {
		for _, tc := range []struct {
			name, user, id string
			status         int
		}{
			{"anonymous", "", "visible-a", 401},
			{"hidden", "reader", "hidden", 404},
			{"missing", "reader", "missing", 404},
			{"dependency", "reader", "visible-a", 503},
		} {
			t.Run(suffix+tc.name, func(t *testing.T) {
				f := newContentAuthorizationFixture(t)
				book := new(MockBookService)
				var opts []BookHandlerOption
				if tc.name == "dependency" {
					opts = append(opts, WithBookDtoRepo(nil))
				}
				registerReaderContentRoutes(f, book, opts...)
				req := httptest.NewRequest(http.MethodGet, "/api/v1/books/"+tc.id+suffix, nil)
				req.Header.Set("If-None-Match", "*")
				w := f.serve(t, req, tc.user)
				require.Equal(t, tc.status, w.Code)
				require.Empty(t, w.Header().Get("ETag"))
				require.Empty(t, book.Calls)
			})
		}
	}
	for _, suffix := range []string{"/pages/1", "/pages/1/raw"} {
		f := newContentAuthorizationFixture(t)
		book := new(MockBookService)
		registerReaderContentRoutes(f, book)
		req := httptest.NewRequest(http.MethodGet, "/api/v1/books/visible-a"+suffix, nil)
		req.Header.Set("If-None-Match", "*")
		require.Equal(t, 403, f.serve(t, req, "downloader").Code)
		require.Empty(t, book.Calls)
	}
	for _, failure := range []string{"page parameter", "media", "entry open", "thumbnail processor"} {
		t.Run(failure, func(t *testing.T) {
			f := newContentAuthorizationFixture(t)
			book := new(MockBookService)
			registerReaderContentRoutes(f, book)
			target := "/api/v1/books/visible-a/pages/1"
			status := 500
			switch failure {
			case "page parameter":
				target = "/api/v1/books/visible-a/pages/0"
				status = 400
			case "thumbnail processor":
				target += "/thumbnail"
				status = 503
			default:
				book.On("FindByID", mock.Anything, "visible-a").Return(&model.Book{ID: "visible-a"}, nil).Once()
				if failure == "media" {
					book.On("GetMedia", mock.Anything, "visible-a").Return(nil, errors.New("media failure")).Once()
				} else {
					book.On("GetMedia", mock.Anything, "visible-a").Return(&model.Media{MediaType: "application/zip"}, nil).Once()
					book.On("GetPageStream", mock.Anything, "visible-a", 0).Return(nil, "", int64(0), errors.New("entry unavailable")).Once()
				}
			}
			req := httptest.NewRequest(http.MethodGet, target, nil)
			req.Header.Set("If-None-Match", "*")
			w := f.serve(t, req, "reader")
			require.Equal(t, status, w.Code, w.Body.String())
			require.Equal(t, "no-store", w.Header().Get("Cache-Control"))
			require.Empty(t, w.Header().Get("ETag"))
			book.AssertExpectations(t)
		})
	}
}

func TestBookPageCacheBufferedRepresentations(t *testing.T) {
	for _, kind := range []string{"pdf raw", "pdf png", "thumbnail"} {
		t.Run(kind, func(t *testing.T) {
			f := newContentAuthorizationFixture(t)
			book := new(MockBookService)
			mediaType := "application/pdf"
			target := "/api/v1/books/visible-a/pages/1/raw"
			data := []byte("%PDF fixture")
			method := "GetPageContent"
			args := []interface{}{mock.Anything, "visible-a", 0}
			if kind == "pdf png" {
				target = "/api/v1/books/visible-a/pages/1?convert=png"
				method = "GetPageImageContent"
				args = append(args, "png")
				data = pageThumbnailPNG(t, 400, 800)
			} else if kind == "thumbnail" {
				mediaType = "application/zip"
				target = "/api/v1/books/visible-a/pages/1/thumbnail"
				data = pageThumbnailPNG(t, 400, 800)
			}
			book.On("FindByID", mock.Anything, "visible-a").Return(&model.Book{ID: "visible-a"}, nil)
			book.On("GetMedia", mock.Anything, "visible-a").Return(&model.Media{MediaType: mediaType}, nil)
			registerReaderContentRoutes(f, book, WithPageThumbnailProcessor(imageprocessor.NewImageService()))
			serve := func(tag string, broken bool) *httptest.ResponseRecorder {
				if kind == "thumbnail" {
					content := data
					if broken {
						content = []byte("not a png")
					}
					book.On("GetPageStream", mock.Anything, "visible-a", 0).
						Return(io.NopCloser(bytes.NewReader(content)), "image/png", int64(len(content)), nil).Once()
				} else {
					mime := "application/pdf"
					if kind == "pdf png" {
						mime = "image/png"
					}
					var err error
					if broken {
						err = errors.New("page generation failed")
					}
					book.On(method, args...).Return(data, mime, err).Once()
				}
				req := httptest.NewRequest(http.MethodGet, target, nil)
				if tag != "" {
					req.Header.Set("If-None-Match", tag)
				}
				return f.serve(t, req, "reader")
			}
			first := serve("", false)
			require.Equal(t, 200, first.Code, first.Body.String())
			tag := first.Header().Get("ETag")
			require.True(t, strings.HasPrefix(tag, "\""))
			second := serve(tag, false)
			require.Equal(t, 304, second.Code, second.Body.String())
			require.Empty(t, second.Body.Bytes())
			failed := serve("*", true)
			require.Equal(t, 500, failed.Code, failed.Body.String())
			require.Equal(t, "no-store", failed.Header().Get("Cache-Control"))
			require.Empty(t, failed.Header().Get("ETag"))
			book.AssertExpectations(t)
		})
	}
}

// A reader that reports an error only after every body byte has been read.
type pageLateErrorReader struct {
	io.Reader
	failure error
}

func (r pageLateErrorReader) Read(p []byte) (int, error) {
	n, err := r.Reader.Read(p)
	if err == io.EOF {
		return n, r.failure
	}
	return n, err
}

func TestBookPageCacheFailedStreamCannotCompleteCacheableResponse(t *testing.T) {
	for _, tc := range []struct {
		name    string
		data    []byte
		size    int64
		failure error
	}{
		{"late CRC failure", bytes.Repeat([]byte("x"), 64*1024), 64 * 1024, errors.New("checksum failure")},
		{"late unexpected EOF", bytes.Repeat([]byte("x"), 64*1024), 64 * 1024, io.ErrUnexpectedEOF},
		{"before first write", nil, 1, errors.New("read failure")},
		{"canceled before first write", nil, 1, context.Canceled},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newContentAuthorizationFixture(t)
			book := new(MockBookService)
			stream := &pageCacheStream{reader: pageLateErrorReader{bytes.NewReader(tc.data), tc.failure}, version: "generation:one.jpg", size: tc.size}
			book.On("FindByID", mock.Anything, "visible-a").Return(&model.Book{ID: "visible-a"}, nil).Once()
			book.On("GetMedia", mock.Anything, "visible-a").Return(&model.Media{MediaType: "application/zip"}, nil).Once()
			book.On("GetPageStream", mock.Anything, "visible-a", 0).Return(stream, "image/jpeg", tc.size, nil).Once()
			registerReaderContentRoutes(f, book)
			done := make(chan struct{})
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				defer close(done)
				f.router.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), contentAuthorizationRequestKey{}, "http-boundary")))
			}))
			defer server.Close()
			// Use the fixture's signed identity without exposing it in test output.
			token, err := f.jwt.GenerateToken("reader", "test@example.invalid", []string{"PAGE_STREAMING"})
			require.NoError(t, err)
			req, err := http.NewRequest(http.MethodGet, server.URL+"/api/v1/books/visible-a/pages/1", nil)
			require.NoError(t, err)
			req.Header.Set("Authorization", "Bearer "+token)
			response, err := server.Client().Do(req)
			require.NoError(t, err)
			defer response.Body.Close()
			data, readErr := io.ReadAll(response.Body)
			<-done // Synchronize the server defer before inspecting its Close spy.
			if len(tc.data) == 0 {
				require.Equal(t, 500, response.StatusCode)
				require.Equal(t, "no-store", response.Header.Get("Cache-Control"))
				require.Empty(t, response.Header.Get("ETag"))
				require.NoError(t, readErr)
			} else {
				require.Equal(t, 200, response.StatusCode, "headers were already streamed")
				require.ErrorIs(t, readErr, io.ErrUnexpectedEOF, "wire response must be incomplete, not a cacheable truncated 200")
				require.Less(t, int64(len(data)), tc.size)
			}
			require.Equal(t, 1, stream.closes)
			book.AssertExpectations(t)
		})
	}
}

func TestBookPageCacheGeneratedRangesAndConditionOrder(t *testing.T) {
	f, service, _ := newBookMediaHTTPFixture(t)
	path := "/api/v1/books/visible-a/pages/1?convert=jpeg"
	full := bookMediaRequest(t, f, path, "reader", nil)
	require.Equal(t, 200, full.Code)
	tag := full.Header().Get("ETag")
	require.True(t, strings.HasPrefix(tag, "\""), "generated bytes have a strong tag")
	for _, tc := range []struct {
		name    string
		headers map[string]string
		status  int
	}{
		{"strong If-Range", map[string]string{"Range": "bytes=2-8", "If-Range": tag}, 206},
		{"strong If-Match", map[string]string{"Range": "bytes=2-8", "If-Match": tag}, 206},
		{"malformed condition not evaluated twice", map[string]string{"Range": "bytes=2-8", "If-None-Match": tag + " broken"}, 206},
		{"dates cannot override ETag", map[string]string{"Range": "bytes=2-8", "If-None-Match": "\"other\"", "If-Modified-Since": "Wed, 31 Dec 2036 23:59:59 GMT"}, 206},
		{"no date If-Range", map[string]string{"Range": "bytes=2-8", "If-Range": "Wed, 31 Dec 2036 23:59:59 GMT"}, 200},
		{"not modified precedes invalid range", map[string]string{"Range": "bytes=999999-", "If-None-Match": tag}, 304},
		{"If-Match precedes not modified", map[string]string{"Range": "bytes=2-8", "If-Match": "\"other\"", "If-None-Match": tag}, 412},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := bookMediaRequest(t, f, path, "reader", tc.headers)
			require.Equal(t, tc.status, w.Code, w.Body.String())
			if tc.status == 206 {
				require.Equal(t, full.Body.Bytes()[2:9], w.Body.Bytes())
			}
			if tc.status == 200 {
				require.Equal(t, full.Body.Bytes(), w.Body.Bytes())
			}
			if tc.status == 412 {
				require.Equal(t, "no-store", w.Header().Get("Cache-Control"))
				require.Empty(t, w.Header().Get("ETag"))
			}
			require.Empty(t, w.Header().Get("Last-Modified"))
		})
	}
	service.data = []byte("not a valid PNG")
	failed := bookMediaRequest(t, f, path, "reader", map[string]string{"If-None-Match": tag})
	require.Equal(t, 404, failed.Code, "old tag cannot hide failed conversion")
	require.Equal(t, "no-store", failed.Header().Get("Cache-Control"))
	require.Empty(t, failed.Header().Get("ETag"))
}
