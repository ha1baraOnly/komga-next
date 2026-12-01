package service

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSeriesService_ScanEnqueuesDatabaseSeriesScope(t *testing.T) {
	ctx := context.Background()
	seriesRepo := new(MockSeriesRepository)
	seriesRepo.On("FindByID", ctx, "requested-id").Return(&model.Series{
		ID: "stored-id", LibraryID: "stored-library",
	}, nil).Once()
	taskRepo := &recordingTaskRepo{}
	svc := NewSeriesServiceWithTaskRepo(seriesRepo, nil, nil, taskRepo)

	require.NoError(t, svc.Scan(ctx, "requested-id"))
	require.Len(t, taskRepo.created, 1)
	task := taskRepo.created[0]
	assert.Equal(t, model.TaskTypeScanSeries, task.Type)
	assert.Equal(t, "SCAN_SERIES_stored-id", task.UniqueID)
	assert.Equal(t, model.TaskPriorityHighestValue, task.Priority)
	assert.Equal(t, model.TaskStatusPending, task.Status)
	assert.Equal(t, model.JsonMap{"seriesId": "stored-id", "libraryId": "stored-library"}, task.Data)
	seriesRepo.AssertExpectations(t)
}

func TestSeriesService_ScanErrors(t *testing.T) {
	lookupErr := errors.New("series database unavailable")
	queueErr := errors.New("task database unavailable")
	tests := []struct {
		name          string
		series        *model.Series
		lookupErr     error
		queueErr      error
		noSeriesRepo  bool
		noTaskRepo    bool
		wantErr       error
		wantQueueCall bool
	}{
		{name: "not found", lookupErr: model.ErrSeriesNotFound, wantErr: model.ErrSeriesNotFound},
		{name: "wrapped not found", lookupErr: fmt.Errorf("load series: %w", model.ErrSeriesNotFound), wantErr: model.ErrSeriesNotFound},
		{name: "nil series", wantErr: model.ErrSeriesNotFound},
		{name: "lookup failure", lookupErr: lookupErr, wantErr: lookupErr},
		{name: "missing series repository", noSeriesRepo: true},
		{name: "missing task repository", series: &model.Series{ID: "series", LibraryID: "library"}, noTaskRepo: true},
		{name: "queue failure", series: &model.Series{ID: "series", LibraryID: "library"}, queueErr: queueErr, wantErr: queueErr, wantQueueCall: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			seriesRepo := new(MockSeriesRepository)
			taskRepo := &recordingTaskRepo{createFn: func(*model.Task) error { return tt.queueErr }}
			svc := &SeriesServiceImpl{seriesRepo: seriesRepo, taskRepo: taskRepo}
			if tt.noSeriesRepo {
				svc.seriesRepo = nil
			} else {
				seriesRepo.On("FindByID", ctx, "series").Return(tt.series, tt.lookupErr).Once()
			}
			if tt.noTaskRepo {
				svc.taskRepo = nil
			}

			err := svc.Scan(ctx, "series")
			require.Error(t, err)
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
			}
			if tt.wantQueueCall {
				require.Len(t, taskRepo.created, 1)
			} else {
				assert.Empty(t, taskRepo.created)
			}
			seriesRepo.AssertExpectations(t)
		})
	}
}
