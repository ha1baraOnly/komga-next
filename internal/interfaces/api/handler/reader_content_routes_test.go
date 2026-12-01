package handler

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/dto"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/middleware"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func registerReaderContentRoutes(f *contentAuthorizationFixture, book *MockBookService, options ...BookHandlerOption) {
	f.router = gin.New()
	f.router.Use(middleware.AuthMiddleware(middleware.AuthConfig{JWTService: f.jwt}))
	h := NewBookHandler(book, WithBookUserService(f.users), WithBookDtoRepo(f.books))
	for _, option := range options {
		option(h)
	}
	h.RegisterRoutes(f.router.Group("/api/v1"))
}

func TestReaderContentRoutes_VisibilityBeforeAccess(t *testing.T) {
	for _, route := range []struct{ suffix, userID string }{
		{"/file", "downloader"}, {"/file/name.cbz", "downloader"},
		{"/pages", "reader"}, {"/pages/bad", "reader"}, {"/pages/bad/raw", "reader"},
		{"/pages/bad/thumbnail", "reader"}, {"/manifest", "reader"}, {"/manifest/divina", "reader"},
		{"/manifest/epub", "reader"}, {"/manifest/pdf", "reader"}, {"/positions", "reader"},
		{"/resource/Text/chapter.xhtml", "reader"},
	} {
		for _, tc := range []struct {
			name string
			code int
		}{
			{"anonymous", 401}, {"hidden", 404}, {"missing", 404}, {"missing user dependency", 503}, {"missing visibility dependency", 503},
		} {
			t.Run(route.suffix+tc.name, func(t *testing.T) {
				f := newContentAuthorizationFixture(t)
				book := new(MockBookService)
				userID, bookID := route.userID, "visible-a"
				var options []BookHandlerOption
				switch tc.name {
				case "anonymous":
					userID = ""
				case "hidden", "missing":
					bookID = tc.name
				case "missing user dependency":
					options = append(options, WithBookUserService(nil))
				case "missing visibility dependency":
					options = append(options, WithBookDtoRepo(nil))
				}
				registerReaderContentRoutes(f, book, options...)
				w := f.request(t, http.MethodGet, "/api/v1/books/"+bookID+route.suffix, userID, "")
				require.Equal(t, tc.code, w.Code, w.Body.String())
				require.Empty(t, book.Calls, "denied routes must not access media, streams, resources or files")
				require.Zero(t, f.books.rawReads)
			})
		}
	}
}

func TestReaderContentRoutes_ExactReadingRoles(t *testing.T) {
	for _, route := range []struct{ suffix, deniedUser, allowedUser string }{
		{"/file", "reader", "downloader"}, {"/file/display-name.cbz", "reader", "downloader"},
		{"/pages/1", "downloader", "reader"}, {"/pages/1/raw", "downloader", "reader"},
	} {
		t.Run(route.suffix, func(t *testing.T) {
			f := newContentAuthorizationFixture(t)
			book := new(MockBookService)
			registerReaderContentRoutes(f, book)
			for _, userID := range []string{route.deniedUser, "admin"} {
				w := f.request(t, http.MethodGet, "/api/v1/books/visible-a"+route.suffix, userID, "")
				require.Equal(t, http.StatusForbidden, w.Code)
				require.Empty(t, book.Calls)
				require.Zero(t, f.users.calls+f.probe.calls)
			}
			content := []byte("private book content")
			bookRecord := &model.Book{ID: "visible-a"}
			book.On("FindByID", mock.Anything, "visible-a").Return(bookRecord, nil).Once()
			book.On("GetMedia", mock.Anything, "visible-a").Return(&model.Media{MediaType: "application/zip"}, nil).Once()
			if strings.HasPrefix(route.suffix, "/file") {
				bookRecord.URL = filepath.Join(t.TempDir(), "book.cbz")
				require.NoError(t, os.WriteFile(bookRecord.URL, content, 0600))
			} else {
				book.On("GetPageStream", mock.Anything, "visible-a", 0).
					Return(io.NopCloser(bytes.NewReader(content)), "image/jpeg", int64(len(content)), nil).Once()
			}
			w := f.request(t, http.MethodGet, "/api/v1/books/visible-a"+route.suffix, route.allowedUser, "")
			require.Equal(t, http.StatusOK, w.Code, w.Body.String())
			require.Equal(t, content, w.Body.Bytes())
			book.AssertExpectations(t)
		})
	}
}

func TestReaderContentRoutes_VisibleMetadataWithoutReadingRoles(t *testing.T) {
	for _, suffix := range []string{"/pages", "/positions", "/manifest", "/manifest/divina", "/manifest/epub", "/manifest/pdf", "/resource/Text/chapter.xhtml"} {
		t.Run(suffix, func(t *testing.T) {
			f := newContentAuthorizationFixture(t)
			f.users.users["reader"].Roles = nil
			book := new(MockBookService)
			media := &model.Media{MediaType: string(model.MediaTypeEPUB), Pages: model.MediaPages{{FileName: "image.jpg", MediaType: "image/jpeg"}}}
			book.On("FindByID", mock.Anything, "visible-a").Return(&model.Book{ID: "visible-a", Media: media}, nil).Once()
			if suffix == "/pages" || suffix == "/positions" {
				book.On("GetMedia", mock.Anything, "visible-a").Return(media, nil).Once()
			}
			if strings.HasPrefix(suffix, "/resource/") {
				book.On("GetResourceContent", mock.Anything, "visible-a", "Text/chapter.xhtml").Return([]byte("chapter"), "application/xhtml+xml", nil).Once()
			}
			registerReaderContentRoutes(f, book)
			w := f.request(t, http.MethodGet, "/api/v1/books/visible-a"+suffix, "reader", "")
			require.Equal(t, http.StatusOK, w.Code, w.Body.String())
			book.AssertExpectations(t)
		})
	}
}

func TestReaderContentRoutes_DivinaUsesImagesAndEpubUsesSpineFiles(t *testing.T) {
	f := newContentAuthorizationFixture(t)
	book := new(MockBookService)
	record := &model.Book{ID: "visible-a", Media: &model.Media{
		MediaType: string(model.MediaTypeEPUB),
		Pages: model.MediaPages{
			{FileName: "Images/2.jpg", MediaType: "image/jpeg", Width: 200},
			{FileName: "Images/1.png", MediaType: "image/png", Width: 100},
		},
		Files: model.MediaFiles{
			{FileName: "Text/2.xhtml", MediaType: "application/xhtml+xml", SubType: model.MediaFileSubTypeEpubPage},
			{FileName: "Text/1.xhtml", MediaType: "application/xhtml+xml", SubType: model.MediaFileSubTypeEpubPage},
		},
	}}
	book.On("FindByID", mock.Anything, "visible-a").Return(record, nil).Twice()
	registerReaderContentRoutes(f, book)
	w := f.request(t, http.MethodGet, "/api/v1/books/visible-a/manifest/divina", "reader", "")
	require.Equal(t, http.StatusOK, w.Code)
	var divina dto.WebPubManifestDTO
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &divina))
	require.Len(t, divina.ReadingOrder, 2)
	require.Equal(t, "/api/v1/books/visible-a/pages/1", divina.ReadingOrder[0].Href)
	require.Equal(t, "image/jpeg", divina.ReadingOrder[0].Type)
	require.Equal(t, 200, divina.ReadingOrder[0].Width)
	require.Equal(t, "image/png", divina.ReadingOrder[1].Type)
	require.Equal(t, "/api/v1/books/visible-a/manifest/divina", divina.Links[0].Href)
	w = f.request(t, http.MethodGet, "/api/v1/books/visible-a/manifest/epub", "reader", "")
	require.Equal(t, http.StatusOK, w.Code)
	var epub dto.WebPubManifestDTO
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &epub))
	require.Len(t, epub.ReadingOrder, 2)
	require.Equal(t, "/api/v1/books/visible-a/resource/Text/2.xhtml", epub.ReadingOrder[0].Href)
	require.Equal(t, "/api/v1/books/visible-a/resource/Text/1.xhtml", epub.ReadingOrder[1].Href)
	require.Equal(t, "Text/2.xhtml", record.Media.Files[0].FileName)
	book.AssertExpectations(t)
}

func TestReaderContentRoutes_DivinaPreservesPDFPageOrder(t *testing.T) {
	f := newContentAuthorizationFixture(t)
	book := new(MockBookService)
	book.On("FindByID", mock.Anything, "visible-a").Return(&model.Book{ID: "visible-a", Media: &model.Media{
		MediaType: string(model.MediaTypePDF), PageCount: 2,
	}}, nil).Once()
	registerReaderContentRoutes(f, book)
	w := f.request(t, http.MethodGet, "/api/v1/books/visible-a/manifest/divina", "reader", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var manifest dto.WebPubManifestDTO
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &manifest))
	require.Len(t, manifest.ReadingOrder, 2)
	require.Equal(t, "/api/v1/books/visible-a/pages/1/raw", manifest.ReadingOrder[0].Href)
	require.Equal(t, "/api/v1/books/visible-a/pages/2/raw", manifest.ReadingOrder[1].Href)
	book.AssertExpectations(t)
}

func TestReaderContentRoutes_MetadataMutationsRequireAdmin(t *testing.T) {
	for _, route := range []struct{ method, suffix string }{
		{http.MethodPost, "/analyze"}, {http.MethodPost, "/metadata/refresh"}, {http.MethodPatch, "/metadata"},
	} {
		t.Run(route.suffix, func(t *testing.T) {
			f := newContentAuthorizationFixture(t)
			book := new(MockBookService)
			registerReaderContentRoutes(f, book)
			body := &miscParityBodyProbe{reader: strings.NewReader("{")}
			req := httptest.NewRequest(route.method, "/api/v1/books/visible-a"+route.suffix, body)
			req.Header.Set("Content-Type", "application/json")
			w := f.serve(t, req, "reader")
			require.Equal(t, http.StatusForbidden, w.Code)
			require.Zero(t, body.reads)
			require.Empty(t, book.Calls)
			validBody, code := "", http.StatusAccepted
			switch route.suffix {
			case "/analyze":
				book.On("Analyze", mock.Anything, "visible-a").Return(nil).Once()
			case "/metadata/refresh":
				book.On("RefreshMetadata", mock.Anything, "visible-a").Return(nil).Once()
			case "/metadata":
				validBody, code = `{"title":"new title"}`, http.StatusOK
				book.On("PatchMetadata", mock.Anything, "visible-a", mock.Anything).Return(nil).Once()
				book.On("GetMetadata", mock.Anything, "visible-a").Return(&model.BookMetadata{Title: "new title"}, nil).Once()
			}
			w = f.request(t, route.method, "/api/v1/books/visible-a"+route.suffix, "admin", validBody)
			require.Equal(t, code, w.Code, w.Body.String())
			book.AssertExpectations(t)
		})
	}
}
