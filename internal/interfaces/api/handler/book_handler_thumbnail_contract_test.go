package handler

import (
	"bytes"
	"context"
	"image"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync/atomic"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	imageprocessor "github.com/ha1baraOnly/komga-next/internal/infrastructure/image"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/middleware"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

type pageThumbnailContractProcessor struct {
	calls atomic.Int32
}

func (p *pageThumbnailContractProcessor) GenerateThumbnailMaxEdge(ctx context.Context, data []byte, mediaType string, maxEdge int) ([]byte, string, error) {
	p.calls.Add(1)
	return imageprocessor.NewImageService().GenerateThumbnailMaxEdge(ctx, data, mediaType, maxEdge)
}

func TestBookHandlerPageThumbnailHTTPPayloadLengthAndOriginalPage(t *testing.T) {
	for _, thumbnail := range []bool{false, true} {
		t.Run(strconv.FormatBool(thumbnail), func(t *testing.T) {
			f := newContentAuthorizationFixture(t)
			source := pageThumbnailPNG(t, 400, 800)
			book := new(MockBookService)
			book.On("FindByID", mock.Anything, "owner-a").Return(&model.Book{ID: "owner-a"}, nil).Once()
			book.On("GetMedia", mock.Anything, "owner-a").Return(&model.Media{MediaType: string(model.MediaTypeZIP)}, nil).Once()
			book.On("GetPageStream", mock.Anything, "owner-a", 0).
				Return(io.NopCloser(bytes.NewReader(source)), "image/png", int64(len(source)), nil).Once()
			processor := &pageThumbnailContractProcessor{}
			router := gin.New()
			router.Use(middleware.AuthMiddleware(middleware.AuthConfig{JWTService: f.jwt}))
			NewBookHandler(book, WithBookUserService(f.users), WithBookDtoRepo(f.books), WithPageThumbnailProcessor(processor)).RegisterRoutes(router.Group("/api/v1"))
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				ctx := context.WithValue(r.Context(), contentAuthorizationRequestKey{}, "http-boundary")
				router.ServeHTTP(w, r.WithContext(ctx))
			}))
			defer server.Close()
			path := "/api/v1/books/owner-a/pages/1"
			if thumbnail {
				path += "/thumbnail"
			}
			req, err := http.NewRequest(http.MethodGet, server.URL+path, nil)
			require.NoError(t, err)
			token, err := f.jwt.GenerateToken("reader", "test@example.invalid", []string{string(model.UserRolePageStreaming)})
			require.NoError(t, err)
			req.Header.Set("Authorization", "Bearer "+token)
			response, err := server.Client().Do(req)
			require.NoError(t, err)
			defer response.Body.Close()
			body, err := io.ReadAll(response.Body)
			require.NoError(t, err)
			require.Equal(t, http.StatusOK, response.StatusCode)
			require.EqualValues(t, len(body), response.ContentLength)
			require.Equal(t, strconv.Itoa(len(body)), response.Header.Get("Content-Length"))
			if thumbnail {
				require.Equal(t, "image/jpeg", response.Header.Get("Content-Type"))
				require.NotEqual(t, len(source), len(body))
				config, format, err := image.DecodeConfig(bytes.NewReader(body))
				require.NoError(t, err)
				require.Equal(t, "jpeg", format)
				require.Equal(t, 150, config.Width)
				require.Equal(t, 300, config.Height)
				require.EqualValues(t, 1, processor.calls.Load())
			} else {
				require.Equal(t, "image/png", response.Header.Get("Content-Type"))
				require.Equal(t, source, body)
				require.Zero(t, processor.calls.Load())
			}
			book.AssertExpectations(t)
		})
	}
}
