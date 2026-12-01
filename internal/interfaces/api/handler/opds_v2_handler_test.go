package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/domain/service"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/security"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/middleware"
	"github.com/stretchr/testify/require"
)

type opdsV2BookCall struct {
	Context context.Context
	Search  model.BookSearch
	Scope   model.SearchContext
	Page    model.Pageable
}

type opdsV2BooksProbe struct {
	repository.BookDtoRepository
	books      []repository.BookDTO
	total      int64
	err        error
	visible    *repository.BookDTO
	visibleErr error
	calls      []opdsV2BookCall
	deck       []opdsV2BookCall
	details    []model.SearchContext
}

func (p *opdsV2BooksProbe) FindAllWithSearch(ctx context.Context, search model.BookSearch, scope model.SearchContext, pageable model.Pageable) (*model.Page[repository.BookDTO], error) {
	p.calls = append(p.calls, opdsV2BookCall{ctx, search, scope, pageable})
	if p.err != nil {
		return nil, p.err
	}
	page := model.NewPage(p.books, p.total, pageable)
	return &page, nil
}

func (p *opdsV2BooksProbe) FindAllOnDeckVisible(ctx context.Context, scope model.SearchContext, pageable model.Pageable) (*model.Page[repository.BookDTO], error) {
	p.deck = append(p.deck, opdsV2BookCall{Context: ctx, Scope: scope, Page: pageable})
	if p.err != nil {
		return nil, p.err
	}
	page := model.NewPage(p.books, p.total, pageable)
	return &page, nil
}

func (p *opdsV2BooksProbe) FindVisibleByIDOrNull(ctx context.Context, id string, scope model.SearchContext) (*repository.BookDTO, error) {
	p.details = append(p.details, scope)
	return p.visible, p.visibleErr
}

type opdsV2SeriesCall struct {
	Context context.Context
	Search  model.SeriesSearch
	Scope   model.SearchContext
	Page    model.Pageable
}

type opdsV2SeriesProbe struct {
	repository.SeriesDtoRepository
	series     []repository.SeriesDTO
	total      int64
	err        error
	visible    *repository.SeriesDTO
	visibleErr error
	calls      []opdsV2SeriesCall
	details    []model.SearchContext
}

func (p *opdsV2SeriesProbe) FindAllWithSearch(ctx context.Context, search model.SeriesSearch, scope model.SearchContext, pageable model.Pageable) (*model.Page[repository.SeriesDTO], error) {
	p.calls = append(p.calls, opdsV2SeriesCall{ctx, search, scope, pageable})
	if p.err != nil {
		return nil, p.err
	}
	page := model.NewPage(p.series, p.total, pageable)
	return &page, nil
}

func (p *opdsV2SeriesProbe) FindVisibleByIDOrNull(ctx context.Context, id string, scope model.SearchContext) (*repository.SeriesDTO, error) {
	p.details = append(p.details, scope)
	return p.visible, p.visibleErr
}

type opdsV2ContainerCall struct {
	Query      string
	Page, Size int
	Scope      model.SearchContext
	Belongs    []string
}

type opdsV2CollectionsProbe struct {
	service.CollectionService
	service.CollectionVisibilityService
	items   []*model.SeriesCollection
	total   int64
	err     error
	visible *model.SeriesCollection
	calls   []opdsV2ContainerCall
}

func (p *opdsV2CollectionsProbe) FindVisibleByID(ctx context.Context, id string, scope model.SearchContext) (*model.SeriesCollection, error) {
	return p.visible, p.err
}

func (p *opdsV2CollectionsProbe) FindAllVisible(ctx context.Context, query string, page, size int, scope model.SearchContext, belongs []string) ([]*model.SeriesCollection, int64, error) {
	p.calls = append(p.calls, opdsV2ContainerCall{query, page, size, scope, belongs})
	return p.items, p.total, p.err
}

type opdsV2ReadListsProbe struct {
	service.ReadListService
	service.ReadListVisibilityService
	items   []*model.ReadList
	total   int64
	err     error
	visible *model.ReadList
	calls   []opdsV2ContainerCall
}

func (p *opdsV2ReadListsProbe) FindVisibleByID(ctx context.Context, id string, scope model.SearchContext) (*model.ReadList, error) {
	return p.visible, p.err
}

func (p *opdsV2ReadListsProbe) FindAllVisible(ctx context.Context, query string, page, size int, scope model.SearchContext, belongs []string) ([]*model.ReadList, int64, error) {
	p.calls = append(p.calls, opdsV2ContainerCall{query, page, size, scope, belongs})
	return p.items, p.total, p.err
}

type opdsV2ReferentialProbe struct {
	repository.ScopedReferentialRepository
	tags, publishers []string
	scopes           []model.SearchContext
}

func (p *opdsV2ReferentialProbe) FindAllBookTagsBySeriesWithContext(ctx context.Context, id string, scope model.SearchContext) ([]string, error) {
	p.scopes = append(p.scopes, scope)
	return p.tags, nil
}

func (p *opdsV2ReferentialProbe) FindAllPublishersWithContext(ctx context.Context, scope model.SearchContext) ([]string, error) {
	p.scopes = append(p.scopes, scope)
	return p.publishers, nil
}

func (p *opdsV2ReferentialProbe) FindPublishersPagedWithContext(ctx context.Context, query string, filter *model.FilterBy, scope model.SearchContext, page, size int) ([]string, int64, error) {
	p.scopes = append(p.scopes, scope)
	return p.publishers, int64(len(p.publishers)), nil
}

type opdsV2Fixture struct {
	h           *OPDSHandler
	router      *gin.Engine
	users       *contentAuthorizationUsers
	books       *opdsV2BooksProbe
	series      *opdsV2SeriesProbe
	collections *opdsV2CollectionsProbe
	readLists   *opdsV2ReadListsProbe
	referential *opdsV2ReferentialProbe
	libraries   *stubLibraryServiceForOPDS
	jwt         *security.JWTService
}

func newOPDSV2Fixture(t *testing.T) *opdsV2Fixture {
	t.Helper()
	gin.SetMode(gin.TestMode)
	age, condition := 16, string(model.AllowExcludeAllowOnly)
	f := &opdsV2Fixture{
		users: &contentAuthorizationUsers{users: map[string]*model.KomgaUser{
			"reader": {ID: "reader", SharedLibraryIDs: []string{"library-visible", "library-other"}, AgeRestriction: &age, AgeCondition: &condition, LabelsAllow: []string{"safe"}, LabelsExclude: []string{"adult"}},
			"empty":  {ID: "empty"},
		}},
		jwt: security.NewJWTService(security.JWTConfig{Secret: "opds-v2-contract-test", Expiration: time.Hour}),
	}
	book := repository.BookDTO{
		ID: "book1", SeriesID: "series1", SeriesTitle: "Series title", LibraryID: "library-visible",
		Name: "private-file.cbz", URL: "/private/library/private-file.cbz", Title: "Volume One",
		NumberSort: 1.5, Summary: "Book summary", PageCount: 24, MediaStatus: "READY", MediaType: "application/zip",
		ISBN: "9781234567897", ReleaseDate: "2024-03-04", UpdatedAt: "2024-03-05T06:07:08Z", Tags: []string{"A B"},
		Authors: []repository.Author{{Name: "Writer", Role: "author"}, {Name: "Pencil", Role: "penciller"}, {Name: "Helper", Role: "unknown"}},
	}
	series := repository.SeriesDTO{ID: "series1", LibraryID: "library-visible", Name: "Series file", Title: "Series title", BooksMetadataSummary: "Aggregate summary", UpdatedAt: "2024-03-05T06:07:08Z"}
	collection := &model.SeriesCollection{ID: "c1", Name: "Collection", Ordered: true}
	readList := &model.ReadList{ID: "r1", Name: "Reading list", Ordered: true, Summary: "List summary"}
	f.books = &opdsV2BooksProbe{books: []repository.BookDTO{book}, total: 7, visible: &book}
	f.series = &opdsV2SeriesProbe{series: []repository.SeriesDTO{series}, total: 7, visible: &series}
	f.collections = &opdsV2CollectionsProbe{items: []*model.SeriesCollection{collection}, total: 7, visible: collection}
	f.readLists = &opdsV2ReadListsProbe{items: []*model.ReadList{readList}, total: 7, visible: readList}
	f.referential = &opdsV2ReferentialProbe{tags: []string{"A B", "C&D"}, publishers: []string{"Publisher & One", "Other"}}
	f.libraries = &stubLibraryServiceForOPDS{
		findAllFn: func(ctx context.Context) ([]*model.Library, error) {
			return []*model.Library{{ID: "library-visible", Name: "Visible"}, {ID: "library-other", Name: "Other"}, {ID: "library-hidden", Name: "Secret library"}}, nil
		},
		findByIDFn: func(ctx context.Context, id string) (*model.Library, error) {
			return &model.Library{ID: id, Name: "Visible"}, nil
		},
	}
	f.h = NewOPDSHandler(f.libraries, nil, nil, WithOPDSUserService(f.users), WithOPDSOnDeckRepository(f.books), WithOPDSSeriesRepository(f.series), WithOPDSCollectionService(f.collections), WithOPDSReadListService(f.readLists), WithOPDSReferentialRepository(f.referential))
	f.router = gin.New()
	f.router.Use(middleware.OPDSAuthMiddleware(middleware.AuthConfig{JWTService: f.jwt, UserService: f.users}))
	f.h.RegisterRoutes(f.router.Group("/mounted"))
	return f
}

func (f *opdsV2Fixture) request(t *testing.T, path, userID string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "https://reader.example/mounted/opds/v2/"+path, nil)
	req = req.WithContext(context.WithValue(req.Context(), contentAuthorizationRequestKey{}, "http-boundary"))
	if userID != "" {
		token, err := f.jwt.GenerateToken(userID, "reader@example.invalid", nil)
		require.NoError(t, err)
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	f.router.ServeHTTP(w, req)
	return w
}

func opdsV2ReadFeed(t *testing.T, response *httptest.ResponseRecorder) opdsV2Feed {
	t.Helper()
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	require.Equal(t, opdsV2FeedMediaType, response.Header().Get("Content-Type"))
	require.Equal(t, "private, no-cache", response.Header().Get("Cache-Control"))
	var feed opdsV2Feed
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &feed))
	return feed
}

func opdsV2FindLink(t *testing.T, links []opdsV2Link, rel string) opdsV2Link {
	t.Helper()
	for _, link := range links {
		if link.Rel == rel {
			return link
		}
	}
	t.Fatalf("missing %q link in %#v", rel, links)
	return opdsV2Link{}
}

func opdsV2AssertScope(t *testing.T, scope model.SearchContext, libraries []string) {
	t.Helper()
	require.Equal(t, "reader", scope.UserID)
	require.Equal(t, libraries, scope.LibraryIDs)
	require.Equal(t, []string{"safe"}, scope.Restrictions.LabelsAllow)
	require.Equal(t, []string{"adult"}, scope.Restrictions.LabelsExclude)
	require.NotNil(t, scope.Restrictions.AgeRestriction)
	require.Equal(t, 16, scope.Restrictions.AgeRestriction.Age)
}

func TestOPDSV2_SeriesPublicationAndPaginationContract(t *testing.T) {
	f := newOPDSV2Fixture(t)
	response := f.request(t, "series/series1?tag=A%20B&page=1&size=2", "reader")
	feed := opdsV2ReadFeed(t, response)
	require.Equal(t, "Series title", feed.Metadata.Title)
	require.Equal(t, "Aggregate summary", feed.Metadata.Description)
	require.Equal(t, 2, feed.Metadata.CurrentPage)
	require.Equal(t, 2, feed.Metadata.ItemsPerPage)
	require.EqualValues(t, 7, *feed.Metadata.NumberOfItems)
	require.Len(t, f.books.calls, 1)
	call := f.books.calls[0]
	opdsV2AssertScope(t, call.Scope, []string{"library-visible", "library-other"})
	require.Equal(t, "http-boundary", call.Context.Value(contentAuthorizationRequestKey{}))
	require.Equal(t, model.NewPageable(1, 2, model.Sort{Property: "metadata.numberSort", Direction: "ASC"}), call.Page)
	conditions := call.Search.BookCondition.(*model.BookAllOf).Conditions
	found := map[string]bool{}
	for _, condition := range conditions {
		switch c := condition.(type) {
		case *model.SeriesIdCondition:
			found["series"] = c.Operator.Value == "series1"
		case *model.MediaStatusCondition:
			found["ready"] = c.Operator.Value == model.MediaStatusReady
		case *model.DeletedCondition:
			found["active"] = c.Operator.Operator == model.OpIsFalse
		case *model.TagCondition:
			found["tag"] = c.Operator.Value != nil && *c.Operator.Value == "A B"
		}
	}
	require.Equal(t, map[string]bool{"series": true, "ready": true, "active": true, "tag": true}, found)
	for rel, page := range map[string]string{"next": "2", "previous": "0", "self": "1"} {
		link := opdsV2FindLink(t, feed.Links, rel)
		u, err := url.Parse(link.Href)
		require.NoError(t, err)
		require.Equal(t, "/mounted/opds/v2/series/series1", u.Path)
		require.Equal(t, "https", u.Scheme)
		require.Equal(t, "A B", u.Query().Get("tag"))
		require.Equal(t, "2", u.Query().Get("size"))
		require.Equal(t, page, u.Query().Get("page"))
	}
	require.Len(t, feed.Facets, 1)
	require.Len(t, feed.Facets[0].Links, 2)
	require.Equal(t, "self", feed.Facets[0].Links[0].Rel)
	facetURL, err := url.Parse(feed.Facets[0].Links[1].Href)
	require.NoError(t, err)
	require.Equal(t, "C&D", facetURL.Query().Get("tag"))
	require.Empty(t, facetURL.Query().Get("page"))
	require.Len(t, feed.Publications, 1)
	publication := feed.Publications[0]
	require.Equal(t, "https://readium.org/webpub-manifest/context.jsonld", publication.Context)
	require.Equal(t, "Volume One", publication.Metadata.Title)
	require.Equal(t, "urn:isbn:9781234567897", publication.Metadata.Identifier)
	require.Equal(t, "2024-03-04", publication.Metadata.Published)
	require.Equal(t, []string{"Writer"}, publication.Metadata.Author)
	require.Equal(t, []string{"Pencil"}, publication.Metadata.Penciler)
	require.Equal(t, []string{"Helper"}, publication.Metadata.Contributor)
	require.Equal(t, 24, publication.Metadata.NumberOfPages)
	require.Equal(t, 1.5, publication.Metadata.BelongsTo.Series[0].Position)
	require.Equal(t, "https://reader.example/mounted/opds/v2/series/series1", publication.Metadata.BelongsTo.Series[0].Links[0].Href)
	require.Equal(t, opdsV2PublicationMediaType, opdsV2FindLink(t, publication.Links, "self").Type)
	acquisition := opdsV2FindLink(t, publication.Links, "http://opds-spec.org/acquisition")
	require.Equal(t, "application/vnd.comicbook+zip", acquisition.Type)
	require.Equal(t, "https://reader.example/mounted/opds/v2/books/book1/file", acquisition.Href)
	require.Equal(t, "https://reader.example/mounted/opds/v2/auth", acquisition.Properties["authenticate"]["href"])
	progression := opdsV2FindLink(t, publication.Links, "http://www.cantook.com/api/progression")
	require.Equal(t, "application/vnd.readium.progression+json", progression.Type)
	require.Equal(t, "https://reader.example/mounted/opds/v2/books/book1/thumbnail", publication.Images[0].Href)
	require.Equal(t, "image/jpeg", publication.Images[0].Type)
	require.NotContains(t, response.Body.String(), "/api/v1")
	require.NotContains(t, response.Body.String(), "/opds/v1.2")
	require.NotContains(t, response.Body.String(), "/private/library")
}

func TestOPDSV2_RecommendedScopesEveryQueryAndExposesFullFeeds(t *testing.T) {
	f := newOPDSV2Fixture(t)
	feed := opdsV2ReadFeed(t, f.request(t, "libraries/library-visible", "reader"))
	require.Equal(t, "Visible - Recommended", feed.Metadata.Title)
	require.Len(t, feed.Groups, 4)
	require.Len(t, f.books.calls, 2)
	require.Len(t, f.books.deck, 1)
	require.Len(t, f.series.calls, 1)
	for _, call := range append(f.books.calls, f.books.deck...) {
		opdsV2AssertScope(t, call.Scope, []string{"library-visible"})
		require.Equal(t, 0, call.Page.Page)
		require.Equal(t, 5, call.Page.Size)
	}
	opdsV2AssertScope(t, f.series.calls[0].Scope, []string{"library-visible"})
	for _, call := range append(f.collections.calls, f.readLists.calls...) {
		opdsV2AssertScope(t, call.Scope, []string{"library-visible", "library-other"})
		require.Equal(t, []string{"library-visible"}, call.Belongs)
		require.Equal(t, 1, call.Size)
	}
	for _, group := range feed.Groups {
		require.Equal(t, 5, group.Metadata.ItemsPerPage)
		require.EqualValues(t, 7, *group.Metadata.NumberOfItems)
		link := opdsV2FindLink(t, group.Links, "self")
		require.True(t, strings.HasPrefix(link.Href, "https://reader.example/mounted/opds/v2/libraries/library-visible/"), link.Href)
		require.NotContains(t, link.Href, "size=5")
	}
	f = newOPDSV2Fixture(t)
	response := f.request(t, "catalog", "reader")
	feed = opdsV2ReadFeed(t, response)
	require.Equal(t, "Libraries", feed.Groups[0].Metadata.Title)
	require.Len(t, feed.Groups[0].Navigation, 2)
	require.NotContains(t, response.Body.String(), "Secret library")
	opdsV2AssertScope(t, f.books.calls[0].Scope, []string{"library-visible", "library-other"})
}

func TestOPDSV2_BrowsePreservesPublisherFiltersAndContainerEligibility(t *testing.T) {
	f := newOPDSV2Fixture(t)
	feed := opdsV2ReadFeed(t, f.request(t, "libraries/library-visible/browse?publisher=Publisher+%26+One&publisher=Other&page=1&size=2", "reader"))
	require.Len(t, f.series.calls, 1)
	call := f.series.calls[0]
	opdsV2AssertScope(t, call.Scope, []string{"library-visible"})
	require.Equal(t, model.NewPageable(1, 2, model.Sort{Property: "metadata.titleSort", Direction: "ASC"}), call.Page)
	publishers := []string{}
	for _, condition := range call.Search.Condition.(*model.SeriesAllOf).Conditions {
		if value, ok := condition.(*model.PublisherCondition); ok {
			publishers = append(publishers, value.Operator.Value)
		}
	}
	require.Equal(t, []string{"Publisher & One", "Other"}, publishers)
	next, err := url.Parse(opdsV2FindLink(t, feed.Links, "next").Href)
	require.NoError(t, err)
	require.Equal(t, publishers, next.Query()["publisher"])
	require.Equal(t, "2", next.Query().Get("page"))
	require.Equal(t, []string{"library-visible"}, f.referential.scopes[0].LibraryIDs)
	require.Len(t, feed.Groups, 2)
	require.Equal(t, "Series", feed.Groups[0].Metadata.Title)
	require.Equal(t, "Publisher", feed.Groups[1].Metadata.Title)

	f = newOPDSV2Fixture(t)
	opdsV2ReadFeed(t, f.request(t, "libraries/library-visible/collections?page=2&size=2&search=needle", "reader"))
	require.Equal(t, opdsV2ContainerCall{
		Query: "needle", Page: 2, Size: 2,
		Scope: f.collections.calls[0].Scope, Belongs: []string{"library-visible"},
	}, f.collections.calls[0])
	opdsV2AssertScope(t, f.collections.calls[0].Scope, []string{"library-visible", "library-other"})
}

func TestOPDSV2_ContainerMembersUseScopedSearchBeforePaging(t *testing.T) {
	for _, ordered := range []bool{true, false} {
		t.Run(map[bool]string{true: "ordered", false: "unordered"}[ordered], func(t *testing.T) {
			f := newOPDSV2Fixture(t)
			f.collections.visible.Ordered = ordered
			feed := opdsV2ReadFeed(t, f.request(t, "collections/c1?page=1&size=2", "reader"))
			require.Equal(t, "Collection", feed.Metadata.Title)
			call := f.series.calls[0]
			opdsV2AssertScope(t, call.Scope, []string{"library-visible", "library-other"})
			order := "metadata.titleSort"
			if ordered {
				order = "collection.number"
			}
			require.Equal(t, model.NewPageable(1, 2, model.Sort{Property: order, Direction: "ASC"}), call.Page)
			found := false
			for _, condition := range call.Search.Condition.(*model.SeriesAllOf).Conditions {
				if value, ok := condition.(*model.CollectionIdCondition); ok {
					found = value.Operator.Value == "c1"
				}
			}
			require.True(t, found)

			f.readLists.visible.Ordered = ordered
			feed = opdsV2ReadFeed(t, f.request(t, "readlists/r1?page=1&size=2", "reader"))
			require.Equal(t, "List summary", feed.Metadata.Description)
			bookCall := f.books.calls[0]
			opdsV2AssertScope(t, bookCall.Scope, []string{"library-visible", "library-other"})
			order = "metadata.releaseDate"
			if ordered {
				order = "readList.number"
			}
			require.Equal(t, model.NewPageable(1, 2, model.Sort{Property: order, Direction: "ASC"}), bookCall.Page)
			found = false
			for _, condition := range bookCall.Search.BookCondition.(*model.BookAllOf).Conditions {
				if value, ok := condition.(*model.ReadListIdCondition); ok {
					found = value.Operator.Value == "r1"
				}
			}
			require.True(t, found)
		})
	}
}

func TestOPDSV2_SearchPaginatesAllFourGroupsAndKeepsTitleTerms(t *testing.T) {
	f := newOPDSV2Fixture(t)
	feed := opdsV2ReadFeed(t, f.request(t, "search?query=Hero+Space&page=1&size=2", "reader"))
	require.Equal(t, "Search results", feed.Metadata.Title)
	require.Len(t, feed.Groups, 4)
	for _, group := range feed.Groups {
		require.Equal(t, 2, group.Metadata.CurrentPage)
		require.EqualValues(t, 7, *group.Metadata.NumberOfItems)
		next, err := url.Parse(opdsV2FindLink(t, group.Links, "next").Href)
		require.NoError(t, err)
		require.Equal(t, "Hero Space", next.Query().Get("query"))
		require.Equal(t, "2", next.Query().Get("page"))
	}
	for _, conditions := range [][]model.BookCond{f.books.calls[0].Search.BookCondition.(*model.BookAllOf).Conditions} {
		terms := []string{}
		for _, condition := range conditions {
			if value, ok := condition.(*model.TitleCondition); ok {
				require.Equal(t, model.OpContains, value.Operator.Operator)
				terms = append(terms, value.Operator.Value)
			}
		}
		require.Equal(t, []string{"Hero", "Space"}, terms)
	}
	require.Equal(t, "Hero Space", f.collections.calls[0].Query)
	require.Equal(t, 1, f.collections.calls[0].Page)
	require.Equal(t, "Hero Space", f.readLists.calls[0].Query)
	opdsV2AssertScope(t, f.books.calls[0].Scope, []string{"library-visible", "library-other"})
	opdsV2AssertScope(t, f.series.calls[0].Scope, []string{"library-visible", "library-other"})
}

func TestOPDSV2_AllFeedAliasesReturnJSON(t *testing.T) {
	for _, path := range []string{
		"catalog", "libraries", "libraries/library-visible",
		"libraries/browse", "libraries/library-visible/browse",
		"libraries/keep-reading", "libraries/library-visible/keep-reading",
		"libraries/on-deck", "libraries/library-visible/on-deck",
		"libraries/books/latest", "libraries/library-visible/books/latest",
		"libraries/series/latest", "libraries/library-visible/series/latest",
		"libraries/collections", "libraries/library-visible/collections",
		"libraries/readlists", "libraries/library-visible/readlists",
		"collections", "collections/c1", "readlists", "readlists/r1",
		"books/latest", "books/keep-reading", "search", "publishers",
	} {
		t.Run(path, func(t *testing.T) {
			f := newOPDSV2Fixture(t)
			response := f.request(t, path, "reader")
			feed := opdsV2ReadFeed(t, response)
			require.NotEmpty(t, feed.Metadata.Title)
			require.NotContains(t, response.Body.String(), "<feed")
			require.NotContains(t, response.Body.String(), "/opds/v1.2")
		})
	}
}

func TestOPDSV2_EmptyFeedsKeepCollectionAndZeroCount(t *testing.T) {
	for _, tc := range []struct{ path, field string }{
		{"series/series1", "publications"},
		{"libraries/keep-reading", "publications"},
		{"libraries/series/latest", "navigation"},
		{"search", "groups"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			f := newOPDSV2Fixture(t)
			f.books.books, f.books.total = nil, 0
			f.series.series, f.series.total = nil, 0
			f.collections.items, f.collections.total = nil, 0
			f.readLists.items, f.readLists.total = nil, 0
			response := f.request(t, tc.path, "reader")
			opdsV2ReadFeed(t, response)
			var body map[string]json.RawMessage
			require.NoError(t, json.Unmarshal(response.Body.Bytes(), &body))
			require.JSONEq(t, "[]", string(body[tc.field]))
			if tc.path != "search" {
				var metadata map[string]json.RawMessage
				require.NoError(t, json.Unmarshal(body["metadata"], &metadata))
				require.JSONEq(t, "0", string(metadata["numberOfItems"]))
			}
		})
	}
	f := newOPDSV2Fixture(t)
	f.collections.items, f.collections.total = nil, 0
	response := f.request(t, "libraries/collections", "reader")
	opdsV2ReadFeed(t, response)
	var body struct {
		Groups []map[string]json.RawMessage `json:"groups"`
	}
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &body))
	require.Len(t, body.Groups, 1)
	require.JSONEq(t, "[]", string(body.Groups[0]["navigation"]))
}

func TestOPDSV2_DetailVisibilityAndDependenciesFailClosed(t *testing.T) {
	cases := []struct {
		name, path string
		status     int
		arrange    func(*opdsV2Fixture)
	}{
		{"unscoped book repository", "books/book1", 503, func(f *opdsV2Fixture) { f.h.bookDtoRepo = struct{ repository.BookDtoRepository }{f.books} }},
		{"missing user service", "books/book1", 503, func(f *opdsV2Fixture) { f.h.userService = nil }},
		{"hidden book", "books/book1", 404, func(f *opdsV2Fixture) { f.books.visible = nil }},
		{"hidden series", "series/series1", 404, func(f *opdsV2Fixture) { f.series.visible = nil }},
		{"hidden collection", "collections/c1", 404, func(f *opdsV2Fixture) { f.collections.visible = nil }},
		{"hidden read list", "readlists/r1", 404, func(f *opdsV2Fixture) { f.readLists.visible = nil }},
		{"library outside scope", "libraries/library-hidden/books/latest", 404, func(f *opdsV2Fixture) {
			f.libraries.findByIDFn = func(context.Context, string) (*model.Library, error) {
				t.Fatal("denied library triggered lookup")
				return nil, nil
			}
		}},
		{"missing library", "libraries/library-other/books/latest", 404, func(f *opdsV2Fixture) {
			f.libraries.findByIDFn = func(context.Context, string) (*model.Library, error) { return nil, model.ErrLibraryNotFound }
		}},
		{"missing on deck capability", "libraries/on-deck", 503, func(f *opdsV2Fixture) { f.h.bookOnDeckRepo = nil }},
		{"missing collections capability", "libraries/collections", 503, func(f *opdsV2Fixture) { f.h.collectionService = nil }},
		{"missing read list capability", "readlists/r1", 503, func(f *opdsV2Fixture) { f.h.readListService = nil }},
		{"missing scoped facets", "series/series1", 503, func(f *opdsV2Fixture) { f.h.referentialRepo = nil }},
		{"storage failure", "books/book1", 500, func(f *opdsV2Fixture) { f.books.visibleErr = errors.New("private SQL /srv/private/book.db") }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newOPDSV2Fixture(t)
			tc.arrange(f)
			response := f.request(t, tc.path, "reader")
			require.Equal(t, tc.status, response.Code, response.Body.String())
			require.NotContains(t, response.Body.String(), "private SQL")
			require.NotContains(t, response.Body.String(), "/srv/private")
			require.Empty(t, f.books.calls)
			require.Empty(t, f.books.deck)
			require.Empty(t, f.series.calls)
		})
	}
	for _, userID := range []string{"", "removed-user"} {
		t.Run("unauthorized "+userID, func(t *testing.T) {
			f := newOPDSV2Fixture(t)
			response := f.request(t, "libraries/keep-reading", userID)
			require.Equal(t, http.StatusUnauthorized, response.Code)
			require.Contains(t, response.Header().Get("WWW-Authenticate"), "Basic")
			require.Empty(t, f.books.calls)
		})
	}
}

func TestOPDSV2_InvalidPagesDoNotQueryAndEmptyLibraryScopeIsPreserved(t *testing.T) {
	for _, query := range []string{"page=-1", "page=bad", "size=0", "size=-1", "page=9223372036854775807&size=2000"} {
		t.Run(query, func(t *testing.T) {
			f := newOPDSV2Fixture(t)
			response := f.request(t, "libraries/books/latest?"+query, "reader")
			require.Equal(t, http.StatusBadRequest, response.Code)
			require.Empty(t, f.books.calls)
		})
	}
	f := newOPDSV2Fixture(t)
	f.books.books, f.books.total = nil, 0
	feed := opdsV2ReadFeed(t, f.request(t, "libraries/keep-reading?size=5000", "empty"))
	require.NotNil(t, f.books.calls[0].Scope.LibraryIDs)
	require.Empty(t, f.books.calls[0].Scope.LibraryIDs)
	require.Equal(t, "empty", f.books.calls[0].Scope.UserID)
	require.Equal(t, 2000, f.books.calls[0].Page.Size)
	require.Equal(t, 2000, feed.Metadata.ItemsPerPage)
}

func TestOPDSV2_PublicationMediaAndProgressionLinks(t *testing.T) {
	for _, tc := range []struct {
		media, acquisition string
		divina             bool
	}{
		{"application/zip", "application/vnd.comicbook+zip", false},
		{"application/x-rar-compressed; version=4", "application/vnd.comicbook-rar", false},
		{"application/x-rar-compressed; version=5", "application/vnd.comicbook-rar", false},
		{"application/pdf", "application/pdf", true},
		{"application/epub+zip", "application/epub+zip", true},
	} {
		t.Run(tc.media, func(t *testing.T) {
			f := newOPDSV2Fixture(t)
			f.books.visible.MediaType = tc.media
			f.books.visible.EpubDivinaCompatible = tc.divina
			response := f.request(t, "books/book1", "reader")
			require.Equal(t, http.StatusOK, response.Code, response.Body.String())
			require.Equal(t, opdsV2PublicationMediaType, response.Header().Get("Content-Type"))
			require.Equal(t, "private, no-cache", response.Header().Get("Cache-Control"))
			var publication opdsV2Publication
			require.NoError(t, json.Unmarshal(response.Body.Bytes(), &publication))
			require.Equal(t, tc.acquisition, opdsV2FindLink(t, publication.Links, "http://opds-spec.org/acquisition").Type)
			foundDivina := false
			for _, link := range publication.Links {
				require.True(t, strings.HasPrefix(link.Href, "https://reader.example/mounted/opds/v2/"))
				require.Equal(t, "https://reader.example/mounted/opds/v2/auth", link.Properties["authenticate"]["href"])
				if strings.Contains(link.Href, "/manifest") {
					require.Equal(t, opdsV2PublicationMediaType, link.Type)
				}
				foundDivina = foundDivina || strings.HasSuffix(link.Href, "/manifest/divina")
			}
			require.Equal(t, tc.divina, foundDivina)
			opdsV2AssertScope(t, f.books.details[0], []string{"library-visible", "library-other"})
		})
	}
}

func TestOPDSV2_KeepReadingUsesProgressPredicateAndOrderBeforePagination(t *testing.T) {
	f := newOPDSV2Fixture(t)
	opdsV2ReadFeed(t, f.request(t, "libraries/library-visible/keep-reading?page=4&size=2", "reader"))
	require.Len(t, f.books.calls, 1)
	call := f.books.calls[0]
	opdsV2AssertScope(t, call.Scope, []string{"library-visible"})
	require.Equal(t, model.NewPageable(4, 2, model.Sort{Property: "readProgress.readDate", Direction: "DESC"}), call.Page)
	found := false
	for _, condition := range call.Search.BookCondition.(*model.BookAllOf).Conditions {
		if value, ok := condition.(*model.ReadStatusCondition); ok {
			found = reflect.DeepEqual(value.Operator, model.EqualityOp[model.ReadStatus]{Operator: model.OpIs, Value: model.ReadStatusInProgress})
		}
	}
	require.True(t, found, "in-progress filtering must occur in the repository before count/page")
}

func TestOPDSV2_PageNavigationDoesNotOverflow(t *testing.T) {
	f := newOPDSV2Fixture(t)
	page := (int(^uint(0)>>1) - 1) / 2000
	feed := opdsV2ReadFeed(t, f.request(t, "libraries/books/latest?page="+strconv.Itoa(page)+"&size=2000", "reader"))
	for _, link := range feed.Links {
		require.NotEqual(t, "next", link.Rel, "a page beyond the total must not acquire a next link through integer overflow")
	}
}
