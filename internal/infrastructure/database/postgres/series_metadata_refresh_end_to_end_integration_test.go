package postgres

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/service"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/metadata"
	taskhandler "github.com/ha1baraOnly/komga-next/internal/interfaces/task"
	"github.com/stretchr/testify/require"
)

func TestSeriesRefresh_ProviderOnlyRequestSurvivesRestartWithoutEvents_Integration(t *testing.T) {
	env := setupPostgresTestEnv(t)
	db := env.DB
	truncateTables(t, db, "series", "library", "task", "collection")
	seriesDir := t.TempDir()
	bookPath := filepath.Join(seriesDir, "Book.cbz")
	writeRefreshComicInfoFixture(t, bookPath, `<ComicInfo><Series>Provider Title</Series><SeriesGroup>Imported Group</SeriesGroup></ComicInfo>`)
	seriesID, bookID, libraryID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	_, err := db.ExecContext(t.Context(), `INSERT INTO library
		(id, name, root, import_comic_info_book, import_comic_info_series,
		 import_comic_info_collection, import_epub_series, import_mylar_series, created_at, updated_at)
		VALUES ($1, 'library', $2, false, true, true, false, false, now(), now())`, libraryID, seriesDir)
	require.NoError(t, err)
	_, err = db.ExecContext(t.Context(), `INSERT INTO series
		(id, library_id, name, url, file_last_modified, book_count, one_shot, created_at, updated_at)
		VALUES ($1, $2, 'series', $3, now(), 1, false, now(), now())`, seriesID, libraryID, seriesDir)
	require.NoError(t, err)
	require.NoError(t, NewSeriesMetadataRepository(db).Upsert(t.Context(), &model.SeriesMetadata{
		SeriesID: seriesID, Title: "Before Provider", TitleSort: "Before Provider",
	}))
	require.NoError(t, NewBookRepository(db).Upsert(t.Context(), &model.Book{
		ID: bookID, SeriesID: seriesID, LibraryID: libraryID, Name: "Book", URL: bookPath,
		FileLastModified: time.Now().UTC(),
	}))
	require.NoError(t, NewBookMetadataRepository(db).Upsert(t.Context(), &model.BookMetadata{
		BookID: bookID, Title: "Book", Number: "1",
	}))
	_, err = db.ExecContext(t.Context(), `INSERT INTO media
		(book_id, status, media_type, created_at, updated_at)
		VALUES ($1, 'READY', 'application/vnd.comicbook+zip', now(), now())`, bookID)
	require.NoError(t, err)
	metadataRowBefore := refreshRowIdentity(t, db, `SELECT ctid::text FROM book_metadata WHERE book_id=$1`, bookID)

	// Book metadata can be a no-op while ComicInfo still has series and
	// collection data. Request and successful finish each leave durable intent.
	bookTask := &model.Task{Type: model.TaskTypeRefreshBookMetadata, Status: model.TaskStatusPending,
		Priority: model.TaskPriorityHighestValue, Data: model.JsonMap{"bookId": bookID}}
	tasks := NewTaskRepository(db)
	require.NoError(t, tasks.Create(t.Context(), bookTask))
	claimed, err := tasks.ClaimPending(t.Context(), "before-restart", 1)
	require.NoError(t, err)
	require.Len(t, claimed, 1)
	require.Equal(t, bookTask.ID, claimed[0].ID)
	finished, err := tasks.FinishLeased(t.Context(), claimed[0].Lease(), model.TaskStatusCompleted, "")
	require.NoError(t, err)
	require.True(t, finished)
	require.Equal(t, metadataRowBefore, refreshRowIdentity(t, db, `SELECT ctid::text FROM book_metadata WHERE book_id=$1`, bookID))

	// No EventBus/listener is running. A new repository/handler connection
	// reconstructs the managed task from the persisted intent.
	restartedDB, err := database.NewDB(env.Cfg.DSN())
	require.NoError(t, err)
	t.Cleanup(func() { _ = restartedDB.Close() })
	restartedIntent := NewSeriesMetadataRefreshIntentRepository(restartedDB)
	forceSeriesRefreshDue(t, db, seriesID)
	created, err := restartedIntent.EnsurePendingTasks(t.Context(), 10)
	require.NoError(t, err)
	require.EqualValues(t, 1, created)
	restartedTasks := NewTaskRepository(restartedDB)
	claimed, err = restartedTasks.ClaimPending(t.Context(), "after-restart", 1)
	require.NoError(t, err)
	require.Len(t, claimed, 1)
	require.Equal(t, model.TaskTypeRefreshSeriesMetadata, claimed[0].Type)
	lifecycle := service.NewSeriesMetadataLifecycle(
		NewSeriesRepository(restartedDB), NewBookMetadataRepository(restartedDB),
		NewBookRepository(restartedDB), service.NewMetadataAggregator(), nil,
		service.WithSeriesMetadataProviderRepositories(NewLibraryRepository(restartedDB.DB), NewMediaRepository(restartedDB)),
	)
	handler := taskhandler.NewHandler(nil, nil, nil, nil, nil, nil, lifecycle,
		nil, nil, nil, nil, nil, nil, nil)
	handler.SetSeriesMetadataRefresh(restartedIntent, NewSeriesMetadataRefreshWriter(restartedDB))
	require.NoError(t, handler.Handle(t.Context(), claimed[0]))
	finished, err = restartedTasks.FinishLeased(t.Context(), claimed[0].Lease(), model.TaskStatusCompleted, "")
	require.NoError(t, err)
	require.True(t, finished)
	var title string
	require.NoError(t, db.GetContext(t.Context(), &title, `SELECT title FROM series_metadata WHERE series_id=$1`, seriesID))
	require.Equal(t, "Provider Title", title)
	var collection model.SeriesCollection
	require.NoError(t, db.GetContext(t.Context(), &collection, `SELECT * FROM collection WHERE name='Imported Group'`))
	require.Equal(t, model.StringSlice{seriesID}, collection.SeriesIDs)
	require.Equal(t, metadataRowBefore, refreshRowIdentity(t, db, `SELECT ctid::text FROM book_metadata WHERE book_id=$1`, bookID))
	intent, err := restartedIntent.FindBySeriesID(t.Context(), seriesID)
	require.NoError(t, err)
	require.Equal(t, intent.DesiredGeneration, intent.AppliedGeneration)
}

func TestSeriesRefresh_BurstRequestsExecuteOneProviderPass_Integration(t *testing.T) {
	for _, burstSize := range []int{1, 10, 50} {
		t.Run(fmt.Sprintf("N=%d", burstSize), func(t *testing.T) {
			db := setupPostgresTestDB(t)
			truncateTables(t, db, "series", "library", "task", "collection")
			seriesDir := t.TempDir()
			bookPath := filepath.Join(seriesDir, "Book.cbz")
			writeRefreshComicInfoFixture(t, bookPath, `<ComicInfo><Series>Burst Title</Series></ComicInfo>`)
			seriesID, bookID, libraryID := uuid.NewString(), uuid.NewString(), uuid.NewString()
			_, err := db.ExecContext(t.Context(), `INSERT INTO library
				(id, name, root, import_comic_info_series, import_comic_info_collection,
				 import_epub_series, import_mylar_series, created_at, updated_at)
				VALUES ($1, 'library', $2, true, false, false, false, now(), now())`, libraryID, seriesDir)
			require.NoError(t, err)
			_, err = db.ExecContext(t.Context(), `INSERT INTO series
				(id, library_id, name, url, file_last_modified, book_count, one_shot, created_at, updated_at)
				VALUES ($1, $2, 'series', $3, now(), 1, false, now(), now())`, seriesID, libraryID, seriesDir)
			require.NoError(t, err)
			require.NoError(t, NewSeriesMetadataRepository(db).Upsert(t.Context(), &model.SeriesMetadata{
				SeriesID: seriesID, Title: "Before Burst", TitleSort: "Before Burst",
			}))
			require.NoError(t, NewBookRepository(db).Upsert(t.Context(), &model.Book{
				ID: bookID, SeriesID: seriesID, LibraryID: libraryID, Name: "Book", URL: bookPath,
				FileLastModified: time.Now().UTC(),
			}))
			require.NoError(t, NewBookMetadataRepository(db).Upsert(t.Context(), &model.BookMetadata{
				BookID: bookID, Title: "Book", Number: "1",
			}))
			_, err = db.ExecContext(t.Context(), `INSERT INTO media
				(book_id, status, media_type, created_at, updated_at)
				VALUES ($1, 'READY', 'application/vnd.comicbook+zip', now(), now())`, bookID)
			require.NoError(t, err)

			tasks := NewTaskRepository(db)
			var taskID string
			for i := 0; i < burstSize; i++ {
				request := &model.Task{Type: model.TaskTypeRefreshSeriesMetadata, Status: model.TaskStatusPending,
					Priority: model.TaskPriorityHighValue, Data: model.JsonMap{"seriesId": seriesID}}
				require.NoError(t, tasks.Create(t.Context(), request))
				if i == 0 {
					taskID = request.ID
				} else {
					require.Equal(t, taskID, request.ID)
				}
			}
			var activeCount int
			require.NoError(t, db.GetContext(t.Context(), &activeCount, `SELECT count(*) FROM task
				WHERE type=$1 AND unique_id=$2 AND status IN ('PENDING', 'RUNNING')`,
				model.TaskTypeRefreshSeriesMetadata, "series-metadata:"+seriesID))
			require.Equal(t, 1, activeCount)
			forceSeriesRefreshDue(t, db, seriesID)
			claimed, err := tasks.ClaimPending(t.Context(), "burst-owner", 1)
			require.NoError(t, err)
			require.Len(t, claimed, 1)
			require.Equal(t, taskID, claimed[0].ID)

			providerReads := 0
			lifecycle := service.NewSeriesMetadataLifecycle(
				NewSeriesRepository(db), NewBookMetadataRepository(db), NewBookRepository(db),
				service.NewMetadataAggregator(), nil,
				service.WithSeriesMetadataProviderRepositories(NewLibraryRepository(db.DB), NewMediaRepository(db)),
				service.WithSeriesMetadataComicInfoReader(func(path string) (*metadata.ComicInfo, error) {
					providerReads++
					return metadata.ReadComicInfoFromZip(path)
				}),
			)
			handler := taskhandler.NewHandler(nil, nil, nil, nil, nil, nil, lifecycle,
				nil, nil, nil, nil, nil, nil, nil)
			intentRepo := NewSeriesMetadataRefreshIntentRepository(db)
			handler.SetSeriesMetadataRefresh(intentRepo, NewSeriesMetadataRefreshWriter(db))
			require.NoError(t, handler.Handle(t.Context(), claimed[0]))
			finished, err := tasks.FinishLeased(t.Context(), claimed[0].Lease(), model.TaskStatusCompleted, "")
			require.NoError(t, err)
			require.True(t, finished)
			require.Equal(t, 1, providerReads)
			intent, err := intentRepo.FindBySeriesID(t.Context(), seriesID)
			require.NoError(t, err)
			require.Equal(t, intent.DesiredGeneration, intent.AppliedGeneration)
			created, err := intentRepo.EnsurePendingTasks(t.Context(), 10)
			require.NoError(t, err)
			require.Zero(t, created)
			var title string
			require.NoError(t, db.GetContext(t.Context(), &title,
				`SELECT title FROM series_metadata WHERE series_id=$1`, seriesID))
			require.Equal(t, "Burst Title", title)
		})
	}
}

func writeRefreshComicInfoFixture(t *testing.T, path, xml string) {
	t.Helper()
	file, err := os.Create(path)
	require.NoError(t, err)
	writer := zip.NewWriter(file)
	entry, err := writer.Create("ComicInfo.xml")
	require.NoError(t, err)
	_, err = io.WriteString(entry, xml)
	require.NoError(t, err)
	require.NoError(t, writer.Close())
	require.NoError(t, file.Close())
}
