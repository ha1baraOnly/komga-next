package handler

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/service"
)

type searchContextUserService struct {
	service.UserService
	findByID func(context.Context, string) (*model.KomgaUser, error)
}

func (s *searchContextUserService) FindByID(ctx context.Context, id string) (*model.KomgaUser, error) {
	return s.findByID(ctx, id)
}

func TestRequireSearchContext_FailClosed(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tests := []struct {
		name         string
		userID       string
		missing      bool
		user         *model.KomgaUser
		err          error
		status       int
		wantUserCall bool
	}{
		{name: "missing authentication", status: http.StatusUnauthorized},
		{name: "missing dependency", userID: "user-1", missing: true, status: http.StatusServiceUnavailable},
		{name: "nil user", userID: "user-1", status: http.StatusUnauthorized, wantUserCall: true},
		{name: "wrapped missing user", userID: "user-1", err: fmt.Errorf("load user: %w", model.ErrUserNotFound), status: http.StatusUnauthorized, wantUserCall: true},
		{name: "technical failure", userID: "user-1", err: errors.New("private SQL diagnostic"), status: http.StatusInternalServerError, wantUserCall: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(recorder)
			c.Request = httptest.NewRequest(http.MethodGet, "/protected", nil)
			c.Set("user_id", tt.userID)
			called := false
			var userService service.UserService
			if !tt.missing {
				userService = &searchContextUserService{findByID: func(ctx context.Context, id string) (*model.KomgaUser, error) {
					called = true
					if ctx != c.Request.Context() || id != tt.userID {
						t.Fatalf("user lookup did not receive request context and user ID")
					}
					return tt.user, tt.err
				}}
			}
			scope, ok := requireSearchContext(c, userService, nil)
			if ok || !c.IsAborted() || !reflect.DeepEqual(scope, model.SearchContext{}) {
				t.Fatalf("failed authorization returned scope=%+v, ok=%v, aborted=%v", scope, ok, c.IsAborted())
			}
			if recorder.Code != tt.status || called != tt.wantUserCall {
				t.Fatalf("status=%d, user lookup=%v; want status=%d, lookup=%v", recorder.Code, called, tt.status, tt.wantUserCall)
			}
			if strings.Contains(recorder.Body.String(), "private SQL diagnostic") {
				t.Fatal("technical failure leaked to client")
			}
		})
	}
}

func TestRequireSearchContext_PreservesAuthorizedScope(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tests := []struct {
		name      string
		user      model.KomgaUser
		requested []string
		want      []string
	}{
		{name: "unrestricted nil", user: model.KomgaUser{Roles: model.UserRoles{model.UserRoleAdmin}}},
		{name: "unrestricted explicit empty", user: model.KomgaUser{Roles: model.UserRoles{model.UserRoleAdmin}}, requested: []string{}, want: []string{}},
		{name: "restricted nil shared", user: model.KomgaUser{}, want: []string{}},
		{name: "restricted no intersection", user: model.KomgaUser{SharedLibraryIDs: model.StringSlice{"lib-a"}}, requested: []string{"lib-b"}, want: []string{}},
		{name: "intersection after request normalization", user: model.KomgaUser{SharedLibraryIDs: model.StringSlice{"lib-a", "lib-b"}}, requested: []string{" lib-b, lib-c ", "lib-a", "lib-b"}, want: []string{"lib-b", "lib-a"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(recorder)
			requestCtx, cancel := context.WithCancel(context.Background())
			defer cancel()
			c.Request = httptest.NewRequest(http.MethodGet, "/protected", nil).WithContext(requestCtx)
			c.Set("user_id", "user-1")
			tt.user.LabelsAllow = model.StringSlice{" SAFE ", "safe", "blocked"}
			tt.user.LabelsExclude = model.StringSlice{" BLOCKED "}
			userService := &searchContextUserService{findByID: func(ctx context.Context, id string) (*model.KomgaUser, error) {
				if ctx != requestCtx || id != "user-1" {
					t.Fatal("user lookup did not receive request context and user ID")
				}
				return &tt.user, nil
			}}
			scope, ok := requireSearchContext(c, userService, tt.requested)
			if !ok || c.IsAborted() {
				t.Fatalf("scope construction failed: %s", recorder.Body.String())
			}
			if scope.UserID != "user-1" || !reflect.DeepEqual(scope.LibraryIDs, tt.want) {
				t.Fatalf("scope=%+v; want user-1 and library IDs %#v", scope, tt.want)
			}
			if !reflect.DeepEqual(scope.Restrictions.LabelsAllow, []string{"safe"}) || !reflect.DeepEqual(scope.Restrictions.LabelsExclude, []string{"blocked"}) {
				t.Fatalf("restrictions were not normalized: %+v", scope.Restrictions)
			}
		})
	}
}
