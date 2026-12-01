package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/domain/service"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/dto"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/middleware"
)

type onDeckHandlerRepository struct {
	repository.BookDtoRepository
	rawCalls int
	calls    int
	scope    model.SearchContext
	pageable model.Pageable
	ctx      context.Context
	err      error
}

func (r *onDeckHandlerRepository) FindAllOnDeck(ctx context.Context, userID string, libraries []string, pageable model.Pageable) (*model.Page[repository.BookDTO], error) {
	r.rawCalls++
	return nil, errors.New("unexpected raw on-deck query")
}

func (r *onDeckHandlerRepository) FindAllOnDeckVisible(ctx context.Context, sc model.SearchContext, pageable model.Pageable) (*model.Page[repository.BookDTO], error) {
	r.calls++
	r.scope, r.pageable, r.ctx = sc, pageable, ctx
	if r.err != nil {
		return nil, r.err
	}
	content, total := []repository.BookDTO{{ID: "visible-book"}}, int64(5)
	if sc.LibraryIDs != nil && len(sc.LibraryIDs) == 0 {
		content, total = []repository.BookDTO{}, 0
	}
	page := model.NewPage(content, total, pageable)
	return &page, nil
}

type onDeckRawOnlyRepository struct{ repository.BookDtoRepository }

func registerOnDeckRoutes(f *contentAuthorizationFixture, repo repository.BookDtoRepository, users service.UserService) {
	f.router = gin.New()
	f.router.Use(gin.Recovery(), middleware.AuthMiddleware(middleware.AuthConfig{JWTService: f.jwt}))
	NewBookHandler(nil, WithBookDtoRepo(repo), WithBookUserService(users)).RegisterRoutes(f.router.Group("/api/v1"))
}

func TestBookHandlerOnDeck_AuthenticatedScope(t *testing.T) {
	for _, tt := range []struct {
		name, user, query string
		wantLibraries     []string
	}{
		{name: "full restricted scope", user: "reader", wantLibraries: []string{"library-visible", "library-other"}},
		{name: "requested intersection", user: "reader", query: "&library_id=library-hidden,library-other&library_id=library-other", wantLibraries: []string{"library-other"}},
		{name: "no intersection", user: "reader", query: "&library_id=library-hidden", wantLibraries: []string{}},
		{name: "explicit empty", user: "reader", query: "&library_id=", wantLibraries: []string{}},
		{name: "restricted nil shared libraries", user: "empty", wantLibraries: []string{}},
		{name: "admin unrestricted", user: "admin"},
		{name: "admin explicit empty", user: "admin", query: "&library_id=", wantLibraries: []string{}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := newContentAuthorizationFixture(t)
			repo := &onDeckHandlerRepository{}
			registerOnDeckRoutes(f, repo, f.users)
			w := f.request(t, http.MethodGet, "/api/v1/books/ondeck?page=2&size=3"+tt.query, tt.user, "")
			requireContentStatus(t, w, http.StatusOK)
			if repo.rawCalls != 0 || repo.calls != 1 || f.users.calls != 1 {
				t.Fatalf("calls raw=%d scoped=%d user=%d, want 0/1/1", repo.rawCalls, repo.calls, f.users.calls)
			}
			if repo.scope.UserID != tt.user || !reflect.DeepEqual(repo.scope.LibraryIDs, tt.wantLibraries) || !reflect.DeepEqual(repo.scope.Restrictions, f.users.users[tt.user].GetContentRestrictions()) {
				t.Fatalf("wrong on-deck scope: %+v, want user=%s libraries=%#v and full restrictions", repo.scope, tt.user, tt.wantLibraries)
			}
			if repo.ctx.Value(contentAuthorizationRequestKey{}) != "http-boundary" || repo.pageable.Page != 2 || repo.pageable.Size != 3 {
				t.Fatalf("lost request context or pagination: %+v", repo.pageable)
			}
			var response dto.PageResponse[dto.BookDTO]
			if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
				t.Fatal(err)
			}
			if response.Number != 2 || response.Size != 3 {
				t.Fatalf("wrong response page: %+v", response)
			}
			if tt.wantLibraries != nil && len(tt.wantLibraries) == 0 {
				if response.TotalElements != 0 || len(response.Content) != 0 {
					t.Fatalf("deny-all response=%+v", response)
				}
			} else if response.TotalElements != 5 || len(response.Content) != 1 || response.Content[0].ID != "visible-book" {
				t.Fatalf("wrong on-deck response: %+v", response)
			}
		})
	}
}

func TestBookHandlerOnDeck_FailClosed(t *testing.T) {
	for _, tt := range []struct {
		name    string
		status  int
		message string
	}{
		{name: "unauthenticated", status: http.StatusUnauthorized, message: "Missing authentication token"},
		{name: "missing user service", status: http.StatusServiceUnavailable, message: "User service unavailable"},
		{name: "missing scoped repository", status: http.StatusServiceUnavailable, message: "Content access service unavailable"},
		{name: "missing repository", status: http.StatusServiceUnavailable, message: "Content access service unavailable"},
		{name: "user deleted", status: http.StatusUnauthorized, message: "Unauthorized"},
		{name: "user lookup error", status: http.StatusInternalServerError, message: "Failed to load user authorization"},
		{name: "repository error", status: http.StatusInternalServerError, message: "Unable to access content"},
		{name: "authorization unavailable", status: http.StatusServiceUnavailable, message: "Content access service unavailable"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := newContentAuthorizationFixture(t)
			scoped := &onDeckHandlerRepository{}
			var repo repository.BookDtoRepository = scoped
			var users service.UserService = f.users
			userID := "reader"
			wantCalls := 0
			switch tt.name {
			case "unauthenticated":
				userID = ""
			case "missing user service":
				users = nil
			case "missing scoped repository":
				repo = &onDeckRawOnlyRepository{BookDtoRepository: scoped}
			case "missing repository":
				repo = nil
			case "user deleted":
				f.users.err = model.ErrUserNotFound
			case "user lookup error":
				f.users.err = errors.New("private on-deck SQL diagnostic")
			case "repository error":
				scoped.err = errors.New("private on-deck SQL diagnostic")
				wantCalls = 1
			case "authorization unavailable":
				scoped.err = model.ErrAuthorizationUnavailable
				wantCalls = 1
			}
			registerOnDeckRoutes(f, repo, users)
			w := f.request(t, http.MethodGet, "/api/v1/books/ondeck", userID, "")
			requireContentStatus(t, w, tt.status)
			var response middleware.ErrorResponse
			if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
				t.Fatal(err)
			}
			if response.Code != tt.status || response.Message != tt.message || response.Details != nil {
				t.Fatalf("wrong public error response: %+v, want code=%d message=%q and no details", response, tt.status, tt.message)
			}
			if scoped.rawCalls != 0 || scoped.calls != wantCalls || strings.Contains(w.Body.String(), "private on-deck SQL") {
				t.Fatalf("request leaked details or used wrong query: raw=%d scoped=%d response=%s", scoped.rawCalls, scoped.calls, w.Body.String())
			}
		})
	}
}
