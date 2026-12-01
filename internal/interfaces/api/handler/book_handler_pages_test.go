package handler

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	imageprocessor "github.com/ha1baraOnly/komga-next/internal/infrastructure/image"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/middleware"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestBookHandlerGetPages_MediaLoadFailureReturnsInternalError(t *testing.T) {
	gin.SetMode(gin.TestMode)

	bookID := "book-1"
	bookService := new(MockBookService)
	bookService.On("FindByID", mock.Anything, bookID).Return(&model.Book{ID: bookID}, nil).Once()
	bookService.On("GetMedia", mock.Anything, bookID).Return(nil, errors.New("scan media failed")).Once()

	h := visibleBookHandlerForTest(bookService, bookID)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Params = gin.Params{{Key: "id", Value: bookID}}
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/books/"+bookID+"/pages", nil)
	c.Set("user_id", "user-1")

	h.GetPages(c)

	require.Equal(t, http.StatusInternalServerError, w.Code)
	var body middleware.ErrorResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	assert.Equal(t, "Failed to load book pages", body.Message)
	bookService.AssertExpectations(t)
}

func pageThumbnailPNG(t *testing.T, width, height int) []byte {
	t.Helper()
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, width, height))))
	return buf.Bytes()
}

type pageThumbnailReadCloser struct {
	io.Reader
	closed bool
}

func (r *pageThumbnailReadCloser) Close() error { r.closed = true; return nil }

func TestBookHandlerPageThumbnailBoundsAndFormats(t *testing.T) {
	for _, tc := range []struct {
		name, mediaType                      string
		width, height, wantWidth, wantHeight int
		pdf                                  bool
	}{
		{"portrait", "image/png", 400, 800, 150, 300, false},
		{"landscape", "image/png", 900, 300, 300, 100, false},
		{"small", "image/png", 20, 40, 20, 40, false},
		{"pdf", "image/png", 400, 800, 150, 300, true},
		{"deferred svg", "image/svg+xml", 0, 0, 0, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newContentAuthorizationFixture(t)
			source := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="800" height="400"/>`)
			if tc.width > 0 {
				source = pageThumbnailPNG(t, tc.width, tc.height)
			}
			book := new(MockBookService)
			book.On("FindByID", mock.Anything, "owner-a").Return(&model.Book{ID: "owner-a"}, nil).Once()
			media := &model.Media{MediaType: string(model.MediaTypeZIP)}
			stream := &pageThumbnailReadCloser{Reader: bytes.NewReader(source)}
			if tc.pdf {
				media.MediaType = string(model.MediaTypePDF)
				book.On("GetPageImageContent", mock.Anything, "owner-a", 0, "jpeg").Return(source, tc.mediaType, nil).Once()
			} else {
				book.On("GetPageStream", mock.Anything, "owner-a", 0).Return(stream, tc.mediaType, int64(len(source)), nil).Once()
			}
			book.On("GetMedia", mock.Anything, "owner-a").Return(media, nil).Once()
			router := gin.New()
			router.Use(middleware.AuthMiddleware(middleware.AuthConfig{JWTService: f.jwt}))
			NewBookHandler(book, WithBookUserService(f.users), WithBookDtoRepo(f.books), WithPageThumbnailProcessor(imageprocessor.NewImageService())).RegisterRoutes(router.Group("/api/v1"))
			f.router = router
			w := f.request(t, http.MethodGet, "/api/v1/books/owner-a/pages/1/thumbnail", "reader", "")
			require.Equal(t, http.StatusOK, w.Code)
			if tc.width > 0 {
				config, format, err := image.DecodeConfig(bytes.NewReader(w.Body.Bytes()))
				require.NoError(t, err)
				require.Equal(t, "jpeg", format)
				require.Equal(t, "image/jpeg", w.Header().Get("Content-Type"))
				require.Equal(t, tc.wantWidth, config.Width)
				require.Equal(t, tc.wantHeight, config.Height)
			} else {
				require.Equal(t, source, w.Body.Bytes())
				require.Equal(t, tc.mediaType, w.Header().Get("Content-Type"))
			}
			if !tc.pdf {
				require.True(t, stream.closed)
			}
			book.AssertExpectations(t)
		})
	}
}

func TestBookHandlerPageThumbnailMissingProcessorAndCorruptImage(t *testing.T) {
	for _, hasProcessor := range []bool{false, true} {
		t.Run(fmt.Sprint(hasProcessor), func(t *testing.T) {
			f := newContentAuthorizationFixture(t)
			book := new(MockBookService)
			stream := &pageThumbnailReadCloser{Reader: bytes.NewReader([]byte("corrupt PNG"))}
			options := []interface{}{WithBookUserService(f.users), WithBookDtoRepo(f.books)}
			want := http.StatusServiceUnavailable
			if hasProcessor {
				options = append(options, WithPageThumbnailProcessor(imageprocessor.NewImageService()))
				book.On("FindByID", mock.Anything, "owner-a").Return(&model.Book{ID: "owner-a"}, nil).Once()
				book.On("GetMedia", mock.Anything, "owner-a").Return(&model.Media{}, nil).Once()
				book.On("GetPageStream", mock.Anything, "owner-a", 0).Return(stream, "image/png", int64(11), nil).Once()
				want = http.StatusInternalServerError
			}
			router := gin.New()
			router.Use(middleware.AuthMiddleware(middleware.AuthConfig{JWTService: f.jwt}))
			NewBookHandler(book, options...).RegisterRoutes(router.Group("/api/v1"))
			f.router = router
			w := f.request(t, http.MethodGet, "/api/v1/books/owner-a/pages/1/thumbnail", "reader", "")
			require.Equal(t, want, w.Code)
			require.NotContains(t, w.Body.String(), "unknown format")
			require.Equal(t, hasProcessor, stream.closed)
			book.AssertExpectations(t)
		})
	}
}

func TestBookHandlerGetPages_MediaMissingReturnsEmptyList(t *testing.T) {
	gin.SetMode(gin.TestMode)

	bookID := "book-2"
	bookService := new(MockBookService)
	bookService.On("FindByID", mock.Anything, bookID).Return(&model.Book{ID: bookID}, nil).Once()
	bookService.On("GetMedia", mock.Anything, bookID).Return(nil, nil).Once()

	h := visibleBookHandlerForTest(bookService, bookID)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Params = gin.Params{{Key: "id", Value: bookID}}
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/books/"+bookID+"/pages", nil)
	c.Set("user_id", "user-1")

	h.GetPages(c)

	require.Equal(t, http.StatusOK, w.Code)
	assert.JSONEq(t, "[]", w.Body.String())
	bookService.AssertExpectations(t)
}

func TestBookHandlerGetPages_ReturnsPageListWhenMediaExists(t *testing.T) {
	gin.SetMode(gin.TestMode)

	bookID := "book-3"
	bookService := new(MockBookService)
	bookService.On("FindByID", mock.Anything, bookID).Return(&model.Book{ID: bookID}, nil).Once()
	bookService.On("GetMedia", mock.Anything, bookID).Return(&model.Media{
		Pages: model.MediaPages{
			{
				FileName:  "001.jpg",
				MediaType: "image/jpeg",
				Width:     1200,
				Height:    1800,
				FileSize:  12345,
			},
		},
	}, nil).Once()

	h := visibleBookHandlerForTest(bookService, bookID)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Params = gin.Params{{Key: "id", Value: bookID}}
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/books/"+bookID+"/pages", nil)
	c.Set("user_id", "user-1")

	h.GetPages(c)

	require.Equal(t, http.StatusOK, w.Code)
	var pages []map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &pages))
	require.Len(t, pages, 1)
	assert.Equal(t, "001.jpg", pages[0]["fileName"])
	bookService.AssertExpectations(t)
}
