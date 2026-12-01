package postgres

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
	"github.com/stretchr/testify/require"
)

func setupRefreshIntentFixture(t *testing.T) (*database.DB, *SeriesMetadataRefreshIntentRepositoryImpl) {
	t.Helper()
	db := setupPostgresTestDB(t)
	truncateTables(t, db, "task", "book_metadata", "media", "book", "series", "library")
	ctx := context.Background()
	_, err := db.ExecContext(ctx, `INSERT INTO library (id, name, root) VALUES ('refresh-library', 'Refresh', '/fixture')`)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `
		INSERT INTO series (id, library_id, name, url, one_shot)
		VALUES ('refresh-series-a', 'refresh-library', 'A', '/fixture/A', false),
		       ('refresh-series-b', 'refresh-library', 'B', '/fixture/B', false)
	`)
	require.NoError(t, err)
	repo, ok := NewSeriesMetadataRefreshIntentRepository(db).(*SeriesMetadataRefreshIntentRepositoryImpl)
	require.True(t, ok)
	return db, repo
}

func refreshGeneration(t *testing.T, repo *SeriesMetadataRefreshIntentRepositoryImpl, seriesID string) int64 {
	t.Helper()
	intent, err := repo.FindBySeriesID(context.Background(), seriesID)
	require.NoError(t, err)
	require.NotNil(t, intent)
	return intent.DesiredGeneration
}

func forceSeriesRefreshDue(t *testing.T, db *database.DB, seriesID string) {
	t.Helper()
	_, err := db.ExecContext(context.Background(), `
		UPDATE series_metadata_refresh_intent
		SET next_attempt_at = clock_timestamp() - interval '1 second'
		WHERE series_id = $1
	`, seriesID)
	require.NoError(t, err)
}

func TestSeriesRefreshIntent_SourceTriggersArePreciseAndTransactional(t *testing.T) {
	db, repo := setupRefreshIntentFixture(t)
	ctx := context.Background()
	require.EqualValues(t, 1, refreshGeneration(t, repo, "refresh-series-a"))
	_, err := db.ExecContext(ctx, `
		INSERT INTO book (id, series_id, library_id, name, url)
		VALUES ('refresh-book', 'refresh-series-a', 'refresh-library', 'First', '/fixture/A/1.cbz')
	`)
	require.NoError(t, err)
	require.EqualValues(t, 2, refreshGeneration(t, repo, "refresh-series-a"))

	_, err = db.ExecContext(ctx, `UPDATE book SET updated_at = clock_timestamp() WHERE id = 'refresh-book'`)
	require.NoError(t, err)
	require.EqualValues(t, 2, refreshGeneration(t, repo, "refresh-series-a"))
	tx, err := db.BeginTxx(ctx, nil)
	require.NoError(t, err)
	_, err = tx.ExecContext(ctx, `UPDATE book SET name = 'Rolled back' WHERE id = 'refresh-book'`)
	require.NoError(t, err)
	require.NoError(t, tx.Rollback())
	require.EqualValues(t, 2, refreshGeneration(t, repo, "refresh-series-a"))

	_, err = db.ExecContext(ctx, `INSERT INTO book_metadata (book_id, title) VALUES ('refresh-book', 'Original')`)
	require.NoError(t, err)
	require.EqualValues(t, 3, refreshGeneration(t, repo, "refresh-series-a"))
	_, err = db.ExecContext(ctx, `UPDATE book_metadata SET updated_at = clock_timestamp() WHERE book_id = 'refresh-book'`)
	require.NoError(t, err)
	require.EqualValues(t, 3, refreshGeneration(t, repo, "refresh-series-a"))
	_, err = db.ExecContext(ctx, `UPDATE book_metadata SET title = 'Changed' WHERE book_id = 'refresh-book'`)
	require.NoError(t, err)
	require.EqualValues(t, 4, refreshGeneration(t, repo, "refresh-series-a"))

	_, err = db.ExecContext(ctx, `INSERT INTO media (book_id, status, media_type) VALUES ('refresh-book', 'READY', 'application/zip')`)
	require.NoError(t, err)
	require.EqualValues(t, 5, refreshGeneration(t, repo, "refresh-series-a"))
	_, err = db.ExecContext(ctx, `UPDATE media SET page_count = 10 WHERE book_id = 'refresh-book'`)
	require.NoError(t, err)
	require.EqualValues(t, 5, refreshGeneration(t, repo, "refresh-series-a"))
	_, err = db.ExecContext(ctx, `UPDATE media SET media_type = 'application/epub+zip' WHERE book_id = 'refresh-book'`)
	require.NoError(t, err)
	require.EqualValues(t, 6, refreshGeneration(t, repo, "refresh-series-a"))

	_, err = db.ExecContext(ctx, `UPDATE book SET series_id = 'refresh-series-b' WHERE id = 'refresh-book'`)
	require.NoError(t, err)
	require.EqualValues(t, 7, refreshGeneration(t, repo, "refresh-series-a"))
	require.EqualValues(t, 2, refreshGeneration(t, repo, "refresh-series-b"))
	_, err = db.ExecContext(ctx, `UPDATE library SET import_mylar_series = TRUE WHERE id = 'refresh-library'`)
	require.NoError(t, err)
	require.EqualValues(t, 8, refreshGeneration(t, repo, "refresh-series-a"))
	require.EqualValues(t, 3, refreshGeneration(t, repo, "refresh-series-b"))
}

func TestSeriesRefreshIntent_TwoPoolsTrailingRetryAndLeaseFence(t *testing.T) {
	db, firstIntent := setupRefreshIntentFixture(t)
	env := setupPostgresTestEnv(t)
	secondDB, err := database.NewDB(env.Cfg.DSN())
	require.NoError(t, err)
	t.Cleanup(func() { _ = secondDB.Close() })
	secondIntent := &SeriesMetadataRefreshIntentRepositoryImpl{db: secondDB}
	firstTasks := NewTaskRepository(db)
	secondTasks := NewTaskRepository(secondDB)
	ctx := context.Background()
	for i := 0; i < 50; i++ {
		_, err := firstIntent.MarkDirty(ctx, "refresh-series-a")
		require.NoError(t, err)
	}
	require.EqualValues(t, 51, refreshGeneration(t, firstIntent, "refresh-series-a"))
	forceSeriesRefreshDue(t, db, "refresh-series-a")

	type ensured struct {
		count int64
		err   error
	}
	results := make(chan ensured, 2)
	var wg sync.WaitGroup
	for _, repo := range []*SeriesMetadataRefreshIntentRepositoryImpl{firstIntent, secondIntent} {
		wg.Add(1)
		go func(repo *SeriesMetadataRefreshIntentRepositoryImpl) {
			defer wg.Done()
			count, ensureErr := repo.EnsurePendingTasks(ctx, 1)
			results <- ensured{count: count, err: ensureErr}
		}(repo)
	}
	wg.Wait()
	close(results)
	var totalCreated int64
	for result := range results {
		require.NoError(t, result.err)
		totalCreated += result.count
	}
	require.EqualValues(t, 1, totalCreated)
	var activeCount int
	require.NoError(t, db.GetContext(ctx, &activeCount, `
		SELECT count(*) FROM task
		WHERE type = 'REFRESH_SERIES_METADATA' AND status IN ('PENDING', 'RUNNING')
			AND unique_id = 'series-metadata:refresh-series-a'
	`))
	require.Equal(t, 1, activeCount)

	claimed, err := firstTasks.ClaimPending(ctx, "same-owner", 1)
	require.NoError(t, err)
	require.Len(t, claimed, 1)
	firstLease := claimed[0].Lease()
	initial := refreshGeneration(t, firstIntent, "refresh-series-a")
	secondGeneration, err := secondIntent.MarkDirty(ctx, "refresh-series-a")
	require.NoError(t, err)
	require.Equal(t, initial+1, secondGeneration)

	tx, err := db.BeginTxx(ctx, nil)
	require.NoError(t, err)
	current, err := firstIntent.LockCurrentInTx(ctx, tx, "refresh-series-a", initial, firstLease)
	require.NoError(t, err)
	require.False(t, current)
	require.NoError(t, tx.Rollback())
	finished, err := firstTasks.FinishLeased(ctx, firstLease, model.TaskStatusCompleted, "")
	require.NoError(t, err)
	require.True(t, finished)
	forceSeriesRefreshDue(t, db, "refresh-series-a")
	claimed, err = secondTasks.ClaimPending(ctx, "same-owner", 1)
	require.NoError(t, err)
	require.Len(t, claimed, 1)
	secondLease := claimed[0].Lease()
	require.Greater(t, secondLease.Generation, firstLease.Generation)
	finished, err = firstTasks.FinishLeased(ctx, firstLease, model.TaskStatusFailed, "old attempt")
	require.NoError(t, err)
	require.False(t, finished)

	tx, err = secondDB.BeginTxx(ctx, nil)
	require.NoError(t, err)
	current, err = secondIntent.LockCurrentInTx(ctx, tx, "refresh-series-a", secondGeneration, secondLease)
	require.NoError(t, err)
	require.True(t, current)
	advanced, err := secondIntent.AdvanceAppliedInTx(ctx, tx, "refresh-series-a", secondGeneration)
	require.NoError(t, err)
	require.True(t, advanced)
	require.NoError(t, tx.Commit())
	finished, err = secondTasks.FinishLeased(ctx, secondLease, model.TaskStatusCompleted, "")
	require.NoError(t, err)
	require.True(t, finished)

	thirdGeneration, err := firstIntent.MarkDirty(ctx, "refresh-series-a")
	require.NoError(t, err)
	require.Equal(t, secondGeneration+1, thirdGeneration)
	forceSeriesRefreshDue(t, db, "refresh-series-a")
	created, err := firstIntent.EnsurePendingTasks(ctx, 1)
	require.NoError(t, err)
	require.EqualValues(t, 1, created)
	claimed, err = firstTasks.ClaimPending(ctx, "same-owner", 1)
	require.NoError(t, err)
	require.Len(t, claimed, 1)
	failedLease := claimed[0].Lease()
	finished, err = firstTasks.FinishLeased(ctx, failedLease, model.TaskStatusFailed, "temporary provider error")
	require.NoError(t, err)
	require.True(t, finished)
	intent, err := firstIntent.FindBySeriesID(ctx, "refresh-series-a")
	require.NoError(t, err)
	require.Equal(t, 1, intent.RetryCount)
	require.Equal(t, "temporary provider error", intent.LastError)
	require.True(t, intent.NextAttemptAt.After(time.Now()))
	claimed, err = secondTasks.ClaimPending(ctx, "same-owner", 1)
	require.NoError(t, err)
	require.Empty(t, claimed)
	forceSeriesRefreshDue(t, db, "refresh-series-a")
	claimed, err = secondTasks.ClaimPending(ctx, "same-owner", 1)
	require.NoError(t, err)
	require.Len(t, claimed, 1)
	retryLease := claimed[0].Lease()
	require.Greater(t, retryLease.Generation, failedLease.Generation)
	finished, err = firstTasks.FinishLeased(ctx, failedLease, model.TaskStatusCompleted, "")
	require.NoError(t, err)
	require.False(t, finished)

	tx, err = secondDB.BeginTxx(ctx, nil)
	require.NoError(t, err)
	current, err = secondIntent.LockCurrentInTx(ctx, tx, "refresh-series-a", thirdGeneration, retryLease)
	require.NoError(t, err)
	require.True(t, current)
	advanced, err = secondIntent.AdvanceAppliedInTx(ctx, tx, "refresh-series-a", thirdGeneration)
	require.NoError(t, err)
	require.True(t, advanced)
	require.NoError(t, tx.Commit())
	finished, err = secondTasks.FinishLeased(ctx, retryLease, model.TaskStatusCompleted, "")
	require.NoError(t, err)
	require.True(t, finished)
	intent, err = firstIntent.FindBySeriesID(ctx, "refresh-series-a")
	require.NoError(t, err)
	require.Equal(t, thirdGeneration, intent.AppliedGeneration)
	require.Zero(t, intent.RetryCount)
	require.Empty(t, intent.LastError)
}

func TestSeriesRefreshIntent_TaskRequestAndSuccessfulSourceDiscovery(t *testing.T) {
	db, intentRepo := setupRefreshIntentFixture(t)
	ctx := context.Background()
	_, err := db.ExecContext(ctx, `
		INSERT INTO book (id, series_id, library_id, name)
		VALUES ('refresh-book', 'refresh-series-a', 'refresh-library', 'First')
	`)
	require.NoError(t, err)
	tasks := NewTaskRepository(db)
	before := refreshGeneration(t, intentRepo, "refresh-series-a")
	explicit := &model.Task{Type: model.TaskTypeRefreshSeriesMetadata, Status: model.TaskStatusPending,
		Data: model.JsonMap{"seriesId": "refresh-series-a"}}
	require.NoError(t, tasks.Create(ctx, explicit))
	require.Equal(t, before+1, refreshGeneration(t, intentRepo, "refresh-series-a"))
	oldPath, err := tasks.FindByID(ctx, explicit.ID)
	require.NoError(t, err)
	require.NotNil(t, oldPath)
	require.Equal(t, model.TaskStatusPending, oldPath.Status)
	require.Equal(t, seriesRefreshTaskKeyPrefix+"refresh-series-a", oldPath.UniqueID)
	duplicate := &model.Task{Type: model.TaskTypeRefreshSeriesMetadata, Status: model.TaskStatusPending,
		Data: model.JsonMap{"seriesId": "refresh-series-a"}}
	require.NoError(t, tasks.Create(ctx, duplicate))
	require.Equal(t, explicit.ID, duplicate.ID, "same-series request must reuse the active task row")

	bookTask := &model.Task{Type: model.TaskTypeRefreshBookMetadata, Status: model.TaskStatusPending,
		Priority: model.TaskPriorityHighestValue, Data: model.JsonMap{"bookId": "refresh-book"}}
	before = refreshGeneration(t, intentRepo, "refresh-series-a")
	require.NoError(t, tasks.Create(ctx, bookTask))
	require.Equal(t, before+1, refreshGeneration(t, intentRepo, "refresh-series-a"))
	claimed, err := tasks.ClaimPending(ctx, "source-owner", 1)
	require.NoError(t, err)
	require.Len(t, claimed, 1)
	require.Equal(t, bookTask.ID, claimed[0].ID)
	staleLease := claimed[0].Lease()
	staleLease.Generation--
	finished, err := tasks.FinishLeased(ctx, staleLease, model.TaskStatusCompleted, "")
	require.NoError(t, err)
	require.False(t, finished)
	require.Equal(t, before+1, refreshGeneration(t, intentRepo, "refresh-series-a"))
	finished, err = tasks.FinishLeased(ctx, claimed[0].Lease(), model.TaskStatusCompleted, "")
	require.NoError(t, err)
	require.True(t, finished)
	require.Equal(t, before+2, refreshGeneration(t, intentRepo, "refresh-series-a"))

	scanTask := &model.Task{Type: model.TaskTypeScanSeries, Status: model.TaskStatusPending,
		Priority: model.TaskPriorityHighestValue, Data: model.JsonMap{"seriesId": "refresh-series-a", "libraryId": "refresh-library"}}
	require.NoError(t, tasks.Create(ctx, scanTask))
	before = refreshGeneration(t, intentRepo, "refresh-series-a")
	claimed, err = tasks.ClaimPending(ctx, "source-owner", 1)
	require.NoError(t, err)
	require.Len(t, claimed, 1)
	require.Equal(t, scanTask.ID, claimed[0].ID)
	finished, err = tasks.FinishLeased(ctx, claimed[0].Lease(), model.TaskStatusCompleted, "")
	require.NoError(t, err)
	require.True(t, finished)
	require.Equal(t, before+1, refreshGeneration(t, intentRepo, "refresh-series-a"))

	failedScan := &model.Task{Type: model.TaskTypeScanSeries, Status: model.TaskStatusPending,
		Priority: model.TaskPriorityHighestValue, Data: model.JsonMap{"seriesId": "refresh-series-a", "libraryId": "refresh-library"}}
	require.NoError(t, tasks.Create(ctx, failedScan))
	before = refreshGeneration(t, intentRepo, "refresh-series-a")
	claimed, err = tasks.ClaimPending(ctx, "source-owner", 1)
	require.NoError(t, err)
	require.Len(t, claimed, 1)
	finished, err = tasks.FinishLeased(ctx, claimed[0].Lease(), model.TaskStatusFailed, "scan failed")
	require.NoError(t, err)
	require.True(t, finished)
	require.Equal(t, before, refreshGeneration(t, intentRepo, "refresh-series-a"))

	_, err = intentRepo.MarkDirty(ctx, "missing-series")
	require.ErrorIs(t, err, model.ErrSeriesNotFound)
	_, err = intentRepo.MarkLibraryDirty(ctx, "missing-library")
	require.ErrorIs(t, err, model.ErrLibraryNotFound)
	_, err = intentRepo.MarkBookDirty(ctx, "missing-book")
	require.ErrorIs(t, err, model.ErrBookNotFound)
	for _, seriesID := range []string{"refresh-series-a", "refresh-series-b"} {
		intent, findErr := intentRepo.FindBySeriesID(ctx, seriesID)
		require.NoError(t, findErr)
		require.NotNil(t, intent, fmt.Sprintf("missing intent for %s", seriesID))
	}
}

func TestSeriesRefreshIntent_ActiveAttemptUniqueIndex(t *testing.T) {
	env := setupPostgresTestEnv(t)
	ctx := context.Background()
	truncateTables(t, env.DB, database.TableTask)
	_, err := env.DB.ExecContext(ctx, `
		INSERT INTO task (id, type, unique_id, status, data, created_at)
		VALUES ('managed-one', 'REFRESH_SERIES_METADATA', 'series-metadata:series-a', 'PENDING', $1, clock_timestamp())
	`, model.JsonMap{"seriesId": "series-a"})
	require.NoError(t, err)
	_, err = env.DB.ExecContext(ctx, `
		INSERT INTO task (id, type, unique_id, status, data, created_at)
		VALUES ('managed-two', 'REFRESH_SERIES_METADATA', 'series-metadata:series-a', 'RUNNING', $1, clock_timestamp())
	`, model.JsonMap{"seriesId": "series-a"})
	require.Error(t, err, "only one active refresh attempt may exist per series")
	_, err = env.DB.ExecContext(ctx, `
		INSERT INTO task (id, type, unique_id, status, data, created_at)
		VALUES ('managed-done', 'REFRESH_SERIES_METADATA', 'series-metadata:series-a', 'COMPLETED', $1, clock_timestamp())
	`, model.JsonMap{"seriesId": "series-a"})
	require.NoError(t, err, "finished attempts are not part of the active-attempt index")
}
