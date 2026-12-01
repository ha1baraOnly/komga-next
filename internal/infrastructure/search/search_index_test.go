package search

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
)

func TestSearchIndexLifecycle_PersistentDocuments(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	postgresImage := os.Getenv("KOMGA_TEST_POSTGRES_IMAGE")
	if postgresImage == "" {
		postgresImage = "postgres:18-alpine"
	}

	container, err := tcpostgres.Run(ctx,
		postgresImage,
		tcpostgres.WithDatabase("search_index_test"),
		tcpostgres.WithUsername("testuser"),
		tcpostgres.WithPassword("testpass"),
		testcontainers.WithWaitStrategy(wait.ForLog("database system is ready to accept connections").
			WithOccurrence(2).WithStartupTimeout(60*time.Second)),
	)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, container.Terminate(context.Background())) })

	host, err := container.Host(ctx)
	require.NoError(t, err)
	port, err := container.MappedPort(ctx, "5432")
	require.NoError(t, err)
	dsn := fmt.Sprintf("postgres://testuser:testpass@%s:%d/search_index_test?sslmode=disable", host, port.Int())
	db, err := database.NewDB(dsn)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })

	_, err = db.ExecContext(ctx, `
		CREATE TABLE book_search_document (book_id text PRIMARY KEY, document tsvector NOT NULL);
		CREATE TABLE series_search_document (series_id text PRIMARY KEY, document tsvector NOT NULL);
		CREATE INDEX idx_book_search_document_gin ON book_search_document USING GIN (document);
		CREATE INDEX idx_series_search_document_gin ON series_search_document USING GIN (document);
		INSERT INTO book_search_document VALUES
			('book-b', to_tsvector('simple', 'hello world')),
			('book-a', to_tsvector('simple', 'hello world'));
		INSERT INTO series_search_document VALUES
			('series-a', to_tsvector('simple', 'hello series'));
	`)
	require.NoError(t, err)

	lifecycle := NewSearchIndexLifecycle(db)
	require.NoError(t, lifecycle.InitializeIndexes(ctx))
	books, err := lifecycle.SearchBooks(ctx, "hello", 10, 0)
	require.NoError(t, err)
	require.Equal(t, []string{"book-a", "book-b"}, books)
	series, err := lifecycle.SearchSeries(ctx, "hello", 10, 0)
	require.NoError(t, err)
	require.Equal(t, []string{"series-a"}, series)

	stats, err := lifecycle.GetIndexStats(ctx)
	require.NoError(t, err)
	require.NotEmpty(t, stats["book_index_size"])
	require.NotEmpty(t, stats["series_index_size"])
	require.NoError(t, lifecycle.RebuildAllIndexes(ctx))

	_, err = db.ExecContext(ctx, `
		DROP INDEX idx_book_search_document_gin;
		CREATE INDEX idx_book_search_document_gin
			ON book_search_document USING GIN (to_tsvector('simple', book_id));
	`)
	require.NoError(t, err)
	require.ErrorContains(t, lifecycle.InitializeIndexes(ctx), "missing or invalid")
	require.ErrorContains(t, lifecycle.RebuildAllIndexes(ctx), "missing or invalid")
}

func TestSearchIndexLifecycle_EmptyQuery(t *testing.T) {
	lifecycle := NewSearchIndexLifecycle(nil)
	books, err := lifecycle.SearchBooks(t.Context(), "  ", 10, 0)
	require.NoError(t, err)
	require.Nil(t, books)
	series, err := lifecycle.SearchSeries(t.Context(), "", 10, 0)
	require.NoError(t, err)
	require.Nil(t, series)
	require.Equal(t, "simple", DefaultSearchConfig().Language)
}
