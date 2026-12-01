package task

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type softDeletedTrashServiceStub struct {
	*baseLibraryServiceStub
	softDeletedCalls []string
	softDeletedErr   error
}

func (s *softDeletedTrashServiceStub) EmptySoftDeletedTrashAction(ctx context.Context, libraryID string) error {
	s.softDeletedCalls = append(s.softDeletedCalls, libraryID)
	return s.softDeletedErr
}

func TestHandleEmptyTrashModeDispatch(t *testing.T) {
	for _, tc := range []struct {
		name       string
		data       string
		limited    bool
		serviceErr error
	}{
		{name: "legacy task", data: `{"libraryId":"library"}`},
		{name: "explicit full audit", data: `{"libraryId":"library","onlySoftDeleted":false}`},
		{name: "daily limited cleanup", data: `{"libraryId":"library","onlySoftDeleted":true}`, limited: true},
		{name: "full audit error", data: `{"libraryId":"library","onlySoftDeleted":false}`, serviceErr: errors.New("full audit failed")},
		{name: "limited cleanup error", data: `{"libraryId":"library","onlySoftDeleted":true}`, limited: true, serviceErr: errors.New("limited cleanup failed")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			libraryService := &softDeletedTrashServiceStub{
				baseLibraryServiceStub: &baseLibraryServiceStub{emptyTrashErr: tc.serviceErr},
				softDeletedErr:         tc.serviceErr,
			}
			handler := &Handler{libraryService: libraryService}
			task := &model.Task{Type: model.TaskTypeEmptyTrash}
			require.NoError(t, json.Unmarshal([]byte(tc.data), &task.Data))

			err := handler.Handle(context.Background(), task)

			require.ErrorIs(t, err, tc.serviceErr)
			if tc.limited {
				assert.Equal(t, []string{"library"}, libraryService.softDeletedCalls)
				assert.Empty(t, libraryService.emptyTrashCalls)
			} else {
				assert.Equal(t, []string{"library"}, libraryService.emptyTrashCalls)
				assert.Empty(t, libraryService.softDeletedCalls)
			}
		})
	}
}

func TestHandleEmptyTrashRejectsMalformedModeWithoutServiceCalls(t *testing.T) {
	for _, value := range []string{`null`, `"true"`, `"false"`, `0`, `1`, `[]`, `{}`} {
		t.Run(value, func(t *testing.T) {
			libraryService := &softDeletedTrashServiceStub{baseLibraryServiceStub: &baseLibraryServiceStub{}}
			handler := &Handler{libraryService: libraryService}
			task := &model.Task{Type: model.TaskTypeEmptyTrash}
			require.NoError(t, json.Unmarshal([]byte(`{"libraryId":"library","onlySoftDeleted":`+value+`}`), &task.Data))

			err := handler.Handle(context.Background(), task)

			require.ErrorContains(t, err, "onlySoftDeleted")
			assert.Empty(t, libraryService.softDeletedCalls)
			assert.Empty(t, libraryService.emptyTrashCalls)
		})
	}
}

func TestHandleEmptyTrashLimitedModeRequiresExtension(t *testing.T) {
	for _, name := range []string{"missing extension", "nil service"} {
		t.Run(name, func(t *testing.T) {
			base := &baseLibraryServiceStub{}
			var libraryService service.LibraryService
			if name == "missing extension" {
				libraryService = base
			}
			handler := &Handler{libraryService: libraryService}

			err := handler.Handle(context.Background(), &model.Task{
				Type: model.TaskTypeEmptyTrash,
				Data: model.JsonMap{"libraryId": "library", "onlySoftDeleted": true},
			})

			require.Error(t, err)
			assert.Empty(t, base.emptyTrashCalls, "limited cleanup must never fall back to a full audit")
		})
	}
}
