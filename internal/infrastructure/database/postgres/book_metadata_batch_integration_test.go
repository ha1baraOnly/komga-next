package postgres

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	dbinfra "github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
	"github.com/stretchr/testify/require"
)

func TestBookMetadataRepository_ScanBatchesExceedPostgresParameterLimit(t *testing.T) {
	db := setupPostgresTestDB(t)
	truncateTables(t, db, dbinfra.TableBookMetadata, dbinfra.TableBook, dbinfra.TableSeries, dbinfra.TableLibrary)
	seedScanSessionLibrary(t, db, "batch-library")
	seedScanSessionSeries(t, db, "batch-series", "batch-library")
	ctx := context.Background()
	// Both original unbounded statements exceed 65535 parameters at this size.
	const count = 21845
	books := make([]*model.Book, count)
	metadatas := make([]*model.BookMetadata, count)
	for i := range books {
		id := fmt.Sprintf("batch-book-%05d", i)
		books[i] = &model.Book{
			ID: id, LibraryID: "batch-library", SeriesID: "batch-series",
			Name: id, URL: "/books/" + id + ".cbz", FileLastModified: time.Now().UTC(),
		}
		metadatas[i] = &model.BookMetadata{BookID: id, Title: id, Number: "1", NumberSort: 1}
	}
	require.NoError(t, NewBookRepository(db).UpsertBatch(ctx, books))
	repo := NewBookMetadataRepository(db)
	require.NoError(t, repo.EnsureDefaultsBatch(ctx, metadatas))
	var initialized int
	require.NoError(t, db.GetContext(ctx, &initialized, "SELECT COUNT(*) FROM book_metadata"))
	require.Equal(t, count, initialized)

	first := loadBookMetadata(t, repo, metadatas[0].BookID)
	last := loadBookMetadata(t, repo, metadatas[count-1].BookID)
	require.True(t, first.CreatedAt.Equal(last.CreatedAt))
	for _, metadata := range metadatas {
		metadata.Number, metadata.NumberSort = "2", 2
	}
	require.NoError(t, repo.UpdateAutoNumberingBatch(ctx, metadatas))
	var updated int
	require.NoError(t, db.GetContext(ctx, &updated, "SELECT COUNT(*) FROM book_metadata WHERE number = '2' AND number_sort = 2"))
	require.Equal(t, count, updated)
	first = loadBookMetadata(t, repo, metadatas[0].BookID)
	last = loadBookMetadata(t, repo, metadatas[count-1].BookID)
	require.True(t, first.UpdatedAt.Equal(last.UpdatedAt))
	require.NoError(t, repo.EnsureDefaultsBatch(ctx, metadatas))
	require.NoError(t, repo.UpdateAutoNumberingBatch(ctx, metadatas))
	unchanged := loadBookMetadata(t, repo, metadatas[count-1].BookID)
	require.True(t, last.UpdatedAt.Equal(unchanged.UpdatedAt))
	require.Equal(t, last.Title, unchanged.Title)
}
