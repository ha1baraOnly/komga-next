package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/app/events"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

type readerProgressRepositoryStub struct {
	*MockReadProgressRepository
	find        func(context.Context, string, string) (*model.ReadProgressState, error)
	conditional func(context.Context, *model.ReadProgress, int64, string, string) (*model.ReadProgressWriteResult, error)
	progression func(context.Context, *model.ReadProgress) (bool, error)
	invalidate  func(context.Context, string, string) error
	completed   func(context.Context, *model.ReadProgress) (bool, error)
}

func (r *readerProgressRepositoryStub) FindState(ctx context.Context, bookID, userID string) (*model.ReadProgressState, error) {
	return r.find(ctx, bookID, userID)
}

func (r *readerProgressRepositoryStub) UpsertConditional(ctx context.Context, p *model.ReadProgress, base int64, operationID, payloadHash string) (*model.ReadProgressWriteResult, error) {
	return r.conditional(ctx, p, base, operationID, payloadHash)
}

func (r *readerProgressRepositoryStub) UpsertProgressionIfNewer(ctx context.Context, p *model.ReadProgress) (bool, error) {
	return r.progression(ctx, p)
}

func (r *readerProgressRepositoryStub) Invalidate(ctx context.Context, bookID, userID string) error {
	return r.invalidate(ctx, bookID, userID)
}

func (r *readerProgressRepositoryStub) UpsertCompleted(ctx context.Context, progress *model.ReadProgress) (bool, error) {
	return r.completed(ctx, progress)
}

func TestReaderProgressService_ConditionalEventsAndMetadata(t *testing.T) {
	for _, tc := range []struct {
		name    string
		applied bool
		err     error
	}{
		{name: "applied", applied: true}, {name: "replay"},
		{name: "conflict", err: model.ErrProgressConflict}, {name: "storage failure", err: errors.New("storage unavailable")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			modified := time.Date(2099, 1, 1, 8, 0, 0, 0, time.FixedZone("device", 8*60*60))
			base := int64(3)
			media := new(MockMediaRepository)
			media.On("FindByBookID", mock.Anything, "book").Return(&model.Media{Status: model.MediaStatusReady, PageCount: 10}, nil).Once()
			repo := &readerProgressRepositoryStub{conditional: func(_ context.Context, p *model.ReadProgress, revision int64, operation, hash string) (*model.ReadProgressWriteResult, error) {
				require.Equal(t, base, revision)
				require.Equal(t, "operation", operation)
				require.Len(t, hash, 64)
				require.True(t, p.Completed)
				require.True(t, p.ReadDate.Equal(modified))
				require.Equal(t, time.UTC, p.ReadDate.Location())
				require.True(t, p.UpdatedAt.Before(modified))
				require.Equal(t, "device", p.DeviceID)
				require.Equal(t, "Device name", p.DeviceName)
				return &model.ReadProgressWriteResult{Revision: 4, Applied: tc.applied}, tc.err
			}}
			bus := events.NewEventBus(&events.EventBusConfig{WorkerPoolSize: 1, QueueSize: 4})
			defer bus.Stop()
			updates := make(chan string, 3)
			bus.Subscribe(model.DomainEventReadProgressChanged, func(_ context.Context, event model.DomainEvent) {
				updates <- event.Payload["bookId"].(string)
			})
			svc := NewReadProgressServiceWithEventBus(repo, nil, media, bus).(ReaderProgressService)
			_, err := svc.MarkReaderProgress(context.Background(), "book", "user", model.ReadProgressUpdate{
				Page: 10, Modified: &modified, Device: &model.R2Device{ID: "device", Name: "Device name"}, BaseRevision: &base, OperationID: "operation",
			})
			require.ErrorIs(t, err, tc.err)
			bus.Publish(context.Background(), model.ReadProgressChangedEvent(&model.ReadProgress{BookID: "barrier"}))
			if tc.applied && tc.err == nil {
				require.Equal(t, "book", <-updates)
			}
			require.Equal(t, "barrier", <-updates, "replays/conflicts/errors publish no success event")
			media.AssertExpectations(t)
		})
	}
}

func TestReaderProgressService_StableReceiptAcrossAuditAndMediaChanges(t *testing.T) {
	modified := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	base := int64(0)
	media := new(MockMediaRepository)
	media.On("FindByBookID", mock.Anything, "book").Return(&model.Media{Status: model.MediaStatusReady, PageCount: 10}, nil).Once()
	media.On("FindByBookID", mock.Anything, "book").Return(&model.Media{Status: model.MediaStatusReady, PageCount: 5}, nil).Once()
	var hashes []string
	var completed []bool
	repo := &readerProgressRepositoryStub{conditional: func(_ context.Context, p *model.ReadProgress, _ int64, _, hash string) (*model.ReadProgressWriteResult, error) {
		hashes = append(hashes, hash)
		completed = append(completed, p.Completed)
		return &model.ReadProgressWriteResult{Revision: 1, Applied: len(hashes) == 1}, nil
	}}
	svc := NewReadProgressService(repo, nil, media).(ReaderProgressService)
	update := model.ReadProgressUpdate{Page: 9, Modified: &modified, BaseRevision: &base, OperationID: "stable"}
	_, err := svc.MarkReaderProgress(context.Background(), "book", "user", update)
	require.NoError(t, err)
	zoneModified := modified.In(time.FixedZone("same instant", -5*60*60))
	update.Modified = &zoneModified
	_, err = svc.MarkReaderProgress(context.Background(), "book", "user", update)
	require.NoError(t, err)
	require.Equal(t, []bool{false, true}, completed)
	require.Equal(t, hashes[0], hashes[1], "audit times and automatic completion must not alter the client receipt")
}

func TestReaderProgressService_LegacyReadiumConflictAndCapability(t *testing.T) {
	repo := &readerProgressRepositoryStub{progression: func(_ context.Context, p *model.ReadProgress) (bool, error) {
		require.Equal(t, "phone", p.DeviceID)
		return false, nil
	}}
	svc := NewReadProgressService(repo, nil, nil).(ReaderProgressService)
	_, err := svc.MarkReaderProgress(context.Background(), "book", "user", model.ReadProgressUpdate{Page: 2, Device: &model.R2Device{ID: "phone"}})
	require.ErrorIs(t, err, model.ErrProgressConflict)
	unsupported := NewReadProgressService(new(MockReadProgressRepository), nil, nil).(ReaderProgressService)
	_, err = unsupported.GetProgressState(context.Background(), "book", "user")
	require.ErrorIs(t, err, model.ErrProgressVersionUnavailable)
	_, err = unsupported.MarkReaderProgress(context.Background(), "book", "user", model.ReadProgressUpdate{})
	require.ErrorIs(t, err, model.ErrProgressVersionUnavailable)
}

func TestReadProgressService_UnreadIncludesAbsentRows(t *testing.T) {
	books := new(MockBookRepository)
	books.On("FindAllBySeriesID", mock.Anything, "series").Return([]*model.Book{{ID: "saved"}, {ID: "pending-first"}}, nil).Once()
	repo := new(MockReadProgressRepository)
	repo.On("FindBySeriesIDAndUserID", mock.Anything, "series", "user").Return([]*model.ReadProgress{{BookID: "saved", UserID: "user"}}, nil).Once()
	repo.On("Delete", mock.Anything, "saved", "user").Return(nil).Once()
	repo.On("Delete", mock.Anything, "pending-first", "user").Return(nil).Once()
	svc := NewReadProgressService(repo, books, nil)
	require.NoError(t, svc.MarkSeriesAsUnread(context.Background(), "series", "user"))
	books.AssertExpectations(t)
	repo.AssertExpectations(t)
}

func TestReadProgressService_CompletedSkipInvalidatesReaders(t *testing.T) {
	books := new(MockBookRepository)
	books.On("FindAllBySeriesID", mock.Anything, "series").Return([]*model.Book{{ID: "completed"}}, nil).Once()
	legacy := new(MockReadProgressRepository)
	legacy.On("FindByBookIDsAndUserID", mock.Anything, []string{"completed"}, "user").Return([]*model.ReadProgress{{BookID: "completed", Completed: true}}, nil).Once()
	media := new(MockMediaRepository)
	media.On("FindAllByBookIDs", mock.Anything, []string{"completed"}).Return([]*model.Media{}, nil).Once()
	completions := 0
	repo := &readerProgressRepositoryStub{MockReadProgressRepository: legacy, completed: func(_ context.Context, progress *model.ReadProgress) (bool, error) {
		require.Equal(t, "completed", progress.BookID)
		require.Equal(t, "user", progress.UserID)
		require.True(t, progress.Completed)
		completions++
		return false, nil
	}}
	svc := NewReadProgressService(repo, books, media)
	require.NoError(t, svc.MarkSeriesAsRead(context.Background(), "series", "user"))
	require.Equal(t, 1, completions)
	legacy.AssertExpectations(t)
	books.AssertExpectations(t)
	media.AssertExpectations(t)
}

func TestReaderProgressService_CompletionPublishesOnlyChangedPayload(t *testing.T) {
	for _, tc := range []struct {
		name    string
		applied bool
		err     error
	}{
		{name: "new completion", applied: true}, {name: "completed barrier"},
		{name: "failed write", applied: true, err: errors.New("commit outcome unknown")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &readerProgressRepositoryStub{completed: func(_ context.Context, progress *model.ReadProgress) (bool, error) {
				require.True(t, progress.Completed)
				require.Equal(t, 1, progress.Page)
				return tc.applied, tc.err
			}}
			bus := events.NewEventBus(&events.EventBusConfig{WorkerPoolSize: 1, QueueSize: 4})
			defer bus.Stop()
			updates := make(chan string, 3)
			bus.Subscribe(model.DomainEventReadProgressChanged, func(_ context.Context, event model.DomainEvent) {
				updates <- event.Payload["bookId"].(string)
			})
			svc := NewReadProgressServiceWithEventBus(repo, nil, nil, bus).(CompletedProgressService)
			applied, err := svc.MarkCompletedProgress(context.Background(), "book", "user", 1)
			require.ErrorIs(t, err, tc.err)
			require.Equal(t, tc.applied && tc.err == nil, applied)
			bus.Publish(context.Background(), model.ReadProgressChangedEvent(&model.ReadProgress{BookID: "barrier"}))
			if applied {
				require.Equal(t, "book", <-updates)
			}
			require.Equal(t, "barrier", <-updates)
		})
	}
	unsupported := NewReadProgressService(new(MockReadProgressRepository), nil, nil).(CompletedProgressService)
	_, err := unsupported.MarkCompletedProgress(context.Background(), "book", "user", 1)
	require.ErrorIs(t, err, model.ErrProgressVersionUnavailable)
}
