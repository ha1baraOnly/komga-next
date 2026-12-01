package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	dbinfra "github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
	"github.com/stretchr/testify/require"
)

func TestBookMetadataRepository_EnsureDefaultsInitializesReadableRows(t *testing.T) {
	db, repo := setupBookMetadataIntegration(t, "book-single", "book-batch")
	ctx := context.Background()
	single := &model.BookMetadata{BookID: "book-single", Title: "Single", Number: "1", NumberSort: 1}
	batch := &model.BookMetadata{BookID: "book-batch", Title: "Batch", Number: "2", NumberSort: 2}
	require.NoError(t, repo.EnsureDefaults(ctx, single))
	require.NoError(t, repo.EnsureDefaultsBatch(ctx, []*model.BookMetadata{single, batch}))
	require.NoError(t, repo.EnsureDefaultsBatch(ctx, nil))

	for _, expected := range []*model.BookMetadata{single, batch} {
		found := loadBookMetadata(t, repo, expected.BookID)
		require.Equal(t, expected.Title, found.Title)
		require.Equal(t, expected.Number, found.Number)
		require.Equal(t, expected.NumberSort, found.NumberSort)
		require.Equal(t, "", found.Summary)
		require.Equal(t, "", found.ISBN)
		require.Nil(t, found.ReleaseDate)
		require.False(t, found.TitleLock)
		require.False(t, found.NumberLock)
		require.False(t, found.NumberSortLock)
		require.False(t, found.SummaryLock)
		require.False(t, found.ReleaseDateLock)
		require.False(t, found.AuthorsLock)
		require.False(t, found.TagsLock)
		require.False(t, found.ISBNLock)
		require.False(t, found.LinksLock)
		require.NotNil(t, found.Authors)
		require.Empty(t, found.Authors)
		require.NotNil(t, found.Tags)
		require.Empty(t, found.Tags)
		require.NotNil(t, found.Links)
		require.Empty(t, found.Links)
		require.False(t, found.CreatedAt.IsZero())
		require.True(t, found.CreatedAt.Equal(found.UpdatedAt))

		var encoded struct {
			Authors []byte `db:"authors"`
			Tags    []byte `db:"tags"`
			Links   []byte `db:"links"`
		}
		require.NoError(t, db.GetContext(ctx, &encoded, `SELECT authors, tags, links FROM book_metadata WHERE book_id = $1`, expected.BookID))
		require.Equal(t, []byte("[]"), encoded.Authors)
		require.Equal(t, []byte("[]"), encoded.Tags)
		require.Equal(t, []byte("[]"), encoded.Links)
	}
}

func TestBookMetadataRepository_EnsureDefaultsPreservesManualFieldsAndAllLocks(t *testing.T) {
	_, repo := setupBookMetadataIntegration(t, "book-unlocked", "book-locked")
	ctx := context.Background()
	for _, tc := range []struct {
		bookID string
		locked bool
	}{
		{bookID: "book-unlocked"},
		{bookID: "book-locked", locked: true},
	} {
		t.Run(tc.bookID, func(t *testing.T) {
			manual := manualBookMetadata(tc.bookID, tc.locked)
			require.NoError(t, repo.Upsert(ctx, manual))
			before := loadBookMetadata(t, repo, tc.bookID)
			defaults := &model.BookMetadata{BookID: tc.bookID, Title: "Filename", Number: "1", NumberSort: 1}
			require.NoError(t, repo.EnsureDefaults(ctx, defaults))
			require.NoError(t, repo.EnsureDefaultsBatch(ctx, []*model.BookMetadata{defaults}))
			assertBookMetadataEqual(t, before, loadBookMetadata(t, repo, tc.bookID))
		})
	}
}

func TestBookMetadataRepository_UpdateAutoNumberingRespectsIndependentLocksAndSkipsUnchanged(t *testing.T) {
	db, repo := setupBookMetadataIntegration(t, "book-unlocked", "book-number-locked", "book-sort-locked", "book-both-locked", "book-missing")
	ctx := context.Background()
	testCases := []struct {
		bookID         string
		numberLock     bool
		numberSortLock bool
		number         string
		numberSort     float64
	}{
		{bookID: "book-unlocked", number: "2", numberSort: 2},
		{bookID: "book-number-locked", numberLock: true, number: "Manual 7", numberSort: 2},
		{bookID: "book-sort-locked", numberSortLock: true, number: "2", numberSort: 7.5},
		{bookID: "book-both-locked", numberLock: true, numberSortLock: true, number: "Manual 7", numberSort: 7.5},
	}
	before := make(map[string]*model.BookMetadata, len(testCases))
	updates := make([]*model.BookMetadata, 0, len(testCases)+1)
	for _, tc := range testCases {
		metadata := manualBookMetadata(tc.bookID, true)
		metadata.NumberLock = tc.numberLock
		metadata.NumberSortLock = tc.numberSortLock
		require.NoError(t, repo.Upsert(ctx, metadata))
		require.NoError(t, setBookMetadataUpdatedAt(ctx, db, tc.bookID))
		before[tc.bookID] = loadBookMetadata(t, repo, tc.bookID)
		updates = append(updates, &model.BookMetadata{BookID: tc.bookID, Number: "2", NumberSort: 2})
	}
	updates = append(updates, &model.BookMetadata{BookID: "book-missing", Number: "2", NumberSort: 2})
	require.NoError(t, repo.UpdateAutoNumberingBatch(ctx, updates))

	for _, tc := range testCases {
		t.Run(tc.bookID, func(t *testing.T) {
			found := loadBookMetadata(t, repo, tc.bookID)
			expected := *before[tc.bookID]
			expected.Number = tc.number
			expected.NumberSort = tc.numberSort
			if !tc.numberLock || !tc.numberSortLock {
				require.True(t, found.UpdatedAt.After(expected.UpdatedAt))
				expected.UpdatedAt = found.UpdatedAt
			}
			assertBookMetadataEqual(t, &expected, found)
			before[tc.bookID] = found
		})
	}
	missing, err := repo.FindByBookID(ctx, "book-missing")
	require.NoError(t, err)
	require.Nil(t, missing)

	require.NoError(t, repo.UpdateAutoNumberingBatch(ctx, updates))
	require.NoError(t, repo.UpdateAutoNumberingBatch(ctx, nil))
	for _, tc := range testCases {
		assertBookMetadataEqual(t, before[tc.bookID], loadBookMetadata(t, repo, tc.bookID))
	}
}

func TestBookMetadataRepository_UpsertKeepsFullManualWriteSemantics(t *testing.T) {
	_, repo := setupBookMetadataIntegration(t, "book-1")
	ctx := context.Background()
	metadata := manualBookMetadata("book-1", true)
	require.NoError(t, repo.EnsureDefaults(ctx, &model.BookMetadata{BookID: metadata.BookID, Title: "Filename", Number: "1", NumberSort: 1}))
	require.NoError(t, repo.Upsert(ctx, metadata))
	first := loadBookMetadata(t, repo, metadata.BookID)
	metadata.CreatedAt = first.CreatedAt
	metadata.UpdatedAt = first.UpdatedAt
	assertBookMetadataEqual(t, metadata, first)

	replacement := &model.BookMetadata{BookID: metadata.BookID, Title: "Edited", Number: "3", NumberSort: 3, CreatedAt: first.CreatedAt}
	require.NoError(t, repo.UpsertBatch(ctx, []*model.BookMetadata{replacement}))
	replacement.Authors = model.Authors{}
	replacement.Tags = model.StringSlice{}
	replacement.Links = model.WebLinks{}
	last := loadBookMetadata(t, repo, metadata.BookID)
	replacement.UpdatedAt = last.UpdatedAt
	assertBookMetadataEqual(t, replacement, last)
}

func setupBookMetadataIntegration(t *testing.T, bookIDs ...string) (*dbinfra.DB, repository.BookMetadataRepository) {
	t.Helper()
	db := setupPostgresTestDB(t)
	truncateTables(t, db, dbinfra.TableBookMetadata, dbinfra.TableBook, dbinfra.TableSeries, dbinfra.TableLibrary)
	seedScanSessionLibrary(t, db, "lib-1")
	seedScanSessionSeries(t, db, "series-1", "lib-1")
	bookRepo := NewBookRepository(db)
	for _, bookID := range bookIDs {
		require.NoError(t, bookRepo.Upsert(context.Background(), &model.Book{
			ID: bookID, LibraryID: "lib-1", SeriesID: "series-1", URL: "/books/" + bookID + ".cbz", Name: bookID, Number: 1,
		}))
	}
	return db, NewBookMetadataRepository(db)
}

func manualBookMetadata(bookID string, locked bool) *model.BookMetadata {
	return &model.BookMetadata{
		BookID: bookID, Title: "Manual title", Number: "Manual 7", NumberSort: 7.5,
		Summary: "Manual summary", ReleaseDate: ptrTime(time.Date(2020, time.January, 2, 0, 0, 0, 0, time.UTC)), ISBN: "9780306406157",
		TitleLock: locked, NumberLock: locked, NumberSortLock: locked, SummaryLock: locked, ReleaseDateLock: locked,
		AuthorsLock: locked, TagsLock: locked, ISBNLock: locked, LinksLock: locked,
		Authors: model.Authors{{Name: "Manual author", Role: "writer"}}, Tags: model.StringSlice{"manual", "favorite"},
		Links: model.WebLinks{{Label: "Manual link", URL: "https://example.test/book"}},
	}
}

func loadBookMetadata(t *testing.T, repo repository.BookMetadataRepository, bookID string) *model.BookMetadata {
	t.Helper()
	metadata, err := repo.FindByBookID(context.Background(), bookID)
	require.NoError(t, err)
	require.NotNil(t, metadata)
	return metadata
}

func assertBookMetadataEqual(t *testing.T, expected, actual *model.BookMetadata) {
	t.Helper()
	require.True(t, expected.CreatedAt.Equal(actual.CreatedAt), "created_at changed")
	require.True(t, expected.UpdatedAt.Equal(actual.UpdatedAt), "updated_at changed")
	if expected.ReleaseDate == nil {
		require.Nil(t, actual.ReleaseDate)
	} else {
		require.NotNil(t, actual.ReleaseDate)
		require.True(t, expected.ReleaseDate.Equal(*actual.ReleaseDate))
	}
	expectedFields := *expected
	actualFields := *actual
	expectedFields.CreatedAt, expectedFields.UpdatedAt, expectedFields.ReleaseDate = time.Time{}, time.Time{}, nil
	actualFields.CreatedAt, actualFields.UpdatedAt, actualFields.ReleaseDate = time.Time{}, time.Time{}, nil
	require.Equal(t, expectedFields, actualFields)
}

func setBookMetadataUpdatedAt(ctx context.Context, db *dbinfra.DB, bookID string) error {
	_, err := db.ExecContext(ctx, `UPDATE book_metadata SET updated_at = $1 WHERE book_id = $2`, time.Date(2020, time.January, 1, 0, 0, 0, 0, time.UTC), bookID)
	return err
}
