package handler

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/service"
	archiveinfra "github.com/ha1baraOnly/komga-next/internal/infrastructure/archive"
	mediainfra "github.com/ha1baraOnly/komga-next/internal/infrastructure/media"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/middleware"
	"github.com/stretchr/testify/require"
)

type pageCacheArchiveService struct {
	service.BookService
	path     string
	page     model.MediaPage
	analyzer *mediainfra.BookAnalyzer
}

func (s *pageCacheArchiveService) FindByID(context.Context, string) (*model.Book, error) {
	return &model.Book{ID: "visible-a", URL: s.path}, nil
}
func (s *pageCacheArchiveService) GetMedia(context.Context, string) (*model.Media, error) {
	return &model.Media{MediaType: "application/zip", PageCount: 1, Pages: []model.MediaPage{s.page}}, nil
}
func (s *pageCacheArchiveService) GetPageStream(ctx context.Context, _ string, index int) (io.ReadCloser, string, int64, error) {
	stream, mime, err := s.analyzer.GetPageStream(ctx, s.path, index, []model.MediaPage{s.page})
	return stream, mime, s.page.FileSize, err
}

func TestBookPageCacheRealArchiveReplacementAndFailures(t *testing.T) {
	for _, ext := range []string{".cbz", ".7z"} {
		t.Run(ext, func(t *testing.T) {
			path, next := filepath.Join(t.TempDir(), "book"+ext), filepath.Join(t.TempDir(), "next"+ext)
			oldData, newData := []byte("OLD"), []byte("NEW")
			if ext == ".cbz" {
				require.NoError(t, archiveinfra.CreateZip(path, map[string][]byte{"000.jpg": oldData}))
				require.NoError(t, archiveinfra.CreateZip(next, map[string][]byte{"000.jpg": newData}))
			} else {
				oldData, newData = bytes.Repeat([]byte{0}, 8192), bytes.Repeat([]byte{16}, 8192)
				for dest, gen := range map[string]string{path: "old", next: "new"} {
					data, err := os.ReadFile(filepath.Join("..", "..", "..", "infrastructure", "archive", "testdata", "solid8-"+gen+".7z"))
					require.NoError(t, err)
					require.NoError(t, os.WriteFile(dest, data, 0600))
				}
			}
			info, err := os.Stat(path)
			require.NoError(t, err)
			require.NoError(t, os.Chtimes(next, info.ModTime(), info.ModTime()))
			nextInfo, err := os.Stat(next)
			require.NoError(t, err)
			require.Equal(t, info.Size(), nextInfo.Size())
			require.Equal(t, info.ModTime(), nextInfo.ModTime())

			pool := archiveinfra.NewArchiverPool(time.Hour)
			defer pool.Close()
			book := &pageCacheArchiveService{path: path, page: model.MediaPage{FileName: "000.jpg", MediaType: "image/jpeg", FileSize: 1}, analyzer: mediainfra.NewBookAnalyzerWithPool(pool)}
			f := newContentAuthorizationFixture(t)
			f.router = gin.New()
			f.router.Use(middleware.AuthMiddleware(middleware.AuthConfig{JWTService: f.jwt}))
			NewBookHandler(book, WithBookUserService(f.users), WithBookDtoRepo(f.books)).RegisterRoutes(f.router.Group("/api/v1"))
			request := func(tag string) *httptest.ResponseRecorder {
				req := httptest.NewRequest(http.MethodGet, "/api/v1/books/visible-a/pages/1", nil)
				if tag != "" {
					req.Header.Set("If-None-Match", tag)
				}
				return f.serve(t, req, "reader")
			}
			first := request("")
			require.Equal(t, 200, first.Code, first.Body.String())
			require.Equal(t, oldData, first.Body.Bytes())
			tag := first.Header().Get("ETag")
			require.NotEmpty(t, tag)
			require.Equal(t, 304, request(tag).Code)
			require.NoError(t, os.Rename(next, path))
			changed := request(tag)
			require.Equal(t, 200, changed.Code, changed.Body.String())
			require.Equal(t, newData, changed.Body.Bytes())
			require.NotEqual(t, tag, changed.Header().Get("ETag"))
			tag = changed.Header().Get("ETag")
			book.page.FileName = "missing.jpg"
			require.Equal(t, 404, request(tag).Code, "entry existence is checked before the tag")
			book.page.FileName = "000.jpg"
			require.NoError(t, os.WriteFile(path, []byte("broken archive"), 0600))
			broken := request(tag)
			require.Equal(t, 500, broken.Code)
			require.Empty(t, broken.Header().Get("ETag"))
			require.Equal(t, "no-store", broken.Header().Get("Cache-Control"))
			require.NoError(t, os.Remove(path))
			require.Equal(t, 404, request(tag).Code, "missing source must not reuse a retired generation")
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			require.NoError(t, pool.Stop(ctx), "conditional/error paths must return their leases")
		})
	}
}
