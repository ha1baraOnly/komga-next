package handler

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestSeriesGetAndAlphabeticalGroupsShareUserSearchContext(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ageCondition := string(model.AllowExcludeAllowOnly)
	users := &stubUserServiceForHandlerCoverage{
		findByIDFn: func(_ context.Context, id string) (*model.KomgaUser, error) {
			return &model.KomgaUser{
				ID:               id,
				SharedLibraryIDs: model.StringSlice{"lib-1"},
				AgeRestriction:   ptrIntForSeriesSearchTest(12),
				AgeCondition:     &ageCondition,
				LabelsExclude:    model.StringSlice{"adult"},
			}, nil
		},
	}
	matchScope := mock.MatchedBy(func(scope model.SearchContext) bool {
		return scope.UserID == "user-1" && len(scope.LibraryIDs) == 1 && scope.LibraryIDs[0] == "lib-1" &&
			scope.Restrictions.AgeRestriction != nil && scope.Restrictions.AgeRestriction.Age == 12 &&
			scope.Restrictions.AgeRestriction.Restriction == model.AllowExcludeAllowOnly &&
			len(scope.Restrictions.LabelsExclude) == 1 && scope.Restrictions.LabelsExclude[0] == "adult"
	})
	matchGetSearch := mock.MatchedBy(func(search model.SeriesSearch) bool {
		deleted, ok := search.Condition.(*model.DeletedCondition)
		return search.FullTextSearch == "needle" && ok && deleted.Operator.Operator == model.OpIsFalse
	})
	matchPostSearch := mock.MatchedBy(func(search model.SeriesSearch) bool {
		return search.FullTextSearch == "needle" && search.Condition == nil
	})
	repo := new(MockSeriesDtoRepository)
	repo.On("FindAllWithSearch", mock.Anything, matchGetSearch, matchScope, mock.Anything).
		Return(&model.Page[repository.SeriesDTO]{Content: []repository.SeriesDTO{}}, nil).Once()
	repo.On("CountByFirstCharacter", mock.Anything, matchGetSearch, matchScope).
		Return([]model.GroupCountDTO{{Group: "N", Count: 2}}, nil).Once()
	repo.On("CountByFirstCharacter", mock.Anything, matchPostSearch, matchScope).
		Return([]model.GroupCountDTO{{Group: "N", Count: 2}}, nil).Once()
	h := NewSeriesHandler(nil, nil, WithSeriesDtoRepo(repo), WithSeriesUserService(users))

	requests := []struct {
		name   string
		method string
		url    string
		body   []byte
		call   func(*gin.Context)
	}{
		{"GET list", http.MethodGet, "/api/v1/series?library_id=lib-1,lib-2&search=needle&deleted=false", nil, h.GetAll},
		{"GET groups", http.MethodGet, "/api/v1/series/alphabetical-groups?library_id=lib-1,lib-2&search=needle&deleted=false", nil, h.GetAlphabeticalGroups},
		{"POST groups", http.MethodPost, "/api/v1/series/list/alphabetical-groups", []byte(`{"libraryIds":["lib-1","lib-2"],"fullTextSearch":"needle"}`), h.GetAlphabeticalGroupsPost},
	}
	for _, request := range requests {
		t.Run(request.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest(request.method, request.url, bytes.NewReader(request.body))
			c.Request.Header.Set("Content-Type", "application/json")
			c.Set("user_id", "user-1")
			request.call(c)
			require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		})
	}
	repo.AssertExpectations(t)
}

func TestSeriesAlphabeticalGroupsRequireAuthenticatedUser(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := new(MockSeriesDtoRepository)
	h := NewSeriesHandler(nil, nil, WithSeriesDtoRepo(repo))
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(method, "/api/v1/series/alphabetical-groups", bytes.NewReader([]byte(`{}`)))
		c.Request.Header.Set("Content-Type", "application/json")
		if method == http.MethodGet {
			h.GetAlphabeticalGroups(c)
		} else {
			h.GetAlphabeticalGroupsPost(c)
		}
		require.Equal(t, http.StatusUnauthorized, w.Code)
	}
	repo.AssertNotCalled(t, "CountByFirstCharacter", mock.Anything, mock.Anything, mock.Anything)
}
