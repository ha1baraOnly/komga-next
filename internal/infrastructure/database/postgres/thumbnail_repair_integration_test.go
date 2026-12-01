package postgres

import (
	"context"
	"os"
	"testing"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/storage"
	"github.com/stretchr/testify/require"
)

func TestThumbnailGeneratedRepair_ScanFiltersAndResumes_Integration(t *testing.T) {
	db := setupPostgresTestDB(t)
	ctx := context.Background()
	truncateTables(t, db, "thumbnail_book")
	seedThumbnailOwnerRows(t, db, "book", "repair-owner")
	st := storage.NewFilesystemThumbnailStorage(t.TempDir())
	book := NewThumbnailBookRepository(db, st).(*ThumbnailBookRepositoryImpl)
	repo := repository.ThumbnailBookGeneratedRepairRepository(book)

	insert := func(row *thumbnailRecord) {
		t.Helper()
		require.NoError(t, book.persistence().create(ctx, row, false))
	}
	insert(&thumbnailRecord{ID: "ra-generated-old", OwnerID: "repair-owner", Type: "GENERATED", MediaType: "image/webp", Selected: true, Thumbnail: []byte("oversized")})
	insert(&thumbnailRecord{ID: "rb-legacy-empty", OwnerID: "repair-owner", Type: "", MediaType: "image/webp", Thumbnail: []byte("oversized")})
	insert(&thumbnailRecord{ID: "rc-user-upload", OwnerID: "repair-owner", Type: "USER_UPLOADED", MediaType: "image/jpeg", Thumbnail: []byte("user")})
	insert(&thumbnailRecord{ID: "rd-sidecar", OwnerID: "repair-owner", Type: "SIDECAR", MediaType: "image/jpeg", Thumbnail: []byte("sidecar")})
	insert(&thumbnailRecord{ID: "re-already-repaired", OwnerID: "repair-owner", Type: "GENERATED", MediaType: "image/jpeg", Thumbnail: []byte("small"), Dimension: model.Dimension{Width: 200, Height: 300}})

	batch, err := repo.FindGeneratedRepairBatch(ctx, "", 10)
	require.NoError(t, err)
	ids := make([]string, 0, len(batch))
	for _, row := range batch {
		ids = append(ids, row.ID)
	}
	require.Equal(t, []string{"ra-generated-old", "rb-legacy-empty"}, ids, "scan must select only zero-dimension generated-family rows")

	require.NoError(t, repo.RepairGeneratedMetadata(ctx, "repair-owner", "ra-generated-old", 9, model.Dimension{Width: 200, Height: 300}))
	batch, err = repo.FindGeneratedRepairBatch(ctx, "", 10)
	require.NoError(t, err)
	require.Len(t, batch, 1, "repaired rows must leave the resumable scan result set")
	require.Equal(t, "rb-legacy-empty", batch[0].ID)
}

func TestThumbnailGeneratedRepair_KeysetPagination_Integration(t *testing.T) {
	db := setupPostgresTestDB(t)
	ctx := context.Background()
	truncateTables(t, db, "thumbnail_book")
	seedThumbnailOwnerRows(t, db, "book", "paged-owner")
	st := storage.NewFilesystemThumbnailStorage(t.TempDir())
	book := NewThumbnailBookRepository(db, st).(*ThumbnailBookRepositoryImpl)
	repo := repository.ThumbnailBookGeneratedRepairRepository(book)
	for _, id := range []string{"pa", "pb", "pc", "pd"} {
		require.NoError(t, book.persistence().create(ctx, &thumbnailRecord{ID: id, OwnerID: "paged-owner", Type: "GENERATED", MediaType: "image/webp", Thumbnail: []byte("x")}, false))
	}
	first, err := repo.FindGeneratedRepairBatch(ctx, "", 2)
	require.NoError(t, err)
	require.Len(t, first, 2)
	require.Equal(t, "pa", first[0].ID)
	rest, err := repo.FindGeneratedRepairBatch(ctx, first[len(first)-1].ID, 10)
	require.NoError(t, err)
	require.Len(t, rest, 2)
	require.Equal(t, "pc", rest[0].ID)
}

func TestThumbnailGeneratedRepair_ContentReplacement_Integration(t *testing.T) {
	db := setupPostgresTestDB(t)
	ctx := context.Background()
	truncateTables(t, db, "thumbnail_book")
	seedThumbnailOwnerRows(t, db, "book", "content-owner")
	baseDir := t.TempDir()
	st := storage.NewFilesystemThumbnailStorage(baseDir)
	book := NewThumbnailBookRepository(db, st).(*ThumbnailBookRepositoryImpl)
	repo := repository.ThumbnailBookGeneratedRepairRepository(book)

	row := &thumbnailRecord{ID: "content-target", OwnerID: "content-owner", Type: "GENERATED", MediaType: "image/webp", Selected: true, Thumbnail: []byte("huge-original-bytes")}
	require.NoError(t, book.persistence().create(ctx, row, false))
	oldURL := *row.URL
	require.FileExists(t, oldURL)

	err := repo.RepairGeneratedContent(ctx, "content-owner", "content-target", []byte("small-jpeg"), "image/jpeg", model.Dimension{Width: 200, Height: 300})
	require.NoError(t, err)

	updated, err := book.FindByIDAndBookID(ctx, "content-owner", "content-target")
	require.NoError(t, err)
	require.NotNil(t, updated.URL)
	require.NotEqual(t, oldURL, *updated.URL, "webp source must move to the jpeg canonical path")
	require.Equal(t, "image/jpeg", updated.MediaType)
	require.Equal(t, int64(len("small-jpeg")), updated.FileSize)
	require.Equal(t, 200, updated.Dimension.Width)
	require.Equal(t, 300, updated.Dimension.Height)
	require.Empty(t, updated.Thumbnail)

	content, err := os.ReadFile(*updated.URL)
	require.NoError(t, err)
	require.Equal(t, "small-jpeg", string(content))
	require.NoFileExists(t, oldURL, "stale webp file must be removed after commit")

	// Same-extension repair reuses the canonical path and never deletes the live file.
	err = repo.RepairGeneratedContent(ctx, "content-owner", "content-target", []byte("smaller-jpeg"), "image/jpeg", model.Dimension{Width: 100, Height: 150})
	require.NoError(t, err)
	again, err := book.FindByIDAndBookID(ctx, "content-owner", "content-target")
	require.NoError(t, err)
	require.Equal(t, *updated.URL, *again.URL)
	content, err = os.ReadFile(*again.URL)
	require.NoError(t, err)
	require.Equal(t, "smaller-jpeg", string(content))
}

func TestThumbnailGeneratedRepair_RejectsNonGeneratedAndMissing_Integration(t *testing.T) {
	db := setupPostgresTestDB(t)
	ctx := context.Background()
	truncateTables(t, db, "thumbnail_book")
	seedThumbnailOwnerRows(t, db, "book", "guard-owner")
	baseDir := t.TempDir()
	st := storage.NewFilesystemThumbnailStorage(baseDir)
	book := NewThumbnailBookRepository(db, st).(*ThumbnailBookRepositoryImpl)
	repo := repository.ThumbnailBookGeneratedRepairRepository(book)

	userRow := &thumbnailRecord{ID: "guarded-upload", OwnerID: "guard-owner", Type: "USER_UPLOADED", MediaType: "image/jpeg", Selected: true, Thumbnail: []byte("user-bytes")}
	require.NoError(t, book.persistence().create(ctx, userRow, false))

	err := repo.RepairGeneratedContent(ctx, "guard-owner", "guarded-upload", []byte("evil"), "image/jpeg", model.Dimension{Width: 1, Height: 1})
	require.ErrorIs(t, err, model.ErrThumbnailNotFound)
	untouched, err := book.FindByIDAndBookID(ctx, "guard-owner", "guarded-upload")
	require.NoError(t, err)
	require.Equal(t, "image/jpeg", untouched.MediaType)
	content, readErr := os.ReadFile(*userRow.URL)
	require.NoError(t, readErr)
	require.Equal(t, "user-bytes", string(content), "user upload content must stay byte-identical")

	err = repo.RepairGeneratedMetadata(ctx, "guard-owner", "guarded-upload", 4, model.Dimension{Width: 1, Height: 1})
	require.ErrorIs(t, err, model.ErrThumbnailNotFound)

	err = repo.RepairGeneratedContent(ctx, "guard-owner", "missing-row", []byte("evil"), "image/jpeg", model.Dimension{Width: 1, Height: 1})
	require.ErrorIs(t, err, model.ErrThumbnailNotFound)
	require.NoFileExists(t, baseDir+"/books/mi/miss/missing-row.jpg", "compensation must remove the orphaned replacement file")
}
