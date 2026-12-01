package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/service"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/security"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/middleware"
)

type referentialUserServiceStub struct {
	service.UserService
	findByIDFn     func(context.Context, string) (*model.KomgaUser, error)
	authenticateFn func(context.Context, string, string) (*model.KomgaUser, error)
}

func (s *referentialUserServiceStub) FindByID(ctx context.Context, id string) (*model.KomgaUser, error) {
	if s.findByIDFn != nil {
		return s.findByIDFn(ctx, id)
	}
	return nil, model.ErrUserNotFound
}

func (s *referentialUserServiceStub) Authenticate(ctx context.Context, email, password string) (*model.KomgaUser, error) {
	return s.authenticateFn(ctx, email, password)
}

type stubReferentialService struct {
	lastReferentialScope service.ReferentialScope
	failMethod           string
	nilStrings           bool
	authorsTotal         int64
	lastCtx              context.Context
	lastScope            model.SearchContext
	lastCollection       string
	lastSearch           string
	lastRole             string
	lastPage, lastSize   int
	lastFilterBy         *model.FilterBy
	lastInclude          model.FilterTags
	calls                int
	failure              error
}

func (s *stubReferentialService) maybeFail(method string) error {
	if s.failMethod == method {
		if s.failure != nil {
			return s.failure
		}
		return errors.New(method + " failed")
	}
	return nil
}

func (s *stubReferentialService) asStrings(values ...string) []string {
	if s.nilStrings {
		return nil
	}
	if s.lastScope.LibraryIDs != nil && len(s.lastScope.LibraryIDs) == 0 {
		return nil
	}
	return values
}

func (s *stubReferentialService) GetAllAgeRatings(ctx context.Context, sc model.SearchContext, scope service.ReferentialScope) ([]string, error) {
	s.lastCollection = scope.CollectionID
	s.lastReferentialScope = scope
	s.record(ctx, sc)
	if err := s.maybeFail("GetAllAgeRatings"); err != nil {
		return nil, err
	}
	return s.asStrings("Teen", "Mature"), nil
}

func (s *stubReferentialService) GetAllGenres(ctx context.Context, sc model.SearchContext, scope service.ReferentialScope) ([]string, error) {
	s.lastReferentialScope = scope
	s.record(ctx, sc)
	if err := s.maybeFail("GetAllGenres"); err != nil {
		return nil, err
	}
	return s.asStrings("Action", "Drama"), nil
}

func (s *stubReferentialService) GetAllTags(ctx context.Context, sc model.SearchContext, scope service.ReferentialScope) ([]string, error) {
	s.lastReferentialScope = scope
	s.record(ctx, sc)
	if err := s.maybeFail("GetAllTags"); err != nil {
		return nil, err
	}
	return s.asStrings("tag-a", "tag-b"), nil
}

func (s *stubReferentialService) GetAllBookTags(ctx context.Context, sc model.SearchContext, scope service.ReferentialScope) ([]string, error) {
	s.lastReferentialScope = scope
	s.record(ctx, sc)
	if err := s.maybeFail("GetAllBookTags"); err != nil {
		return nil, err
	}
	return s.asStrings("book-tag"), nil
}

func (s *stubReferentialService) GetAllSeriesTags(ctx context.Context, sc model.SearchContext) ([]string, error) {
	s.record(ctx, sc)
	if err := s.maybeFail("GetAllSeriesTags"); err != nil {
		return nil, err
	}
	return s.asStrings("series-tag"), nil
}

func (s *stubReferentialService) GetAllLanguages(ctx context.Context, sc model.SearchContext, scope service.ReferentialScope) ([]string, error) {
	s.lastReferentialScope = scope
	s.record(ctx, sc)
	if err := s.maybeFail("GetAllLanguages"); err != nil {
		return nil, err
	}
	return s.asStrings("en", "zh"), nil
}

func (s *stubReferentialService) GetAllPublishers(ctx context.Context, sc model.SearchContext, scope service.ReferentialScope) ([]string, error) {
	s.lastReferentialScope = scope
	s.record(ctx, sc)
	if err := s.maybeFail("GetAllPublishers"); err != nil {
		return nil, err
	}
	return s.asStrings("publisher-a"), nil
}

func (s *stubReferentialService) GetAllSharingLabels(ctx context.Context, sc model.SearchContext, scope service.ReferentialScope) ([]string, error) {
	s.lastReferentialScope = scope
	s.record(ctx, sc)
	if err := s.maybeFail("GetAllSharingLabels"); err != nil {
		return nil, err
	}
	return s.asStrings("label-a"), nil
}

func (s *stubReferentialService) GetAuthorNames(ctx context.Context, sc model.SearchContext, search string) ([]string, error) {
	s.lastSearch = search
	s.record(ctx, sc)
	if err := s.maybeFail("GetAuthorNames"); err != nil {
		return nil, err
	}
	return s.asStrings("Author A"), nil
}

func (s *stubReferentialService) GetAuthorRoles(ctx context.Context, sc model.SearchContext) ([]string, error) {
	s.record(ctx, sc)
	if err := s.maybeFail("GetAuthorRoles"); err != nil {
		return nil, err
	}
	return s.asStrings("writer", "artist"), nil
}

func (s *stubReferentialService) GetAuthors(ctx context.Context, sc model.SearchContext, search, role string, scope service.ReferentialScope, page, size int) ([]model.Author, int64, error) {
	s.lastReferentialScope = scope
	s.lastSearch, s.lastRole, s.lastPage, s.lastSize = search, role, page, size
	s.record(ctx, sc)
	if err := s.maybeFail("GetAuthors"); err != nil {
		return nil, 0, err
	}
	if s.authorsTotal == 0 {
		s.authorsTotal = 1
	}
	if s.nilStrings || (sc.LibraryIDs != nil && len(sc.LibraryIDs) == 0) {
		return nil, 0, nil
	}
	return []model.Author{{Name: "Author A", Role: "writer"}}, s.authorsTotal, nil
}

func (s *stubReferentialService) v2Strings(method string, values ...string) ([]string, int64, error) {
	if err := s.maybeFail(method); err != nil {
		return nil, 0, err
	}
	strings := s.asStrings(values...)
	return strings, int64(len(strings)), nil
}

func (s *stubReferentialService) recordV2(ctx context.Context, sc model.SearchContext, filterBy *model.FilterBy, page, size int) {
	s.lastFilterBy = filterBy
	s.lastPage, s.lastSize = page, size
	s.record(ctx, sc)
}

func (s *stubReferentialService) GetAuthorsV2(ctx context.Context, sc model.SearchContext, search, role string, filterBy *model.FilterBy, page, size int) ([]model.Author, int64, error) {
	s.lastSearch, s.lastRole = search, role
	s.recordV2(ctx, sc, filterBy, page, size)
	if err := s.maybeFail("GetAuthorsV2"); err != nil {
		return nil, 0, err
	}
	if s.nilStrings || (sc.LibraryIDs != nil && len(sc.LibraryIDs) == 0) {
		return nil, 0, nil
	}
	return []model.Author{{Name: "Author A", Role: "writer"}}, 1, nil
}

func (s *stubReferentialService) GetAuthorRolesV2(ctx context.Context, sc model.SearchContext, filterBy *model.FilterBy, page, size int) ([]string, int64, error) {
	s.recordV2(ctx, sc, filterBy, page, size)
	return s.v2Strings("GetAuthorRolesV2", "writer", "artist")
}

func (s *stubReferentialService) GetAuthorNamesV2(ctx context.Context, sc model.SearchContext, search, role string, filterBy *model.FilterBy, page, size int) ([]string, int64, error) {
	s.lastSearch, s.lastRole = search, role
	s.recordV2(ctx, sc, filterBy, page, size)
	return s.v2Strings("GetAuthorNamesV2", "Author A")
}

func (s *stubReferentialService) GetGenresV2(ctx context.Context, sc model.SearchContext, search string, filterBy *model.FilterBy, page, size int) ([]string, int64, error) {
	s.lastSearch = search
	s.recordV2(ctx, sc, filterBy, page, size)
	return s.v2Strings("GetGenresV2", "Action")
}

func (s *stubReferentialService) GetSharingLabelsV2(ctx context.Context, sc model.SearchContext, search string, filterBy *model.FilterBy, page, size int) ([]string, int64, error) {
	s.lastSearch = search
	s.recordV2(ctx, sc, filterBy, page, size)
	return s.v2Strings("GetSharingLabelsV2", "label-a")
}

func (s *stubReferentialService) GetLanguagesV2(ctx context.Context, sc model.SearchContext, search string, filterBy *model.FilterBy, page, size int) ([]string, int64, error) {
	s.lastSearch = search
	s.recordV2(ctx, sc, filterBy, page, size)
	return s.v2Strings("GetLanguagesV2", "en")
}

func (s *stubReferentialService) GetPublishersV2(ctx context.Context, sc model.SearchContext, search string, filterBy *model.FilterBy, page, size int) ([]string, int64, error) {
	s.lastSearch = search
	s.recordV2(ctx, sc, filterBy, page, size)
	return s.v2Strings("GetPublishersV2", "publisher-a")
}

func (s *stubReferentialService) GetTagsV2(ctx context.Context, sc model.SearchContext, search string, filterBy *model.FilterBy, include model.FilterTags, page, size int) ([]string, int64, error) {
	s.lastSearch = search
	s.lastInclude = include
	s.recordV2(ctx, sc, filterBy, page, size)
	return s.v2Strings("GetTagsV2", "tag-a")
}

func (s *stubReferentialService) GetSeriesReleaseYearsV2(ctx context.Context, sc model.SearchContext, filterBy *model.FilterBy, page, size int) ([]string, int64, error) {
	s.recordV2(ctx, sc, filterBy, page, size)
	return s.v2Strings("GetSeriesReleaseYearsV2", "2024")
}

func (s *stubReferentialService) GetAgeRatingsV2(ctx context.Context, sc model.SearchContext, filterBy *model.FilterBy, page, size int) ([]int, int64, error) {
	s.recordV2(ctx, sc, filterBy, page, size)
	if err := s.maybeFail("GetAgeRatingsV2"); err != nil {
		return nil, 0, err
	}
	if s.nilStrings || (sc.LibraryIDs != nil && len(sc.LibraryIDs) == 0) {
		return nil, 0, nil
	}
	return []int{12, 18}, 2, nil
}

func (s *stubReferentialService) record(ctx context.Context, sc model.SearchContext) {
	s.lastCtx, s.lastScope = ctx, sc
	s.calls++
}

func referentialAllLibrariesUser(id string) *model.KomgaUser {
	sharedAll := true
	return &model.KomgaUser{ID: id, SharedAllLibraries: &sharedAll}
}

func newReferentialRouter(svc ReferentialService) *gin.Engine {
	userService := &referentialUserServiceStub{findByIDFn: func(ctx context.Context, id string) (*model.KomgaUser, error) {
		return referentialAllLibrariesUser(id), nil
	}}
	return scopedReferentialRouter(svc, userService, false)
}

func scopedReferentialRouter(svc ReferentialService, userService service.UserService, authenticate bool) *gin.Engine {
	router := gin.New()
	if authenticate {
		jwtService := security.NewJWTService(security.JWTConfig{Secret: "referential-test", Expiration: time.Hour})
		router.Use(middleware.AuthMiddleware(middleware.AuthConfig{UserService: userService, JWTService: jwtService}))
	} else {
		router.Use(func(c *gin.Context) { c.Set("user_id", "user-1") })
	}
	h := NewReferentialHandler(nil, nil, svc, WithReferentialUserService(userService))
	h.RegisterRoutes(router.Group("/api/v1"))
	h.RegisterRoutesV2(router.Group("/api/v2"))
	return router
}

func TestReferentialHandler_ReadEndpoints_SuccessAndNilDefaults(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("service success", func(t *testing.T) {
		router := newReferentialRouter(&stubReferentialService{})
		tests := []struct {
			path     string
			contains string
		}{
			{path: "/api/v1/age-ratings?library_id=l1&collection_id=c1", contains: "Teen"},
			{path: "/api/v1/genres?library_id=l1", contains: "Action"},
			{path: "/api/v1/tags?library_id=l1", contains: "tag-a"},
			{path: "/api/v1/tags/book?library_id=l1", contains: "book-tag"},
			{path: "/api/v1/tags/series?library_id=l1", contains: "series-tag"},
			{path: "/api/v1/languages?library_id=l1", contains: "en"},
			{path: "/api/v1/publishers?library_id=l1", contains: "publisher-a"},
			{path: "/api/v1/sharing-labels?library_id=l1", contains: "label-a"},
			{path: "/api/v1/authors?library_id=l1&search=au&role=writer&page=1&size=5", contains: "Author A"},
			{path: "/api/v1/authors/names?library_id=l1&search=au", contains: "Author A"},
			{path: "/api/v1/authors/roles?library_id=l1", contains: "writer"},
			{path: "/api/v2/authors?library_id=l1&search=au&role=writer&page=1&size=5", contains: "Author A"},
		}

		for _, tt := range tests {
			req := httptest.NewRequest(http.MethodGet, tt.path, nil)
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)
			if w.Code != http.StatusOK {
				t.Fatalf("path %s expected status 200, got %d", tt.path, w.Code)
			}
			if !strings.Contains(w.Body.String(), tt.contains) {
				t.Fatalf("path %s expected body to contain %q, got %q", tt.path, tt.contains, w.Body.String())
			}
		}
	})

	t.Run("nil string slices converted to empty json arrays", func(t *testing.T) {
		router := newReferentialRouter(&stubReferentialService{nilStrings: true})
		paths := []string{
			"/api/v1/age-ratings",
			"/api/v1/genres",
			"/api/v1/tags",
			"/api/v1/tags/book",
			"/api/v1/tags/series",
			"/api/v1/languages",
			"/api/v1/publishers",
			"/api/v1/sharing-labels",
			"/api/v1/authors/names",
			"/api/v1/authors/roles",
		}

		for _, path := range paths {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)
			if w.Code != http.StatusOK {
				t.Fatalf("path %s expected status 200, got %d", path, w.Code)
			}
			if strings.TrimSpace(w.Body.String()) != "[]" {
				t.Fatalf("path %s expected empty array response, got %q", path, w.Body.String())
			}
		}
	})

	t.Run("nil service fails closed", func(t *testing.T) {
		router := newReferentialRouter(nil)
		paths := []string{
			"/api/v1/age-ratings",
			"/api/v1/genres",
			"/api/v1/tags",
			"/api/v1/tags/book",
			"/api/v1/tags/series",
			"/api/v1/languages",
			"/api/v1/publishers",
			"/api/v1/sharing-labels",
			"/api/v1/authors",
			"/api/v1/authors/names",
			"/api/v1/authors/roles",
			"/api/v2/authors",
		}
		for _, path := range paths {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)
			if w.Code != http.StatusServiceUnavailable {
				t.Fatalf("path %s expected status 503, got %d", path, w.Code)
			}
		}
	})
}

func TestReferentialHandler_ReadEndpoints_ErrorBranches(t *testing.T) {
	gin.SetMode(gin.TestMode)

	tests := []struct {
		name       string
		failMethod string
		path       string
		contains   string
		wantCode   int
	}{
		{name: "age ratings error", failMethod: "GetAllAgeRatings", path: "/api/v1/age-ratings", contains: "Failed to retrieve referential data", wantCode: http.StatusInternalServerError},
		{name: "genres error", failMethod: "GetAllGenres", path: "/api/v1/genres", contains: "Failed to retrieve referential data", wantCode: http.StatusInternalServerError},
		{name: "tags error", failMethod: "GetAllTags", path: "/api/v1/tags", contains: "Failed to retrieve referential data", wantCode: http.StatusInternalServerError},
		{name: "book tags error", failMethod: "GetAllBookTags", path: "/api/v1/tags/book", contains: "Failed to retrieve referential data", wantCode: http.StatusInternalServerError},
		{name: "series tags error", failMethod: "GetAllSeriesTags", path: "/api/v1/tags/series", contains: "Failed to retrieve referential data", wantCode: http.StatusInternalServerError},
		{name: "languages error", failMethod: "GetAllLanguages", path: "/api/v1/languages", contains: "Failed to retrieve referential data", wantCode: http.StatusInternalServerError},
		{name: "publishers error", failMethod: "GetAllPublishers", path: "/api/v1/publishers", contains: "Failed to retrieve referential data", wantCode: http.StatusInternalServerError},
		{name: "sharing labels error", failMethod: "GetAllSharingLabels", path: "/api/v1/sharing-labels", contains: "Failed to retrieve referential data", wantCode: http.StatusInternalServerError},
		{name: "authors v1 error", failMethod: "GetAuthors", path: "/api/v1/authors", contains: "Failed to retrieve referential data", wantCode: http.StatusInternalServerError},
		{name: "author names error", failMethod: "GetAuthorNames", path: "/api/v1/authors/names", contains: "Failed to retrieve referential data", wantCode: http.StatusInternalServerError},
		{name: "author roles error", failMethod: "GetAuthorRoles", path: "/api/v1/authors/roles", contains: "Failed to retrieve referential data", wantCode: http.StatusInternalServerError},
		{name: "authors v2 error", failMethod: "GetAuthorsV2", path: "/api/v2/authors", contains: "Failed to retrieve referential data", wantCode: http.StatusInternalServerError},
		{name: "author roles v2 error", failMethod: "GetAuthorRolesV2", path: "/api/v2/authors/roles", contains: "Failed to retrieve referential data", wantCode: http.StatusInternalServerError},
		{name: "author names v2 error", failMethod: "GetAuthorNamesV2", path: "/api/v2/authors/names", contains: "Failed to retrieve referential data", wantCode: http.StatusInternalServerError},
		{name: "genres v2 error", failMethod: "GetGenresV2", path: "/api/v2/genres", contains: "Failed to retrieve referential data", wantCode: http.StatusInternalServerError},
		{name: "sharing labels v2 error", failMethod: "GetSharingLabelsV2", path: "/api/v2/sharing-labels", contains: "Failed to retrieve referential data", wantCode: http.StatusInternalServerError},
		{name: "languages v2 error", failMethod: "GetLanguagesV2", path: "/api/v2/languages", contains: "Failed to retrieve referential data", wantCode: http.StatusInternalServerError},
		{name: "publishers v2 error", failMethod: "GetPublishersV2", path: "/api/v2/publishers", contains: "Failed to retrieve referential data", wantCode: http.StatusInternalServerError},
		{name: "tags v2 error", failMethod: "GetTagsV2", path: "/api/v2/tags", contains: "Failed to retrieve referential data", wantCode: http.StatusInternalServerError},
		{name: "release years v2 error", failMethod: "GetSeriesReleaseYearsV2", path: "/api/v2/series/release-years", contains: "Failed to retrieve referential data", wantCode: http.StatusInternalServerError},
		{name: "age ratings v2 error", failMethod: "GetAgeRatingsV2", path: "/api/v2/age-ratings", contains: "Failed to retrieve referential data", wantCode: http.StatusInternalServerError},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			router := newReferentialRouter(&stubReferentialService{failMethod: tt.failMethod})
			req := httptest.NewRequest(http.MethodGet, tt.path, nil)
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)

			if w.Code != tt.wantCode {
				t.Fatalf("expected status %d, got %d", tt.wantCode, w.Code)
			}
			if !strings.Contains(w.Body.String(), tt.contains) {
				t.Fatalf("expected body to contain %q, got %q", tt.contains, w.Body.String())
			}
		})
	}
}

var referentialReadRoutes = []string{
	"/api/v1/age-ratings",
	"/api/v1/genres",
	"/api/v1/tags",
	"/api/v1/tags/book",
	"/api/v1/tags/series",
	"/api/v1/languages",
	"/api/v1/publishers",
	"/api/v1/sharing-labels",
	"/api/v1/authors",
	"/api/v1/authors/names",
	"/api/v1/authors/roles",
	"/api/v2/authors",
	"/api/v2/authors/roles",
	"/api/v2/authors/names",
	"/api/v2/genres",
	"/api/v2/sharing-labels",
	"/api/v2/languages",
	"/api/v2/publishers",
	"/api/v2/tags",
	"/api/v2/series/release-years",
	"/api/v2/age-ratings",
}

func TestReferentialHandler_RegisteredRoutesCarryAuthorizationAndRequestContext(t *testing.T) {
	gin.SetMode(gin.TestMode)
	condition := string(model.AllowExcludeAllowOnly)
	age := 16
	user := &model.KomgaUser{
		ID: "user-1", SharedLibraryIDs: model.StringSlice{"lib-a", "lib-b"},
		AgeRestriction: &age, AgeCondition: &condition,
		LabelsAllow: model.StringSlice{"safe"}, LabelsExclude: model.StringSlice{"adult"},
	}
	for _, path := range referentialReadRoutes {
		t.Run(path, func(t *testing.T) {
			type key struct{}
			ctx := context.WithValue(context.Background(), key{}, path)
			userService := &referentialUserServiceStub{
				findByIDFn: func(gotCtx context.Context, id string) (*model.KomgaUser, error) {
					if gotCtx != ctx || id != user.ID {
						t.Fatalf("user lookup lost request context or identity: ctx=%v id=%s", gotCtx, id)
					}
					return user, nil
				},
				authenticateFn: func(gotCtx context.Context, email, password string) (*model.KomgaUser, error) {
					if gotCtx != ctx {
						t.Fatal("authentication lost request context")
					}
					return user, nil
				},
			}
			svc := &stubReferentialService{}
			router := scopedReferentialRouter(svc, userService, true)
			req := httptest.NewRequest(http.MethodGet, path+"?library_id=lib-a,lib-hidden&library_id=lib-a&collection_id=collection&search=ali&role=writer&page=1&size=5", nil).WithContext(ctx)
			req.SetBasicAuth("user@example.org", "password")
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)
			if w.Code != http.StatusOK {
				t.Fatalf("code=%d body=%s", w.Code, w.Body.String())
			}
			if svc.calls != 1 || svc.lastCtx != ctx {
				t.Fatalf("service lost request context or called %d times", svc.calls)
			}
			want := model.NewSearchContext(user.ID, user.GetContentRestrictions(), []string{"lib-a"})
			if !reflect.DeepEqual(svc.lastScope, want) {
				t.Fatalf("scope=%+v want=%+v", svc.lastScope, want)
			}
			if path == "/api/v1/age-ratings" && svc.lastCollection != "collection" {
				t.Fatal("collection filter lost")
			}
			if strings.Contains(path, "authors") && !strings.HasSuffix(path, "/roles") && svc.lastSearch != "ali" {
				t.Fatal("search filter lost")
			}
			if strings.HasSuffix(path, "/authors") && svc.lastRole != "writer" {
				t.Fatal("authors role parameter lost")
			}
			if path == "/api/v1/authors" && (svc.lastPage != -1 || svc.lastSize != -1) {
				t.Fatalf("v1 authors must be unpaged, got page=%d size=%d", svc.lastPage, svc.lastSize)
			}
			if path == "/api/v2/authors" && (svc.lastPage != 1 || svc.lastSize != 5) {
				t.Fatal("v2 authors pagination parameters lost")
			}
		})
	}
}

func TestReferentialHandler_EmptyAuthorizationReturnsEmptyWireResponse(t *testing.T) {
	for _, tc := range []struct {
		name      string
		libraries model.StringSlice
		query     string
	}{
		{"nil restricted grants", nil, ""},
		{"empty restricted grants", model.StringSlice{}, ""},
		{"requested libraries outside grants", model.StringSlice{"lib-a"}, "?library_id=lib-hidden"},
		{"explicit empty requested libraries", model.StringSlice{"lib-a"}, "?library_id="},
	} {
		t.Run(tc.name, func(t *testing.T) {
			userService := &referentialUserServiceStub{findByIDFn: func(ctx context.Context, id string) (*model.KomgaUser, error) {
				return &model.KomgaUser{ID: id, SharedLibraryIDs: tc.libraries}, nil
			}}
			for _, path := range referentialReadRoutes {
				svc := &stubReferentialService{}
				router := scopedReferentialRouter(svc, userService, false)
				w := httptest.NewRecorder()
				router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path+tc.query, nil))
				if w.Code != http.StatusOK {
					t.Fatalf("%s code=%d body=%s", path, w.Code, w.Body.String())
				}
				if svc.lastScope.LibraryIDs == nil || len(svc.lastScope.LibraryIDs) != 0 {
					t.Fatalf("%s escaped empty scope: %+v", path, svc.lastScope)
				}
				if path == "/api/v1/authors" {
					if strings.TrimSpace(w.Body.String()) != "[]" {
						t.Fatalf("empty v1 authors list leaked: %s", w.Body.String())
					}
				} else if strings.HasPrefix(path, "/api/v2/") {
					var page struct {
						Content       []json.RawMessage `json:"content"`
						TotalElements int64             `json:"totalElements"`
					}
					if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil {
						t.Fatalf("%s expected page response: %v", path, err)
					}
					if len(page.Content) != 0 || page.TotalElements != 0 {
						t.Fatalf("empty V2 page leaked: %s", w.Body.String())
					}
				} else if strings.TrimSpace(w.Body.String()) != "[]" {
					t.Fatalf("empty values leaked: %s", w.Body.String())
				}
			}
		})
	}
}

func TestReferentialHandler_AuthorizationFailuresStopServiceReads(t *testing.T) {
	workingUserService := &referentialUserServiceStub{findByIDFn: func(ctx context.Context, id string) (*model.KomgaUser, error) {
		return referentialAllLibrariesUser(id), nil
	}}
	for _, tc := range []struct {
		name        string
		userService service.UserService
		auth        bool
		code        int
	}{
		{"unauthenticated", workingUserService, true, http.StatusUnauthorized},
		{"missing user service", nil, false, http.StatusServiceUnavailable},
		{"unknown user", &referentialUserServiceStub{}, false, http.StatusUnauthorized},
		{"authorization lookup fails", &referentialUserServiceStub{findByIDFn: func(ctx context.Context, id string) (*model.KomgaUser, error) {
			return nil, errors.New("private SQL failure")
		}}, false, http.StatusInternalServerError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, path := range referentialReadRoutes {
				svc := &stubReferentialService{}
				router := scopedReferentialRouter(svc, tc.userService, tc.auth)
				w := httptest.NewRecorder()
				router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
				if w.Code != tc.code || svc.calls != 0 {
					t.Fatalf("%s code=%d calls=%d body=%s", path, w.Code, svc.calls, w.Body.String())
				}
				if strings.Contains(w.Body.String(), "private SQL") {
					t.Fatal("private error exposed")
				}
			}
		})
	}
}

func TestReferentialHandler_MapsScopedRepositoryUnavailableAndCancellation(t *testing.T) {
	for _, tc := range []struct {
		err  error
		code int
	}{
		{model.ErrAuthorizationUnavailable, http.StatusServiceUnavailable},
		{context.Canceled, http.StatusInternalServerError},
	} {
		for _, route := range []struct{ path, method string }{
			{"/api/v1/genres", "GetAllGenres"},
			{"/api/v1/authors", "GetAuthors"},
			{"/api/v2/authors", "GetAuthorsV2"},
			{"/api/v2/genres", "GetGenresV2"},
			{"/api/v2/tags", "GetTagsV2"},
			{"/api/v2/age-ratings", "GetAgeRatingsV2"},
		} {
			svc := &stubReferentialService{failMethod: route.method, failure: tc.err}
			router := newReferentialRouter(svc)
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, route.path, nil).WithContext(ctx))
			if w.Code != tc.code || svc.lastCtx != ctx {
				t.Fatalf("code=%d ctx=%v body=%s", w.Code, svc.lastCtx, w.Body.String())
			}
			if strings.Contains(w.Body.String(), tc.err.Error()) {
				t.Fatalf("internal error exposed: %s", w.Body.String())
			}
		}
	}
}
