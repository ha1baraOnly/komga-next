package koreader

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/domain/service"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/middleware"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type koreaderUsers struct {
	service.UserService
	user    *model.KomgaUser
	findErr error
	missing bool
}

func (u *koreaderUsers) AuthenticateByApiKey(_ context.Context, key string) (*model.KomgaUser, error) {
	if key != "valid-key" {
		return nil, errors.New("invalid key")
	}
	return u.user, nil
}

func (u *koreaderUsers) FindByID(_ context.Context, _ string) (*model.KomgaUser, error) {
	if u.missing {
		return nil, u.findErr
	}
	return u.user, u.findErr
}

type scopedKoreaderBooks struct {
	repository.BookRepository
	raw, visible []*model.Book
	err          error
	queries      int
	scope        model.SearchContext
}

func (b *scopedKoreaderBooks) FindAllByHashKoreader(_ context.Context, _ string) ([]*model.Book, error) {
	b.queries++
	return b.raw, b.err
}

func (b *scopedKoreaderBooks) FindAllVisibleByHashKoreader(_ context.Context, _ string, scope model.SearchContext) ([]*model.Book, error) {
	b.queries++
	b.scope = scope
	return b.visible, b.err
}

type koreaderMediaProbe struct {
	repository.MediaRepository
	calls int
}

type unscopedKoreaderBooks struct {
	repository.BookRepository
	calls int
}

func (b *unscopedKoreaderBooks) FindAllByHashKoreader(_ context.Context, _ string) ([]*model.Book, error) {
	b.calls++
	return []*model.Book{{ID: "hidden"}}, nil
}

func (m *koreaderMediaProbe) FindByBookID(_ context.Context, bookID string) (*model.Media, error) {
	m.calls++
	return &model.Media{BookID: bookID, MediaType: "application/pdf", PageCount: 10}, nil
}

type koreaderProgressProbe struct {
	*fakeProgressService
	reads, writes  int
	bookID, userID string
}

func (p *koreaderProgressProbe) GetProgress(_ context.Context, bookID, userID string) (*model.ReadProgress, error) {
	p.reads++
	p.bookID, p.userID = bookID, userID
	return &model.ReadProgress{Page: 1}, nil
}

func (p *koreaderProgressProbe) MarkReaderProgress(_ context.Context, bookID, userID string, _ model.ReadProgressUpdate) (*model.ReadProgressWriteResult, error) {
	p.writes++
	p.bookID, p.userID = bookID, userID
	return &model.ReadProgressWriteResult{Applied: true, Revision: 1}, nil
}

func koreaderSecurityRouter(controller *KoreaderSyncController, users service.UserService) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	group := router.Group("/koreader")
	group.Use(middleware.InjectAPIKeyFromHeader("X-Auth-User"), middleware.AuthMiddleware(middleware.AuthConfig{UserService: users}), middleware.RequireRole(string(model.UserRoleKoreaderSync)))
	controller.RegisterProtectedRoutes(group)
	return router
}

func koreaderSecurityRequest(router *gin.Engine, method, key string) *httptest.ResponseRecorder {
	path := "/koreader/syncs/progress/hash"
	var body *strings.Reader
	if method == http.MethodPut {
		path = "/koreader/syncs/progress"
		body = strings.NewReader(`{"document":"hash","progress":"1","percentage":0.1}`)
	} else {
		body = strings.NewReader("")
	}
	req := httptest.NewRequest(method, path, body)
	req.Header.Set("X-Auth-User", key)
	req.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)
	return recorder
}

func TestKoreaderScopedHashRoutes(t *testing.T) {
	age := 12
	ageCondition := string(model.AllowExcludeAllowOnly)
	user := &model.KomgaUser{ID: "reader", Roles: model.UserRoles{model.UserRoleKoreaderSync}, SharedLibraryIDs: model.StringSlice{"allowed"}, AgeRestriction: &age, AgeCondition: &ageCondition, LabelsAllow: model.StringSlice{"safe"}, LabelsExclude: model.StringSlice{"blocked"}}
	visible := &model.Book{ID: "visible"}
	hidden := &model.Book{ID: "hidden"}
	for _, method := range []string{http.MethodGet, http.MethodPut} {
		for _, tt := range []struct {
			name       string
			raw        []*model.Book
			visible    []*model.Book
			wantStatus int
			wantAccess bool
		}{
			{name: "hidden only", raw: []*model.Book{hidden}, wantStatus: http.StatusNotFound},
			{name: "hidden duplicate", raw: []*model.Book{visible, hidden}, visible: []*model.Book{visible}, wantStatus: http.StatusOK, wantAccess: true},
			{name: "visible duplicates", raw: []*model.Book{visible, hidden}, visible: []*model.Book{visible, hidden}, wantStatus: http.StatusConflict},
		} {
			t.Run(method+"/"+tt.name, func(t *testing.T) {
				users := &koreaderUsers{user: user}
				books := &scopedKoreaderBooks{raw: tt.raw, visible: tt.visible}
				media := &koreaderMediaProbe{}
				progress := &koreaderProgressProbe{fakeProgressService: &fakeProgressService{}}
				controller := NewKoreaderSyncController(books, media, progress, users)
				response := koreaderSecurityRequest(koreaderSecurityRouter(controller, users), method, "valid-key")
				require.Equal(t, tt.wantStatus, response.Code, response.Body.String())
				assert.Equal(t, model.NewSearchContext(user.ID, user.GetContentRestrictions(), []string{"allowed"}), books.scope)
				if tt.wantAccess {
					assert.Equal(t, 1, media.calls)
					assert.Equal(t, "visible", progress.bookID)
					assert.Equal(t, "reader", progress.userID)
					assert.Equal(t, 1, progress.reads+progress.writes)
				} else {
					assert.Zero(t, media.calls)
					assert.Zero(t, progress.reads+progress.writes)
				}
			})
		}
	}
}

func TestKoreaderRoutesRequireAuthenticationAndRole(t *testing.T) {
	for _, tt := range []struct {
		name   string
		key    string
		roles  model.UserRoles
		status int
	}{
		{name: "missing key", status: http.StatusUnauthorized},
		{name: "invalid key", key: "wrong", status: http.StatusUnauthorized},
		{name: "missing role", key: "valid-key", status: http.StatusForbidden},
	} {
		t.Run(tt.name, func(t *testing.T) {
			users := &koreaderUsers{user: &model.KomgaUser{ID: "reader", Roles: tt.roles}}
			books := &scopedKoreaderBooks{}
			media := &koreaderMediaProbe{}
			progress := &koreaderProgressProbe{fakeProgressService: &fakeProgressService{}}
			controller := NewKoreaderSyncController(books, media, progress, users)
			response := koreaderSecurityRequest(koreaderSecurityRouter(controller, users), http.MethodGet, tt.key)
			assert.Equal(t, tt.status, response.Code)
			assert.Zero(t, books.queries)
			assert.Zero(t, media.calls)
			assert.Zero(t, progress.reads+progress.writes)
		})
	}
}

func TestKoreaderAuthSupportsBothAPIKeyHeaders(t *testing.T) {
	users := &koreaderUsers{user: &model.KomgaUser{ID: "reader", Roles: model.UserRoles{model.UserRoleKoreaderSync}}}
	books := &scopedKoreaderBooks{visible: []*model.Book{{ID: "visible"}}}
	media := &koreaderMediaProbe{}
	progress := &koreaderProgressProbe{fakeProgressService: &fakeProgressService{}}
	controller := NewKoreaderSyncController(books, media, progress, users)
	router := koreaderSecurityRouter(controller, users)
	for _, tt := range []struct {
		name, authUser, apiKey string
	}{
		{name: "KOReader header", authUser: "valid-key"},
		{name: "API key header", apiKey: "valid-key"},
		{name: "API key precedence", authUser: "wrong", apiKey: "valid-key"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			for _, path := range []string{"/koreader/users/auth", "/koreader/syncs/progress/hash"} {
				req := httptest.NewRequest(http.MethodGet, path, nil)
				req.Header.Set("X-Auth-User", tt.authUser)
				req.Header.Set("X-API-Key", tt.apiKey)
				response := httptest.NewRecorder()
				router.ServeHTTP(response, req)
				assert.Equal(t, http.StatusOK, response.Code, response.Body.String())
			}
		})
	}
}

func TestKoreaderAuthorizationFailuresFailClosed(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodPut} {
		for _, tt := range []struct {
			name             string
			missingService   bool
			missingUser      bool
			userErr          error
			missingScopeRepo bool
			scopeErr         error
			status           int
		}{
			{name: "user service unavailable", missingService: true, status: http.StatusServiceUnavailable},
			{name: "deleted user", missingUser: true, status: http.StatusUnauthorized},
			{name: "user not found error", userErr: model.ErrUserNotFound, status: http.StatusUnauthorized},
			{name: "user lookup error", userErr: errors.New("private database detail"), status: http.StatusInternalServerError},
			{name: "scope capability unavailable", missingScopeRepo: true, status: http.StatusServiceUnavailable},
			{name: "scope query error", scopeErr: errors.New("private query detail"), status: http.StatusInternalServerError},
		} {
			t.Run(method+"/"+tt.name, func(t *testing.T) {
				users := &koreaderUsers{user: &model.KomgaUser{ID: "reader", Roles: model.UserRoles{model.UserRoleKoreaderSync}}, findErr: tt.userErr, missing: tt.missingUser}
				var books repository.BookRepository = &scopedKoreaderBooks{err: tt.scopeErr}
				unscoped := &unscopedKoreaderBooks{}
				if tt.missingScopeRepo {
					books = unscoped
				}
				media := &koreaderMediaProbe{}
				progress := &koreaderProgressProbe{fakeProgressService: &fakeProgressService{}}
				var controllerUsers service.UserService = users
				if tt.missingService {
					controllerUsers = nil
				}
				controller := NewKoreaderSyncController(books, media, progress, controllerUsers)
				response := koreaderSecurityRequest(koreaderSecurityRouter(controller, users), method, "valid-key")
				assert.Equal(t, tt.status, response.Code, response.Body.String())
				assert.NotContains(t, response.Body.String(), "private")
				assert.Zero(t, unscoped.calls)
				assert.Zero(t, media.calls)
				assert.Zero(t, progress.reads+progress.writes)
			})
		}
	}
}
