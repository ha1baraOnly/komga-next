package handler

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
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type purgeErrorsTaskRepoStub struct {
	repository.TaskRepository
	createErr error
	created   []*model.Task
}

func (s *purgeErrorsTaskRepoStub) Create(ctx context.Context, task *model.Task) error {
	if s.createErr != nil {
		return s.createErr
	}
	s.created = append(s.created, task)
	return nil
}

func TestBookHandlerPurgeErrors(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("accepts empty body and creates purge task", func(t *testing.T) {
		taskRepo := &purgeErrorsTaskRepoStub{}
		h := NewBookHandler(nil, WithTaskRepo(taskRepo))

		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/books/purge-errors", nil)
		c.Request.Header.Set("Content-Type", "application/json")

		h.PurgeErrors(c)

		require.Equal(t, http.StatusAccepted, c.Writer.Status())
		require.Len(t, taskRepo.created, 1)

		task := taskRepo.created[0]
		assert.Equal(t, model.TaskTypePurgeErrorBooks, task.Type)
		assert.Equal(t, model.TaskPriorityHighValue, task.Priority)
		assert.Equal(t, model.TaskStatusPending, task.Status)
		assert.Equal(t, true, task.Data["deleteFiles"])
		_, hasLibraryIDs := task.Data["libraryIds"]
		assert.True(t, hasLibraryIDs)
		assert.Nil(t, task.Data["libraryIds"])
	})

	t.Run("binds library ids and stores task data", func(t *testing.T) {
		taskRepo := &purgeErrorsTaskRepoStub{}
		h := NewBookHandler(nil, WithTaskRepo(taskRepo))

		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(
			http.MethodPost,
			"/api/v1/books/purge-errors",
			strings.NewReader(`{"libraryIds":["lib-a","lib-b"]}`),
		)
		c.Request.Header.Set("Content-Type", "application/json")

		h.PurgeErrors(c)

		require.Equal(t, http.StatusAccepted, c.Writer.Status())
		require.Len(t, taskRepo.created, 1)

		libraryIDs, ok := taskRepo.created[0].Data["libraryIds"].([]string)
		require.True(t, ok)
		assert.Equal(t, []string{"lib-a", "lib-b"}, libraryIDs)
	})

	t.Run("returns bad request for invalid json", func(t *testing.T) {
		taskRepo := &purgeErrorsTaskRepoStub{}
		h := NewBookHandler(nil, WithTaskRepo(taskRepo))

		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(
			http.MethodPost,
			"/api/v1/books/purge-errors",
			strings.NewReader(`{"libraryIds":[`),
		)
		c.Request.Header.Set("Content-Type", "application/json")

		h.PurgeErrors(c)

		assert.Equal(t, http.StatusBadRequest, w.Code)
		assert.Empty(t, taskRepo.created)
	})

	t.Run("returns internal server error when task repository is missing", func(t *testing.T) {
		h := NewBookHandler(nil)

		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/books/purge-errors", strings.NewReader(`{}`))
		c.Request.Header.Set("Content-Type", "application/json")

		h.PurgeErrors(c)

		assert.Equal(t, http.StatusInternalServerError, w.Code)
	})

	t.Run("returns internal server error when task create fails", func(t *testing.T) {
		taskRepo := &purgeErrorsTaskRepoStub{createErr: errors.New("db unavailable")}
		h := NewBookHandler(nil, WithTaskRepo(taskRepo))

		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/books/purge-errors", strings.NewReader(`{}`))
		c.Request.Header.Set("Content-Type", "application/json")

		h.PurgeErrors(c)

		assert.Equal(t, http.StatusInternalServerError, w.Code)
	})
}
