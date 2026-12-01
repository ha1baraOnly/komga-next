package handler

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/opds"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/middleware"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func registerOPDSContracts(f *contentAuthorizationFixture, h *OPDSHandler) {
	f.router = gin.New()
	f.router.Use(middleware.OPDSAuthMiddleware(middleware.AuthConfig{
		JWTService: f.jwt, UserService: f.users, SkipPaths: []string{"/opds/v2/auth"},
	}))
	h.RegisterRoutes(f.router.Group(""))
}

func decodeOPDSFeed(t *testing.T, w *httptest.ResponseRecorder) opds.Feed {
	t.Helper()
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var feed opds.Feed
	require.NoError(t, xml.Unmarshal(w.Body.Bytes(), &feed))
	require.Equal(t, "http://www.w3.org/2005/Atom", feed.XMLName.Space)
	return feed
}

func opdsFeedLink(t *testing.T, feed opds.Feed, rel string) *url.URL {
	t.Helper()
	for _, link := range feed.Links {
		if link.Rel == rel {
			parsed, err := url.Parse(link.Href)
			require.NoError(t, err)
			return parsed
		}
	}
	t.Fatalf("missing %s link: %+v", rel, feed.Links)
	return nil
}

func TestOPDSV1SeriesNavigationFiltersBeforePaging(t *testing.T) {
	for _, query := range []string{
		"page=2&size=3",
		"publisher=Publisher+A&publisher=B%26C&page=2&size=3",
		"search=hero&publisher=Publisher+A&page=2&size=3",
	} {
		t.Run(query, func(t *testing.T) {
			f := newContentAuthorizationFixture(t)
			calls := 0
			repo := &opdsSeriesVisibilityRepoStub{searchFn: func(ctx context.Context, search model.SeriesSearch, scope model.SearchContext, page model.Pageable) (*model.Page[repository.SeriesDTO], error) {
				calls++
				f.probe.record(ctx, scope)
				require.Equal(t, 2, page.Page)
				require.Equal(t, 3, page.Size)
				conditions, ok := search.Condition.(*model.SeriesAllOf)
				require.True(t, ok)
				require.IsType(t, &model.DeletedCondition{}, conditions.Conditions[0])
				require.Equal(t, model.OpIsFalse, conditions.Conditions[0].(*model.DeletedCondition).Operator.Operator)
				params, _ := url.ParseQuery(query)
				require.Equal(t, params.Get("search"), search.FullTextSearch)
				sortProperty := "metadata.titleSort"
				if search.FullTextSearch != "" {
					sortProperty = "relevance"
				}
				require.Equal(t, []model.Sort{{Property: sortProperty, Direction: "ASC"}}, page.Sort)
				if want := params["publisher"]; len(want) > 0 {
					any, ok := conditions.Conditions[1].(*model.SeriesAnyOf)
					require.True(t, ok)
					var got []string
					for _, condition := range any.Conditions {
						publisher := condition.(*model.PublisherCondition)
						require.Equal(t, model.OpIs, publisher.Operator.Operator)
						got = append(got, publisher.Operator.Value)
					}
					require.Equal(t, want, got)
				}
				result := model.NewPage([]repository.SeriesDTO{{ID: "visible", Title: "Metadata title", Name: "raw folder"}}, 12, page)
				return &result, nil
			}}
			h := NewOPDSHandler(nil, nil, nil, WithOPDSUserService(f.users), WithOPDSSeriesRepository(repo))
			registerOPDSContracts(f, h)
			w := f.request(t, http.MethodGet, "/opds/v1.2/series?"+query, "reader", "")
			feed := decodeOPDSFeed(t, w)
			require.Equal(t, opds.MimeTypeOPDSNav, w.Header().Get("Content-Type"))
			require.Equal(t, 1, calls)
			require.Len(t, feed.Entries, 1)
			require.Equal(t, "Metadata title", feed.Entries[0].Title)
			for rel, page := range map[string]string{"first": "0", "previous": "1", "next": "3", "last": "3"} {
				link := opdsFeedLink(t, feed, rel)
				require.Equal(t, "/opds/v1.2/series", link.Path)
				require.Equal(t, page, link.Query().Get("page"))
				require.Equal(t, "3", link.Query().Get("size"))
				original, _ := url.ParseQuery(query)
				require.Equal(t, original["publisher"], link.Query()["publisher"])
				require.Equal(t, original.Get("search"), link.Query().Get("search"))
			}
		})
	}
}

func TestOPDSV1LibraryScopeIsAppliedInTheQuery(t *testing.T) {
	f := newContentAuthorizationFixture(t)
	calls := 0
	repo := &opdsSeriesVisibilityRepoStub{searchFn: func(ctx context.Context, search model.SeriesSearch, scope model.SearchContext, page model.Pageable) (*model.Page[repository.SeriesDTO], error) {
		calls++
		require.Equal(t, "reader", scope.UserID)
		require.Equal(t, []string{"library-other"}, scope.LibraryIDs)
		require.Equal(t, f.users.users["reader"].GetContentRestrictions(), scope.Restrictions)
		require.Equal(t, 7, page.Page)
		require.Equal(t, 2, page.Size)
		result := model.NewPage([]repository.SeriesDTO{{ID: "series", LibraryID: "library-other", Title: "Visible series"}}, 19, page)
		return &result, nil
	}}
	h := NewOPDSHandler(&stubLibraryServiceForOPDS{}, nil, nil, WithOPDSUserService(f.users), WithOPDSSeriesRepository(repo))
	registerOPDSContracts(f, h)
	w := f.request(t, http.MethodGet, "/opds/v1.2/libraries/library-other?page=7&size=2", "reader", "")
	feed := decodeOPDSFeed(t, w)
	require.Len(t, feed.Entries, 1)
	require.Equal(t, "8", opdsFeedLink(t, feed, "next").Query().Get("page"))
	w = f.request(t, http.MethodGet, "/opds/v1.2/libraries/private", "reader", "")
	requireContentStatus(t, w, http.StatusNotFound)
	require.Equal(t, 1, calls)
	w = f.request(t, http.MethodGet, "/opds/v1.2/libraries", "admin", "")
	requireContentStatus(t, w, http.StatusOK)
	require.NotContains(t, w.Body.String(), "/data")
}

func assertOPDSBookConditions(t *testing.T, search model.BookSearch, expectedReadStatus bool) {
	t.Helper()
	all, ok := search.BookCondition.(*model.BookAllOf)
	require.True(t, ok)
	ready, active, inProgress := false, false, false
	for _, condition := range all.Conditions {
		switch value := condition.(type) {
		case *model.MediaStatusCondition:
			ready = value.Operator.Operator == model.OpIs && value.Operator.Value == model.MediaStatusReady
		case *model.DeletedCondition:
			active = value.Operator.Operator == model.OpIsFalse
		case *model.ReadStatusCondition:
			inProgress = value.Operator.Operator == model.OpIs && value.Operator.Value == model.ReadStatusInProgress
		}
	}
	require.True(t, ready, "media readiness must be filtered before count/pagination")
	require.True(t, active, "deleted books must be filtered before count/pagination")
	require.Equal(t, expectedReadStatus, inProgress)
}

func TestOPDSV1KeepReadingUsesOneScopedQuery(t *testing.T) {
	f := newContentAuthorizationFixture(t)
	calls := 0
	repo := &opdsBookVisibilityRepoStub{searchFn: func(ctx context.Context, search model.BookSearch, scope model.SearchContext, page model.Pageable) (*model.Page[repository.BookDTO], error) {
		calls++
		f.probe.record(ctx, scope)
		assertOPDSBookConditions(t, search, true)
		require.Equal(t, model.NewPageable(30, 20, model.Sort{Property: "readProgress.readDate", Direction: "DESC"}), page)
		result := model.NewPage([]repository.BookDTO{{ID: "older-in-progress", Title: "Still reading", URL: "/private/book.cbz", MediaType: "application/zip", PageCount: 15, ReadProgress: &repository.ReadProgressDTO{Page: 4}}}, 641, page)
		return &result, nil
	}}
	h := NewOPDSHandler(nil, nil, nil, WithOPDSUserService(f.users), WithOPDSOnDeckRepository(repo))
	registerOPDSContracts(f, h)
	w := f.request(t, http.MethodGet, "/opds/v1.2/keep-reading?page=30&size=20", "reader", "")
	feed := decodeOPDSFeed(t, w)
	require.Equal(t, 1, calls)
	require.Equal(t, "older-in-progress", feed.Entries[0].ID)
	require.Equal(t, "31", opdsFeedLink(t, feed, "next").Query().Get("page"))
	require.Equal(t, "32", opdsFeedLink(t, feed, "last").Query().Get("page"))
	require.Contains(t, w.Body.String(), "pse:lastRead=\"4\"")
	require.Contains(t, w.Body.String(), "?convert=jpeg")
	require.NotContains(t, w.Body.String(), "/private/")
}

func TestOPDSV1AcquisitionQueriesAndFailures(t *testing.T) {
	for _, tc := range []struct{ path, sort string }{
		{"/opds/v1.2/books/latest", "createdDate"},
		{"/opds/v1.2/series/visible-series", "metadata.numberSort"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			f := newContentAuthorizationFixture(t)
			repo := &opdsBookVisibilityRepoStub{searchFn: func(ctx context.Context, search model.BookSearch, scope model.SearchContext, page model.Pageable) (*model.Page[repository.BookDTO], error) {
				f.probe.record(ctx, scope)
				assertOPDSBookConditions(t, search, false)
				require.Equal(t, tc.sort, page.Sort[0].Property)
				return nil, errors.New("private SQL /data/secret")
			}}
			h := NewOPDSHandler(nil, nil, nil, WithOPDSUserService(f.users), WithOPDSOnDeckRepository(repo), WithOPDSSeriesRepository(&opdsSeriesVisibilityRepoStub{}))
			registerOPDSContracts(f, h)
			w := f.request(t, http.MethodGet, tc.path, "reader", "")
			requireContentStatus(t, w, http.StatusInternalServerError)
			require.NotContains(t, w.Body.String(), "private SQL")
		})
	}
	for _, query := range []string{"page=-1", "page=oops", "size=0", "size=-2", "size=oops", "page=9223372036854775807"} {
		f := newContentAuthorizationFixture(t)
		h := NewOPDSHandler(nil, nil, nil, WithOPDSUserService(f.users), WithOPDSSeriesRepository(&opdsSeriesVisibilityRepoStub{}))
		registerOPDSContracts(f, h)
		w := f.request(t, http.MethodGet, "/opds/v1.2/series?"+query, "reader", "")
		requireContentStatus(t, w, http.StatusBadRequest)
	}
}

func TestOPDSV1PublicationRepresentation(t *testing.T) {
	for _, tc := range []struct {
		mediaType          string
		compatible, stream bool
	}{
		{"application/zip", false, true},
		{"application/pdf", false, true},
		{"application/epub+zip", true, true},
		{"application/epub+zip", false, false},
	} {
		t.Run(tc.mediaType+"/"+stringBool(tc.compatible), func(t *testing.T) {
			gin.SetMode(gin.TestMode)
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodGet, "https://example.test/mount/opds/v1.2/books/latest", nil)
			entry := opdsV1BookEntry(c, repository.BookDTO{ID: "book", Title: "A <title>", URL: "/data/A; book.CBZ", MediaType: tc.mediaType, PageCount: 10, EpubDivinaCompatible: tc.compatible}, false)
			pse := 0
			for _, link := range entry.Links {
				require.True(t, strings.HasPrefix(link.Href, "/mount/opds/v1.2/books/book/"))
				if link.Rel == opds.RelPageStream {
					pse++
					require.Equal(t, "image/jpeg", link.Type)
					require.True(t, strings.HasSuffix(link.Href, "?convert=jpeg"))
				}
				if link.Rel == opds.RelAcquisition {
					require.Equal(t, "/mount/opds/v1.2/books/book/file/A%20book.CBZ", link.Href)
				}
			}
			require.Equal(t, tc.stream, pse == 1)
		})
	}
	f := newContentAuthorizationFixture(t)
	h := NewOPDSHandler(nil, nil, nil, WithOPDSUserService(f.users), WithOPDSOnDeckRepository(&opdsBookVisibilityRepoStub{}))
	registerOPDSContracts(f, h)
	w := f.request(t, http.MethodGet, "/opds/v1.2/books/visible-book", "reader", "")
	requireContentStatus(t, w, http.StatusOK)
	var document struct {
		XMLName xml.Name
		Title   string `xml:"title"`
	}
	require.NoError(t, xml.Unmarshal(w.Body.Bytes(), &document))
	require.Equal(t, "entry", document.XMLName.Local)
	require.Equal(t, "http://www.w3.org/2005/Atom", document.XMLName.Space)
	require.Equal(t, opds.MimeTypeOPDSEntry, w.Header().Get("Content-Type"))
}

func TestOPDSMediaAliasesAuthorizeBeforeConditionalReads(t *testing.T) {
	cases := []struct {
		method, path, user string
		status             int
	}{
		{"GET", "/opds/v1.2/books/hidden/pages/0", "reader", 404},
		{"GET", "/opds/v2/books/hidden/pages/1", "reader", 404},
		{"GET", "/opds/v2/books/hidden/pages/1/raw", "reader", 404},
		{"GET", "/opds/v1.2/books/hidden/file/name.cbz", "downloader", 404},
		{"GET", "/opds/v2/books/hidden/file", "downloader", 404},
		{"GET", "/opds/v1.2/books/hidden/thumbnail", "reader", 404},
		{"GET", "/opds/v1.2/books/hidden/thumbnail/small", "reader", 404},
		{"GET", "/opds/v2/books/hidden/resource/chapter.xhtml", "reader", 404},
		{"GET", "/opds/v2/books/hidden/manifest", "reader", 404},
		{"GET", "/opds/v2/books/hidden/progression", "reader", 404},
		{"PUT", "/opds/v2/books/hidden/progression", "reader", 404},
		{"GET", "/opds/v2/books/visible-a/file", "admin", 403},
		{"GET", "/opds/v1.2/books/visible-a/pages/0", "admin", 403},
		{"GET", "/opds/v2/books/visible-a/pages/1", "admin", 403},
		{"GET", "/opds/v1.2/series", "", 401},
	}
	for _, tc := range cases {
		t.Run(tc.method+" "+tc.path+"/"+tc.user, func(t *testing.T) {
			f := newContentAuthorizationFixture(t)
			books := new(MockBookService)
			media := NewBookHandler(books, WithBookUserService(f.users), WithBookDtoRepo(f.books))
			h := NewOPDSHandler(nil, nil, books, WithOPDSUserService(f.users), WithOPDSOnDeckRepository(f.books), WithOPDSBookHandler(media))
			registerOPDSContracts(f, h)
			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader("{invalid"))
			req.Header.Set("If-None-Match", "*")
			req.Header.Set("Range", "bytes=0-1")
			w := f.serve(t, req, tc.user)
			requireContentStatus(t, w, tc.status)
			books.AssertNotCalled(t, "FindByID", mock.Anything, mock.Anything)
			books.AssertNotCalled(t, "GetMedia", mock.Anything, mock.Anything)
		})
	}
}

func TestOPDSManifestUsesAuthorizedV2ResourcesAndPublicationMIME(t *testing.T) {
	f := newContentAuthorizationFixture(t)
	books := new(MockBookService)
	book := &model.Book{ID: "visible-a", Name: "Book", Media: &model.Media{Status: model.MediaStatusReady, MediaType: "application/pdf", PageCount: 2}}
	books.On("FindByID", mock.Anything, "visible-a").Return(book, nil).Times(3)
	repo := &opdsBookVisibilityRepoStub{visibleBook: &repository.BookDTO{ID: "visible-a", Title: "Book", MediaType: "application/pdf", PageCount: 2}}
	h := NewOPDSHandler(nil, nil, books, WithOPDSUserService(f.users), WithOPDSOnDeckRepository(repo))
	registerOPDSContracts(f, h)
	w := f.request(t, http.MethodGet, "/opds/v2/books/visible-a/manifest/divina", "reader", "")
	requireContentStatus(t, w, http.StatusOK)
	require.Equal(t, opdsV2PublicationMediaType, w.Header().Get("Content-Type"))
	var document struct {
		ReadingOrder []dtoManifestTestLink `json:"readingOrder"`
		Links        []dtoManifestTestLink `json:"links"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &document))
	require.Len(t, document.ReadingOrder, 2)
	for i, link := range document.ReadingOrder {
		require.Equal(t, "image/jpeg", link.Type)
		require.True(t, strings.HasSuffix(link.Href, "/pages/"+string(rune('1'+i))+"?convert=jpeg"))
		require.NotContains(t, link.Href, "/api/v1/")
	}
	etag := w.Header().Get("ETag")
	require.NotEmpty(t, etag)
	req := httptest.NewRequest(http.MethodGet, "/opds/v2/books/visible-a/manifest/divina", nil)
	req.Header.Set("If-None-Match", etag)
	w = f.serve(t, req, "reader")
	requireContentStatus(t, w, http.StatusNotModified)
	require.Empty(t, w.Body.String())
	w = f.request(t, http.MethodGet, "/opds/v2/books/visible-a/manifest/pdf", "reader", "")
	requireContentStatus(t, w, http.StatusOK)
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &document))
	require.Equal(t, "application/pdf", document.ReadingOrder[0].Type)
	require.True(t, strings.HasSuffix(document.ReadingOrder[0].Href, "/pages/1/raw"))
	require.NotEqual(t, etag, w.Header().Get("ETag"))
	require.True(t, reflect.DeepEqual(book.Media.Pages, model.MediaPages(nil)), "manifest must not mutate shared book media")
	books.AssertExpectations(t)
}

type dtoManifestTestLink struct{ Href, Type, Rel string }

func TestOPDSManifestPresentationProfiles(t *testing.T) {
	for _, tc := range []struct {
		name, mediaType, variant, profile, direction, progression, layout string
		fixed, compatible                                                 bool
	}{
		{name: "default PDF RTL", mediaType: "application/pdf", profile: "pdf", direction: "RIGHT_TO_LEFT", progression: "rtl"},
		{name: "PDF as DIVINA webtoon", mediaType: "application/pdf", variant: "/divina", profile: "divina", direction: "WEBTOON", progression: "ttb"},
		{name: "default fixed EPUB", mediaType: "application/epub+zip", profile: "epub", direction: "LEFT_TO_RIGHT", progression: "ltr", fixed: true, layout: "fixed"},
		{name: "explicit reflowable EPUB", mediaType: "application/epub+zip", variant: "/epub", profile: "epub", layout: "reflowable"},
		{name: "comic EPUB as DIVINA", mediaType: "application/epub+zip", variant: "/divina", profile: "divina", compatible: true},
		{name: "default DIVINA vertical", mediaType: "application/zip", profile: "divina", direction: "VERTICAL", progression: "ttb"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newContentAuthorizationFixture(t)
			books := new(MockBookService)
			media := &model.Media{Status: model.MediaStatusReady, MediaType: tc.mediaType, PageCount: 1, EpubDivinaCompatible: tc.compatible,
				Extension: &model.MediaExtensionEpub{IsFixedLayout: tc.fixed},
				Pages:     model.MediaPages{{FileName: "cover.jpg", MediaType: "image/jpeg", Width: 100, Height: 200}},
				Files:     model.MediaFiles{{FileName: "text/page.xhtml", MediaType: "application/xhtml+xml", SubType: model.MediaFileSubTypeEpubPage}},
			}
			books.On("FindByID", mock.Anything, "book").Return(&model.Book{ID: "book", SeriesID: "series", Name: "Book", Media: media}, nil).Once()
			bookRepo := &opdsBookVisibilityRepoStub{visibleBook: &repository.BookDTO{ID: "book", SeriesID: "series", Title: "Book", MediaType: tc.mediaType, PageCount: 1, EpubDivinaCompatible: tc.compatible}}
			seriesRepo := &opdsV2SeriesProbe{visible: &repository.SeriesDTO{ID: "series", Language: "ja", ReadingDirection: tc.direction}}
			h := NewOPDSHandler(nil, nil, books, WithOPDSUserService(f.users), WithOPDSOnDeckRepository(bookRepo), WithOPDSSeriesRepository(seriesRepo))
			registerOPDSContracts(f, h)
			w := f.request(t, http.MethodGet, "/opds/v2/books/book/manifest"+tc.variant, "reader", "")
			requireContentStatus(t, w, http.StatusOK)
			var document struct {
				Metadata opdsV2PublicationMetadata `json:"metadata"`
			}
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &document))
			require.Equal(t, "https://readium.org/webpub-manifest/profiles/"+tc.profile, document.Metadata.ConformsTo)
			require.Equal(t, "ja", document.Metadata.Language)
			require.Equal(t, tc.progression, document.Metadata.ReadingProgression)
			if tc.layout == "" {
				require.Nil(t, document.Metadata.Rendition)
			} else {
				require.NotNil(t, document.Metadata.Rendition)
				require.Equal(t, tc.layout, document.Metadata.Rendition.Layout)
			}
			require.Len(t, seriesRepo.details, 1)
			require.Equal(t, f.users.users["reader"].GetContentRestrictions(), seriesRepo.details[0].Restrictions)
			books.AssertExpectations(t)
		})
	}
}
