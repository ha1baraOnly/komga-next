package service

import (
	"context"
	"testing"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stubLibraryRepository struct {
	library *model.Library
	err     error
}

func (r *stubLibraryRepository) Upsert(ctx context.Context, library *model.Library) error {
	return nil
}

func (r *stubLibraryRepository) Delete(ctx context.Context, id string) error {
	return nil
}

func (r *stubLibraryRepository) FindByID(ctx context.Context, id string) (*model.Library, error) {
	if r.err != nil {
		return nil, r.err
	}
	if r.library == nil {
		return nil, model.ErrLibraryNotFound
	}
	return r.library, nil
}

func (r *stubLibraryRepository) FindByName(ctx context.Context, name string) (*model.Library, error) {
	return nil, nil
}

func (r *stubLibraryRepository) FindAll(ctx context.Context) ([]*model.Library, error) {
	return []*model.Library{}, nil
}

func (r *stubLibraryRepository) FindAllByIDs(ctx context.Context, ids []string) ([]*model.Library, error) {
	return []*model.Library{}, nil
}

func (r *stubLibraryRepository) ExistsByName(ctx context.Context, name string) (bool, error) {
	return false, nil
}

func (r *stubLibraryRepository) Count(ctx context.Context) (int64, error) {
	return 0, nil
}

func (r *stubLibraryRepository) DeleteAll(ctx context.Context) error {
	return nil
}

type stubSeriesMetadataRefresher struct {
	calls []string
	errBy map[string]error
}

func (r *stubSeriesMetadataRefresher) RefreshMetadata(ctx context.Context, seriesID string) error {
	r.calls = append(r.calls, seriesID)
	if r.errBy != nil {
		if err, ok := r.errBy[seriesID]; ok {
			return err
		}
	}
	return nil
}

func TestLibraryService_EmptyTrashAction_RefreshesAffectedSeriesDeduped(t *testing.T) {
	ctx := context.Background()
	libraryID := "lib-1"

	mockBookRepo := new(MockBookRepository)
	softDeletedBooks := []*model.Book{
		{ID: "book-1", SeriesID: "series-b"},
		{ID: "book-2", SeriesID: "series-a"},
		{ID: "book-3", SeriesID: "series-b"},
	}
	bookIDs := []string{"book-1", "book-2", "book-3"}

	mockBookRepo.On("FindAllSoftDeletedByLibraryID", ctx, libraryID).Return(softDeletedBooks, nil).Once()
	mockBookRepo.On("FindAllByIDs", ctx, bookIDs).Return(softDeletedBooks, nil).Once()
	mockBookRepo.On("DeleteByIDs", ctx, bookIDs).Return(nil).Once()

	refresher := &stubSeriesMetadataRefresher{}
	service := &LibraryServiceImpl{
		libraryRepo:      &stubLibraryRepository{library: &model.Library{ID: libraryID}},
		bookRepo:         mockBookRepo,
		seriesRefresher:  refresher,
		seriesRepo:       nil,
		mediaRepo:        nil,
		bookMetadataRepo: nil,
	}

	err := service.EmptyTrashAction(ctx, libraryID)
	require.NoError(t, err)
	assert.Equal(t, []string{"series-a", "series-b"}, refresher.calls)
	mockBookRepo.AssertExpectations(t)
}

func TestLibraryService_EmptyTrashAction_SkipsDeletedSeriesOnFinalRefresh(t *testing.T) {
	ctx := context.Background()
	libraryID := "lib-1"

	mockBookRepo := new(MockBookRepository)
	softDeletedBooks := []*model.Book{
		{ID: "book-1", SeriesID: "series-a"},
		{ID: "book-2", SeriesID: "series-b"},
	}
	bookIDs := []string{"book-1", "book-2"}

	mockBookRepo.On("FindAllSoftDeletedByLibraryID", ctx, libraryID).Return(softDeletedBooks, nil).Once()
	mockBookRepo.On("FindAllByIDs", ctx, bookIDs).Return(softDeletedBooks, nil).Once()
	mockBookRepo.On("DeleteByIDs", ctx, bookIDs).Return(nil).Once()

	refresher := &stubSeriesMetadataRefresher{
		errBy: map[string]error{
			"series-a": model.ErrSeriesNotFound,
		},
	}
	service := &LibraryServiceImpl{
		libraryRepo:     &stubLibraryRepository{library: &model.Library{ID: libraryID}},
		bookRepo:        mockBookRepo,
		seriesRefresher: refresher,
	}

	err := service.EmptyTrashAction(ctx, libraryID)
	require.NoError(t, err)
	assert.Equal(t, []string{"series-a", "series-b"}, refresher.calls)
	mockBookRepo.AssertExpectations(t)
}

func TestLibraryService_EmptyTrashAction_SkipsSeriesWithInFlightFileDeletion(t *testing.T) {
	ctx := context.Background()
	libraryID := "lib-1"

	mockBookRepo := new(MockBookRepository)
	mockSeriesRepo := new(MockSeriesRepository)

	// No soft-deleted books eligible (PENDING/FAILED already filtered by repo).
	mockBookRepo.On("FindAllSoftDeletedByLibraryID", ctx, libraryID).Return([]*model.Book{}, nil).Once()

	// Soft-deleted series: one in-flight DELETE_SERIES, one ready to hard-delete.
	mockSeriesRepo.On("FindAllSoftDeletedByLibraryID", ctx, libraryID).Return([]*model.Series{
		{ID: "series-pending"},
		{ID: "series-ready"},
	}, nil).Once()
	mockBookRepo.On("HasInFlightFileDeletionBySeriesID", ctx, "series-pending").Return(true, nil).Once()
	mockBookRepo.On("HasInFlightFileDeletionBySeriesID", ctx, "series-ready").Return(false, nil).Once()

	// Only ready series is hard-deleted. FindAllIDsBySeriesID still works for DELETE_SERIES
	// because SoftDeleteBySeriesID only soft-marks rows (does not hard-delete).
	mockBookRepo.On("FindAllIDsBySeriesID", ctx, "series-ready").Return([]string{}, nil).Once()
	mockSeriesRepo.On("FindAllByIDs", ctx, []string{"series-ready"}).Return([]*model.Series{
		{ID: "series-ready"},
	}, nil).Once()
	mockSeriesRepo.On("DeleteByIDs", ctx, []string{"series-ready"}).Return(nil).Once()

	// cleanupMissingFileBooks path: mediaRepo nil skips further work.
	// cleanupEmptySeries still runs when seriesRepo+bookRepo are set.
	mockSeriesRepo.On("FindAllByLibraryIDNoPaging", ctx, libraryID).Return([]*model.Series{}, nil).Once()

	service := &LibraryServiceImpl{
		libraryRepo: &stubLibraryRepository{library: &model.Library{ID: libraryID}},
		bookRepo:    mockBookRepo,
		seriesRepo:  mockSeriesRepo,
		mediaRepo:   nil,
	}

	err := service.EmptyTrashAction(ctx, libraryID)
	require.NoError(t, err)
	mockBookRepo.AssertExpectations(t)
	mockSeriesRepo.AssertExpectations(t)
	// series-pending must never be hard-deleted while books are in-flight.
	mockSeriesRepo.AssertNotCalled(t, "DeleteByIDs", ctx, []string{"series-pending"})
	mockBookRepo.AssertNotCalled(t, "FindAllIDsBySeriesID", ctx, "series-pending")
}
