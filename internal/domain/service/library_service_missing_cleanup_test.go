package service

import (
	"context"
	"maps"
	"os"
	"path/filepath"
	"testing"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

type missingCleanupThumbnailRepository struct {
	repository.ThumbnailBookRepository
	mock.Mock
}

func (r *missingCleanupThumbnailRepository) DeleteByBookIDs(ctx context.Context, ids []string) error {
	return r.Called(ctx, ids).Error(0)
}

type missingCleanupFixture struct {
	service *LibraryServiceImpl
	books   *MockBookRepository
	media   *MockMediaRepository
	rows    map[string]map[string]any
	repos   map[string]*mock.Mock
}

func newMissingCleanupFixture(t *testing.T, ctx context.Context, root string, books []*model.Book) *missingCleanupFixture {
	t.Helper()
	bookRepo := new(MockBookRepository)
	mediaRepo := new(MockMediaRepository)
	metadataRepo := new(MockBookMetadataRepository)
	thumbnailRepo := new(missingCleanupThumbnailRepository)
	progressRepo := new(MockReadProgressRepository)
	seriesRepo := new(MockSeriesRepository)
	seriesMetadataRepo := new(MockSeriesMetadataRepository)
	f := &missingCleanupFixture{
		service: &LibraryServiceImpl{
			libraryRepo:        &stubLibraryRepository{library: &model.Library{ID: "library", Root: root}},
			bookRepo:           bookRepo,
			mediaRepo:          mediaRepo,
			bookMetadataRepo:   metadataRepo,
			thumbnailBookRepo:  thumbnailRepo,
			readProgressRepo:   progressRepo,
			seriesRepo:         seriesRepo,
			seriesMetadataRepo: seriesMetadataRepo,
		},
		books: bookRepo,
		media: mediaRepo,
		rows:  make(map[string]map[string]any),
		repos: map[string]*mock.Mock{
			"book":            &bookRepo.Mock,
			"media":           &mediaRepo.Mock,
			"metadata":        &metadataRepo.Mock,
			"thumbnail":       &thumbnailRepo.Mock,
			"read_progress":   &progressRepo.Mock,
			"series":          &seriesRepo.Mock,
			"series_metadata": &seriesMetadataRepo.Mock,
		},
	}
	for name, repo := range f.repos {
		f.rows[name] = make(map[string]any)
		method := missingCleanupDeleteMethod(name)
		// Let a regression execute the deletion pipeline so both calls and lost rows are observable.
		repo.On(method, ctx, mock.Anything).Return(nil).Maybe().Run(func(args mock.Arguments) {
			for _, id := range args.Get(1).([]string) {
				delete(f.rows[name], id)
			}
		})
	}
	for _, book := range books {
		f.rows["book"][book.ID] = *book
		f.rows["media"][book.ID] = model.Media{BookID: book.ID, Status: model.MediaStatusReady, PageCount: 40}
		f.rows["metadata"][book.ID] = model.BookMetadata{BookID: book.ID, Title: "Kept title", TitleLock: true}
		f.rows["thumbnail"][book.ID] = model.ThumbnailBook{ID: "cover-" + book.ID, BookID: book.ID, Selected: true}
		f.rows["read_progress"][book.ID] = model.ReadProgress{BookID: book.ID, UserID: "reader", Page: 17}
		f.rows["series"][book.SeriesID] = model.Series{ID: book.SeriesID}
		f.rows["series_metadata"][book.SeriesID] = model.SeriesMetadata{SeriesID: book.SeriesID}
	}
	bookRepo.On("FindAllSoftDeletedByLibraryID", ctx, "library").Return([]*model.Book{}, nil).Once()
	bookRepo.On("FindAllByLibraryIDNoPaging", ctx, "library").Return(books, nil).Once()
	seriesRepo.On("FindAllSoftDeletedByLibraryID", ctx, "library").Return([]*model.Series{}, nil).Once()
	seriesRepo.On("FindAllByLibraryIDNoPaging", ctx, "library").Return([]*model.Series{}, nil).Maybe()
	seriesRepo.On("SyncBookCount", ctx, mock.Anything).Return(nil).Maybe()
	bookRepo.On("FindAllIDsBySeriesID", ctx, mock.Anything).Return([]string{}, nil).Maybe()
	seriesMetadataRepo.On("FindBySeriesID", ctx, mock.Anything).Return(nil, nil).Maybe()
	mediaRepo.On("UpsertBatch", ctx, mock.Anything).Return(nil).Maybe().Run(func(args mock.Arguments) {
		for _, media := range args.Get(1).([]*model.Media) {
			f.rows["media"][media.BookID] = *media
		}
	})
	return f
}

func missingCleanupDeleteMethod(name string) string {
	switch name {
	case "book", "series":
		return "DeleteByIDs"
	case "series_metadata":
		return "DeleteBySeriesIDs"
	default:
		return "DeleteByBookIDs"
	}
}

func (f *missingCleanupFixture) snapshot() map[string]map[string]any {
	rows := make(map[string]map[string]any, len(f.rows))
	for name, records := range f.rows {
		rows[name] = maps.Clone(records)
	}
	return rows
}

func (f *missingCleanupFixture) assertNoCleanup(t *testing.T, before map[string]map[string]any) {
	t.Helper()
	for name, repo := range f.repos {
		repo.AssertNumberOfCalls(t, missingCleanupDeleteMethod(name), 0)
		repo.AssertExpectations(t)
	}
	f.media.AssertNumberOfCalls(t, "UpsertBatch", 0)
	f.books.AssertNumberOfCalls(t, "FindAllByIDs", 0)
	assert.Equal(t, before, f.rows)
}

func unreadableMissingCleanupDirectory(t *testing.T) (root, unreadable, bookPath string) {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("permission fixture requires a non-root user")
	}
	root = t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, "a-readable.cbz"), []byte("readable fixture"), 0600))
	unreadable = filepath.Join(root, "z-unreadable")
	require.NoError(t, os.Mkdir(unreadable, 0700))
	bookPath = filepath.Join(unreadable, "exists.cbz")
	require.NoError(t, os.WriteFile(bookPath, []byte("unreadable fixture"), 0600))
	t.Cleanup(func() { assert.NoError(t, os.Chmod(unreadable, 0700)) })
	require.NoError(t, os.Chmod(unreadable, 0000))
	_, err := os.ReadDir(unreadable)
	require.ErrorIs(t, err, os.ErrPermission, "fixture must fail with a real permission error")
	return root, unreadable, bookPath
}

func TestScanLibraryFilesUnreadableSubdirectoryRejectsPartialResult(t *testing.T) {
	root, unreadable, _ := unreadableMissingCleanupDirectory(t)
	service := &LibraryServiceImpl{}

	files, err := service.scanLibraryFiles(context.Background(), root)

	assert.ErrorIs(t, err, os.ErrPermission)
	if assert.Error(t, err) {
		assert.ErrorContains(t, err, unreadable)
	}
	assert.Nil(t, files, "a failed walk must not expose its partially collected paths")
}

func TestLibraryService_EmptyTrashAction_UnreadableSubdirectoryPreservesRecords(t *testing.T) {
	root, unreadable, bookPath := unreadableMissingCleanupDirectory(t)
	ctx := context.Background()
	books := []*model.Book{
		{ID: "readable", SeriesID: "series", URL: filepath.Join(root, "a-readable.cbz")},
		{ID: "unreadable", SeriesID: "series", URL: bookPath},
		{ID: "missing", SeriesID: "series", URL: filepath.Join(root, "missing.cbz")},
	}
	f := newMissingCleanupFixture(t, ctx, root, books)
	f.books.On("FindAllByIDs", ctx, []string{"unreadable", "missing"}).Return(books[1:], nil).Maybe()
	before := f.snapshot()

	err := f.service.EmptyTrashAction(ctx, "library")

	assert.ErrorIs(t, err, os.ErrPermission)
	if assert.Error(t, err) {
		assert.ErrorContains(t, err, unreadable)
	}
	f.assertNoCleanup(t, before)
	require.NoError(t, os.Chmod(unreadable, 0700))
	data, err := os.ReadFile(bookPath)
	require.NoError(t, err)
	assert.Equal(t, "unreadable fixture", string(data))
	assert.Equal(t, before["read_progress"], f.rows["read_progress"])
}

func TestLibraryService_EmptyTrashAction_MissingCleanupScanFailurePreservesRecords(t *testing.T) {
	for _, name := range []string{"missing root", "root is a file", "canceled"} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			wantErr := error(nil)
			switch name {
			case "missing root":
				root = filepath.Join(root, "missing")
				wantErr = os.ErrNotExist
			case "root is a file":
				root = filepath.Join(root, "file.cbz")
				require.NoError(t, os.WriteFile(root, []byte("fixture"), 0600))
			case "canceled":
				cancel()
				wantErr = context.Canceled
			}
			books := []*model.Book{{ID: "book", SeriesID: "series", URL: filepath.Join(root, "book.cbz")}}
			f := newMissingCleanupFixture(t, ctx, root, books)
			before := f.snapshot()

			err := f.service.EmptyTrashAction(ctx, "library")

			require.Error(t, err)
			if wantErr != nil {
				assert.ErrorIs(t, err, wantErr)
			}
			f.assertNoCleanup(t, before)
		})
	}
}

func TestLibraryService_EmptyTrashAction_CompleteWalkCleansOnlyEligibleMissingBooks(t *testing.T) {
	root := t.TempDir()
	bookPath := filepath.Join(root, "exists.cbz")
	require.NoError(t, os.WriteFile(bookPath, []byte("existing fixture"), 0600))
	ctx := context.Background()
	books := []*model.Book{
		{ID: "existing", SeriesID: "series", URL: bookPath},
		{ID: "pending", SeriesID: "series", URL: filepath.Join(root, "pending.cbz"), FileDeleteStatus: model.BookFileDeleteStatusPending},
		{ID: "failed", SeriesID: "series", URL: filepath.Join(root, "failed.cbz"), FileDeleteStatus: model.BookFileDeleteStatusFailed},
		{ID: "missing", SeriesID: "series", URL: filepath.Join(root, "missing.cbz")},
		{ID: "completed", SeriesID: "series", URL: filepath.Join(root, "completed.cbz"), FileDeleteStatus: model.BookFileDeleteStatusCompleted},
	}
	f := newMissingCleanupFixture(t, ctx, root, books)
	missingIDs := []string{"missing", "completed"}
	f.books.On("FindAllByIDs", ctx, missingIDs).Return(books[3:], nil).Once()
	want := f.snapshot()
	for name, rows := range want {
		if name != "series" && name != "series_metadata" {
			delete(rows, "missing")
			delete(rows, "completed")
		}
	}

	err := f.service.EmptyTrashAction(ctx, "library")

	require.NoError(t, err)
	for name, repo := range f.repos {
		method := missingCleanupDeleteMethod(name)
		if name == "series" || name == "series_metadata" {
			repo.AssertNumberOfCalls(t, method, 0)
		} else {
			repo.AssertNumberOfCalls(t, method, 1)
			repo.AssertCalled(t, method, ctx, missingIDs)
		}
		repo.AssertExpectations(t)
	}
	f.media.AssertNumberOfCalls(t, "UpsertBatch", 1)
	f.media.AssertCalled(t, "UpsertBatch", ctx, []*model.Media{
		{BookID: "missing", Status: model.MediaStatusError, Comment: model.ErrCodeFileNotFound},
		{BookID: "completed", Status: model.MediaStatusError, Comment: model.ErrCodeFileNotFound},
	})
	assert.Equal(t, want, f.rows)
	data, err := os.ReadFile(bookPath)
	require.NoError(t, err)
	assert.Equal(t, "existing fixture", string(data))
}
