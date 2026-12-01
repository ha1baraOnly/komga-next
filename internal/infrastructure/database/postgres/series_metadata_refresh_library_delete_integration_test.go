package postgres

import (
	"context"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/domain/service"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
	"github.com/stretchr/testify/require"
)

// This wrapper pauses the legacy whole-row metadata write after it reads a
// snapshot. The managed refresh can then commit a newer result on another pool.
type deleteMetadataSnapshotRepository struct {
	repository.SeriesMetadataRepository
	readStarted chan struct{}
	resume      chan struct{}
	reads       atomic.Int32
	upserts     atomic.Int32
}

func (r *deleteMetadataSnapshotRepository) FindBySeriesID(ctx context.Context, seriesID string) (*model.SeriesMetadata, error) {
	r.reads.Add(1)
	metadata, err := r.SeriesMetadataRepository.FindBySeriesID(ctx, seriesID)
	if err != nil {
		return nil, err
	}
	r.readStarted <- struct{}{}
	select {
	case <-r.resume:
		return metadata, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (r *deleteMetadataSnapshotRepository) Upsert(ctx context.Context, metadata *model.SeriesMetadata) error {
	r.upserts.Add(1)
	return r.SeriesMetadataRepository.Upsert(ctx, metadata)
}

func TestSeriesRefresh_HardDeleteCannotOverwriteNewerManagedResult_Integration(t *testing.T) {
	env := setupPostgresTestEnv(t)
	db := env.DB
	truncateTables(t, db, "task", "collection", "book_metadata", "media", "book", "series", "library")
	refreshDB, err := database.NewDB(env.Cfg.DSN())
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, refreshDB.Close()) })
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()

	root := t.TempDir()
	seriesID, libraryID := uuid.NewString(), uuid.NewString()
	oldBookID, newBookID := uuid.NewString(), uuid.NewString()
	_, err = db.ExecContext(ctx, `INSERT INTO library
		(id, name, root, import_comic_info_series, import_comic_info_collection,
		 import_epub_series, import_mylar_series, created_at, updated_at)
		VALUES ($1, 'library', $2, true, false, false, false, now(), now())`, libraryID, root)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `INSERT INTO series
		(id, library_id, name, url, file_last_modified, book_count, one_shot, created_at, updated_at)
		VALUES ($1, $2, 'series', $3, now(), 1, false, now(), now())`, seriesID, libraryID, root)
	require.NoError(t, err)
	initialCount := 1
	baseMetadata := NewSeriesMetadataRepository(db)
	require.NoError(t, baseMetadata.Upsert(ctx, &model.SeriesMetadata{
		SeriesID: seriesID, Title: "Old Title", Publisher: "Old Publisher", TotalBookCount: &initialCount,
	}))
	books := NewBookRepository(db)
	require.NoError(t, books.Upsert(ctx, &model.Book{
		ID: oldBookID, SeriesID: seriesID, LibraryID: libraryID,
		Name: "Old Book", URL: filepath.Join(root, "old.cbz"), FileLastModified: time.Now().UTC(),
	}))

	metadataSnapshot := &deleteMetadataSnapshotRepository{
		SeriesMetadataRepository: baseMetadata,
		readStarted:              make(chan struct{}, 1),
		resume:                   make(chan struct{}),
	}
	release := sync.OnceFunc(func() { close(metadataSnapshot.resume) })
	defer release()
	seriesRepo := NewSeriesRepository(db)
	libraryService := service.NewLibraryService(NewLibraryRepository(db.DB), seriesRepo,
		books, NewMediaRepository(db), NewBookMetadataRepository(db), metadataSnapshot,
		nil, nil, nil, nil, false).(*service.LibraryServiceImpl)
	type purgeResult struct {
		seriesIDs []string
		err       error
	}
	purged := make(chan purgeResult, 1)
	go func() {
		ids, purgeErr := libraryService.PurgeBooksHard(ctx, []string{oldBookID}, false)
		purged <- purgeResult{seriesIDs: ids, err: purgeErr}
	}()

	// The fixed path finishes without reading series_metadata. The old path
	// stops at its stale snapshot until after the managed commit below.
	var finished *purgeResult
	select {
	case <-metadataSnapshot.readStarted:
	case result := <-purged:
		finished = &result
	case <-ctx.Done():
		t.Fatalf("hard delete did not reach its synchronization point: %v", ctx.Err())
	}

	newBookPath := filepath.Join(root, "new.cbz")
	writeRefreshComicInfoFixture(t, newBookPath,
		`<ComicInfo><Series>Provider Title</Series><Publisher>Provider Publisher</Publisher></ComicInfo>`)
	require.NoError(t, NewBookRepository(refreshDB).Upsert(ctx, &model.Book{
		ID: newBookID, SeriesID: seriesID, LibraryID: libraryID,
		Name: "New Book", URL: newBookPath, FileLastModified: time.Now().UTC(),
	}))
	require.NoError(t, NewBookMetadataRepository(refreshDB).Upsert(ctx, &model.BookMetadata{
		BookID: newBookID, Title: "New Book", Number: "1",
	}))
	_, err = refreshDB.ExecContext(ctx, `INSERT INTO media
		(book_id, status, media_type, created_at, updated_at)
		VALUES ($1, 'READY', 'application/vnd.comicbook+zip', now(), now())`, newBookID)
	require.NoError(t, err)
	_, err = refreshDB.ExecContext(ctx, `UPDATE series_metadata
		SET publisher = 'Manual Publisher', publisher_lock = true WHERE series_id = $1`, seriesID)
	require.NoError(t, err)
	require.NoError(t, NewSeriesRepository(refreshDB).SyncBookCount(ctx, seriesID))

	intents := NewSeriesMetadataRefreshIntentRepository(refreshDB)
	intent, err := intents.FindBySeriesID(ctx, seriesID)
	require.NoError(t, err)
	require.NotNil(t, intent)
	require.Greater(t, intent.DesiredGeneration, intent.AppliedGeneration)
	forceSeriesRefreshDue(t, refreshDB, seriesID)
	created, err := intents.EnsurePendingTasks(ctx, 1)
	require.NoError(t, err)
	require.EqualValues(t, 1, created)
	tasks := NewTaskRepository(refreshDB)
	claimed, err := tasks.ClaimPending(ctx, "managed-refresh", 1)
	require.NoError(t, err)
	require.Len(t, claimed, 1)
	require.Equal(t, model.TaskTypeRefreshSeriesMetadata, claimed[0].Type)
	lifecycle := service.NewSeriesMetadataLifecycle(NewSeriesRepository(refreshDB),
		NewBookMetadataRepository(refreshDB), NewBookRepository(refreshDB),
		service.NewMetadataAggregator(), nil,
		service.WithSeriesMetadataProviderRepositories(NewLibraryRepository(refreshDB.DB), NewMediaRepository(refreshDB)))
	computed, err := lifecycle.ComputeRefresh(ctx, seriesID)
	require.NoError(t, err)
	require.Equal(t, 1, computed.ActiveBookCount)
	applied, changed, err := NewSeriesMetadataRefreshWriter(refreshDB).Apply(ctx, claimed[0].Lease(),
		seriesID, intent.DesiredGeneration, computed.Aggregation, computed.Patches, computed.Collections)
	require.NoError(t, err)
	require.True(t, applied)
	require.True(t, changed)
	leaseFinished, err := tasks.FinishLeased(ctx, claimed[0].Lease(), model.TaskStatusCompleted, "")
	require.NoError(t, err)
	require.True(t, leaseFinished)

	release()
	if finished == nil {
		select {
		case result := <-purged:
			finished = &result
		case <-ctx.Done():
			t.Fatalf("hard delete did not finish: %v", ctx.Err())
		}
	}
	require.NoError(t, finished.err)
	require.Equal(t, []string{seriesID}, finished.seriesIDs)
	stored, err := NewSeriesMetadataRepository(refreshDB).FindBySeriesID(ctx, seriesID)
	require.NoError(t, err)
	require.NotNil(t, stored)
	require.Equal(t, "Provider Title", stored.Title)
	require.Equal(t, "Manual Publisher", stored.Publisher)
	require.True(t, stored.PublisherLock)
	require.NotNil(t, stored.TotalBookCount)
	require.Equal(t, 1, *stored.TotalBookCount)
	var bookCount int
	require.NoError(t, refreshDB.GetContext(ctx, &bookCount,
		`SELECT book_count FROM series WHERE id = $1`, seriesID))
	require.Equal(t, 1, bookCount)
	require.Zero(t, metadataSnapshot.reads.Load(), "hard delete must not read a stale derived row")
	require.Zero(t, metadataSnapshot.upserts.Load(), "hard delete must not upsert derived metadata")
}
