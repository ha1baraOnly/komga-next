package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

// MockSeriesDtoRepository helps to mock repository calls
type MockSeriesDtoRepository struct {
	mock.Mock
}

func (m *MockSeriesDtoRepository) FindByIDOrNull(ctx context.Context, seriesID, userID string) (*repository.SeriesDTO, error) {
	args := m.Called(ctx, seriesID, userID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*repository.SeriesDTO), args.Error(1)
}

func (m *MockSeriesDtoRepository) FindAll(ctx context.Context, pageable model.Pageable) (*model.Page[repository.SeriesDTO], error) {
	args := m.Called(ctx, pageable)
	return args.Get(0).(*model.Page[repository.SeriesDTO]), args.Error(1)
}

func (m *MockSeriesDtoRepository) FindAllWithContext(ctx context.Context, searchCtx model.SearchContext, pageable model.Pageable) (*model.Page[repository.SeriesDTO], error) {
	args := m.Called(ctx, searchCtx, pageable)
	return args.Get(0).(*model.Page[repository.SeriesDTO]), args.Error(1)
}

func (m *MockSeriesDtoRepository) FindAllWithSearch(ctx context.Context, search model.SeriesSearch, searchCtx model.SearchContext, pageable model.Pageable) (*model.Page[repository.SeriesDTO], error) {
	args := m.Called(ctx, search, searchCtx, pageable)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.Page[repository.SeriesDTO]), args.Error(1)
}

func (m *MockSeriesDtoRepository) FindAllRecentlyUpdated(ctx context.Context, search model.SeriesSearch, searchCtx model.SearchContext, pageable model.Pageable) (*model.Page[repository.SeriesDTO], error) {
	args := m.Called(ctx, search, searchCtx, pageable)
	return args.Get(0).(*model.Page[repository.SeriesDTO]), args.Error(1)
}

func (m *MockSeriesDtoRepository) CountByFirstCharacter(ctx context.Context, search model.SeriesSearch, searchCtx model.SearchContext) ([]model.GroupCountDTO, error) {
	args := m.Called(ctx, search, searchCtx)
	return args.Get(0).([]model.GroupCountDTO), args.Error(1)
}

func TestGetAll_LibraryIdParsing(t *testing.T) {
	gin.SetMode(gin.TestMode)
	users := &stubUserServiceForHandlerCoverage{
		findByIDFn: func(_ context.Context, id string) (*model.KomgaUser, error) {
			return &model.KomgaUser{ID: id, Roles: model.UserRoles{model.UserRoleAdmin}}, nil
		},
	}

	t.Run("Should split comma separated library_ids", func(t *testing.T) {
		mockRepo := new(MockSeriesDtoRepository)

		// Expect FindAllWithSearch to be called with searchCtx.LibraryIDs = ["lib1", "lib2"]
		mockRepo.On("FindAllWithSearch", mock.Anything, mock.MatchedBy(func(s model.SeriesSearch) bool {
			// Ensure no LibraryIdCondition was added to s.Condition
			return s.Condition == nil // Or check if LibraryID is not in condition if other conditions exist
		}), mock.MatchedBy(func(ctx model.SearchContext) bool {
			if len(ctx.LibraryIDs) != 2 {
				return false
			}
			return ctx.LibraryIDs[0] == "lib1" && ctx.LibraryIDs[1] == "lib2"
		}), mock.Anything).Return(&model.Page[repository.SeriesDTO]{
			Content: []repository.SeriesDTO{},
		}, nil)

		h := NewSeriesHandler(nil, nil, WithSeriesDtoRepo(mockRepo), WithSeriesUserService(users))

		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)

		// Simulate request with comma separated library_id
		c.Request, _ = http.NewRequest("GET", "/api/v1/series?library_id=lib1,lib2", nil)
		c.Set("user_id", "user-1")

		h.GetAll(c)

		assert.Equal(t, http.StatusOK, w.Code)
		mockRepo.AssertExpectations(t)
	})

	t.Run("Should handle single library_id", func(t *testing.T) {
		mockRepo := new(MockSeriesDtoRepository)

		mockRepo.On("FindAllWithSearch", mock.Anything, mock.Anything, mock.MatchedBy(func(ctx model.SearchContext) bool {
			return len(ctx.LibraryIDs) == 1 && ctx.LibraryIDs[0] == "lib1"
		}), mock.Anything).Return(&model.Page[repository.SeriesDTO]{
			Content: []repository.SeriesDTO{},
		}, nil)

		h := NewSeriesHandler(nil, nil, WithSeriesDtoRepo(mockRepo), WithSeriesUserService(users))
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request, _ = http.NewRequest("GET", "/api/v1/series?library_id=lib1", nil)
		c.Set("user_id", "user-1")

		h.GetAll(c)
		mockRepo.AssertExpectations(t)
	})
}

func TestGetNew_OneShotFilter(t *testing.T) {
	gin.SetMode(gin.TestMode)

	tests := []struct {
		name       string
		queryValue string
		operator   string
		expectCond bool
	}{
		{name: "oneshot true", queryValue: "true", operator: model.OpIsTrue, expectCond: true},
		{name: "oneshot false", queryValue: "false", operator: model.OpIsFalse, expectCond: true},
		{name: "oneshot invalid", queryValue: "invalid", expectCond: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockRepo := new(MockSeriesDtoRepository)
			mockRepo.On(
				"FindAllWithSearch",
				mock.Anything,
				mock.MatchedBy(matchSeriesSearchOneShot(tt.expectCond, tt.operator)),
				mock.Anything,
				mock.Anything,
			).Return(&model.Page[repository.SeriesDTO]{Content: []repository.SeriesDTO{}}, nil)

			h := NewSeriesHandler(nil, nil, WithSeriesDtoRepo(mockRepo))
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request, _ = http.NewRequest("GET", "/api/v1/series/new?oneshot="+tt.queryValue, nil)

			h.GetNew(c)

			assert.Equal(t, http.StatusOK, w.Code)
			mockRepo.AssertExpectations(t)
		})
	}
}

func TestGetUpdated_OneShotFilter(t *testing.T) {
	gin.SetMode(gin.TestMode)

	tests := []struct {
		name       string
		queryValue string
		operator   string
		expectCond bool
	}{
		{name: "oneshot true", queryValue: "true", operator: model.OpIsTrue, expectCond: true},
		{name: "oneshot false", queryValue: "false", operator: model.OpIsFalse, expectCond: true},
		{name: "oneshot invalid", queryValue: "invalid", expectCond: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockRepo := new(MockSeriesDtoRepository)
			mockRepo.On(
				"FindAllWithSearch",
				mock.Anything,
				mock.MatchedBy(matchSeriesSearchOneShot(tt.expectCond, tt.operator)),
				mock.Anything,
				mock.Anything,
			).Return(&model.Page[repository.SeriesDTO]{Content: []repository.SeriesDTO{}}, nil)

			h := NewSeriesHandler(nil, nil, WithSeriesDtoRepo(mockRepo))
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request, _ = http.NewRequest("GET", "/api/v1/series/updated?oneshot="+tt.queryValue, nil)

			h.GetUpdated(c)

			assert.Equal(t, http.StatusOK, w.Code)
			mockRepo.AssertExpectations(t)
		})
	}
}

func matchSeriesSearchOneShot(expectCondition bool, expectedOperator string) func(model.SeriesSearch) bool {
	return func(s model.SeriesSearch) bool {
		if !expectCondition {
			return s.Condition == nil
		}
		allOf, ok := s.Condition.(*model.SeriesAllOf)
		if !ok || len(allOf.Conditions) != 1 {
			return false
		}
		oneShot, ok := allOf.Conditions[0].(*model.OneShotCondition)
		if !ok {
			return false
		}
		return oneShot.Operator.Operator == expectedOperator
	}
}

func TestParseSeriesSearchSorts_SpringStyle(t *testing.T) {
	sorts := parseSeriesSearchSorts([]string{"series,metadata.numberSort,asc"}, "")

	if len(sorts) != 2 {
		t.Fatalf("len(sorts) = %d, want 2", len(sorts))
	}
	assert.Equal(t, "series", sorts[0].Property)
	assert.Equal(t, "ASC", sorts[0].Direction)
	assert.Equal(t, "metadata.numberSort", sorts[1].Property)
	assert.Equal(t, "ASC", sorts[1].Direction)
}

func TestResolveSeriesSearchPagination_Unpaged(t *testing.T) {
	page, size := resolveSeriesSearchPagination(1, 20, true)
	assert.Equal(t, -1, page)
	assert.Equal(t, -1, size)
}

func TestParseSeriesSearchRequest_QueryOverrides(t *testing.T) {
	gin.SetMode(gin.TestMode)

	body := map[string]any{
		"page":           0,
		"size":           20,
		"fullTextSearch": "manga",
	}
	payload, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("marshal body: %v", err)
	}

	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	req, err := http.NewRequest(http.MethodPost, "/api/v1/series/list?page=3&size=40&sort=series,metadata.titleSort,desc&unpaged=true", bytes.NewReader(payload))
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	c.Request = req

	parsed, page, size, pageable, err := parseSeriesSearchRequest(c)
	if err != nil {
		t.Fatalf("parseSeriesSearchRequest() error = %v", err)
	}

	assert.NotNil(t, parsed)
	assert.True(t, parsed.Unpaged)
	assert.Equal(t, -1, page)
	assert.Equal(t, -1, size)
	assert.Equal(t, -1, pageable.Page)
	assert.Equal(t, -1, pageable.Size)
	assert.Len(t, pageable.Sort, 2)
	assert.Equal(t, "series", pageable.Sort[0].Property)
	assert.Equal(t, "metadata.titleSort", pageable.Sort[1].Property)
	assert.Equal(t, "DESC", pageable.Sort[0].Direction)
	assert.Equal(t, "DESC", pageable.Sort[1].Direction)
}

func TestGetAllPost_SearchContextFromUser(t *testing.T) {
	gin.SetMode(gin.TestMode)

	ageCondition := string(model.AllowExcludeExclude)
	userService := &stubUserServiceForHandlerCoverage{
		findByIDFn: func(ctx context.Context, id string) (*model.KomgaUser, error) {
			return &model.KomgaUser{
				ID:               id,
				AgeRestriction:   ptrIntForSeriesSearchTest(18),
				AgeCondition:     &ageCondition,
				LabelsAllow:      model.StringSlice{"safe"},
				LabelsExclude:    model.StringSlice{"adult"},
				SharedLibraryIDs: model.StringSlice{"lib-1", "lib-2"},
			}, nil
		},
	}

	mockRepo := new(MockSeriesDtoRepository)
	mockRepo.On(
		"FindAllWithSearch",
		mock.Anything,
		mock.Anything,
		mock.MatchedBy(func(ctx model.SearchContext) bool {
			if ctx.UserID != "user-1" {
				return false
			}
			if len(ctx.LibraryIDs) != 1 || ctx.LibraryIDs[0] != "lib-1" {
				return false
			}
			if ctx.Restrictions.AgeRestriction == nil {
				return false
			}
			return ctx.Restrictions.AgeRestriction.Age == 18 &&
				ctx.Restrictions.AgeRestriction.Restriction == model.AllowExcludeExclude &&
				assert.ObjectsAreEqual([]string{"safe"}, ctx.Restrictions.LabelsAllow) &&
				assert.ObjectsAreEqual([]string{"adult"}, ctx.Restrictions.LabelsExclude)
		}),
		mock.Anything,
	).Return(&model.Page[repository.SeriesDTO]{Content: []repository.SeriesDTO{}}, nil)

	h := NewSeriesHandler(nil, nil, WithSeriesDtoRepo(mockRepo), WithSeriesUserService(userService))

	body := []byte(`{
		"libraryIds": ["lib-1", "lib-9"],
		"fullTextSearch": "manga"
	}`)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/series/list", bytes.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Set("user_id", "user-1")

	h.GetAllPost(c)

	assert.Equal(t, http.StatusOK, w.Code)
	mockRepo.AssertExpectations(t)
}

func ptrIntForSeriesSearchTest(v int) *int {
	return &v
}
