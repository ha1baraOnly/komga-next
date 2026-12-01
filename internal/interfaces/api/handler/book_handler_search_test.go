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
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type postSearchBookDtoRepoStub struct {
	*bookHandlerBookDtoRepoStub
	lastSearch    model.BookSearch
	lastSearchCtx model.SearchContext
}

func (s *postSearchBookDtoRepoStub) FindAllWithSearch(ctx context.Context, search model.BookSearch, searchCtx model.SearchContext, pageable model.Pageable) (*model.Page[repository.BookDTO], error) {
	s.lastSearch = search
	s.lastSearchCtx = searchCtx
	page := model.NewPage([]repository.BookDTO{}, 0, pageable)
	return &page, nil
}

func TestBookHandlerGetAllPost_UsesTypedBookCondition(t *testing.T) {
	gin.SetMode(gin.TestMode)

	stub := &postSearchBookDtoRepoStub{
		bookHandlerBookDtoRepoStub: &bookHandlerBookDtoRepoStub{},
	}
	h := NewBookHandler(nil, WithBookDtoRepo(stub))

	body := []byte(`{
		"condition": {
			"allOf": [
				{"mediaStatus": {"operator": "is", "value": "READY"}},
				{"poster": {"operator": "isNot", "value": {"selected": true}}}
			]
		}
	}`)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/books/list?page=0&size=20", bytes.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Set("user_id", "user-1")

	h.GetAllPost(c)

	require.Equal(t, http.StatusOK, w.Code)
	require.Nil(t, stub.lastSearch.Condition, "legacy SearchQuery path should not be used for books/list")
	require.NotNil(t, stub.lastSearch.BookCondition, "typed BookCond path should be populated")

	allOf, ok := stub.lastSearch.BookCondition.(*model.BookAllOf)
	require.True(t, ok, "expected BookAllOf, got %T", stub.lastSearch.BookCondition)
	require.Len(t, allOf.Conditions, 2)

	mediaCond, ok := allOf.Conditions[0].(*model.MediaStatusCondition)
	require.True(t, ok, "expected first condition to be MediaStatusCondition, got %T", allOf.Conditions[0])
	assert.Equal(t, model.OpIs, mediaCond.Operator.Operator)
	assert.Equal(t, model.MediaStatusReady, mediaCond.Operator.Value)

	posterCond, ok := allOf.Conditions[1].(*model.PosterCondition)
	require.True(t, ok, "expected second condition to be PosterCondition, got %T", allOf.Conditions[1])
	assert.Equal(t, model.OpIsNot, posterCond.Operator.Operator)
	require.NotNil(t, posterCond.Operator.Value.Selected)
	assert.True(t, *posterCond.Operator.Value.Selected)
}

func TestBookHandlerGetAllPost_BuildsSearchContextFromUser(t *testing.T) {
	gin.SetMode(gin.TestMode)

	ageCondition := string(model.AllowExcludeAllowOnly)
	stubUserService := &stubUserServiceForHandlerCoverage{
		findByIDFn: func(ctx context.Context, id string) (*model.KomgaUser, error) {
			return &model.KomgaUser{
				ID:               id,
				AgeRestriction:   ptrIntForBookSearchTest(16),
				AgeCondition:     &ageCondition,
				LabelsAllow:      model.StringSlice{"safe"},
				LabelsExclude:    model.StringSlice{"adult"},
				SharedLibraryIDs: model.StringSlice{"lib-a", "lib-b"},
			}, nil
		},
	}

	stub := &postSearchBookDtoRepoStub{
		bookHandlerBookDtoRepoStub: &bookHandlerBookDtoRepoStub{},
	}
	h := NewBookHandler(nil, WithBookDtoRepo(stub), WithBookUserService(stubUserService))

	body := []byte(`{
		"libraryIds": ["lib-a", "lib-x"],
		"fullTextSearch": "manga"
	}`)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/books/list", bytes.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Set("user_id", "user-1")

	h.GetAllPost(c)

	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "user-1", stub.lastSearchCtx.UserID)
	assert.Equal(t, []string{"lib-a"}, stub.lastSearchCtx.LibraryIDs)
	require.NotNil(t, stub.lastSearchCtx.Restrictions.AgeRestriction)
	assert.Equal(t, 16, stub.lastSearchCtx.Restrictions.AgeRestriction.Age)
	assert.Equal(t, model.AllowExcludeAllowOnly, stub.lastSearchCtx.Restrictions.AgeRestriction.Restriction)
	assert.Equal(t, []string{"safe"}, stub.lastSearchCtx.Restrictions.LabelsAllow)
	assert.Equal(t, []string{"adult"}, stub.lastSearchCtx.Restrictions.LabelsExclude)
}

func ptrIntForBookSearchTest(v int) *int {
	return &v
}
