package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/middleware"
)

type seriesReleaseDatesScopeRepository struct {
	repository.ReferentialRepository
	repository.ScopedReferentialRepository
	probe      *contentAuthorizationScopeProbe
	rawCalls   int
	branch     string
	libraries  []string
	collection string
	err        error
}

func (s *seriesReleaseDatesScopeRepository) dates(ctx context.Context, sc model.SearchContext) ([]time.Time, error) {
	s.probe.record(ctx, sc)
	if s.err != nil {
		return nil, s.err
	}
	if sc.LibraryIDs != nil && len(sc.LibraryIDs) == 0 {
		return []time.Time{}, nil
	}
	return []time.Time{
		time.Date(2020, time.January, 1, 0, 0, 0, 0, time.UTC),
		time.Date(2024, time.February, 1, 0, 0, 0, 0, time.UTC),
		time.Date(2020, time.March, 1, 0, 0, 0, 0, time.UTC),
	}, nil
}

func (s *seriesReleaseDatesScopeRepository) FindAllSeriesReleaseDatesWithContext(ctx context.Context, sc model.SearchContext) ([]time.Time, error) {
	s.branch = "global"
	return s.dates(ctx, sc)
}

func (s *seriesReleaseDatesScopeRepository) FindAllSeriesReleaseDatesByLibrariesWithContext(ctx context.Context, libraries []string, sc model.SearchContext) ([]time.Time, error) {
	s.branch, s.libraries = "libraries", libraries
	return s.dates(ctx, sc)
}

func (s *seriesReleaseDatesScopeRepository) FindAllSeriesReleaseDatesByCollectionWithContext(ctx context.Context, collection string, sc model.SearchContext) ([]time.Time, error) {
	s.branch, s.collection = "collection", collection
	return s.dates(ctx, sc)
}

func (s *seriesReleaseDatesScopeRepository) FindAllSeriesReleaseDates(ctx context.Context, libraries []string) ([]time.Time, error) {
	s.rawCalls++
	return nil, errors.New("unexpected unscoped release dates")
}

func (s *seriesReleaseDatesScopeRepository) FindAllSeriesReleaseDatesByLibraries(ctx context.Context, target, libraries []string) ([]time.Time, error) {
	s.rawCalls++
	return nil, errors.New("unexpected unscoped library release dates")
}

func (s *seriesReleaseDatesScopeRepository) FindAllSeriesReleaseDatesByCollection(ctx context.Context, collection string, libraries []string) ([]time.Time, error) {
	s.rawCalls++
	return nil, errors.New("unexpected unscoped collection release dates")
}

type seriesReleaseDatesRawOnlyRepository struct {
	repository.ReferentialRepository
}

func registerSeriesReleaseDatesRoutes(f *contentAuthorizationFixture, repo repository.ReferentialRepository, users *contentAuthorizationUsers) {
	f.router = gin.New()
	f.router.Use(middleware.AuthMiddleware(middleware.AuthConfig{JWTService: f.jwt}))
	if users == nil {
		NewSeriesHandler(nil, nil, WithSeriesReferentialRepo(repo)).RegisterRoutes(f.router.Group("/api/v1"))
	} else {
		NewSeriesHandler(nil, nil, WithSeriesReferentialRepo(repo), WithSeriesUserService(users)).RegisterRoutes(f.router.Group("/api/v1"))
	}
}

func TestSeriesReleaseDatesAuthorizationRoutesScopeAndBranches(t *testing.T) {
	for _, request := range []struct {
		query, branch, collection string
		libraries                 []string
	}{
		{"", "global", "", nil},
		{"?collection_id=mixed", "collection", "mixed", nil},
		{"?library_id=library-visible&library_id=library-hidden&collection_id=mixed", "libraries", "", []string{"library-visible", "library-hidden"}},
		{"?library_id=&collection_id=mixed", "libraries", "", []string{""}},
	} {
		for _, user := range []string{"reader", "admin", "empty"} {
			t.Run(request.branch+"/"+user+request.query, func(t *testing.T) {
				f := newContentAuthorizationFixture(t)
				repo := &seriesReleaseDatesScopeRepository{probe: f.probe}
				registerSeriesReleaseDatesRoutes(f, repo, f.users)
				w := f.request(t, http.MethodGet, "/api/v1/series/release-dates"+request.query, user, "")
				requireContentStatus(t, w, http.StatusOK)
				var years []string
				if err := json.Unmarshal(w.Body.Bytes(), &years); err != nil {
					t.Fatal(err)
				}
				want := []string{"2024", "2020"}
				if user == "empty" {
					want = []string{}
				}
				if !reflect.DeepEqual(years, want) {
					t.Fatalf("release date years = %v, want %v", years, want)
				}
				if repo.branch != request.branch || !reflect.DeepEqual(repo.libraries, request.libraries) || repo.collection != request.collection || repo.rawCalls != 0 || f.probe.calls != 1 {
					t.Fatalf("wrong date source boundary: branch=%s libraries=%v collection=%s raw=%d scoped=%d", repo.branch, repo.libraries, repo.collection, repo.rawCalls, f.probe.calls)
				}
			})
		}
	}
}

func TestSeriesReleaseDatesAuthorizationRoutesFailureStatus(t *testing.T) {
	for _, failure := range []struct {
		name string
		want int
	}{
		{"unauthenticated", http.StatusUnauthorized},
		{"missing-user-service", http.StatusServiceUnavailable},
		{"raw-repository-only", http.StatusServiceUnavailable},
		{"missing-repository", http.StatusServiceUnavailable},
		{"technical-error", http.StatusInternalServerError},
	} {
		t.Run(failure.name, func(t *testing.T) {
			f := newContentAuthorizationFixture(t)
			scoped := &seriesReleaseDatesScopeRepository{probe: f.probe}
			var repo repository.ReferentialRepository = scoped
			users, userID := f.users, "reader"
			switch failure.name {
			case "unauthenticated":
				userID = ""
			case "missing-user-service":
				users = nil
			case "raw-repository-only":
				repo = &seriesReleaseDatesRawOnlyRepository{ReferentialRepository: scoped}
			case "missing-repository":
				repo = nil
			case "technical-error":
				scoped.err = errors.New("private date SQL diagnostic")
			}
			registerSeriesReleaseDatesRoutes(f, repo, users)
			w := f.request(t, http.MethodGet, "/api/v1/series/release-dates?collection_id=mixed", userID, "")
			requireContentStatus(t, w, failure.want)
			if strings.Contains(w.Body.String(), "private date SQL") || scoped.rawCalls != 0 {
				t.Fatal("date request leaked an error or fell back to raw metadata")
			}
			if failure.name != "technical-error" && f.probe.calls != 0 {
				t.Fatal("date request with missing authentication/dependencies reached scoped metadata")
			}
		})
	}
}
