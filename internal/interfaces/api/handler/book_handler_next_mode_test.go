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
)

type bookHandlerBookDtoRepoStub struct {
	nextCalled      bool
	randomCalled    bool
	allRandomCalled bool
	followingCalled bool
	findByIDCalled  bool
	nextResp        *repository.BookDTO
	randomResp      *repository.BookDTO
	allRandomResp   *repository.BookDTO
	followingResp   *repository.BookDTO
	findByIDResp    *repository.BookDTO
	randomSearch    *model.BookSearch
	randomCtx       *model.SearchContext
	allRandomSearch *model.BookSearch
	allRandomCtx    *model.SearchContext
	followingCall   *bookHandlerFollowingCall
	searchCalls     []bookHandlerSearchCall
	searchPages     [][]repository.BookDTO
}

type bookHandlerSearchCall struct {
	search    model.BookSearch
	searchCtx model.SearchContext
	pageable  model.Pageable
}

type bookHandlerFollowingCall struct {
	search              model.BookSearch
	searchCtx           model.SearchContext
	sorts               []model.Sort
	forceCurrentLibrary bool
}

func (s *bookHandlerBookDtoRepoStub) FindByIDOrNull(ctx context.Context, bookID, userID string) (*repository.BookDTO, error) {
	s.findByIDCalled = true
	return s.findByIDResp, nil
}
func (s *bookHandlerBookDtoRepoStub) FindAll(ctx context.Context, pageable model.Pageable) (*model.Page[repository.BookDTO], error) {
	return nil, nil
}
func (s *bookHandlerBookDtoRepoStub) FindAllWithContext(ctx context.Context, searchCtx model.SearchContext, pageable model.Pageable) (*model.Page[repository.BookDTO], error) {
	return nil, nil
}
func (s *bookHandlerBookDtoRepoStub) FindAllWithSearch(ctx context.Context, search model.BookSearch, searchCtx model.SearchContext, pageable model.Pageable) (*model.Page[repository.BookDTO], error) {
	s.searchCalls = append(s.searchCalls, bookHandlerSearchCall{
		search:    search,
		searchCtx: searchCtx,
		pageable:  pageable,
	})
	var content []repository.BookDTO
	if len(s.searchPages) > 0 {
		index := len(s.searchCalls) - 1
		if index >= len(s.searchPages) {
			index = len(s.searchPages) - 1
		}
		content = s.searchPages[index]
	}
	page := model.NewPage(content, int64(len(content)), pageable)
	return &page, nil
}
func (s *bookHandlerBookDtoRepoStub) FindBySeriesID(ctx context.Context, seriesID, userID string, pageable model.Pageable) (*model.Page[repository.BookDTO], error) {
	return nil, nil
}
func (s *bookHandlerBookDtoRepoStub) FindByReadListID(ctx context.Context, readListID, userID string, pageable model.Pageable) (*model.Page[repository.BookDTO], error) {
	return nil, nil
}
func (s *bookHandlerBookDtoRepoStub) FindPreviousInSeriesOrNull(ctx context.Context, bookID, userID string) (*repository.BookDTO, error) {
	return nil, nil
}
func (s *bookHandlerBookDtoRepoStub) FindNextInSeriesOrNull(ctx context.Context, bookID, userID string) (*repository.BookDTO, error) {
	s.nextCalled = true
	return s.nextResp, nil
}
func (s *bookHandlerBookDtoRepoStub) FindRandomNextOrNull(
	ctx context.Context,
	bookID, userID string,
	search model.BookSearch,
	searchCtx model.SearchContext,
) (*repository.BookDTO, error) {
	s.randomCalled = true
	s.randomSearch = &search
	s.randomCtx = &searchCtx
	return s.randomResp, nil
}
func (s *bookHandlerBookDtoRepoStub) FindAllRandomNextOrNull(
	ctx context.Context,
	bookID string,
	search model.BookSearch,
	searchCtx model.SearchContext,
) (*repository.BookDTO, error) {
	s.allRandomCalled = true
	s.allRandomSearch = &search
	s.allRandomCtx = &searchCtx
	return s.allRandomResp, nil
}
func (s *bookHandlerBookDtoRepoStub) FindFollowingBySearchOrNull(
	ctx context.Context,
	bookID string,
	search model.BookSearch,
	searchCtx model.SearchContext,
	sorts []model.Sort,
	forceCurrentLibrary bool,
) (*repository.BookDTO, error) {
	s.followingCalled = true
	s.followingCall = &bookHandlerFollowingCall{
		search:              search,
		searchCtx:           searchCtx,
		sorts:               sorts,
		forceCurrentLibrary: forceCurrentLibrary,
	}
	return s.followingResp, nil
}
func (s *bookHandlerBookDtoRepoStub) FindAllOnDeck(ctx context.Context, userID string, filterOnLibraryIDs []string, pageable model.Pageable) (*model.Page[repository.BookDTO], error) {
	return nil, nil
}
func (s *bookHandlerBookDtoRepoStub) FindAllDuplicates(ctx context.Context, userID string, pageable model.Pageable) (*model.Page[repository.BookDTO], error) {
	return nil, nil
}

func TestBookHandlerGetNextBookModeRouting(t *testing.T) {
	gin.SetMode(gin.TestMode)

	currentBook := testBookDTO("book-1", "lib-1")
	baseBook := testBookDTO("book-next", "lib-1")
	baseBookPtr := &baseBook

	t.Run("default mode uses series next", func(t *testing.T) {
		stub := &bookHandlerBookDtoRepoStub{nextResp: baseBookPtr}
		h := NewBookHandler(nil, WithBookDtoRepo(stub))

		w, c := newNextBookContext(http.MethodGet, "/api/v1/books/book-1/next", "")

		h.GetNextBook(c)

		assert.Equal(t, http.StatusOK, w.Code)
		assert.True(t, stub.nextCalled)
		assert.False(t, stub.randomCalled)
		assert.Empty(t, stub.searchCalls)
	})

	t.Run("random mode uses random next", func(t *testing.T) {
		stub := &bookHandlerBookDtoRepoStub{
			randomResp: baseBookPtr,
		}
		h := NewBookHandler(nil, WithBookDtoRepo(stub))

		w, c := newNextBookContext(http.MethodGet, "/api/v1/books/book-1/next?mode=random", "")

		h.GetNextBook(c)

		assert.Equal(t, http.StatusOK, w.Code)
		assert.True(t, stub.randomCalled)
		assert.False(t, stub.nextCalled)
		assert.Empty(t, stub.searchCalls)
		assert.NotNil(t, stub.randomSearch)
		assert.True(t, bookConditionHasNotCompleted(stub.randomSearch.BookCondition))
	})

	t.Run("random mode accepts book search payload filters", func(t *testing.T) {
		stub := &bookHandlerBookDtoRepoStub{
			randomResp: baseBookPtr,
		}
		h := NewBookHandler(nil, WithBookDtoRepo(stub))

		w, c := newNextBookContext(http.MethodPost, "/api/v1/books/book-1/next?mode=random", `{
			"condition": {"allOf": [{"tag": {"operator": "is", "value": "reading"}}]}
		}`)

		h.GetNextBook(c)

		assert.Equal(t, http.StatusOK, w.Code)
		assert.True(t, stub.randomCalled)
		assert.NotNil(t, stub.randomSearch)
		assert.True(t, bookConditionHasTag(stub.randomSearch.BookCondition, "reading"))
		assert.True(t, bookConditionHasNotCompleted(stub.randomSearch.BookCondition))
	})

	t.Run("unauthenticated next-book is rejected", func(t *testing.T) {
		stub := &bookHandlerBookDtoRepoStub{
			findByIDResp: &currentBook,
			randomResp:   baseBookPtr,
		}
		h := NewBookHandler(nil, WithBookDtoRepo(stub))

		w, c := newNextBookContext(http.MethodGet, "/api/v1/books/book-1/next?mode=random", "")
		c.Set("user_id", "")

		h.GetNextBook(c)

		assert.Equal(t, http.StatusUnauthorized, w.Code)
		assert.False(t, stub.randomCalled)
		assert.False(t, stub.nextCalled)
		assert.Empty(t, stub.searchCalls)
	})

	t.Run("authenticated all-random applies default not-completed", func(t *testing.T) {
		stub := &bookHandlerBookDtoRepoStub{
			allRandomResp: baseBookPtr,
		}
		h := NewBookHandler(nil, WithBookDtoRepo(stub))

		w, c := newNextBookContext(http.MethodPost, "/api/v1/books/book-1/next?mode=all-random", `{
			"condition": {"anyOf": [{"libraryId": {"operator": "is", "value": "lib-2"}}]}
		}`)

		h.GetNextBook(c)

		assert.Equal(t, http.StatusOK, w.Code)
		assert.True(t, stub.allRandomCalled)
		assert.NotNil(t, stub.allRandomSearch)
		assert.True(t, bookConditionHasNotCompleted(stub.allRandomSearch.BookCondition))
		assert.True(t, bookConditionHasBookIDIsNot(stub.allRandomSearch.BookCondition, "book-1"))
	})

	t.Run("library mode follows search payload and forces current library", func(t *testing.T) {
		stub := &bookHandlerBookDtoRepoStub{
			followingResp: baseBookPtr,
		}
		h := NewBookHandler(nil, WithBookDtoRepo(stub))

		w, c := newNextBookContext(http.MethodPost, "/api/v1/books/book-1/next?mode=library", `{
			"condition": {"allOf": [{"tag": {"operator": "is", "value": "reading"}}]}
		}`)

		h.GetNextBook(c)

		assert.Equal(t, http.StatusOK, w.Code)
		assert.False(t, stub.findByIDCalled)
		assert.True(t, stub.followingCalled)
		assert.NotNil(t, stub.followingCall)
		assert.Equal(t, []model.Sort{
			{Property: "series", Direction: "ASC"},
			{Property: "metadata.numberSort", Direction: "ASC"},
		}, stub.followingCall.sorts)
		assert.True(t, stub.followingCall.forceCurrentLibrary)
		assert.True(t, bookConditionHasTag(stub.followingCall.search.BookCondition, "reading"))
	})

	t.Run("all mode follows all-library search payload", func(t *testing.T) {
		stub := &bookHandlerBookDtoRepoStub{
			followingResp: baseBookPtr,
		}
		h := NewBookHandler(nil, WithBookDtoRepo(stub))

		w, c := newNextBookContext(http.MethodPost, "/api/v1/books/book-1/next?mode=all", `{
			"condition": {"anyOf": [{"libraryId": {"operator": "is", "value": "lib-1"}}, {"libraryId": {"operator": "is", "value": "lib-2"}}]},
			"sort": ["name,desc"]
		}`)

		h.GetNextBook(c)

		assert.Equal(t, http.StatusOK, w.Code)
		assert.False(t, stub.findByIDCalled)
		assert.True(t, stub.followingCalled)
		assert.NotNil(t, stub.followingCall)
		assert.Equal(t, []model.Sort{{Property: "name", Direction: "DESC"}}, stub.followingCall.sorts)
		assert.False(t, stub.followingCall.forceCurrentLibrary)
		assert.True(t, bookConditionHasLibraryID(stub.followingCall.search.BookCondition, "lib-2"))
	})

	t.Run("all random mode filters payload and excludes current book", func(t *testing.T) {
		stub := &bookHandlerBookDtoRepoStub{
			allRandomResp: baseBookPtr,
		}
		h := NewBookHandler(nil, WithBookDtoRepo(stub))

		w, c := newNextBookContext(http.MethodPost, "/api/v1/books/book-1/next?mode=all-random", `{
			"condition": {"anyOf": [{"libraryId": {"operator": "is", "value": "lib-1"}}, {"libraryId": {"operator": "is", "value": "lib-2"}}]},
			"sort": ["name,desc"]
		}`)

		h.GetNextBook(c)

		assert.Equal(t, http.StatusOK, w.Code)
		assert.True(t, stub.allRandomCalled)
		assert.NotNil(t, stub.allRandomSearch)
		assert.Empty(t, stub.searchCalls)
		assert.True(t, bookConditionHasBookIDIsNot(stub.allRandomSearch.BookCondition, "book-1"))
		assert.True(t, bookConditionHasLibraryID(stub.allRandomSearch.BookCondition, "lib-2"))
		assert.True(t, bookConditionHasNotCompleted(stub.allRandomSearch.BookCondition))
	})

	t.Run("invalid mode returns bad request", func(t *testing.T) {
		stub := &bookHandlerBookDtoRepoStub{nextResp: baseBookPtr}
		h := NewBookHandler(nil, WithBookDtoRepo(stub))

		w, c := newNextBookContext(http.MethodGet, "/api/v1/books/book-1/next?mode=unknown", "")

		h.GetNextBook(c)

		assert.Equal(t, http.StatusBadRequest, w.Code)
		assert.False(t, stub.nextCalled)
		assert.False(t, stub.randomCalled)
		assert.Empty(t, stub.searchCalls)

		var body map[string]interface{}
		err := json.Unmarshal(w.Body.Bytes(), &body)
		assert.NoError(t, err)
		assert.Equal(t, invalidNextBookModeMessage, body["message"])
	})
}

func testBookDTO(id, libraryID string) repository.BookDTO {
	return repository.BookDTO{
		ID:          id,
		SeriesID:    "series-1",
		LibraryID:   libraryID,
		Name:        "Book 2",
		Title:       "Book 2",
		Number:      2,
		NumberSort:  2,
		CreatedAt:   "2026-01-01T00:00:00Z",
		UpdatedAt:   "2026-01-01T00:00:00Z",
		MediaStatus: "READY",
	}
}

func newNextBookContext(method, target, body string) (*httptest.ResponseRecorder, *gin.Context) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Set("user_id", "user-1")
	c.Params = gin.Params{{Key: "id", Value: "book-1"}}
	if body == "" {
		c.Request = httptest.NewRequest(method, target, nil)
		return w, c
	}
	c.Request = httptest.NewRequest(method, target, bytes.NewBufferString(body))
	c.Request.Header.Set("Content-Type", "application/json")
	return w, c
}

func bookConditionHasLibraryID(cond model.BookCond, value string) bool {
	switch c := cond.(type) {
	case *model.LibraryIdCondition:
		return c.Operator.Operator == model.OpIs && c.Operator.Value == value
	case *model.BookAllOf:
		return bookConditionsHaveLibraryID(c.Conditions, value)
	case *model.BookAnyOf:
		return bookConditionsHaveLibraryID(c.Conditions, value)
	default:
		return false
	}
}

func bookConditionsHaveLibraryID(conditions []model.BookCond, value string) bool {
	for _, condition := range conditions {
		if bookConditionHasLibraryID(condition, value) {
			return true
		}
	}
	return false
}

func bookConditionHasBookIDIsNot(cond model.BookCond, value string) bool {
	switch c := cond.(type) {
	case *model.BookIdCondition:
		return c.Operator.Operator == model.OpIsNot && c.Operator.Value == value
	case *model.BookAllOf:
		return bookConditionsHaveBookIDIsNot(c.Conditions, value)
	case *model.BookAnyOf:
		return bookConditionsHaveBookIDIsNot(c.Conditions, value)
	default:
		return false
	}
}

func bookConditionsHaveBookIDIsNot(conditions []model.BookCond, value string) bool {
	for _, condition := range conditions {
		if bookConditionHasBookIDIsNot(condition, value) {
			return true
		}
	}
	return false
}

func bookConditionHasNotCompleted(cond model.BookCond) bool {
	switch c := cond.(type) {
	case *model.ReadStatusCondition:
		return c.Operator.Operator == model.OpIsNot && c.Operator.Value == model.ReadStatusRead
	case *model.BookAllOf:
		return bookConditionsHaveNotCompleted(c.Conditions)
	case *model.BookAnyOf:
		return bookConditionsHaveNotCompleted(c.Conditions)
	default:
		return false
	}
}

func bookConditionsHaveNotCompleted(conditions []model.BookCond) bool {
	for _, condition := range conditions {
		if bookConditionHasNotCompleted(condition) {
			return true
		}
	}
	return false
}

func bookConditionHasTag(cond model.BookCond, value string) bool {
	switch c := cond.(type) {
	case *model.TagCondition:
		return c.Operator.Operator == model.OpIs && c.Operator.Value != nil && *c.Operator.Value == value
	case *model.BookAllOf:
		return bookConditionsHaveTag(c.Conditions, value)
	case *model.BookAnyOf:
		return bookConditionsHaveTag(c.Conditions, value)
	default:
		return false
	}
}

func bookConditionsHaveTag(conditions []model.BookCond, value string) bool {
	for _, condition := range conditions {
		if bookConditionHasTag(condition, value) {
			return true
		}
	}
	return false
}
