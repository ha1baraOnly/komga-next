package handler

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	interfaceopds "github.com/ha1baraOnly/komga-next/internal/interfaces/opds"
	"github.com/stretchr/testify/mock"
)

type stubLibraryServiceForOPDS struct {
	findAllFn  func(ctx context.Context) ([]*model.Library, error)
	findByIDFn func(ctx context.Context, id string) (*model.Library, error)
}

func (s *stubLibraryServiceForOPDS) Create(ctx context.Context, library *model.Library) error {
	return nil
}

func (s *stubLibraryServiceForOPDS) Update(ctx context.Context, library *model.Library) error {
	return nil
}

func (s *stubLibraryServiceForOPDS) Delete(ctx context.Context, id string) error {
	return nil
}

func (s *stubLibraryServiceForOPDS) FindByID(ctx context.Context, id string) (*model.Library, error) {
	if s.findByIDFn != nil {
		return s.findByIDFn(ctx, id)
	}
	return &model.Library{ID: id, Name: "Library " + id, Root: "/data"}, nil
}

func (s *stubLibraryServiceForOPDS) FindAll(ctx context.Context) ([]*model.Library, error) {
	if s.findAllFn != nil {
		return s.findAllFn(ctx)
	}
	return []*model.Library{{ID: "lib1", Name: "Library 1", Root: "/data/lib1"}}, nil
}

func (s *stubLibraryServiceForOPDS) Scan(ctx context.Context, libraryID string, deep bool, forceAnalyze bool) error {
	return nil
}

func (s *stubLibraryServiceForOPDS) Analyze(ctx context.Context, libraryID string, force bool) error {
	return nil
}

func (s *stubLibraryServiceForOPDS) AnalyzeUnknownAndOutdatedBooksInSeries(ctx context.Context, seriesID string) error {
	return nil
}

func (s *stubLibraryServiceForOPDS) RefreshMetadata(ctx context.Context, libraryID string) error {
	return nil
}

func (s *stubLibraryServiceForOPDS) EmptyTrash(ctx context.Context, libraryID string) error {
	return nil
}

func (s *stubLibraryServiceForOPDS) EmptyTrashAction(ctx context.Context, libraryID string) error {
	return nil
}

func (s *stubLibraryServiceForOPDS) CleanSinglePageBooks(ctx context.Context, libraryID string) error {
	return nil
}

func (s *stubLibraryServiceForOPDS) CleanSinglePageBooksAction(ctx context.Context, libraryID string) error {
	return nil
}

func (s *stubLibraryServiceForOPDS) CleanAllLibrariesSinglePageBooks(ctx context.Context) error {
	return nil
}

func TestOPDSHandler_ReadEndpoints(t *testing.T) {
	gin.SetMode(gin.TestMode)

	libSvc := &stubLibraryServiceForOPDS{}
	seriesSvc := new(MockSeriesService)
	bookSvc := new(MockBookService)

	seriesSvc.On("FindAllByLibraryID", mock.Anything, "lib1").
		Return([]*model.Series{{ID: "series1", Name: "Series One", LibraryID: "lib1"}}, nil).Maybe()
	seriesSvc.On("FindByID", mock.Anything, "series1").
		Return(&model.Series{ID: "series1", Name: "Series One", LibraryID: "lib1"}, nil).Maybe()
	seriesSvc.On("Search", mock.Anything, mock.Anything, mock.Anything).
		Return([]*model.Series{{ID: "series1", Name: "Series One", LibraryID: "lib1"}}, int64(1), nil).Maybe()

	bookSvc.On("FindBySeriesID", mock.Anything, "series1", 0, 500).
		Return([]*model.Book{{ID: "book1", Name: "book1.cbz", URL: "/tmp/book1.cbz"}}, int64(1), nil).Maybe()
	bookSvc.On("GetMedia", mock.Anything, "book1").
		Return(&model.Media{BookID: "book1", PageCount: 10}, nil).Maybe()
	bookSvc.On("FindByID", mock.Anything, "book1").
		Return(&model.Book{ID: "book1", Name: "book1.cbz", URL: "/tmp/book1.cbz"}, nil).Maybe()
	bookSvc.On("Search", mock.Anything, mock.Anything, mock.Anything).
		Return([]*model.Book{{ID: "book1", Name: "book1.epub", URL: "/tmp/book1.epub"}}, int64(1), nil).Maybe()

	userSvc := new(MockUserService)
	allLibraries := true
	userSvc.On("FindByID", mock.Anything, "reader").Return(&model.KomgaUser{ID: "reader", SharedAllLibraries: &allLibraries}, nil).Maybe()
	bookRepo := &opdsBookVisibilityRepoStub{}
	seriesRepo := &opdsSeriesVisibilityRepoStub{}
	referentialRepo := &opdsReferentialRepoStub{publishers: []string{"Publisher A"}}
	h := NewOPDSHandler(libSvc, seriesSvc, bookSvc,
		WithOPDSUserService(userSvc),
		WithOPDSOnDeckRepository(bookRepo),
		WithOPDSSeriesRepository(seriesRepo),
		WithOPDSReferentialRepository(referentialRepo),
	)
	router := gin.New()
	router.Use(func(c *gin.Context) { c.Set("user_id", "reader"); c.Next() })
	h.RegisterRoutes(router.Group("/api"))

	tests := []struct {
		name       string
		path       string
		wantStatus int
		contains   string
	}{
		{name: "catalog", path: "/api/opds/v1.2/catalog", wantStatus: http.StatusOK, contains: "Komga OPDS"},
		{name: "libraries", path: "/api/opds/v1.2/libraries", wantStatus: http.StatusOK, contains: "Library 1"},
		{name: "library series", path: "/api/opds/v1.2/libraries/lib1", wantStatus: http.StatusOK, contains: "Series One"},
		{name: "series books", path: "/api/opds/v1.2/series/series1", wantStatus: http.StatusOK, contains: "book1.epub"},
		{name: "book entry", path: "/api/opds/v1.2/books/book1", wantStatus: http.StatusOK, contains: "book1.cbz"},
		{name: "latest books", path: "/api/opds/v1.2/books/latest", wantStatus: http.StatusOK, contains: "book1.epub"},
		{name: "keep reading", path: "/api/opds/v1.2/books/keep-reading", wantStatus: http.StatusOK, contains: "Keep Reading"},
		{name: "search empty", path: "/api/opds/v1.2/series", wantStatus: http.StatusOK, contains: "All series"},
		{name: "search with query", path: "/api/opds/v1.2/series?q=hero", wantStatus: http.StatusOK, contains: "series1"},
		{name: "opds v2 auth document", path: "/api/opds/v2/auth", wantStatus: http.StatusOK, contains: "http://opds-spec.org/auth/basic"},
		{name: "opensearch v2 descriptor", path: "/api/opds/v2/opensearch.xml", wantStatus: http.StatusOK, contains: "/opds/v2/search?q={searchTerms}"},
		{name: "opensearch v1.2 descriptor", path: "/api/opds/v1.2/search", wantStatus: http.StatusOK, contains: "/opds/v1.2/series?search={searchTerms}"},
		{name: "v1.2 series search alias", path: "/api/opds/v1.2/series?search=hero", wantStatus: http.StatusOK, contains: "series1"},
		{name: "v1.2 publishers", path: "/api/opds/v1.2/publishers", wantStatus: http.StatusOK, contains: "Publisher A"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tt.path, nil)
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)

			if w.Code != tt.wantStatus {
				t.Fatalf("expected status %d, got %d, body=%q", tt.wantStatus, w.Code, w.Body.String())
			}
			if !strings.Contains(w.Body.String(), tt.contains) {
				t.Fatalf("expected response to contain %q, got %q", tt.contains, w.Body.String())
			}
		})
	}

	seriesSvc.AssertExpectations(t)
	bookSvc.AssertExpectations(t)
}

func TestOPDSHandler_AuthDocument(t *testing.T) {
	gin.SetMode(gin.TestMode)

	h := NewOPDSHandler(&stubLibraryServiceForOPDS{}, new(MockSeriesService), new(MockBookService))
	router := gin.New()
	h.RegisterRoutes(router.Group("/api"))

	req := httptest.NewRequest(http.MethodGet, "/api/opds/v2/auth", nil)
	req.Host = "komga.example.test"
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d, body=%q", w.Code, w.Body.String())
	}
	if got := w.Header().Get("Content-Type"); got != interfaceopds.MimeTypeOPDSAuthenticationJSON {
		t.Fatalf("expected auth content type %q, got %q", interfaceopds.MimeTypeOPDSAuthenticationJSON, got)
	}

	var body struct {
		ID             string `json:"id"`
		Title          string `json:"title"`
		Description    string `json:"description"`
		Authentication []struct {
			Type   string `json:"type"`
			Labels struct {
				Login    string `json:"login"`
				Password string `json:"password"`
			} `json:"labels"`
		} `json:"authentication"`
		Links []struct {
			Rel  string `json:"rel"`
			Href string `json:"href"`
		} `json:"links"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode auth document: %v", err)
	}
	if body.ID != "http://komga.example.test/opds/v2/auth" {
		t.Fatalf("unexpected id %q", body.ID)
	}
	if body.Title != "Komga" || body.Description == "" {
		t.Fatalf("unexpected title/description: %#v", body)
	}
	if len(body.Authentication) != 1 || body.Authentication[0].Type != "http://opds-spec.org/auth/basic" {
		t.Fatalf("unexpected authentication flows: %#v", body.Authentication)
	}
	if body.Authentication[0].Labels.Login != "Email" || body.Authentication[0].Labels.Password != "Password" {
		t.Fatalf("unexpected labels: %#v", body.Authentication[0].Labels)
	}
	if len(body.Links) != 2 || body.Links[0].Rel != "help" || body.Links[1].Rel != "logo" {
		t.Fatalf("unexpected links: %#v", body.Links)
	}
}

func opdsTestUserService() *MockUserService {
	users := new(MockUserService)
	allLibraries := true
	users.On("FindByID", mock.Anything, "reader").Return(&model.KomgaUser{ID: "reader", SharedAllLibraries: &allLibraries}, nil).Maybe()
	return users
}

func TestOPDSHandler_ErrorBranches(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("libraries returns 500 when list fails", func(t *testing.T) {
		h := NewOPDSHandler(&stubLibraryServiceForOPDS{findAllFn: func(ctx context.Context) ([]*model.Library, error) {
			return nil, errors.New("list failed")
		}}, new(MockSeriesService), new(MockBookService), WithOPDSUserService(opdsTestUserService()))

		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Set("user_id", "reader")
		c.Request = httptest.NewRequest(http.MethodGet, "/opds/v2/libraries", nil)

		h.Libraries(c)
		if w.Code != http.StatusInternalServerError {
			t.Fatalf("expected status %d, got %d", http.StatusInternalServerError, w.Code)
		}
	})

	t.Run("library series returns 404 when library missing", func(t *testing.T) {
		h := NewOPDSHandler(&stubLibraryServiceForOPDS{findByIDFn: func(ctx context.Context, id string) (*model.Library, error) {
			return nil, model.ErrLibraryNotFound
		}}, new(MockSeriesService), new(MockBookService),
			WithOPDSUserService(opdsTestUserService()), WithOPDSSeriesRepository(&opdsSeriesVisibilityRepoStub{}))

		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Set("user_id", "reader")
		c.Params = gin.Params{{Key: "id", Value: "lib-x"}}
		c.Request = httptest.NewRequest(http.MethodGet, "/opds/v2/libraries/lib-x", nil)

		h.LibrarySeries(c)
		if w.Code != http.StatusNotFound {
			t.Fatalf("expected status %d, got %d", http.StatusNotFound, w.Code)
		}
	})

	t.Run("series books returns 500 when book service fails", func(t *testing.T) {
		libSvc := &stubLibraryServiceForOPDS{findByIDFn: func(ctx context.Context, id string) (*model.Library, error) {
			return &model.Library{ID: "lib1", Name: "Library 1"}, nil
		}}
		seriesSvc := new(MockSeriesService)
		bookSvc := new(MockBookService)
		bookRepo := &opdsBookVisibilityRepoStub{searchErr: errors.New("series books failed")}
		seriesRepo := &opdsSeriesVisibilityRepoStub{}
		h := NewOPDSHandler(libSvc, seriesSvc, bookSvc,
			WithOPDSUserService(opdsTestUserService()), WithOPDSOnDeckRepository(bookRepo), WithOPDSSeriesRepository(seriesRepo))

		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Set("user_id", "reader")
		c.Params = gin.Params{{Key: "id", Value: "series1"}}
		c.Request = httptest.NewRequest(http.MethodGet, "/opds/v2/series/series1", nil)

		h.SeriesBooks(c)
		if w.Code != http.StatusInternalServerError {
			t.Fatalf("expected status %d, got %d", http.StatusInternalServerError, w.Code)
		}
	})

	t.Run("book entry returns 404 when missing", func(t *testing.T) {
		bookSvc := new(MockBookService)
		bookRepo := &opdsBookVisibilityRepoStub{visibleBookMissing: true}
		h := NewOPDSHandler(&stubLibraryServiceForOPDS{}, new(MockSeriesService), bookSvc,
			WithOPDSUserService(opdsTestUserService()), WithOPDSOnDeckRepository(bookRepo))

		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Set("user_id", "reader")
		c.Params = gin.Params{{Key: "id", Value: "missing"}}
		c.Request = httptest.NewRequest(http.MethodGet, "/opds/v2/books/missing", nil)

		h.BookEntry(c)
		if w.Code != http.StatusNotFound {
			t.Fatalf("expected status %d, got %d", http.StatusNotFound, w.Code)
		}
		bookSvc.AssertExpectations(t)
	})

	t.Run("latest books returns 500 when search fails", func(t *testing.T) {
		bookSvc := new(MockBookService)
		userSvc := new(MockUserService)
		userSvc.On("FindByID", mock.Anything, "reader").Return(&model.KomgaUser{ID: "reader"}, nil).Once()
		repo := &opdsBookVisibilityRepoStub{searchErr: errors.New("search failed")}
		h := NewOPDSHandler(&stubLibraryServiceForOPDS{}, new(MockSeriesService), bookSvc,
			WithOPDSUserService(userSvc), WithOPDSOnDeckRepository(repo))

		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Set("user_id", "reader")
		c.Request = httptest.NewRequest(http.MethodGet, "/opds/v2/books/latest", nil)

		h.LatestBooks(c)
		if w.Code != http.StatusInternalServerError {
			t.Fatalf("expected status %d, got %d", http.StatusInternalServerError, w.Code)
		}
		bookSvc.AssertExpectations(t)
	})
}

func TestOPDSHelpers(t *testing.T) {
	gin.SetMode(gin.TestMode)

	httpReq := httptest.NewRequest(http.MethodGet, "http://example.com/opds/v2/catalog", nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httpReq

	if got := getBaseURL(c); got != "http://example.com" {
		t.Fatalf("expected base URL http://example.com, got %q", got)
	}

	httpsReq := httptest.NewRequest(http.MethodGet, "https://secure.example.com/opds/v2/catalog", nil)
	httpsReq.TLS = &tls.ConnectionState{}
	c.Request = httpsReq
	if got := getBaseURL(c); got != "https://secure.example.com" {
		t.Fatalf("expected base URL https://secure.example.com, got %q", got)
	}

	tests := []struct {
		name     string
		filename string
		want     string
	}{
		{name: "epub", filename: "book.epub", want: "application/epub+zip"},
		{name: "cbz", filename: "comic.cbz", want: "application/vnd.comicbook+zip"},
		{name: "zip", filename: "comic.zip", want: "application/vnd.comicbook+zip"},
		{name: "pdf", filename: "doc.pdf", want: "application/pdf"},
		{name: "fallback", filename: "data.bin", want: "application/octet-stream"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := getMimeType(tt.filename); got != tt.want {
				t.Fatalf("expected mime %q, got %q", tt.want, got)
			}
		})
	}
}

func TestOPDSHandler_GetOPDSPage(t *testing.T) {
	gin.SetMode(gin.TestMode)
	users := opdsTestUserService()
	books := new(MockBookService)
	books.On("FindByID", mock.Anything, "book1").Return(&model.Book{ID: "book1", Name: "Book", FileHash: "file-hash"}, nil).Times(3)
	books.On("GetMedia", mock.Anything, "book1").Return(&model.Media{BookID: "book1", Status: model.MediaStatusReady, PageCount: 10, MediaType: "application/zip"}, nil).Times(3)

	for i := 0; i < 3; i++ {
		stream := &pageCacheStream{reader: bytes.NewReader([]byte("first")), version: "archive:first.jpg", size: 5}
		books.On("GetPageStream", mock.Anything, "book1", 0).Return(stream, "image/jpeg", int64(5), nil).Once()
	}
	repo := &opdsBookVisibilityRepoStub{}
	media := NewBookHandler(books, WithBookUserService(users), WithBookDtoRepo(repo))
	h := NewOPDSHandler(nil, nil, books, WithOPDSUserService(users), WithOPDSOnDeckRepository(repo), WithOPDSBookHandler(media))
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("user_id", "reader")
		c.Set("user_roles", []string{"PAGE_STREAMING"})
		c.Next()
	})
	h.RegisterRoutes(router.Group("/api"))
	var etag string
	for _, target := range []string{"/api/opds/v1.2/books/book1/pages/0", "/api/opds/v2/books/book1/pages/1"} {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, target, nil))
		if w.Code != 200 || w.Body.String() != "first" || w.Header().Get("Content-Type") != "image/jpeg" {
			t.Fatalf("page %s: %d %s", target, w.Code, w.Body.String())
		}
		if w.Header().Get("Cache-Control") != "private, no-cache" || w.Header().Get("ETag") == "" {
			t.Fatalf("missing private validators: %v", w.Header())
		}
		if etag != "" && etag != w.Header().Get("ETag") {
			t.Fatal("same representation got different validators across OPDS versions")
		}
		etag = w.Header().Get("ETag")
	}
	req := httptest.NewRequest(http.MethodGet, "/api/opds/v1.2/books/book1/pages/0", nil)
	req.Header.Set("If-None-Match", etag)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusNotModified || w.Body.Len() != 0 {
		t.Fatalf("conditional page: %d %s", w.Code, w.Body.String())
	}
	books.AssertExpectations(t)
}

func TestOPDSHandler_GetOPDSPageRequiresPageStreamingRole(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewOPDSHandler(nil, nil, nil)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("user_id", "reader")
		c.Set("user_roles", []string{"FILE_DOWNLOAD"})
		c.Next()
	})
	h.RegisterRoutes(router.Group("/api"))

	req := httptest.NewRequest(http.MethodGet, "/api/opds/v2/books/book1/pages/0", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusForbidden {
		t.Fatalf("expected status 403 without PAGE_STREAMING, got %d body=%q", w.Code, w.Body.String())
	}
}

func TestOPDSHandler_GetOPDSPageRejectsUnauthorizedLibrary(t *testing.T) {
	gin.SetMode(gin.TestMode)
	users := opdsTestUserService()
	books := new(MockBookService)
	repo := &opdsBookVisibilityRepoStub{visibleBookMissing: true}
	media := NewBookHandler(books, WithBookUserService(users), WithBookDtoRepo(repo))
	h := NewOPDSHandler(nil, nil, books, WithOPDSUserService(users), WithOPDSOnDeckRepository(repo), WithOPDSBookHandler(media))
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("user_id", "reader")
		c.Set("user_roles", []string{"PAGE_STREAMING"})
		c.Next()
	})
	h.RegisterRoutes(router.Group("/api"))
	req := httptest.NewRequest(http.MethodGet, "/api/opds/v1.2/books/book1/pages/0", nil)
	req.Header.Set("If-None-Match", "*")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusNotFound {
		t.Fatalf("hidden page: %d %s", w.Code, w.Body.String())
	}
	books.AssertNotCalled(t, "FindByID", mock.Anything, mock.Anything)
	books.AssertNotCalled(t, "GetPageStream", mock.Anything, mock.Anything, mock.Anything)
}

func TestOPDSHandler_V12CatalogUsesV12Routes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewOPDSHandler(nil, nil, nil)
	router := gin.New()
	h.RegisterRoutes(router.Group("/api"))

	req := httptest.NewRequest(http.MethodGet, "/api/opds/v1.2/catalog", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d body=%q", w.Code, w.Body.String())
	}
	for _, want := range []string{
		"/opds/v1.2/keep-reading",
		"/opds/v1.2/ondeck",
		"/opds/v1.2/series",
		"/opds/v1.2/series/latest",
		"/opds/v1.2/books/latest",
		"/opds/v1.2/libraries",
	} {
		if !strings.Contains(w.Body.String(), want) {
			t.Errorf("catalog missing route %q: %s", want, w.Body.String())
		}
	}
	if strings.Count(w.Body.String(), "/opds/v2/") != 1 || !strings.Contains(w.Body.String(), `rel="alternate"`) {
		t.Fatalf("expected only the OPDS2 alternate link: %s", w.Body.String())
	}
}

func TestOPDSHandler_OnDeckUsesVisibilityScopedRepository(t *testing.T) {
	gin.SetMode(gin.TestMode)
	userSvc := new(MockUserService)
	allLibraries := true
	userSvc.On("FindByID", mock.Anything, "reader").Return(&model.KomgaUser{
		ID: "reader", SharedAllLibraries: &allLibraries,
	}, nil).Once()
	repo := &onDeckHandlerRepository{}
	h := NewOPDSHandler(nil, nil, nil,
		WithOPDSUserService(userSvc),
		WithOPDSOnDeckRepository(repo),
	)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("user_id", "reader")
		c.Next()
	})
	h.RegisterRoutes(router.Group("/api"))

	req := httptest.NewRequest(http.MethodGet, "/api/opds/v1.2/ondeck", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d body=%q", w.Code, w.Body.String())
	}
	if repo.calls != 1 || repo.rawCalls != 0 {
		t.Fatalf("expected only scoped on-deck query, calls=%d rawCalls=%d", repo.calls, repo.rawCalls)
	}
	if repo.scope.UserID != "reader" {
		t.Fatalf("expected reader scope, got %+v", repo.scope)
	}
	if !strings.Contains(w.Body.String(), "visible-book") {
		t.Fatalf("expected visible on-deck book in feed, got %s", w.Body.String())
	}
	userSvc.AssertExpectations(t)
}

type opdsBookVisibilityRepoStub struct {
	repository.BookDtoRepository
	findAllErr         error
	searchErr          error
	visibleBook        *repository.BookDTO
	visibleBookErr     error
	visibleBookMissing bool
	searchFn           func(context.Context, model.BookSearch, model.SearchContext, model.Pageable) (*model.Page[repository.BookDTO], error)
}

func (s *opdsBookVisibilityRepoStub) FindAllWithContext(ctx context.Context, sc model.SearchContext, pageable model.Pageable) (*model.Page[repository.BookDTO], error) {
	if s.findAllErr != nil {
		return nil, s.findAllErr
	}
	page := model.NewPage([]repository.BookDTO{{ID: "book1", Name: "book1.epub", URL: "/tmp/book1.epub", SeriesID: "series1", LibraryID: "lib1", PageCount: 10}}, 1, pageable)
	return &page, nil
}
func (s *opdsBookVisibilityRepoStub) FindVisibleByIDOrNull(ctx context.Context, id string, sc model.SearchContext) (*repository.BookDTO, error) {
	if s.visibleBookErr != nil {
		return nil, s.visibleBookErr
	}
	if s.visibleBookMissing {
		return nil, nil
	}
	if s.visibleBook != nil {
		return s.visibleBook, nil
	}
	return &repository.BookDTO{ID: id, Name: "book1.cbz", URL: "/tmp/book1.cbz", SeriesID: "series1", LibraryID: "lib1"}, nil
}
func (s *opdsBookVisibilityRepoStub) FindAllWithSearch(ctx context.Context, search model.BookSearch, sc model.SearchContext, pageable model.Pageable) (*model.Page[repository.BookDTO], error) {
	if s.searchFn != nil {
		return s.searchFn(ctx, search, sc, pageable)
	}
	if s.searchErr != nil {
		return nil, s.searchErr
	}
	page := model.NewPage([]repository.BookDTO{{ID: "book1", Name: "book1.epub", URL: "/tmp/book1.epub", SeriesID: "series1", LibraryID: "lib1", PageCount: 10}}, 1, pageable)
	return &page, nil
}

type opdsSeriesVisibilityRepoStub struct {
	repository.SeriesDtoRepository
	searchErr        error
	visibleSeriesErr error
	searchFn         func(context.Context, model.SeriesSearch, model.SearchContext, model.Pageable) (*model.Page[repository.SeriesDTO], error)
}

func (s *opdsSeriesVisibilityRepoStub) FindAllWithContext(ctx context.Context, sc model.SearchContext, pageable model.Pageable) (*model.Page[repository.SeriesDTO], error) {
	page := model.NewPage([]repository.SeriesDTO{{ID: "series1", Name: "Series One", LibraryID: "lib1"}}, 1, pageable)
	return &page, nil
}
func (s *opdsSeriesVisibilityRepoStub) FindVisibleByIDOrNull(ctx context.Context, id string, sc model.SearchContext) (*repository.SeriesDTO, error) {
	if s.visibleSeriesErr != nil {
		return nil, s.visibleSeriesErr
	}
	return &repository.SeriesDTO{ID: id, Name: "Series One", LibraryID: "lib1"}, nil
}
func (s *opdsSeriesVisibilityRepoStub) FindAllWithSearch(ctx context.Context, search model.SeriesSearch, sc model.SearchContext, pageable model.Pageable) (*model.Page[repository.SeriesDTO], error) {
	if s.searchFn != nil {
		return s.searchFn(ctx, search, sc, pageable)
	}
	if s.searchErr != nil {
		return nil, s.searchErr
	}
	page := model.NewPage([]repository.SeriesDTO{{ID: "series1", Name: "Series One"}}, 1, pageable)
	return &page, nil
}
func (s *opdsSeriesVisibilityRepoStub) FindAllRecentlyUpdated(ctx context.Context, search model.SeriesSearch, sc model.SearchContext, pageable model.Pageable) (*model.Page[repository.SeriesDTO], error) {
	page := model.NewPage([]repository.SeriesDTO{{ID: "series1", Name: "Series One"}}, 1, pageable)
	return &page, nil
}

func TestOPDSHandler_CollectionAndReadListFeedsUseVisibilityServices(t *testing.T) {
	gin.SetMode(gin.TestMode)
	users := &contentAuthorizationUsers{users: map[string]*model.KomgaUser{
		"admin": {ID: "admin", Roles: []model.UserRole{model.UserRoleAdmin}, LabelsExclude: model.StringSlice{"adult"}},
	}}
	probe := &contentAuthorizationScopeProbe{t: t}
	readLists := &contentAuthorizationReadLists{probe: probe, books: []*model.Book{
		{ID: "visible-a", Name: "Visible A.cbz", URL: "/books/a.cbz"},
	}}
	collections := &stubCollectionServiceForHandler{
		visibleAllFn: func(ctx context.Context, search string, page, size int, sc model.SearchContext, belongs []string) ([]*model.SeriesCollection, int64, error) {
			return []*model.SeriesCollection{{ID: "collection-1", Name: "Collection One"}}, 1, nil
		},
		visibleByIDFn: func(ctx context.Context, id string, sc model.SearchContext) (*model.SeriesCollection, error) {
			return &model.SeriesCollection{ID: id, Name: "Collection One"}, nil
		},
		visibleSeriesFn: func(ctx context.Context, id string, page, size int, sc model.SearchContext) ([]*model.Series, int64, error) {
			return []*model.Series{{ID: "series-1", Name: "Series One"}}, 1, nil
		},
	}
	h := NewOPDSHandler(nil, nil, nil,
		WithOPDSUserService(users),
		WithOPDSCollectionService(collections),
		WithOPDSReadListService(readLists),
		WithOPDSOnDeckRepository(&opdsBookVisibilityRepoStub{}),
		WithOPDSSeriesRepository(&opdsSeriesVisibilityRepoStub{}),
	)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("user_id", "admin")
		c.Request = c.Request.WithContext(context.WithValue(c.Request.Context(), contentAuthorizationRequestKey{}, "http-boundary"))
		c.Next()
	})
	h.RegisterRoutes(router.Group("/api"))

	for _, tc := range []struct{ path, want string }{
		{"/api/opds/v1.2/collections", "Collection One"},
		{"/api/opds/v1.2/collections/collection-1", "Series One"},
		{"/api/opds/v1.2/readlists", "mixed"},
		{"/api/opds/v1.2/readlists/mixed", "book1.epub"},
	} {
		req := httptest.NewRequest(http.MethodGet, tc.path, nil)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("%s: expected 200, got %d body=%q", tc.path, w.Code, w.Body.String())
		}
		if !strings.Contains(w.Body.String(), tc.want) {
			t.Fatalf("%s: expected %q in body %q", tc.path, tc.want, w.Body.String())
		}
	}
	if probe.calls < 2 {
		t.Fatalf("expected scoped read-list service calls, got %d", probe.calls)
	}
	if readLists.rawReads != 0 {
		t.Fatalf("expected no unscoped read-list reads, got %d", readLists.rawReads)
	}
}

type opdsReferentialRepoStub struct {
	repository.ScopedReferentialRepository
	publishers []string
	err        error
}

func (s *opdsReferentialRepoStub) FindAllPublishersWithContext(ctx context.Context, sc model.SearchContext) ([]string, error) {
	return s.publishers, s.err
}

func (s *opdsReferentialRepoStub) FindPublishersPagedWithContext(ctx context.Context, search string, filter *model.FilterBy, sc model.SearchContext, page, size int) ([]string, int64, error) {
	return s.publishers, int64(len(s.publishers)), s.err
}
