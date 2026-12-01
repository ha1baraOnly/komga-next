package database

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/infrastructure/database/migrations"
	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/require"
)

func newSearchMigrationTestDB(t *testing.T) *DB {
	t.Helper()
	admin := setupTestDB(t)
	name := uniqueTableName("search_docs")
	_, err := admin.DB.ExecContext(t.Context(), "CREATE DATABASE "+name)
	require.NoError(t, err)
	cfg := *admin.Cfg
	cfg.Name = name
	db, err := NewDB(cfg.DSN())
	if err != nil {
		_, _ = admin.DB.ExecContext(context.Background(), "DROP DATABASE "+name+" WITH (FORCE)")
		require.NoError(t, err)
	}
	t.Cleanup(func() {
		_ = db.Close()
		_, dropErr := admin.DB.ExecContext(context.Background(), "DROP DATABASE "+name+" WITH (FORCE)")
		require.NoError(t, dropErr)
	})
	return db
}

// importRowsWithoutSearchDocuments reproduces a database filled by a bulk importer
// (for example the SQLite migrator): the baseline schema exists, rows were written
// without maintaining search documents, and activation has not happened yet.
func importRowsWithoutSearchDocuments(t *testing.T, db *DB, seed func()) {
	t.Helper()
	goose.SetBaseFS(migrations.MainMigrations)
	require.NoError(t, goose.SetDialect("postgres"))
	require.NoError(t, goose.UpToContext(t.Context(), db.DB.DB, "main", searchDocumentSchemaVersion))
	triggers := []struct{ table, trigger string }{
		{"book", "search_book_source"},
		{"series", "search_series_source"},
		{"book_metadata", "search_book_metadata_source"},
		{"series_metadata", "search_series_metadata_source"},
		{"book_metadata_aggregation_author", "search_series_author_source"},
	}
	for _, trg := range triggers {
		_, err := db.ExecContext(t.Context(), fmt.Sprintf(`ALTER TABLE public.%s DISABLE TRIGGER %s`, trg.table, trg.trigger))
		require.NoError(t, err)
	}
	seed()
	for _, trg := range triggers {
		_, err := db.ExecContext(t.Context(), fmt.Sprintf(`ALTER TABLE public.%s ENABLE TRIGGER %s`, trg.table, trg.trigger))
		require.NoError(t, err)
	}
	_, err := db.ExecContext(t.Context(), `
		TRUNCATE public.book_search_document, public.series_search_document, public.search_document_activation
	`)
	require.NoError(t, err)
}

func searchDocumentMatches(t *testing.T, db *DB, table, idColumn, id, term string) bool {
	t.Helper()
	var matches bool
	query := fmt.Sprintf(`SELECT document @@ websearch_to_tsquery('simple', $2) FROM %s WHERE %s = $1`, table, idColumn)
	require.NoError(t, db.GetContext(t.Context(), &matches, query, id, term))
	return matches
}

func assertCurrentSearchDocument(t *testing.T, db *DB, entity, id string) {
	t.Helper()
	var equal bool
	if entity == "book" {
		require.NoError(t, db.GetContext(t.Context(), &equal, `
			SELECT document = public.compute_book_search_document(book_id)
			FROM public.book_search_document WHERE book_id = $1
		`, id))
	} else {
		require.NoError(t, db.GetContext(t.Context(), &equal, `
			SELECT document = public.compute_series_search_document(series_id)
			FROM public.series_search_document WHERE series_id = $1
		`, id))
	}
	require.True(t, equal, "%s %s document is stale", entity, id)
}

func TestSearchDocuments_SourceTriggersAndRollback(t *testing.T) {
	db := newSearchMigrationTestDB(t)
	require.NoError(t, RunMigrationsContext(t.Context(), db, slog.Default()))
	require.NoError(t, ValidateSearchDocumentIndexes(t.Context(), db))

	_, err := db.ExecContext(t.Context(), `
		INSERT INTO series(id, name) VALUES ('series-a', 'Series Name'), ('series-b', 'Other Series')
	`)
	require.NoError(t, err)
	_, err = db.ExecContext(t.Context(), `INSERT INTO book(id, series_id, name) VALUES ('book-a', 'series-a', 'File Name')`)
	require.NoError(t, err)
	require.True(t, searchDocumentMatches(t, db, "public.book_search_document", "book_id", "book-a", "File"))
	require.True(t, searchDocumentMatches(t, db, "public.series_search_document", "series_id", "series-a", "Series"))

	_, err = db.ExecContext(t.Context(), `
		INSERT INTO book_metadata(book_id, title, summary, authors)
		VALUES ('book-a', 'Book Title', 'Book Summary', convert_to('[{"name":"Book Author"}]', 'UTF8'))
	`)
	require.NoError(t, err)
	for _, term := range []string{"Title", "Summary", "Author", "File"} {
		require.True(t, searchDocumentMatches(t, db, "public.book_search_document", "book_id", "book-a", term), term)
	}
	_, err = db.ExecContext(t.Context(), `UPDATE book SET name = 'Renamed File' WHERE id = 'book-a'`)
	require.NoError(t, err)
	require.False(t, searchDocumentMatches(t, db, "public.book_search_document", "book_id", "book-a", "File Name"))
	require.True(t, searchDocumentMatches(t, db, "public.book_search_document", "book_id", "book-a", "Renamed"))
	_, err = db.ExecContext(t.Context(), `UPDATE book_metadata SET authors = convert_to('[]', 'UTF8'), title='Revised' WHERE book_id = 'book-a'`)
	require.NoError(t, err)
	require.False(t, searchDocumentMatches(t, db, "public.book_search_document", "book_id", "book-a", "Author"))
	require.True(t, searchDocumentMatches(t, db, "public.book_search_document", "book_id", "book-a", "Revised"))
	_, err = db.ExecContext(t.Context(), `UPDATE book_metadata SET authors = convert_to('null', 'UTF8') WHERE book_id = 'book-a'`)
	require.NoError(t, err, "JSON null represents an empty legacy authors list")
	require.False(t, searchDocumentMatches(t, db, "public.book_search_document", "book_id", "book-a", "Author"))

	_, err = db.ExecContext(t.Context(), `INSERT INTO series_metadata(series_id, title, summary) VALUES ('series-a', 'Series Title', 'Series Summary')`)
	require.NoError(t, err)
	_, err = db.ExecContext(t.Context(), `INSERT INTO book_metadata_aggregation_author(series_id, name, role) VALUES ('series-a', 'Series Author', 'writer')`)
	require.NoError(t, err)
	for _, term := range []string{"Title", "Summary", "Author"} {
		require.True(t, searchDocumentMatches(t, db, "public.series_search_document", "series_id", "series-a", term), term)
	}
	_, err = db.ExecContext(t.Context(), `UPDATE book_metadata_aggregation_author SET series_id='series-b' WHERE series_id='series-a'`)
	require.NoError(t, err)
	require.False(t, searchDocumentMatches(t, db, "public.series_search_document", "series_id", "series-a", "Author"))
	require.True(t, searchDocumentMatches(t, db, "public.series_search_document", "series_id", "series-b", "Author"))
	_, err = db.ExecContext(t.Context(), `DELETE FROM book_metadata_aggregation_author WHERE series_id='series-b'`)
	require.NoError(t, err)
	require.False(t, searchDocumentMatches(t, db, "public.series_search_document", "series_id", "series-b", "Author"))

	_, err = db.ExecContext(t.Context(), `UPDATE book_metadata SET authors = convert_to('{bad', 'UTF8') WHERE book_id='book-a'`)
	require.ErrorContains(t, err, "invalid authors JSON for book book-a")
	assertCurrentSearchDocument(t, db, "book", "book-a")
	tx, err := db.BeginTxx(t.Context(), nil)
	require.NoError(t, err)
	_, err = tx.ExecContext(t.Context(), `UPDATE book SET name='Uncommitted Name' WHERE id='book-a'`)
	require.NoError(t, err)
	require.NoError(t, tx.Rollback())
	require.False(t, searchDocumentMatches(t, db, "public.book_search_document", "book_id", "book-a", "Uncommitted"))
	assertCurrentSearchDocument(t, db, "book", "book-a")
	assertCurrentSearchDocument(t, db, "series", "series-a")
	assertCurrentSearchDocument(t, db, "series", "series-b")

	_, err = db.ExecContext(t.Context(), `DELETE FROM book_metadata WHERE book_id='book-a'`)
	require.NoError(t, err)
	require.True(t, searchDocumentMatches(t, db, "public.book_search_document", "book_id", "book-a", "Renamed"))
	require.False(t, searchDocumentMatches(t, db, "public.book_search_document", "book_id", "book-a", "Revised"))
	_, err = db.ExecContext(t.Context(), `DELETE FROM book WHERE id='book-a'`)
	require.NoError(t, err)
	var count int
	require.NoError(t, db.GetContext(t.Context(), &count, `SELECT count(*) FROM book_search_document WHERE book_id='book-a'`))
	require.Zero(t, count)
}

func TestSearchDocuments_InterruptedBackfillResumesAndGatesGIN(t *testing.T) {
	db := newSearchMigrationTestDB(t)
	importRowsWithoutSearchDocuments(t, db, func() {
		_, err := db.ExecContext(t.Context(), `INSERT INTO series(id, name) VALUES ('legacy-series', 'Legacy Series')`)
		require.NoError(t, err)
		_, err = db.ExecContext(t.Context(), `
			INSERT INTO book(id, series_id, name)
			SELECT 'book-' || lpad(i::text, 4, '0'), 'legacy-series', 'Legacy File ' || i
			FROM generate_series(1, 260) AS i
		`)
		require.NoError(t, err)
		_, err = db.ExecContext(t.Context(), `
			INSERT INTO book_metadata(book_id, authors)
			VALUES ('book-0257', convert_to('{bad', 'UTF8'))
		`)
		require.NoError(t, err)
	})

	err := RunMigrationsContext(t.Context(), db, slog.Default())
	require.ErrorContains(t, err, "invalid authors JSON for book book-0257")
	var version int64
	require.NoError(t, db.GetContext(t.Context(), &version, `SELECT version_id FROM goose_db_version ORDER BY id DESC LIMIT 1`))
	require.EqualValues(t, searchDocumentSchemaVersion, version)
	var count int
	require.NoError(t, db.GetContext(t.Context(), &count, `SELECT count(*) FROM book_search_document`))
	require.Equal(t, searchDocumentBatchSize, count)
	require.Error(t, ValidateSearchDocumentIndexes(t.Context(), db), "GIN cannot exist before a complete backfill")

	_, err = db.ExecContext(t.Context(), `UPDATE book_metadata SET authors=convert_to('[{"name":"Repaired"}]', 'UTF8') WHERE book_id='book-0257'`)
	require.NoError(t, err)
	require.NoError(t, RunMigrationsContext(t.Context(), db, slog.Default()))
	require.NoError(t, ValidateSearchDocumentIndexes(t.Context(), db))
	require.NoError(t, verifySearchDocumentCoverage(t.Context(), db))
	require.NoError(t, db.GetContext(t.Context(), &count, `SELECT count(*) FROM book_search_document`))
	require.Equal(t, 260, count)
	require.True(t, searchDocumentMatches(t, db, "public.book_search_document", "book_id", "book-0257", "Repaired"))
	require.NoError(t, RunMigrationsContext(t.Context(), db, slog.Default()), "migration is idempotent")

	_, err = db.ExecContext(t.Context(), `DELETE FROM book_search_document WHERE book_id='book-0001'`)
	require.NoError(t, err)
	_, err = db.ExecContext(t.Context(), `UPDATE book SET name='Must Fail' WHERE id='book-0001'`)
	require.ErrorContains(t, err, "missing search document for book book-0001")
	require.NoError(t, backfillSearchDocuments(t.Context(), db, slog.Default()))
	_, err = db.ExecContext(t.Context(), `DROP INDEX public.idx_book_search_document_gin`)
	require.NoError(t, err)
	require.ErrorContains(t, ValidateSearchDocumentIndexes(t.Context(), db), "idx_book_search_document_gin")
	_, err = db.ExecContext(t.Context(), `
		CREATE INDEX idx_book_search_document_gin ON public.book_search_document
		USING GIN (setweight(document, 'A'))
	`)
	require.NoError(t, err)
	require.ErrorContains(t, ValidateSearchDocumentIndexes(t.Context(), db), "idx_book_search_document_gin")
	require.ErrorContains(t, RunMigrationsContext(t.Context(), db, slog.Default()), "idx_book_search_document_gin")
}

func TestSearchDocuments_BackfillTreatsJSONNullAuthorsAsEmpty(t *testing.T) {
	db := newSearchMigrationTestDB(t)
	importRowsWithoutSearchDocuments(t, db, func() {
		_, err := db.ExecContext(t.Context(), `INSERT INTO series(id, name) VALUES ('legacy-series', 'Legacy Series')`)
		require.NoError(t, err)
		_, err = db.ExecContext(t.Context(), `INSERT INTO book(id, series_id, name) VALUES ('book-null-authors', 'legacy-series', 'Legacy File')`)
		require.NoError(t, err)
		_, err = db.ExecContext(t.Context(), `
			INSERT INTO book_metadata(book_id, title, authors)
			VALUES ('book-null-authors', 'Legacy Title', convert_to('null', 'UTF8'))
		`)
		require.NoError(t, err)
	})

	require.NoError(t, RunMigrationsContext(t.Context(), db, slog.Default()))
	require.NoError(t, ValidateSearchDocumentIndexes(t.Context(), db))
	require.True(t, searchDocumentMatches(t, db, "public.book_search_document", "book_id", "book-null-authors", "Legacy"))
	require.False(t, searchDocumentMatches(t, db, "public.book_search_document", "book_id", "book-null-authors", "Author"))
}

func TestSearchDocuments_ConcurrentSourceChangesRecomputeAfterDocumentLock(t *testing.T) {
	db := newSearchMigrationTestDB(t)
	require.NoError(t, RunMigrationsContext(t.Context(), db, slog.Default()))
	_, err := db.ExecContext(t.Context(), `INSERT INTO series(id, name) VALUES ('series-a', 'Before'), ('series-b', 'Before')`)
	require.NoError(t, err)
	_, err = db.ExecContext(t.Context(), `INSERT INTO book(id, series_id, name) VALUES ('book-a', 'series-a', 'Before')`)
	require.NoError(t, err)
	_, err = db.ExecContext(t.Context(), `INSERT INTO book_metadata(book_id, title) VALUES ('book-a', 'Before')`)
	require.NoError(t, err)

	runSearchSourceInterleave(t, db,
		`UPDATE book SET name='New Filename' WHERE id='book-a'`,
		`UPDATE book_metadata SET title='New Book Title' WHERE book_id='book-a'`)
	assertCurrentSearchDocument(t, db, "book", "book-a")
	require.True(t, searchDocumentMatches(t, db, "public.book_search_document", "book_id", "book-a", "Filename"))
	require.True(t, searchDocumentMatches(t, db, "public.book_search_document", "book_id", "book-a", "Title"))

	runSearchSourceInterleave(t, db,
		`UPDATE series SET name='New Series Name' WHERE id='series-b'`,
		`INSERT INTO book_metadata_aggregation_author(series_id, name, role) VALUES ('series-b', 'New Author', 'writer')`)
	assertCurrentSearchDocument(t, db, "series", "series-b")
	require.True(t, searchDocumentMatches(t, db, "public.series_search_document", "series_id", "series-b", "Name"))
	require.True(t, searchDocumentMatches(t, db, "public.series_search_document", "series_id", "series-b", "Author"))
}

func runSearchSourceInterleave(t *testing.T, db *DB, firstSQL, secondSQL string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	first, err := db.BeginTxx(ctx, nil)
	require.NoError(t, err)
	defer first.Rollback()
	_, err = first.ExecContext(ctx, firstSQL)
	require.NoError(t, err)
	second, err := db.BeginTxx(ctx, nil)
	require.NoError(t, err)
	defer second.Rollback()
	var secondPID int
	require.NoError(t, second.GetContext(ctx, &secondPID, `SELECT pg_backend_pid()`))
	finished := make(chan error, 1)
	go func() {
		_, execErr := second.ExecContext(ctx, secondSQL)
		finished <- execErr
	}()
	require.Eventually(t, func() bool {
		var waiting bool
		checkErr := db.GetContext(ctx, &waiting, `
			SELECT wait_event_type = 'Lock' FROM pg_stat_activity WHERE pid = $1
		`, secondPID)
		return checkErr == nil && waiting
	}, 2*time.Second, 10*time.Millisecond, "second source writer should wait for the document row")
	require.NoError(t, first.Commit())
	select {
	case err := <-finished:
		require.NoError(t, err)
	case <-ctx.Done():
		t.Fatal("second source writer did not finish after the document lock was released")
	}
	require.NoError(t, second.Commit())
}

func TestSearchDocuments_MigrationLockHonorsCancellation(t *testing.T) {
	db := newSearchMigrationTestDB(t)
	lockConn, err := db.Conn(t.Context())
	require.NoError(t, err)
	defer lockConn.Close()
	_, err = lockConn.ExecContext(t.Context(), `SELECT pg_advisory_lock($1)`, mainMigrationAdvisoryKey)
	require.NoError(t, err)
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	err = RunMigrationsContext(ctx, db, slog.Default())
	require.Error(t, err)
	require.True(t, strings.Contains(err.Error(), "context deadline exceeded") || strings.Contains(err.Error(), "canceling statement"), err)
	_, err = lockConn.ExecContext(t.Context(), `SELECT pg_advisory_unlock($1)`, mainMigrationAdvisoryKey)
	require.NoError(t, err)
	require.NoError(t, RunMigrationsContext(t.Context(), db, slog.Default()))
}
