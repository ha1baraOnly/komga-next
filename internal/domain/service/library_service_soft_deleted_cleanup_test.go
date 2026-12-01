package service

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func runSoftDeletedTrash(t *testing.T, svc LibraryService, ctx context.Context, libraryID string) error {
	t.Helper()
	limited, ok := svc.(LibrarySoftDeletedTrashService)
	require.True(t, ok, "library service must support limited cleanup")
	return limited.EmptySoftDeletedTrashAction(ctx, libraryID)
}

func TestLibraryService_EmptySoftDeletedTrashAction_UnreadableRoot(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("permission fixture requires a non-root user")
	}
	ctx := context.Background()
	root := t.TempDir()
	activePath := filepath.Join(root, "active.cbz")
	deletedPath := filepath.Join(root, "deleted.cbz")
	emptySeriesPath := filepath.Join(root, "active-empty-series")
	require.NoError(t, os.WriteFile(activePath, []byte("active fixture"), 0600))
	require.NoError(t, os.WriteFile(deletedPath, []byte("deleted fixture"), 0600))
	require.NoError(t, os.Mkdir(emptySeriesPath, 0700))
	t.Cleanup(func() { assert.NoError(t, os.Chmod(root, 0700)) })
	require.NoError(t, os.Chmod(root, 0000))
	_, err := os.ReadDir(root)
	require.ErrorIs(t, err, os.ErrPermission, "fixture must prove the media root cannot be traversed")

	deletedAt := time.Now()
	deletedBooks := []*model.Book{
		{ID: "deleted-1", SeriesID: "series-active", URL: deletedPath, DeletedDate: &deletedAt},
		{ID: "deleted-2", SeriesID: "series-active", DeletedDate: &deletedAt, FileDeleteStatus: model.BookFileDeleteStatusCompleted},
		{ID: "deleted-3", SeriesID: "series-deleted", DeletedDate: &deletedAt},
	}
	bookIDs := []string{"deleted-1", "deleted-2", "deleted-3"}
	books := new(MockBookRepository)
	series := new(MockSeriesRepository)
	media := new(MockMediaRepository)
	metadata := new(MockBookMetadataRepository)
	thumbnails := new(missingCleanupThumbnailRepository)
	progress := new(MockReadProgressRepository)
	seriesMetadata := new(MockSeriesMetadataRepository)
	books.On("FindAllSoftDeletedByLibraryID", ctx, "library").Return(deletedBooks, nil).Once()
	books.On("FindAllByIDs", ctx, bookIDs).Return(deletedBooks, nil).Once()
	books.On("DeleteByIDs", ctx, bookIDs).Return(nil).Once()
	media.On("DeleteByBookIDs", ctx, bookIDs).Return(nil).Once()
	metadata.On("DeleteByBookIDs", ctx, bookIDs).Return(nil).Once()
	thumbnails.On("DeleteByBookIDs", ctx, bookIDs).Return(nil).Once()
	progress.On("DeleteByBookIDs", ctx, bookIDs).Return(nil).Once()
	for _, seriesID := range []string{"series-active", "series-deleted"} {
		series.On("SyncBookCount", ctx, seriesID).Return(nil).Once()
	}
	deletedSeries := []*model.Series{{ID: "series-deleted", DeletedDate: &deletedAt}}
	series.On("FindAllSoftDeletedByLibraryID", ctx, "library").Return(deletedSeries, nil).Once()
	books.On("HasInFlightFileDeletionBySeriesID", ctx, "series-deleted").Return(false, nil).Once()
	series.On("FindAllByIDs", ctx, []string{"series-deleted"}).Return(deletedSeries, nil).Once()
	books.On("FindAllIDsBySeriesID", ctx, "series-deleted").Return([]string{}, nil).Once()
	seriesMetadata.On("DeleteBySeriesIDs", ctx, []string{"series-deleted"}).Return(nil).Once()
	series.On("DeleteByIDs", ctx, []string{"series-deleted"}).Return(nil).Once()
	books.On("FindAllByLibraryIDNoPaging", ctx, "library").Return([]*model.Book{{ID: "active", URL: activePath}}, nil).Maybe()
	series.On("FindAllByLibraryIDNoPaging", ctx, "library").Return([]*model.Series{{ID: "active-empty", URL: emptySeriesPath}}, nil).Maybe()
	books.On("GetSeriesBookCounts", ctx, mock.Anything).Return(map[string]int{}, nil).Maybe()
	refresher := &stubSeriesMetadataRefresher{errBy: map[string]error{"series-deleted": model.ErrSeriesNotFound}}
	svc := &LibraryServiceImpl{
		libraryRepo:        &stubLibraryRepository{library: &model.Library{ID: "library", Root: root}},
		bookRepo:           books,
		seriesRepo:         series,
		mediaRepo:          media,
		bookMetadataRepo:   metadata,
		thumbnailBookRepo:  thumbnails,
		readProgressRepo:   progress,
		seriesMetadataRepo: seriesMetadata,
		seriesRefresher:    refresher,
	}

	require.NoError(t, runSoftDeletedTrash(t, svc, ctx, "library"))

	for _, repo := range []*mock.Mock{&books.Mock, &series.Mock, &media.Mock, &metadata.Mock, &thumbnails.Mock, &progress.Mock, &seriesMetadata.Mock} {
		repo.AssertExpectations(t)
	}
	seriesMetadata.AssertNumberOfCalls(t, "FindBySeriesID", 0)
	seriesMetadata.AssertNumberOfCalls(t, "Upsert", 0)
	books.AssertNumberOfCalls(t, "FindAllByLibraryIDNoPaging", 0)
	series.AssertNumberOfCalls(t, "FindAllByLibraryIDNoPaging", 0)
	books.AssertNumberOfCalls(t, "GetSeriesBookCounts", 0)
	media.AssertNumberOfCalls(t, "UpsertBatch", 0)
	assert.Equal(t, []string{"series-active", "series-deleted"}, refresher.calls)
	require.NoError(t, os.Chmod(root, 0700))
	activeBytes, err := os.ReadFile(activePath)
	require.NoError(t, err)
	assert.Equal(t, "active fixture", string(activeBytes))
	deletedBytes, err := os.ReadFile(deletedPath)
	require.NoError(t, err)
	assert.Equal(t, "deleted fixture", string(deletedBytes), "trash cleanup does not request physical file deletion")
	assert.DirExists(t, emptySeriesPath)
}

func TestLibraryService_EmptySoftDeletedTrashAction_PreservesInFlightSeries(t *testing.T) {
	ctx := context.Background()
	books := new(MockBookRepository)
	series := new(MockSeriesRepository)
	books.On("FindAllSoftDeletedByLibraryID", ctx, "library").Return([]*model.Book{}, nil).Once()
	series.On("FindAllSoftDeletedByLibraryID", ctx, "library").Return([]*model.Series{
		{ID: "series-pending"}, {ID: "series-failed"}, {ID: "series-completed"},
	}, nil).Once()
	books.On("HasInFlightFileDeletionBySeriesID", ctx, "series-pending").Return(true, nil).Once()
	books.On("HasInFlightFileDeletionBySeriesID", ctx, "series-failed").Return(true, nil).Once()
	books.On("HasInFlightFileDeletionBySeriesID", ctx, "series-completed").Return(false, nil).Once()
	series.On("FindAllByIDs", ctx, []string{"series-completed"}).Return([]*model.Series{{ID: "series-completed"}}, nil).Once()
	books.On("FindAllIDsBySeriesID", ctx, "series-completed").Return([]string{}, nil).Once()
	series.On("DeleteByIDs", ctx, []string{"series-completed"}).Return(nil).Once()
	svc := &LibraryServiceImpl{
		libraryRepo: &stubLibraryRepository{library: &model.Library{ID: "library", Root: filepath.Join(t.TempDir(), "missing-root")}},
		bookRepo:    books,
		seriesRepo:  series,
		mediaRepo:   new(MockMediaRepository),
	}

	require.NoError(t, runSoftDeletedTrash(t, svc, ctx, "library"))

	books.AssertExpectations(t)
	series.AssertExpectations(t)
	books.AssertNumberOfCalls(t, "FindAllByLibraryIDNoPaging", 0)
	series.AssertNumberOfCalls(t, "FindAllByLibraryIDNoPaging", 0)
	books.AssertNumberOfCalls(t, "GetSeriesBookCounts", 0)
	books.AssertNumberOfCalls(t, "DeleteByIDs", 0)
	books.AssertNotCalled(t, "FindAllIDsBySeriesID", ctx, "series-pending")
	books.AssertNotCalled(t, "FindAllIDsBySeriesID", ctx, "series-failed")
}

func TestLibraryService_EmptySoftDeletedTrashAction_PropagatesErrors(t *testing.T) {
	ctx := context.Background()
	for _, stage := range []string{"library", "books", "series", "deletion guard", "refresh"} {
		t.Run(stage, func(t *testing.T) {
			wantErr := errors.New(stage + " failed")
			library := &stubLibraryRepository{library: &model.Library{ID: "library"}}
			books := new(MockBookRepository)
			series := new(MockSeriesRepository)
			refresher := &stubSeriesMetadataRefresher{}
			svc := &LibraryServiceImpl{libraryRepo: library, bookRepo: books, seriesRepo: series, seriesRefresher: refresher}
			switch stage {
			case "library":
				library.err = wantErr
			case "books":
				books.On("FindAllSoftDeletedByLibraryID", ctx, "library").Return([]*model.Book(nil), wantErr).Once()
			case "series":
				books.On("FindAllSoftDeletedByLibraryID", ctx, "library").Return([]*model.Book{}, nil).Once()
				series.On("FindAllSoftDeletedByLibraryID", ctx, "library").Return([]*model.Series(nil), wantErr).Once()
			case "deletion guard":
				books.On("FindAllSoftDeletedByLibraryID", ctx, "library").Return([]*model.Book{}, nil).Once()
				series.On("FindAllSoftDeletedByLibraryID", ctx, "library").Return([]*model.Series{{ID: "series"}}, nil).Once()
				books.On("HasInFlightFileDeletionBySeriesID", ctx, "series").Return(false, wantErr).Once()
			case "refresh":
				deletedBooks := []*model.Book{{ID: "book", SeriesID: "series"}}
				books.On("FindAllSoftDeletedByLibraryID", ctx, "library").Return(deletedBooks, nil).Once()
				books.On("FindAllByIDs", ctx, []string{"book"}).Return(deletedBooks, nil).Once()
				books.On("DeleteByIDs", ctx, []string{"book"}).Return(nil).Once()
				series.On("SyncBookCount", ctx, "series").Return(nil).Once()
				series.On("FindAllSoftDeletedByLibraryID", ctx, "library").Return([]*model.Series{}, nil).Once()
				refresher.errBy = map[string]error{"series": wantErr}
			}

			require.ErrorIs(t, runSoftDeletedTrash(t, svc, ctx, "library"), wantErr)

			books.AssertExpectations(t)
			series.AssertExpectations(t)
			books.AssertNumberOfCalls(t, "FindAllByLibraryIDNoPaging", 0)
			series.AssertNumberOfCalls(t, "FindAllByLibraryIDNoPaging", 0)
		})
	}
}

func TestLibraryService_EmptyTrash_QueuesLegacyFullAudit(t *testing.T) {
	tasks := &recordingTaskRepo{}
	svc := &LibraryServiceImpl{
		libraryRepo: &stubLibraryRepository{library: &model.Library{ID: "library"}},
		taskRepo:    tasks,
	}

	require.NoError(t, svc.EmptyTrash(context.Background(), "library"))

	require.Len(t, tasks.created, 1)
	assert.Equal(t, model.TaskTypeEmptyTrash, tasks.created[0].Type)
	assert.Equal(t, "library", tasks.created[0].Data["libraryId"])
	assert.NotContains(t, tasks.created[0].Data, "onlySoftDeleted")
}
