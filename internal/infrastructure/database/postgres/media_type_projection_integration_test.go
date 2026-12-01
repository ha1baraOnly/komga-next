package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	dbinfra "github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
	"github.com/stretchr/testify/require"
)

func TestMediaRepositoryFindMediaTypesByBookIDsDoesNotDecodePagesOrFiles(t *testing.T) {
	db := setupPostgresTestDB(t)
	truncateTables(t, db, dbinfra.TableMedia, dbinfra.TableBook, dbinfra.TableSeries, dbinfra.TableLibrary)
	seedScanSessionLibrary(t, db, "media-type-library")
	seedScanSessionSeries(t, db, "media-type-series", "media-type-library")
	ctx := context.Background()
	require.NoError(t, NewBookRepository(db).Upsert(ctx, &model.Book{
		ID: "media-type-book", LibraryID: "media-type-library", SeriesID: "media-type-series",
		Name: "Book", URL: "/books/book.cbz", FileLastModified: time.Now().UTC(),
	}))
	mediaRepo := NewMediaRepository(db)
	require.NoError(t, mediaRepo.Upsert(ctx, &model.Media{BookID: "media-type-book", MediaType: "application/zip"}))
	_, err := db.ExecContext(ctx, `UPDATE media SET pages = convert_to('{"unexpected":"object"}', 'UTF8'),
		files = convert_to('{"unexpected":"object"}', 'UTF8') WHERE book_id = $1`, "media-type-book")
	require.NoError(t, err)
	_, err = mediaRepo.FindByBookID(ctx, "media-type-book")
	require.Error(t, err)
	types, err := mediaRepo.FindMediaTypesByBookIDs(ctx, []string{"media-type-book", "missing"})
	require.NoError(t, err)
	require.Equal(t, map[string]string{"media-type-book": "application/zip"}, types)
	empty, err := mediaRepo.FindMediaTypesByBookIDs(ctx, nil)
	require.NoError(t, err)
	require.Empty(t, empty)
}
