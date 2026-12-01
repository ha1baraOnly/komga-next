package postgres

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/service"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
	taskpool "github.com/ha1baraOnly/komga-next/internal/infrastructure/task"
	api "github.com/ha1baraOnly/komga-next/internal/interfaces/api/handler"
	"github.com/stretchr/testify/require"
)

func TestSeriesRefresh_RealScanAndAPIWritePersistIntentWithoutEventBus_Integration(t *testing.T) {
	db := setupPostgresTestDB(t)
	truncateTables(t, db, "scan_session", "task", "collection", "book_metadata", "media", "book", "series", "library")
	root := t.TempDir()
	bookPath := filepath.Join(root, "Series", "Book.cbz")
	writeMetadataTestCBZ(t, bookPath, 1, "", time.Now().UTC().Add(-time.Hour))

	libraryID := uuid.NewString()
	libraries := NewLibraryRepository(db.DB)
	books := NewBookRepository(db)
	bookMetadata := NewBookMetadataRepository(db)
	media := NewMediaRepository(db)
	disableArtwork := false
	require.NoError(t, libraries.Upsert(t.Context(), &model.Library{
		ID: libraryID, Name: "fixture", Root: root, ImportLocalArtwork: &disableArtwork,
	}))
	// The scanner and book service have no EventBus or metadata listener.
	scanner := service.NewScannerService(libraries, NewScanSessionRepository(db),
		NewSeriesRepository(db), books, NewSeriesMetadataRepository(db),
		bookMetadata, media, nil, nil, nil, nil)
	require.NoError(t, scanner.ScanLibrary(t.Context(), libraryID))
	book, err := books.FindByURL(t.Context(), bookPath)
	require.NoError(t, err)
	require.NotNil(t, book)

	intents := NewSeriesMetadataRefreshIntentRepository(db)
	intent, err := intents.FindBySeriesID(t.Context(), book.SeriesID)
	require.NoError(t, err)
	require.NotNil(t, intent, "successful scan source writes must leave durable intent")
	require.Greater(t, intent.DesiredGeneration, intent.AppliedGeneration)

	_, err = db.ExecContext(t.Context(), `
		UPDATE series_metadata_refresh_intent
		SET applied_generation = desired_generation, applied_at = clock_timestamp()
		WHERE series_id = $1
	`, book.SeriesID)
	require.NoError(t, err)
	before := intent.DesiredGeneration

	bookService := service.NewBookService(books, bookMetadata, media, nil, nil, libraries)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("user_id", "fixture-admin")
		c.Set("user_roles", []string{"ADMIN"})
		c.Next()
	})
	api.NewBookHandler(bookService).RegisterRoutes(router.Group("/api/v1"))
	request := httptest.NewRequest(http.MethodPatch,
		"/api/v1/books/"+book.ID+"/metadata", strings.NewReader(`{"title":"API Title"}`))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())

	stored, err := bookMetadata.FindByBookID(t.Context(), book.ID)
	require.NoError(t, err)
	require.Equal(t, "API Title", stored.Title)
	intent, err = intents.FindBySeriesID(t.Context(), book.SeriesID)
	require.NoError(t, err)
	require.Greater(t, intent.DesiredGeneration, before,
		"successful HTTP source write must mark intent without EventBus delivery")
	require.Less(t, intent.AppliedGeneration, intent.DesiredGeneration)
}

func TestSeriesRefresh_ContinuousInputRespectsQuietAndMaximumWait_Integration(t *testing.T) {
	db, intents := setupRefreshIntentFixture(t)
	seriesID := "refresh-series-a"
	_, err := db.ExecContext(t.Context(), `
		UPDATE series_metadata_refresh_intent
		SET applied_generation = desired_generation, applied_at = clock_timestamp()
		WHERE series_id = $1
	`, seriesID)
	require.NoError(t, err)

	_, err = intents.MarkDirty(t.Context(), seriesID)
	require.NoError(t, err)
	first, err := intents.FindBySeriesID(t.Context(), seriesID)
	require.NoError(t, err)
	require.InDelta(t, (2 * time.Second).Seconds(),
		first.NextAttemptAt.Sub(first.RequestedAt).Seconds(), 0.05)
	require.False(t, seriesRefreshEntryDue(t, db, seriesID), "quiet window must defer a fresh request")

	for range 5 {
		_, err = intents.MarkDirty(t.Context(), seriesID)
		require.NoError(t, err)
	}
	quiet, err := intents.FindBySeriesID(t.Context(), seriesID)
	require.NoError(t, err)
	require.Equal(t, first.FirstRequestedAt, quiet.FirstRequestedAt,
		"continuous input must retain the beginning of the dirty interval")
	require.InDelta(t, (2 * time.Second).Seconds(),
		quiet.NextAttemptAt.Sub(quiet.RequestedAt).Seconds(), 0.05)

	// Simulate elapsed time in the isolated database while new input keeps arriving.
	_, err = db.ExecContext(t.Context(), `
		UPDATE series_metadata_refresh_intent
		SET first_requested_at = clock_timestamp() - interval '29 seconds'
		WHERE series_id = $1
	`, seriesID)
	require.NoError(t, err)
	_, err = intents.MarkDirty(t.Context(), seriesID)
	require.NoError(t, err)
	nearMaximum, err := intents.FindBySeriesID(t.Context(), seriesID)
	require.NoError(t, err)
	require.InDelta(t, (30 * time.Second).Seconds(),
		nearMaximum.NextAttemptAt.Sub(nearMaximum.FirstRequestedAt).Seconds(), 0.05)
	require.Less(t, nearMaximum.NextAttemptAt.Sub(nearMaximum.RequestedAt), 2*time.Second,
		"the maximum wait must beat a newly restarted quiet window")

	_, err = db.ExecContext(t.Context(), `
		UPDATE series_metadata_refresh_intent
		SET first_requested_at = clock_timestamp() - interval '31 seconds'
		WHERE series_id = $1
	`, seriesID)
	require.NoError(t, err)
	_, err = intents.MarkDirty(t.Context(), seriesID)
	require.NoError(t, err)
	require.True(t, seriesRefreshEntryDue(t, db, seriesID),
		"new input after the maximum wait must not postpone a due refresh")
}

func seriesRefreshEntryDue(t *testing.T, db *database.DB, seriesID string) bool {
	t.Helper()
	var due bool
	require.NoError(t, db.GetContext(t.Context(), &due, `
		SELECT next_attempt_at <= clock_timestamp()
		FROM series_metadata_refresh_intent WHERE series_id = $1
	`, seriesID))
	return due
}

func TestSeriesRefresh_DifferentSeriesRunInTwoPoolsConcurrently_Integration(t *testing.T) {
	db, intents := setupRefreshIntentFixture(t)
	secondDB, err := database.NewDB(setupPostgresTestEnv(t).Cfg.DSN())
	require.NoError(t, err)
	t.Cleanup(func() { _ = secondDB.Close() })
	for _, seriesID := range []string{"refresh-series-a", "refresh-series-b"} {
		forceSeriesRefreshDue(t, db, seriesID)
	}
	created, err := intents.EnsurePendingTasks(t.Context(), 2)
	require.NoError(t, err)
	require.EqualValues(t, 2, created)

	started := make(chan string, 2)
	release := make(chan struct{})
	var releaseOnce sync.Once
	handler := taskpool.TaskHandlerFunc(func(ctx context.Context, task *model.Task) error {
		seriesID, _ := task.Data["seriesId"].(string)
		select {
		case started <- seriesID:
		case <-ctx.Done():
			return ctx.Err()
		}
		select {
		case <-release:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	})
	firstPool := taskpool.NewPool(1, 10*time.Millisecond, NewTaskRepository(db), handler)
	secondPool := taskpool.NewPool(1, 10*time.Millisecond, NewTaskRepository(secondDB), handler)
	firstPool.Start(context.Background())
	secondPool.Start(context.Background())
	t.Cleanup(func() {
		firstPool.BeginDrain()
		secondPool.BeginDrain()
		releaseOnce.Do(func() { close(release) })
		stopCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		require.NoError(t, firstPool.Stop(stopCtx))
		require.NoError(t, secondPool.Stop(stopCtx))
	})

	waitCtx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	running := make(map[string]struct{}, 2)
	for len(running) < 2 {
		select {
		case seriesID := <-started:
			require.NotEmpty(t, seriesID)
			running[seriesID] = struct{}{}
		case <-waitCtx.Done():
			t.Fatalf("two independent pools did not run different series concurrently: %v", waitCtx.Err())
		}
	}
	require.Contains(t, running, "refresh-series-a")
	require.Contains(t, running, "refresh-series-b")
	var owners []string
	require.NoError(t, db.SelectContext(t.Context(), &owners, `
		SELECT owner_id FROM task
		WHERE type = 'REFRESH_SERIES_METADATA' AND status = 'RUNNING'
		ORDER BY unique_id
	`))
	require.Len(t, owners, 2)
	require.NotEqual(t, owners[0], owners[1])
	firstPool.BeginDrain()
	secondPool.BeginDrain()
	releaseOnce.Do(func() { close(release) })
}
