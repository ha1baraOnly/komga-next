package postgres

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/service"
	"github.com/stretchr/testify/require"
)

func TestSeriesMetadataRefreshWriter_FencesOldGenerationAndLease_Integration(t *testing.T) {
	db := setupPostgresTestDB(t)
	truncateTables(t, db, "series", "task", "collection")
	seriesID := uuid.NewString()
	_, err := db.ExecContext(t.Context(), `INSERT INTO series (id, name, url, one_shot) VALUES ($1, 'series', '/tmp/series', false)`, seriesID)
	require.NoError(t, err)
	metadataRepo := NewSeriesMetadataRepository(db)
	require.NoError(t, metadataRepo.Upsert(t.Context(), &model.SeriesMetadata{SeriesID: seriesID, Title: "initial"}))

	intentRepo := NewSeriesMetadataRefreshIntentRepository(db)
	intent, err := intentRepo.FindBySeriesID(t.Context(), seriesID)
	require.NoError(t, err)
	require.NotNil(t, intent, "series insert must record intent in its transaction")

	taskID := uuid.NewString()
	_, err = db.ExecContext(t.Context(), `INSERT INTO task
		(id, type, unique_id, priority, status, data, owner_id, lease_generation, created_at)
		VALUES ($1, $2, $3, 1, 'RUNNING', $4, 'owner-a', 1, now())`,
		taskID, model.TaskTypeRefreshSeriesMetadata, "series-metadata:"+seriesID, model.JsonMap{"seriesId": seriesID})
	require.NoError(t, err)
	writer := NewSeriesMetadataRefreshWriter(db)
	firstLease := model.TaskLease{ID: taskID, OwnerID: "owner-a", Generation: 1}
	firstTitle := "first"
	first := &model.BookMetadataAggregation{SeriesID: seriesID, Summary: "first", Authors: model.Authors{{Name: "Alice", Role: "writer"}}}
	applied, changed, err := writer.Apply(t.Context(), firstLease, seriesID, intent.DesiredGeneration,
		first, []*model.SeriesMetadataPatch{{Title: &firstTitle}}, []string{"Imported"})
	require.NoError(t, err)
	require.True(t, applied)
	require.True(t, changed)
	assertRefreshWriterContent(t, db, seriesID, "first", "first", "writer", 1)

	secondGeneration, err := intentRepo.MarkDirty(t.Context(), seriesID)
	require.NoError(t, err)
	_, err = db.ExecContext(t.Context(), `UPDATE task SET owner_id='owner-b', lease_generation=2 WHERE id=$1`, taskID)
	require.NoError(t, err)
	secondLease := model.TaskLease{ID: taskID, OwnerID: "owner-b", Generation: 2}
	secondTitle := "second"
	second := &model.BookMetadataAggregation{SeriesID: seriesID, Summary: "second", Authors: model.Authors{{Name: "Alice", Role: "artist"}}}
	applied, changed, err = writer.Apply(t.Context(), firstLease, seriesID, intent.DesiredGeneration,
		first, []*model.SeriesMetadataPatch{{Title: &firstTitle}}, []string{"Stale"})
	require.NoError(t, err)
	require.False(t, applied)
	require.False(t, changed)
	applied, changed, err = writer.Apply(t.Context(), secondLease, seriesID, secondGeneration,
		second, []*model.SeriesMetadataPatch{{Title: &secondTitle}}, []string{"Imported"})
	require.NoError(t, err)
	require.True(t, applied)
	require.True(t, changed)
	assertRefreshWriterContent(t, db, seriesID, "second", "second", "artist", 1)
	beforeSeries := refreshRowIdentity(t, db, `SELECT ctid::text FROM series_metadata WHERE series_id=$1`, seriesID)
	beforeAggregation := refreshRowIdentity(t, db, `SELECT ctid::text FROM book_metadata_aggregation WHERE series_id=$1`, seriesID)
	beforeAuthor := refreshRowIdentity(t, db, `SELECT ctid::text FROM book_metadata_aggregation_author WHERE series_id=$1`, seriesID)
	beforeCollection := refreshRowIdentity(t, db, `SELECT ctid::text FROM collection WHERE name=$1`, "Imported")
	thirdGeneration, err := intentRepo.MarkDirty(t.Context(), seriesID)
	require.NoError(t, err)
	_, err = db.ExecContext(t.Context(), `UPDATE task SET lease_generation=3 WHERE id=$1`, taskID)
	require.NoError(t, err)
	applied, changed, err = writer.Apply(t.Context(), model.TaskLease{ID: taskID, OwnerID: "owner-b", Generation: 3},
		seriesID, thirdGeneration, second, []*model.SeriesMetadataPatch{{Title: &secondTitle}}, []string{"Imported"})
	require.NoError(t, err)
	require.True(t, applied)
	require.False(t, changed, "an equal result must only advance the intent")
	require.Equal(t, beforeSeries, refreshRowIdentity(t, db, `SELECT ctid::text FROM series_metadata WHERE series_id=$1`, seriesID))
	require.Equal(t, beforeAggregation, refreshRowIdentity(t, db, `SELECT ctid::text FROM book_metadata_aggregation WHERE series_id=$1`, seriesID))
	require.Equal(t, beforeAuthor, refreshRowIdentity(t, db, `SELECT ctid::text FROM book_metadata_aggregation_author WHERE series_id=$1`, seriesID))
	require.Equal(t, beforeCollection, refreshRowIdentity(t, db, `SELECT ctid::text FROM collection WHERE name=$1`, "Imported"))

	// A late first attempt cannot rewrite any of the three derived targets.
	applied, changed, err = writer.Apply(t.Context(), firstLease, seriesID, intent.DesiredGeneration,
		first, []*model.SeriesMetadataPatch{{Title: &firstTitle}}, []string{"Stale"})
	require.NoError(t, err)
	require.False(t, applied)
	require.False(t, changed)
	assertRefreshWriterContent(t, db, seriesID, "second", "second", "artist", 1)
}

func TestSeriesMetadataRefreshWriter_NewGenerationInvalidatesComputedResult_Integration(t *testing.T) {
	db := setupPostgresTestDB(t)
	truncateTables(t, db, "series", "task", "collection")
	seriesID := uuid.NewString()
	_, err := db.ExecContext(t.Context(), `INSERT INTO series (id, name, url, one_shot) VALUES ($1, 'series', '/tmp/series', false)`, seriesID)
	require.NoError(t, err)
	require.NoError(t, NewSeriesMetadataRepository(db).Upsert(t.Context(), &model.SeriesMetadata{SeriesID: seriesID, Title: "initial"}))
	intentRepo := NewSeriesMetadataRefreshIntentRepository(db)
	intent, err := intentRepo.FindBySeriesID(t.Context(), seriesID)
	require.NoError(t, err)
	taskID := uuid.NewString()
	_, err = db.ExecContext(t.Context(), `INSERT INTO task
		(id, type, unique_id, priority, status, data, owner_id, lease_generation, created_at)
		VALUES ($1, $2, $3, 1, 'RUNNING', $4, 'owner', 1, now())`,
		taskID, model.TaskTypeRefreshSeriesMetadata, "series-metadata:"+seriesID, model.JsonMap{"seriesId": seriesID})
	require.NoError(t, err)
	_, err = intentRepo.MarkDirty(t.Context(), seriesID)
	require.NoError(t, err)
	title := "obsolete"
	applied, changed, err := NewSeriesMetadataRefreshWriter(db).Apply(t.Context(),
		model.TaskLease{ID: taskID, OwnerID: "owner", Generation: 1}, seriesID, intent.DesiredGeneration,
		&model.BookMetadataAggregation{SeriesID: seriesID, Summary: "obsolete"},
		[]*model.SeriesMetadataPatch{{Title: &title}}, []string{"Obsolete"})
	require.NoError(t, err)
	require.False(t, applied)
	require.False(t, changed)
	var titleStored string
	require.NoError(t, db.GetContext(t.Context(), &titleStored, `SELECT title FROM series_metadata WHERE series_id=$1`, seriesID))
	require.Equal(t, "initial", titleStored)
	var count int
	require.NoError(t, db.GetContext(t.Context(), &count, `SELECT count(*) FROM book_metadata_aggregation WHERE series_id=$1`, seriesID))
	require.Zero(t, count)
	require.NoError(t, db.GetContext(t.Context(), &count, `SELECT count(*) FROM collection WHERE name='Obsolete'`))
	require.Zero(t, count)
}

func TestSeriesMetadataRefreshWriter_IntermediatePatchesRestoreOriginalWithoutDML_Integration(t *testing.T) {
	db := setupPostgresTestDB(t)
	truncateTables(t, db, "series", "task", "collection")
	seriesID := uuid.NewString()
	_, err := db.ExecContext(t.Context(), `INSERT INTO series (id, name, url, one_shot)
		VALUES ($1, 'series', '/tmp/series', false)`, seriesID)
	require.NoError(t, err)
	initialCount := 12
	require.NoError(t, NewSeriesMetadataRepository(db).Upsert(t.Context(), &model.SeriesMetadata{
		SeriesID: seriesID, Title: "unchanged", TotalBookCount: &initialCount,
	}))
	aggregation := &model.BookMetadataAggregation{SeriesID: seriesID}
	require.NoError(t, NewBookMetadataAggregationRepository(db).Upsert(t.Context(), aggregation))
	intentRepo := NewSeriesMetadataRefreshIntentRepository(db)
	intent, err := intentRepo.FindBySeriesID(t.Context(), seriesID)
	require.NoError(t, err)
	taskID := uuid.NewString()
	_, err = db.ExecContext(t.Context(), `INSERT INTO task
		(id, type, unique_id, priority, status, data, owner_id, lease_generation, created_at)
		VALUES ($1, $2, $3, 1, 'RUNNING', $4, 'owner', 1, now())`,
		taskID, model.TaskTypeRefreshSeriesMetadata, "series-metadata:"+seriesID,
		model.JsonMap{"seriesId": seriesID})
	require.NoError(t, err)
	before := refreshRowIdentity(t, db, `SELECT ctid::text FROM series_metadata WHERE series_id=$1`, seriesID)

	intermediateCount := 1
	applied, changed, err := NewSeriesMetadataRefreshWriter(db).Apply(t.Context(),
		model.TaskLease{ID: taskID, OwnerID: "owner", Generation: 1}, seriesID,
		intent.DesiredGeneration, aggregation,
		[]*model.SeriesMetadataPatch{
			{TotalBookCount: &intermediateCount},
			{TotalBookCount: &initialCount},
		}, nil)
	require.NoError(t, err)
	require.True(t, applied)
	require.False(t, changed)
	require.Equal(t, before, refreshRowIdentity(t, db,
		`SELECT ctid::text FROM series_metadata WHERE series_id=$1`, seriesID))
	var storedCount int
	require.NoError(t, db.GetContext(t.Context(), &storedCount,
		`SELECT total_book_count FROM series_metadata WHERE series_id=$1`, seriesID))
	require.Equal(t, initialCount, storedCount)
}

func TestSeriesMetadataRefreshWriter_SourceTriggerAndLastBookCleanup_Integration(t *testing.T) {
	db := setupPostgresTestDB(t)
	truncateTables(t, db, "series", "task", "collection")
	seriesID, bookID, libraryID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	_, err := db.ExecContext(t.Context(), `INSERT INTO library (id, name, root) VALUES ($1, 'library', '/tmp')`, libraryID)
	require.NoError(t, err)
	_, err = db.ExecContext(t.Context(), `INSERT INTO series
		(id, library_id, name, url, file_last_modified, book_count, one_shot, created_at, updated_at)
		VALUES ($1, $2, 'series', '/tmp/series', now(), 1, false, now(), now())`, seriesID, libraryID)
	require.NoError(t, err)
	require.NoError(t, NewSeriesMetadataRepository(db).Upsert(t.Context(), &model.SeriesMetadata{SeriesID: seriesID, Title: "series"}))
	require.NoError(t, NewBookRepository(db).Upsert(t.Context(), &model.Book{
		ID: bookID, SeriesID: seriesID, LibraryID: libraryID, Name: "book", URL: "/tmp/book.cbz",
	}))
	require.NoError(t, NewBookMetadataRepository(db).Upsert(t.Context(), &model.BookMetadata{
		BookID: bookID, Summary: "from active book", Authors: model.Authors{{Name: "Author", Role: "writer"}},
		Tags: model.StringSlice{"tag"},
	}))
	intentRepo := NewSeriesMetadataRefreshIntentRepository(db)
	intent, err := intentRepo.FindBySeriesID(t.Context(), seriesID)
	require.NoError(t, err)
	require.GreaterOrEqual(t, intent.DesiredGeneration, int64(3), "series, book and metadata writes must mark without EventBus")

	taskID := uuid.NewString()
	_, err = db.ExecContext(t.Context(), `INSERT INTO task
		(id, type, unique_id, priority, status, data, owner_id, lease_generation, created_at)
		VALUES ($1, $2, $3, 1, 'RUNNING', $4, 'owner', 1, now())`,
		taskID, model.TaskTypeRefreshSeriesMetadata, "series-metadata:"+seriesID, model.JsonMap{"seriesId": seriesID})
	require.NoError(t, err)
	lifecycle := service.NewSeriesMetadataLifecycle(
		NewSeriesRepository(db), NewBookMetadataRepository(db), NewBookRepository(db),
		service.NewMetadataAggregator(), nil,
	)
	computed, err := lifecycle.ComputeRefresh(t.Context(), seriesID)
	require.NoError(t, err)
	require.Equal(t, 1, computed.ActiveBookCount)
	applied, changed, err := NewSeriesMetadataRefreshWriter(db).Apply(t.Context(),
		model.TaskLease{ID: taskID, OwnerID: "owner", Generation: 1}, seriesID,
		intent.DesiredGeneration, computed.Aggregation, computed.Patches, computed.Collections)
	require.NoError(t, err)
	require.True(t, applied)
	require.True(t, changed)

	_, err = db.ExecContext(t.Context(), `UPDATE book SET deleted_date = now() WHERE id = $1`, bookID)
	require.NoError(t, err)
	newIntent, err := intentRepo.FindBySeriesID(t.Context(), seriesID)
	require.NoError(t, err)
	require.Greater(t, newIntent.DesiredGeneration, intent.DesiredGeneration)
	_, err = db.ExecContext(t.Context(), `UPDATE task SET lease_generation=2 WHERE id=$1`, taskID)
	require.NoError(t, err)
	computed, err = lifecycle.ComputeRefresh(t.Context(), seriesID)
	require.NoError(t, err)
	require.Zero(t, computed.ActiveBookCount)
	applied, changed, err = NewSeriesMetadataRefreshWriter(db).Apply(t.Context(),
		model.TaskLease{ID: taskID, OwnerID: "owner", Generation: 2}, seriesID,
		newIntent.DesiredGeneration, computed.Aggregation, computed.Patches, computed.Collections)
	require.NoError(t, err)
	require.True(t, applied)
	require.True(t, changed)
	var count int
	var summary string
	require.NoError(t, db.GetContext(t.Context(), &count, `SELECT total_book_count FROM series_metadata WHERE series_id=$1`, seriesID))
	require.Zero(t, count)
	require.NoError(t, db.GetContext(t.Context(), &summary, `SELECT summary FROM book_metadata_aggregation WHERE series_id=$1`, seriesID))
	require.Empty(t, summary)
	require.NoError(t, db.GetContext(t.Context(), &count, `SELECT count(*) FROM book_metadata_aggregation_author WHERE series_id=$1`, seriesID))
	require.Zero(t, count)
	require.NoError(t, db.GetContext(t.Context(), &count, `SELECT count(*) FROM book_metadata_aggregation_tag WHERE series_id=$1`, seriesID))
	require.Zero(t, count)
}

func assertRefreshWriterContent(t *testing.T, db refreshWriterTestDB, seriesID, title, summary, role string, collectionCount int) {
	t.Helper()
	var storedTitle, storedSummary, storedRole string
	require.NoError(t, db.GetContext(t.Context(), &storedTitle, `SELECT title FROM series_metadata WHERE series_id=$1`, seriesID))
	require.NoError(t, db.GetContext(t.Context(), &storedSummary, `SELECT summary FROM book_metadata_aggregation WHERE series_id=$1`, seriesID))
	require.NoError(t, db.GetContext(t.Context(), &storedRole, `SELECT role FROM book_metadata_aggregation_author WHERE series_id=$1`, seriesID))
	require.Equal(t, title, storedTitle)
	require.Equal(t, summary, storedSummary)
	require.Equal(t, role, storedRole)
	var count int
	require.NoError(t, db.GetContext(t.Context(), &count, `SELECT count(*) FROM collection WHERE name='Imported'`))
	require.Equal(t, collectionCount, count)
	require.NoError(t, db.GetContext(t.Context(), &count, `SELECT count(*) FROM collection WHERE name='Stale'`))
	require.Zero(t, count)
}

type refreshWriterTestDB interface {
	GetContext(ctx context.Context, dest any, query string, args ...any) error
}

func refreshRowIdentity(t *testing.T, db refreshWriterTestDB, query, seriesID string) string {
	t.Helper()
	var identity string
	require.NoError(t, db.GetContext(t.Context(), &identity, query, seriesID))
	return identity
}
