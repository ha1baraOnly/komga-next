package handler

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image/color"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/domain/service"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/security"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/middleware"
)

type contentAuthorizationRequestKey struct{}

type contentAuthorizationUsers struct {
	service.UserService
	users map[string]*model.KomgaUser
	calls int
	err   error
}

func (s *contentAuthorizationUsers) FindByID(ctx context.Context, id string) (*model.KomgaUser, error) {
	s.calls++
	if s.err != nil {
		return nil, s.err
	}
	user := s.users[id]
	if user == nil {
		return nil, model.ErrUserNotFound
	}
	return user, nil
}

type contentAuthorizationScopeProbe struct {
	t     *testing.T
	calls int
}

func (p *contentAuthorizationScopeProbe) record(ctx context.Context, sc model.SearchContext) {
	p.t.Helper()
	p.calls++
	if ctx.Value(contentAuthorizationRequestKey{}) != "http-boundary" {
		p.t.Error("authorized read lost the HTTP request context")
	}
	var expected []string
	switch sc.UserID {
	case "reader", "downloader":
		expected = []string{"library-visible", "library-other"}
	case "empty":
		expected = []string{}
	case "admin":
	default:
		p.t.Errorf("authorized read has unexpected user ID %q", sc.UserID)
	}
	if !reflect.DeepEqual(sc.LibraryIDs, expected) {
		p.t.Errorf("authorized libraries = %#v, want %#v for %s", sc.LibraryIDs, expected, sc.UserID)
	}
	if sc.UserID == "reader" || sc.UserID == "downloader" {
		age := sc.Restrictions.AgeRestriction
		if age == nil || age.Age != 16 || age.Restriction != model.AllowExcludeAllowOnly || !reflect.DeepEqual(sc.Restrictions.LabelsAllow, []string{"safe"}) || !reflect.DeepEqual(sc.Restrictions.LabelsExclude, []string{"adult"}) {
			p.t.Errorf("HTTP read lost content restrictions: %+v", sc.Restrictions)
		}
	}
	if sc.UserID == "admin" && !reflect.DeepEqual(sc.Restrictions.LabelsExclude, []string{"adult"}) {
		p.t.Errorf("admin HTTP read lost content restrictions: %+v", sc.Restrictions)
	}
}

type contentAuthorizationReadLists struct {
	service.ReadListService
	probe          *contentAuthorizationScopeProbe
	books          []*model.Book
	rawReads       int
	writes         int
	membersCalls   int
	markedCount    int
	saved          *model.ReadList
	err            error
	belongs        []string
	hideAfterWrite bool
	booksPage      int
	booksSize      int
	booksPagedSeen bool
}

func (s *contentAuthorizationReadLists) projection(id string) *model.ReadList {
	return &model.ReadList{ID: id, Name: "mixed", Ordered: true,
		BookIDs: []string{"visible-a", "visible-b"}, BookNumbers: []int{2, 9}, Filtered: true}
}

func (s *contentAuthorizationReadLists) FindVisibleByID(ctx context.Context, id string, sc model.SearchContext) (*model.ReadList, error) {
	s.probe.record(ctx, sc)
	if s.err != nil {
		return nil, s.err
	}
	if s.hideAfterWrite && s.writes > 0 {
		return nil, model.ErrReadListNotFound
	}
	if id != "mixed" && id != "owner-a" && id != "owner-b" {
		return nil, model.ErrReadListNotFound
	}
	if sc.LibraryIDs != nil && len(sc.LibraryIDs) == 0 {
		return nil, model.ErrReadListNotFound
	}
	return s.projection(id), nil
}

func (s *contentAuthorizationReadLists) FindAllVisible(ctx context.Context, search string, page, size int, sc model.SearchContext, belongs []string) ([]*model.ReadList, int64, error) {
	s.probe.record(ctx, sc)
	s.belongs = belongs
	if s.err != nil {
		return nil, 0, s.err
	}
	if (sc.LibraryIDs != nil && len(sc.LibraryIDs) == 0) || reflect.DeepEqual(belongs, []string{"library-hidden"}) {
		return []*model.ReadList{}, 0, nil
	}
	return []*model.ReadList{s.projection("mixed")}, 1, nil
}

func (s *contentAuthorizationReadLists) FindVisibleByBookID(ctx context.Context, bookID string, sc model.SearchContext) ([]*model.ReadList, error) {
	s.probe.record(ctx, sc)
	return []*model.ReadList{s.projection("mixed")}, s.err
}

func (s *contentAuthorizationReadLists) GetVisibleBooks(ctx context.Context, id string, page, size int, sc model.SearchContext) ([]*model.Book, int64, error) {
	s.probe.record(ctx, sc)
	s.membersCalls++
	s.booksPage = page
	s.booksSize = size
	s.booksPagedSeen = true
	return s.books, int64(len(s.books)), s.err
}

func (s *contentAuthorizationReadLists) GetVisibleNextBook(ctx context.Context, id, bookID string, sc model.SearchContext) (*model.Book, error) {
	s.probe.record(ctx, sc)
	if bookID != "visible-a" {
		return nil, model.ErrBookNotFound
	}
	return s.books[1], s.err
}

func (s *contentAuthorizationReadLists) GetVisiblePreviousBook(ctx context.Context, id, bookID string, sc model.SearchContext) (*model.Book, error) {
	s.probe.record(ctx, sc)
	if bookID != "visible-b" {
		return nil, model.ErrBookNotFound
	}
	return s.books[0], s.err
}

func (s *contentAuthorizationReadLists) GetVisibleBooksToMark(ctx context.Context, id string, count int, sc model.SearchContext) ([]*model.Book, error) {
	s.probe.record(ctx, sc)
	s.markedCount = count
	if count < 0 || count > len(s.books) {
		return nil, errors.New("invalid visible progress index")
	}
	return s.books[:count], s.err
}

func (s *contentAuthorizationReadLists) FindByID(ctx context.Context, id string) (*model.ReadList, error) {
	s.rawReads++
	return &model.ReadList{ID: id, Name: "mixed", BookIDs: []string{"hidden", "visible-a", "visible-b"},
		BookNumbers: []int{1, 2, 9}}, nil
}

func (s *contentAuthorizationReadLists) FindAll(ctx context.Context, page, size int, libraryIDs []string) ([]*model.ReadList, int64, error) {
	s.rawReads++
	return nil, 0, errors.New("unexpected unscoped read")
}

func (s *contentAuthorizationReadLists) Search(ctx context.Context, query string, page, size int, libraryIDs []string) ([]*model.ReadList, int64, error) {
	s.rawReads++
	return nil, 0, errors.New("unexpected unscoped search")
}

func (s *contentAuthorizationReadLists) GetBooks(ctx context.Context, id string, page, size int) ([]*model.Book, int64, error) {
	s.rawReads++
	return nil, 0, errors.New("unexpected unscoped members")
}

func (s *contentAuthorizationReadLists) Create(ctx context.Context, name, summary string, ids []string) (*model.ReadList, error) {
	s.writes++
	return &model.ReadList{ID: "mixed", Name: name, Summary: summary, BookIDs: ids}, nil
}

func (s *contentAuthorizationReadLists) Update(ctx context.Context, item *model.ReadList) error {
	s.writes++
	s.saved = item
	return nil
}

func (s *contentAuthorizationReadLists) Delete(ctx context.Context, id string) error {
	s.writes++
	return nil
}

type contentAuthorizationCollections struct {
	service.CollectionService
	probe          *contentAuthorizationScopeProbe
	series         []*model.Series
	rawReads       int
	writes         int
	saved          *model.SeriesCollection
	err            error
	belongs        []string
	hideAfterWrite bool
}

func (s *contentAuthorizationCollections) projection(id string) *model.SeriesCollection {
	return &model.SeriesCollection{ID: id, Name: "mixed", SeriesIDs: []string{"visible-a", "visible-b"}, Filtered: true}
}

func (s *contentAuthorizationCollections) FindVisibleByID(ctx context.Context, id string, sc model.SearchContext) (*model.SeriesCollection, error) {
	s.probe.record(ctx, sc)
	if s.err != nil {
		return nil, s.err
	}
	if s.hideAfterWrite && s.writes > 0 {
		return nil, model.ErrCollectionNotFound
	}
	if id != "mixed" && id != "owner-a" && id != "owner-b" {
		return nil, model.ErrCollectionNotFound
	}
	if sc.LibraryIDs != nil && len(sc.LibraryIDs) == 0 {
		return nil, model.ErrCollectionNotFound
	}
	return s.projection(id), nil
}

func (s *contentAuthorizationCollections) FindAllVisible(ctx context.Context, search string, page, size int, sc model.SearchContext, belongs []string) ([]*model.SeriesCollection, int64, error) {
	s.probe.record(ctx, sc)
	s.belongs = belongs
	if s.err != nil {
		return nil, 0, s.err
	}
	if (sc.LibraryIDs != nil && len(sc.LibraryIDs) == 0) || reflect.DeepEqual(belongs, []string{"library-hidden"}) {
		return []*model.SeriesCollection{}, 0, nil
	}
	return []*model.SeriesCollection{s.projection("mixed")}, 1, nil
}

func (s *contentAuthorizationCollections) FindVisibleBySeriesID(ctx context.Context, id string, sc model.SearchContext) ([]*model.SeriesCollection, error) {
	s.probe.record(ctx, sc)
	return []*model.SeriesCollection{s.projection("mixed")}, s.err
}

func (s *contentAuthorizationCollections) GetVisibleSeries(ctx context.Context, id string, page, size int, sc model.SearchContext) ([]*model.Series, int64, error) {
	s.probe.record(ctx, sc)
	return s.series, int64(len(s.series)), s.err
}

func (s *contentAuthorizationCollections) FindByID(ctx context.Context, id string) (*model.SeriesCollection, error) {
	s.rawReads++
	return &model.SeriesCollection{ID: id, Name: "mixed", SeriesIDs: []string{"hidden", "visible-a", "visible-b"}}, nil
}

func (s *contentAuthorizationCollections) FindAll(ctx context.Context, page, size int, libraries []string) ([]*model.SeriesCollection, int64, error) {
	s.rawReads++
	return nil, 0, errors.New("unexpected unscoped read")
}

func (s *contentAuthorizationCollections) Search(ctx context.Context, search string, page, size int, libraries []string) ([]*model.SeriesCollection, int64, error) {
	s.rawReads++
	return nil, 0, errors.New("unexpected unscoped search")
}

func (s *contentAuthorizationCollections) FindBySeriesID(ctx context.Context, id string) ([]*model.SeriesCollection, error) {
	s.rawReads++
	return nil, errors.New("unexpected unscoped reverse lookup")
}

func (s *contentAuthorizationCollections) Create(ctx context.Context, name string, ordered bool, ids []string) (*model.SeriesCollection, error) {
	s.writes++
	return &model.SeriesCollection{ID: "mixed", Name: name, Ordered: ordered, SeriesIDs: ids}, nil
}

func (s *contentAuthorizationCollections) Update(ctx context.Context, item *model.SeriesCollection) error {
	s.writes++
	s.saved = item
	return nil
}

func (s *contentAuthorizationCollections) Delete(ctx context.Context, id string) error {
	s.writes++
	return nil
}

type contentAuthorizationBooks struct {
	repository.BookDtoRepository
	probe    *contentAuthorizationScopeProbe
	rawReads int
}

func (s *contentAuthorizationBooks) FindVisibleByIDOrNull(ctx context.Context, id string, sc model.SearchContext) (*repository.BookDTO, error) {
	s.probe.record(ctx, sc)
	if id == "hidden" || id == "missing" || (sc.LibraryIDs != nil && len(sc.LibraryIDs) == 0) {
		return nil, nil
	}
	return &repository.BookDTO{ID: id, LibraryID: "library-visible"}, nil
}

func (s *contentAuthorizationBooks) FindByIDOrNull(ctx context.Context, id, userID string) (*repository.BookDTO, error) {
	s.rawReads++
	return nil, errors.New("unexpected unscoped book lookup")
}

type contentAuthorizationSeries struct {
	repository.SeriesDtoRepository
	probe    *contentAuthorizationScopeProbe
	rawReads int
}

func (s *contentAuthorizationSeries) FindVisibleByIDOrNull(ctx context.Context, id string, sc model.SearchContext) (*repository.SeriesDTO, error) {
	s.probe.record(ctx, sc)
	if id == "hidden" || id == "missing" || (sc.LibraryIDs != nil && len(sc.LibraryIDs) == 0) {
		return nil, nil
	}
	return &repository.SeriesDTO{ID: id, LibraryID: "library-visible"}, nil
}

func (s *contentAuthorizationSeries) FindByIDOrNull(ctx context.Context, id, userID string) (*repository.SeriesDTO, error) {
	s.rawReads++
	return nil, errors.New("unexpected unscoped series lookup")
}

type contentAuthorizationReadListRepo struct {
	repository.ReadListRepository
	lists *contentAuthorizationReadLists
}

func (s *contentAuthorizationReadListRepo) FindByBookID(ctx context.Context, id string) ([]*model.ReadList, error) {
	s.lists.rawReads++
	return nil, errors.New("unexpected unscoped reverse lookup")
}

func (s *contentAuthorizationReadListRepo) FindVisibleByID(ctx context.Context, id string, sc model.SearchContext) (*model.ReadList, error) {
	return s.lists.FindVisibleByID(ctx, id, sc)
}

func (s *contentAuthorizationReadListRepo) FindAllVisible(ctx context.Context, search string, page, size int, sc model.SearchContext, belongs []string) ([]*model.ReadList, int64, error) {
	return s.lists.FindAllVisible(ctx, search, page, size, sc, belongs)
}

func (s *contentAuthorizationReadListRepo) FindVisibleByBookID(ctx context.Context, id string, sc model.SearchContext) ([]*model.ReadList, error) {
	return s.lists.FindVisibleByBookID(ctx, id, sc)
}

type contentAuthorizationProgressRepo struct {
	repository.ReadProgressDtoRepository
	probe *contentAuthorizationScopeProbe
	calls int
}

func (s *contentAuthorizationProgressRepo) FindVisibleProgressByReadList(ctx context.Context, id, userID string, sc model.SearchContext) (*repository.TachiyomiReadProgressDTO, error) {
	s.probe.record(ctx, sc)
	s.calls++
	if userID != sc.UserID || id != "mixed" {
		s.probe.t.Errorf("progress requested for wrong owner/user: %s/%s", id, userID)
	}
	return &repository.TachiyomiReadProgressDTO{BooksCount: 2, BooksReadCount: 1, BooksUnreadCount: 1, LastReadContinuousIndex: 1}, nil
}

type contentAuthorizationProgressService struct {
	service.ReadProgressService
	readIDs   []string
	markedIDs []string
	userIDs   []string
}

func (s *contentAuthorizationProgressService) GetProgress(ctx context.Context, bookID, userID string) (*model.ReadProgress, error) {
	s.readIDs = append(s.readIDs, bookID)
	return nil, nil
}

func (s *contentAuthorizationProgressService) MarkProgress(ctx context.Context, bookID, userID string, page int, completed bool, locator *model.R2Locator) error {
	s.markedIDs = append(s.markedIDs, bookID)
	s.userIDs = append(s.userIDs, userID)
	return nil
}

func (s *contentAuthorizationProgressService) MarkCompletedProgress(ctx context.Context, bookID, userID string, page int) (bool, error) {
	s.markedIDs = append(s.markedIDs, bookID)
	s.userIDs = append(s.userIDs, userID)
	return true, nil
}

// contentAuthorizationSeriesService is a minimal SeriesService stub used to verify
// seriesTitle enrichment on read list book payloads. Unimplemented methods panic
// through the embedded nil interface, which keeps the stub honest.
type contentAuthorizationSeriesService struct {
	service.SeriesService
	series map[string]*model.Series
}

func (s *contentAuthorizationSeriesService) FindByIDs(_ context.Context, ids []string) ([]*model.Series, error) {
	result := make([]*model.Series, 0, len(ids))
	for _, id := range ids {
		if series, ok := s.series[id]; ok {
			result = append(result, series)
		}
	}
	return result, nil
}

type contentAuthorizationFixture struct {
	users       *contentAuthorizationUsers
	probe       *contentAuthorizationScopeProbe
	readLists   *contentAuthorizationReadLists
	collections *contentAuthorizationCollections
	books       *contentAuthorizationBooks
	series      *contentAuthorizationSeries
	progress    *contentAuthorizationProgressService
	progressDTO *contentAuthorizationProgressRepo
	seriesSvc   *contentAuthorizationSeriesService
	router      *gin.Engine
	jwt         *security.JWTService
}

func newContentAuthorizationFixture(t *testing.T) *contentAuthorizationFixture {
	t.Helper()
	gin.SetMode(gin.TestMode)
	age, ageCondition := 16, string(model.AllowExcludeAllowOnly)
	f := &contentAuthorizationFixture{
		probe: &contentAuthorizationScopeProbe{t: t},
		users: &contentAuthorizationUsers{users: map[string]*model.KomgaUser{
			"reader":     {ID: "reader", Roles: []model.UserRole{model.UserRolePageStreaming}, SharedLibraryIDs: []string{"library-visible", "library-other"}, AgeRestriction: &age, AgeCondition: &ageCondition, LabelsAllow: []string{"safe"}, LabelsExclude: []string{"adult"}},
			"downloader": {ID: "downloader", Roles: []model.UserRole{model.UserRoleFileDownload}, SharedLibraryIDs: []string{"library-visible", "library-other"}, AgeRestriction: &age, AgeCondition: &ageCondition, LabelsAllow: []string{"safe"}, LabelsExclude: []string{"adult"}},
			"empty":      {ID: "empty"},
			"admin":      {ID: "admin", Roles: []model.UserRole{model.UserRoleAdmin}, LabelsExclude: []string{"adult"}},
		}},
		jwt: security.NewJWTService(security.JWTConfig{Secret: "content-authorization-test", Expiration: time.Hour}),
	}
	f.readLists = &contentAuthorizationReadLists{probe: f.probe, books: []*model.Book{
		{ID: "visible-a", LibraryID: "library-visible", URL: "/private/library/visible-a.cbz"},
		{ID: "visible-b", LibraryID: "library-other", URL: "/private/other/visible-b.cbz"},
	}}
	f.collections = &contentAuthorizationCollections{probe: f.probe, series: []*model.Series{
		{ID: "visible-a", LibraryID: "library-visible", URL: "/private/library/visible-a"},
		{ID: "visible-b", LibraryID: "library-other", URL: "/private/other/visible-b"},
	}}
	f.books = &contentAuthorizationBooks{probe: f.probe}
	f.series = &contentAuthorizationSeries{probe: f.probe}
	f.progress = &contentAuthorizationProgressService{}
	f.progressDTO = &contentAuthorizationProgressRepo{probe: f.probe}
	f.seriesSvc = &contentAuthorizationSeriesService{series: map[string]*model.Series{}}
	f.register(t, nil)
	return f
}

func (f *contentAuthorizationFixture) register(t *testing.T, thumbnails service.ThumbnailService) {
	t.Helper()
	f.router = gin.New()
	f.router.Use(middleware.AuthMiddleware(middleware.AuthConfig{JWTService: f.jwt}))
	api := f.router.Group("/api/v1")
	NewReadListHandlerWithOptions(f.readLists, WithReadListUserService(f.users), WithReadListThumbnailService(thumbnails),
		WithReadListProgressService(f.progress), WithReadListReadProgressDtoRepo(f.progressDTO),
		WithReadListSeriesService(f.seriesSvc)).RegisterRoutes(api)
	NewCollectionHandlerWithThumbnail(f.collections, nil, thumbnails, WithCollectionUserService(f.users)).RegisterRoutes(api)
	NewBookHandler(nil, WithBookUserService(f.users), WithBookDtoRepo(f.books), WithThumbnailService(thumbnails),
		WithReadListRepo(&contentAuthorizationReadListRepo{lists: f.readLists})).RegisterRoutes(api)
	NewSeriesHandler(nil, nil, WithSeriesUserService(f.users), WithSeriesDtoRepo(f.series),
		WithSeriesThumbnailService(thumbnails), WithSeriesCollectionService(f.collections)).RegisterRoutes(api)
}

func (f *contentAuthorizationFixture) request(t *testing.T, method, target, userID, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	return f.serve(t, req, userID)
}

func (f *contentAuthorizationFixture) serve(t *testing.T, req *http.Request, userID string) *httptest.ResponseRecorder {
	t.Helper()
	req = req.WithContext(context.WithValue(req.Context(), contentAuthorizationRequestKey{}, "http-boundary"))
	if userID != "" {
		user := f.users.users[userID]
		roles := make([]string, len(user.Roles))
		for i, role := range user.Roles {
			roles[i] = string(role)
		}
		token, err := f.jwt.GenerateToken(userID, "test@example.invalid", roles)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	f.router.ServeHTTP(w, req)
	return w
}

func requireContentStatus(t *testing.T, w *httptest.ResponseRecorder, want int) {
	t.Helper()
	if w.Code != want {
		t.Fatalf("HTTP status = %d, want %d; body: %s", w.Code, want, w.Body.String())
	}
}

func TestContentAuthorizationRoutesRoles(t *testing.T) {
	for _, resource := range []string{"readlists", "collections"} {
		for _, method := range []string{http.MethodPost, http.MethodPatch, http.MethodDelete} {
			for _, invalid := range []bool{false, true} {
				t.Run(resource+"/"+method+"/invalid="+stringBool(invalid), func(t *testing.T) {
					f := newContentAuthorizationFixture(t)
					target := "/api/v1/" + resource
					if method != http.MethodPost {
						target += "/mixed"
						if invalid {
							target = "/api/v1/" + resource + "/missing"
						}
					}
					body := `{"name":"valid"}`
					if invalid {
						body = "{"
					}
					w := f.request(t, method, target, "downloader", body)
					requireContentStatus(t, w, http.StatusForbidden)
					if f.users.calls != 0 || f.probe.calls != 0 || f.readLists.writes+f.collections.writes != 0 || f.readLists.rawReads+f.collections.rawReads != 0 {
						t.Fatal("role rejection reached content lookup or mutation")
					}
				})
			}
		}
	}
	for _, user := range []string{"reader", "admin"} {
		t.Run("download-role/"+user, func(t *testing.T) {
			f := newContentAuthorizationFixture(t)
			w := f.request(t, http.MethodGet, "/api/v1/readlists/missing/file", user, "")
			requireContentStatus(t, w, http.StatusForbidden)
			if f.users.calls != 0 || f.probe.calls != 0 || f.readLists.membersCalls != 0 {
				t.Fatal("download rejection reached authorization or file members")
			}
		})
	}
}

func TestContentAuthorizationRoutesAdminWrites(t *testing.T) {
	for _, resource := range []string{"readlists", "collections"} {
		for _, method := range []string{http.MethodPost, http.MethodDelete} {
			t.Run(resource+"/"+method, func(t *testing.T) {
				f := newContentAuthorizationFixture(t)
				target, body := "/api/v1/"+resource, `{"name":"valid","bookIds":["visible-a"],"seriesIds":["visible-a"]}`
				want := http.StatusOK
				if method == http.MethodDelete {
					target += "/mixed"
					body = ""
					want = http.StatusNoContent
				}
				w := f.request(t, method, target, "admin", body)
				requireContentStatus(t, w, want)
				if f.readLists.writes+f.collections.writes != 1 {
					t.Fatal("authorized admin operation did not perform exactly one write")
				}
			})
		}
	}
}

func TestContentAuthorizationRoutesMutationCanHideProjectedMembers(t *testing.T) {
	for _, resource := range []string{"readlists", "collections"} {
		for _, method := range []string{http.MethodPost, http.MethodPatch} {
			t.Run(resource+"/"+method, func(t *testing.T) {
				f := newContentAuthorizationFixture(t)
				f.readLists.hideAfterWrite, f.collections.hideAfterWrite = true, true
				target := "/api/v1/" + resource
				if method == http.MethodPatch {
					target += "/mixed"
				}
				w := f.request(t, method, target, "admin", `{"name":"valid","bookIds":["hidden"],"seriesIds":["hidden"]}`)
				requireContentStatus(t, w, http.StatusOK)
				var response map[string]json.RawMessage
				if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
					t.Fatal(err)
				}
				key := "bookIds"
				if resource == "collections" {
					key = "seriesIds"
				}
				if string(response[key]) != "[]" || string(response["filtered"]) != "true" || strings.Contains(w.Body.String(), "hidden") {
					t.Fatalf("hidden post-write projection did not produce a safe acknowledgment: %s", w.Body.String())
				}
				if f.readLists.writes+f.collections.writes != 1 {
					t.Fatal("successful hidden projection acknowledgment lost or repeated the write")
				}
			})
		}
	}
}

func stringBool(v bool) string {
	if v {
		return "true"
	}
	return "false"
}

func TestContentAuthorizationRoutesUnauthenticated(t *testing.T) {
	for _, request := range []struct{ method, target string }{
		{http.MethodGet, "/api/v1/readlists/missing"},
		{http.MethodGet, "/api/v1/collections/missing"},
		{http.MethodPost, "/api/v1/readlists"},
		{http.MethodPatch, "/api/v1/collections/missing"},
		{http.MethodDelete, "/api/v1/readlists/missing"},
		{http.MethodGet, "/api/v1/readlists/missing/file"},
		{http.MethodGet, "/api/v1/readlists/missing/read-progress/tachiyomi"},
		{http.MethodPut, "/api/v1/readlists/missing/read-progress/tachiyomi"},
		{http.MethodGet, "/api/v1/books/missing/readlists"},
		{http.MethodGet, "/api/v1/series/missing/collections"},
	} {
		t.Run(request.method+"/"+request.target, func(t *testing.T) {
			f := newContentAuthorizationFixture(t)
			w := f.request(t, request.method, request.target, "", "{")
			requireContentStatus(t, w, http.StatusUnauthorized)
			if f.users.calls != 0 || f.probe.calls != 0 || f.readLists.writes+f.collections.writes != 0 {
				t.Fatal("unauthenticated request reached content")
			}
		})
	}
}

func TestContentAuthorizationRoutesVisibleProjection(t *testing.T) {
	for _, target := range []string{
		"/api/v1/readlists/mixed", "/api/v1/collections/mixed",
		"/api/v1/readlists?search=mixed&page=0&size=1&library_id=library-visible",
		"/api/v1/collections?search=mixed&page=0&size=1&library_id=library-visible",
		"/api/v1/books/visible-a/readlists", "/api/v1/series/visible-a/collections",
	} {
		t.Run(target, func(t *testing.T) {
			f := newContentAuthorizationFixture(t)
			w := f.request(t, http.MethodGet, target, "reader", "")
			requireContentStatus(t, w, http.StatusOK)
			body := w.Body.String()
			for _, required := range []string{`"filtered":true`, `"visible-a"`, `"visible-b"`} {
				if !strings.Contains(body, required) {
					t.Errorf("response lacks %s: %s", required, body)
				}
			}
			if strings.Contains(body, "hidden") || strings.Contains(body, "/private/") {
				t.Fatalf("response leaked hidden content: %s", body)
			}
			if strings.Contains(target, "page=") && !strings.Contains(body, `"totalElements":1`) {
				t.Fatalf("wrong visible page total: %s", body)
			}
			if f.readLists.rawReads+f.collections.rawReads+f.books.rawReads+f.series.rawReads != 0 {
				t.Fatal("visible response used a raw read")
			}
		})
	}
	for _, target := range []string{
		"/api/v1/readlists/mixed/books", "/api/v1/collections/mixed/series",
		"/api/v1/readlists/mixed/books/visible-a/next", "/api/v1/readlists/mixed/books/visible-b/previous",
	} {
		t.Run(target, func(t *testing.T) {
			f := newContentAuthorizationFixture(t)
			w := f.request(t, http.MethodGet, target, "reader", "")
			requireContentStatus(t, w, http.StatusOK)
			if strings.Contains(w.Body.String(), "/private/") || strings.Contains(w.Body.String(), "hidden") {
				t.Fatalf("member response exposed hidden content or path: %s", w.Body.String())
			}
			if strings.Contains(target, "/books/") && !strings.Contains(w.Body.String(), ".cbz") {
				t.Fatal("navigation response lost visible filename")
			}
			if f.readLists.rawReads+f.collections.rawReads != 0 {
				t.Fatal("members used raw content")
			}
		})
	}
}

func TestContentAuthorizationRoutesEmptyAndHidden(t *testing.T) {
	for _, resource := range []string{"readlists", "collections"} {
		for _, variant := range []struct{ user, query string }{{"empty", ""}, {"reader", "?library_id=library-hidden"}} {
			t.Run(resource+"/"+variant.user+variant.query, func(t *testing.T) {
				f := newContentAuthorizationFixture(t)
				w := f.request(t, http.MethodGet, "/api/v1/"+resource+variant.query, variant.user, "")
				requireContentStatus(t, w, http.StatusOK)
				var page struct {
					Content []json.RawMessage `json:"content"`
					Total   int64             `json:"totalElements"`
				}
				if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil {
					t.Fatal(err)
				}
				if len(page.Content) != 0 || page.Total != 0 {
					t.Fatalf("empty authorization/query returned content: %s", w.Body.String())
				}
			})
		}
	}
	for _, target := range []string{
		"/api/v1/readlists/hidden", "/api/v1/collections/hidden", "/api/v1/readlists/hidden/books",
		"/api/v1/collections/hidden/series", "/api/v1/readlists/mixed/books/hidden/next",
		"/api/v1/readlists/mixed/books/hidden/previous", "/api/v1/books/hidden/readlists", "/api/v1/series/hidden/collections",
		"/api/v1/readlists/hidden/read-progress/tachiyomi", "/api/v1/readlists/hidden/file",
	} {
		t.Run(target, func(t *testing.T) {
			f := newContentAuthorizationFixture(t)
			w := f.request(t, http.MethodGet, target, "downloader", "")
			requireContentStatus(t, w, http.StatusNotFound)
			if f.readLists.membersCalls != 0 || f.progressDTO.calls != 0 || f.readLists.rawReads+f.collections.rawReads != 0 {
				t.Fatal("hidden owner reached raw members or progress")
			}
		})
	}
}

func TestContentAuthorizationRoutesAdminPatchPreservesMembership(t *testing.T) {
	for _, resource := range []string{"readlists", "collections"} {
		t.Run(resource, func(t *testing.T) {
			f := newContentAuthorizationFixture(t)
			w := f.request(t, http.MethodPatch, "/api/v1/"+resource+"/mixed", "admin", `{"name":"renamed"}`)
			requireContentStatus(t, w, http.StatusOK)
			want := []string{"hidden", "visible-a", "visible-b"}
			if resource == "readlists" {
				if f.readLists.saved == nil || !reflect.DeepEqual([]string(f.readLists.saved.BookIDs), want) || !reflect.DeepEqual(f.readLists.saved.BookNumbers, []int{1, 2, 9}) {
					t.Fatalf("PATCH lost raw sparse membership: %#v", f.readLists.saved)
				}
			} else if f.collections.saved == nil || !reflect.DeepEqual([]string(f.collections.saved.SeriesIDs), want) {
				t.Fatalf("PATCH lost raw membership: %#v", f.collections.saved)
			}
		})
	}
}

func TestContentAuthorizationRoutesProgress(t *testing.T) {
	f := newContentAuthorizationFixture(t)
	w := f.request(t, http.MethodGet, "/api/v1/readlists/mixed/read-progress/tachiyomi", "reader", "")
	requireContentStatus(t, w, http.StatusOK)
	var progress repository.TachiyomiReadProgressDTO
	if err := json.Unmarshal(w.Body.Bytes(), &progress); err != nil {
		t.Fatal(err)
	}
	if progress.BooksCount != 2 || progress.BooksReadCount != 1 || progress.LastReadContinuousIndex != 1 || f.progressDTO.calls != 1 {
		t.Fatalf("wrong visible progress: %+v", progress)
	}

	w = f.request(t, http.MethodPut, "/api/v1/readlists/mixed/read-progress/tachiyomi", "reader", `{"lastBookRead":0}`)
	requireContentStatus(t, w, http.StatusNoContent)
	if len(f.progress.readIDs) != 0 || len(f.progress.markedIDs) != 0 {
		t.Fatal("zero progress index read or marked a book")
	}
	w = f.request(t, http.MethodPut, "/api/v1/readlists/mixed/read-progress/tachiyomi", "reader", `{"lastBookRead":2}`)
	requireContentStatus(t, w, http.StatusNoContent)
	if !reflect.DeepEqual(f.progress.markedIDs, []string{"visible-a", "visible-b"}) || len(f.progress.readIDs) != 0 || !reflect.DeepEqual(f.progress.userIDs, []string{"reader", "reader"}) {
		t.Fatalf("progress crossed visible sequence: reads=%v writes=%v users=%v", f.progress.readIDs, f.progress.markedIDs, f.progress.userIDs)
	}
	w = f.request(t, http.MethodPut, "/api/v1/readlists/hidden/read-progress/tachiyomi", "reader", `{"lastBookRead":2}`)
	requireContentStatus(t, w, http.StatusNotFound)
	if len(f.progress.markedIDs) != 2 {
		t.Fatal("hidden readlist marked progress")
	}
}

func TestContentAuthorizationRoutesZIP(t *testing.T) {
	f := newContentAuthorizationFixture(t)
	dir := t.TempDir()
	for _, file := range []struct{ name, body string }{{"visible-a.cbz", "visible-a-bytes"}, {"visible-b.cbz", "visible-b-bytes"}, {"hidden.cbz", "hidden-secret"}} {
		if err := os.WriteFile(filepath.Join(dir, file.name), []byte(file.body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	f.readLists.books[0].URL = filepath.Join(dir, "visible-a.cbz")
	f.readLists.books[1].URL = filepath.Join(dir, "visible-b.cbz")
	w := f.request(t, http.MethodGet, "/api/v1/readlists/mixed/file", "downloader", "")
	requireContentStatus(t, w, http.StatusOK)
	if w.Header().Get("Content-Type") != "application/zip" {
		t.Fatalf("wrong ZIP media type: %s", w.Header().Get("Content-Type"))
	}
	archive, err := zip.NewReader(bytes.NewReader(w.Body.Bytes()), int64(w.Body.Len()))
	if err != nil {
		t.Fatalf("response is not a valid ZIP: %v", err)
	}
	got := map[string]string{}
	for _, file := range archive.File {
		reader, err := file.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, readErr := io.ReadAll(reader)
		closeErr := reader.Close()
		if readErr != nil {
			t.Fatal(readErr)
		}
		if closeErr != nil {
			t.Fatal(closeErr)
		}
		got[file.Name] = string(data)
	}
	want := map[string]string{"visible-a.cbz": "visible-a-bytes", "visible-b.cbz": "visible-b-bytes"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ZIP contents = %#v, want %#v", got, want)
	}
	if f.readLists.rawReads != 0 || f.readLists.membersCalls != 1 {
		t.Fatal("ZIP used raw members or did not authorize before streaming")
	}
}

func TestContentAuthorizationRoutesDependencyAndFailureStatus(t *testing.T) {
	for _, resource := range []string{"readlists", "collections"} {
		for _, unavailable := range []bool{false, true} {
			t.Run(resource+"/unavailable="+stringBool(unavailable), func(t *testing.T) {
				f := newContentAuthorizationFixture(t)
				err := errors.New("private SQL or filesystem diagnostic")
				want := http.StatusInternalServerError
				if unavailable {
					err = model.ErrAuthorizationUnavailable
					want = http.StatusServiceUnavailable
				}
				f.readLists.err, f.collections.err = err, err
				w := f.request(t, http.MethodGet, "/api/v1/"+resource+"/mixed", "reader", "")
				requireContentStatus(t, w, want)
				if strings.Contains(w.Body.String(), "private SQL") {
					t.Fatal("failure exposed technical diagnostic")
				}
			})
		}
	}
}

type contentAuthorizationUnknownTransaction struct{ Err error }

func (e *contentAuthorizationUnknownTransaction) Error() string                   { return "unknown transaction outcome" }
func (e *contentAuthorizationUnknownTransaction) Unwrap() error                   { return e.Err }
func (e *contentAuthorizationUnknownTransaction) TransactionOutcomeUnknown() bool { return true }

func TestContentAuthorizationRoutesUnknownTransactionIs500(t *testing.T) {
	f := newContentAuthorizationFixture(t)
	s := newThumbnailAccessService(t)
	s.err = fmt.Errorf("persist thumbnail: %w", &contentAuthorizationUnknownTransaction{Err: model.ErrThumbnailNotFound})
	f.register(t, s)
	path := s.rows["books-owner-a-other"].Path
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	w := f.request(t, http.MethodDelete, "/api/v1/books/owner-a/thumbnails/books-owner-a-other", "admin", "")
	requireContentStatus(t, w, http.StatusInternalServerError)
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(after, before) || s.events != 0 {
		t.Fatal("unknown transaction outcome removed a file or reported a successful event")
	}
}

func TestContentAuthorizationRoutesBatchThumbnailsAuthorizeAllBeforeEffects(t *testing.T) {
	for _, method := range []string{http.MethodPatch, http.MethodPut} {
		for _, kind := range []string{"GENERATED", "SIDECAR"} {
			t.Run(method+"/"+kind, func(t *testing.T) {
				f := newContentAuthorizationFixture(t)
				s := newThumbnailAccessService(t)
				dir := t.TempDir()
				path := filepath.Join(dir, "visible.cbz")
				data := thumbnailAccessPNG(t, color.RGBA{R: 255, A: 255})
				if err := os.WriteFile(filepath.Join(dir, "visible.png"), data, 0o600); err != nil {
					t.Fatal(err)
				}
				books := &thumbnailAccessBookService{path: path}
				router := gin.New()
				router.Use(middleware.AuthMiddleware(middleware.AuthConfig{JWTService: f.jwt}))
				NewBookHandler(books, WithBookUserService(f.users), WithBookDtoRepo(f.books), WithThumbnailService(s)).RegisterRoutes(router.Group("/api/v1"))
				f.router = router
				body := fmt.Sprintf(`{"bookIds":["owner-a","hidden"],"thumbnailType":%q}`, kind)
				w := f.request(t, method, "/api/v1/books/thumbnails", "admin", body)
				requireContentStatus(t, w, http.StatusNotFound)
				if books.finds != 0 || books.analyzes != 0 || s.calls != 0 {
					t.Fatal("batch with a hidden member reached an earlier visible member's content or mutation")
				}
			})
		}
	}
}

func TestContentAuthorizationRoutesBatchSidecarUnknownTransaction(t *testing.T) {
	for _, method := range []string{http.MethodPatch, http.MethodPut} {
		t.Run(method, func(t *testing.T) {
			f := newContentAuthorizationFixture(t)
			s := newThumbnailAccessService(t)
			s.err = fmt.Errorf("persist sidecar: %w", &contentAuthorizationUnknownTransaction{Err: model.ErrThumbnailNotFound})
			dir := t.TempDir()
			path := filepath.Join(dir, "visible.cbz")
			data := thumbnailAccessPNG(t, color.RGBA{B: 255, A: 255})
			if err := os.WriteFile(filepath.Join(dir, "visible.png"), data, 0o600); err != nil {
				t.Fatal(err)
			}
			books := &thumbnailAccessBookService{path: path}
			router := gin.New()
			router.Use(middleware.AuthMiddleware(middleware.AuthConfig{JWTService: f.jwt}))
			NewBookHandler(books, WithBookUserService(f.users), WithBookDtoRepo(f.books), WithThumbnailService(s)).RegisterRoutes(router.Group("/api/v1"))
			f.router = router
			w := f.request(t, method, "/api/v1/books/thumbnails", "admin", `{"bookIds":["owner-a"],"thumbnailType":"SIDECAR"}`)
			requireContentStatus(t, w, http.StatusInternalServerError)
			if len(s.uploads) != 1 || !bytes.Equal(s.uploads[0].Bytes, data) || s.events != 0 {
				t.Fatal("sidecar unknown transaction was swallowed or reported successful")
			}
			stored, err := os.ReadFile(filepath.Join(dir, "visible.png"))
			if err != nil || !bytes.Equal(stored, data) {
				t.Fatal("unknown transaction outcome removed the sidecar source")
			}
		})
	}
}

type contentAuthorizationRawOnlyReadLists struct{ service.ReadListService }
type contentAuthorizationRawOnlyCollections struct{ service.CollectionService }
type contentAuthorizationRawOnlyBooks struct{ repository.BookDtoRepository }
type contentAuthorizationRawOnlySeries struct{ repository.SeriesDtoRepository }

func TestContentAuthorizationRoutesMissingScopeDependencies(t *testing.T) {
	for _, resource := range []string{"readlists", "collections", "books", "series"} {
		for _, missing := range []string{"users", "scoped-interface"} {
			t.Run(resource+"/"+missing, func(t *testing.T) {
				f := newContentAuthorizationFixture(t)
				var users service.UserService = f.users
				if missing == "users" {
					users = nil
				}
				f.router = gin.New()
				f.router.Use(middleware.AuthMiddleware(middleware.AuthConfig{JWTService: f.jwt}))
				api := f.router.Group("/api/v1")
				var targets []string
				switch resource {
				case "readlists":
					var lists service.ReadListService = f.readLists
					if missing == "scoped-interface" {
						lists = &contentAuthorizationRawOnlyReadLists{ReadListService: f.readLists}
					}
					NewReadListHandlerWithOptions(lists, WithReadListUserService(users)).RegisterRoutes(api)
					targets = []string{"/readlists", "/readlists/mixed", "/readlists/mixed/books", "/readlists/mixed/file", "/readlists/mixed/read-progress/tachiyomi", "/readlists/mixed/thumbnail"}
				case "collections":
					var collections service.CollectionService = f.collections
					if missing == "scoped-interface" {
						collections = &contentAuthorizationRawOnlyCollections{CollectionService: f.collections}
					}
					NewCollectionHandler(collections, nil, WithCollectionUserService(users)).RegisterRoutes(api)
					targets = []string{"/collections", "/collections/mixed", "/collections/mixed/series", "/collections/mixed/thumbnail"}
				case "books":
					var books repository.BookDtoRepository = f.books
					if missing == "scoped-interface" {
						books = &contentAuthorizationRawOnlyBooks{BookDtoRepository: f.books}
					}
					NewBookHandler(nil, WithBookUserService(users), WithBookDtoRepo(books)).RegisterRoutes(api)
					targets = []string{"/books/owner-a/readlists", "/books/owner-a/thumbnail", "/books/owner-a/thumbnails/thumbnail-id", "/books/owner-a/pages/1/thumbnail"}
				case "series":
					var series repository.SeriesDtoRepository = f.series
					if missing == "scoped-interface" {
						series = &contentAuthorizationRawOnlySeries{SeriesDtoRepository: f.series}
					}
					NewSeriesHandler(nil, nil, WithSeriesUserService(users), WithSeriesDtoRepo(series)).RegisterRoutes(api)
					targets = []string{"/series/owner-a/collections", "/series/owner-a/thumbnail", "/series/owner-a/thumbnails/thumbnail-id"}
				}
				for _, target := range targets {
					w := f.request(t, http.MethodGet, "/api/v1"+target, "downloader", "")
					requireContentStatus(t, w, http.StatusServiceUnavailable)
				}
				if f.probe.calls != 0 || f.readLists.rawReads+f.collections.rawReads+f.books.rawReads+f.series.rawReads != 0 || f.readLists.writes+f.collections.writes != 0 {
					t.Fatal("missing scope dependency fell back to content access")
				}
			})
		}
	}
}

func TestContentAuthorizationRoutesMissingProgressDependencies(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodPut} {
		t.Run(method, func(t *testing.T) {
			f := newContentAuthorizationFixture(t)
			f.router = gin.New()
			f.router.Use(middleware.AuthMiddleware(middleware.AuthConfig{JWTService: f.jwt}))
			NewReadListHandlerWithOptions(f.readLists, WithReadListUserService(f.users)).RegisterRoutes(f.router.Group("/api/v1"))
			w := f.request(t, method, "/api/v1/readlists/mixed/read-progress/tachiyomi", "reader", `{"lastBookRead":2}`)
			requireContentStatus(t, w, http.StatusServiceUnavailable)
			if len(f.progress.markedIDs)+len(f.progress.readIDs) != 0 || f.progressDTO.calls != 0 {
				t.Fatal("missing progress dependency returned or mutated progress")
			}
		})
	}
}
