package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/dto"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type duplicatesBookDtoRepoStub struct {
	*bookHandlerBookDtoRepoStub
	lastUserID   string
	lastPageable model.Pageable
	called       bool
	resp         *model.Page[repository.BookDTO]
	err          error
}

func (s *duplicatesBookDtoRepoStub) FindAllDuplicates(ctx context.Context, userID string, pageable model.Pageable) (*model.Page[repository.BookDTO], error) {
	s.called = true
	s.lastUserID = userID
	s.lastPageable = pageable
	return s.resp, s.err
}

func TestBookHandlerGetDuplicates_UsesDtoRepoAndSortQuery(t *testing.T) {
	gin.SetMode(gin.TestMode)

	repoPage := model.NewPage([]repository.BookDTO{
		{
			ID:       "book-1",
			Name:     "Duplicate",
			FileHash: "hash-1",
		},
	}, 1, model.NewPageable(0, 20, model.Sort{Property: "fileHash", Direction: "ASC"}))

	stub := &duplicatesBookDtoRepoStub{
		bookHandlerBookDtoRepoStub: &bookHandlerBookDtoRepoStub{},
		resp:                       &repoPage,
	}
	h := NewBookHandler(nil, WithBookDtoRepo(stub))

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Set("user_id", "user-1")
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/books/duplicates?page=0&size=20&sort=fileHash,asc", nil)

	h.GetDuplicates(c)

	require.Equal(t, http.StatusOK, w.Code)
	require.True(t, stub.called)
	assert.Equal(t, "user-1", stub.lastUserID)
	require.Len(t, stub.lastPageable.Sort, 1)
	assert.Equal(t, "fileHash", stub.lastPageable.Sort[0].Property)
	assert.Equal(t, "ASC", stub.lastPageable.Sort[0].Direction)

	var resp dto.PageResponse[dto.BookDTO]
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, int64(1), resp.TotalElements)
	assert.Len(t, resp.Content, 1)
	assert.Equal(t, "hash-1", resp.Content[0].FileHash)
}

func TestBookHandlerGetDuplicates_DefaultSortWhenSortQueryMissing(t *testing.T) {
	gin.SetMode(gin.TestMode)

	repoPage := model.NewPage([]repository.BookDTO{}, 0, model.NewPageable(0, 20))
	stub := &duplicatesBookDtoRepoStub{
		bookHandlerBookDtoRepoStub: &bookHandlerBookDtoRepoStub{},
		resp:                       &repoPage,
	}
	h := NewBookHandler(nil, WithBookDtoRepo(stub))

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Set("user_id", "user-1")
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/books/duplicates?page=0&size=20", nil)

	h.GetDuplicates(c)

	require.Equal(t, http.StatusOK, w.Code)
	require.True(t, stub.called)
	require.Len(t, stub.lastPageable.Sort, 2)
	assert.Equal(t, "fileHash", stub.lastPageable.Sort[0].Property)
	assert.Equal(t, "ASC", stub.lastPageable.Sort[0].Direction)
	assert.Equal(t, "numberSort", stub.lastPageable.Sort[1].Property)
	assert.Equal(t, "ASC", stub.lastPageable.Sort[1].Direction)
}
