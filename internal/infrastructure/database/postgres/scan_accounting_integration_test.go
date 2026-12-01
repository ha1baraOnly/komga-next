package postgres

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/domain/service"
	dbinfra "github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
	"github.com/stretchr/testify/require"
)

func TestBookRepository_MarkSeenPreservesContentTimestampAndDeletionState(t *testing.T) {
	db := setupPostgresTestDB(t)
	truncateTables(t, db, dbinfra.TableScanSession, dbinfra.TableBook, dbinfra.TableSeries, dbinfra.TableLibrary)
	seedScanSessionLibrary(t, db, "library")
	seedScanSessionSeries(t, db, "series", "library")
	repo := NewBookRepository(db)
	ctx := context.Background()
	baseline := time.Now().UTC().Add(-time.Hour).Truncate(time.Second)
	for _, id := range []string{"active", "PENDING", "FAILED"} {
		require.NoError(t, repo.Upsert(ctx, &model.Book{ID: id, SeriesID: "series", LibraryID: "library", URL: "/books/" + id + ".cbz", Name: id}))
		if id != "active" {
			require.NoError(t, repo.MarkFileDeletionRequested(ctx, id, baseline))
			if id == "FAILED" {
				require.NoError(t, repo.MarkFileDeletionFailed(ctx, id, "remove failed"))
			}
		}
	}
	_, err := db.ExecContext(ctx, `UPDATE book SET updated_at=$1`, baseline)
	require.NoError(t, err)
	require.NoError(t, repo.MarkSeenByScanID(ctx, []string{"active", "PENDING", "FAILED"}, "scan-only"))
	for _, id := range []string{"active", "PENDING", "FAILED"} {
		book, err := repo.FindByID(ctx, id)
		require.NoError(t, err)
		require.True(t, book.UpdatedAt.Equal(baseline), "scan bookkeeping advanced content timestamp for %s", id)
		require.Equal(t, "scan-only", *book.LastSeenScanID)
		if id == "active" {
			require.Nil(t, book.DeletedDate)
		} else {
			require.NotNil(t, book.DeletedDate)
			require.Equal(t, model.BookFileDeleteStatus(id), book.FileDeleteStatus)
		}
	}
}

func TestSeriesRepository_SyncBookCountWritesOnlyWhenActiveCountChanges(t *testing.T) {
	db := setupPostgresTestDB(t)
	truncateTables(t, db, dbinfra.TableBook, dbinfra.TableSeries, dbinfra.TableLibrary)
	seedScanSessionLibrary(t, db, "library")
	seedScanSessionSeries(t, db, "series", "library")
	ctx := context.Background()
	books := NewBookRepository(db)
	seriesRepo := NewSeriesRepository(db)
	require.NoError(t, books.Upsert(ctx, &model.Book{ID: "book", SeriesID: "series", LibraryID: "library", URL: "/books/book.cbz", Name: "book"}))
	baseline := time.Now().UTC().Add(-time.Hour).Truncate(time.Second)
	_, err := db.ExecContext(ctx, `UPDATE series SET book_count=1,one_shot=false,file_last_modified=$1,updated_at=$1 WHERE id='series'`, baseline)
	require.NoError(t, err)
	require.NoError(t, seriesRepo.SyncBookCount(ctx, "series"))
	series, err := seriesRepo.FindByID(ctx, "series")
	require.NoError(t, err)
	require.True(t, series.UpdatedAt.Equal(baseline))
	require.NoError(t, books.SoftDeleteByIDs(ctx, []string{"book"}))
	require.NoError(t, seriesRepo.SyncBookCount(ctx, "series"))
	series, err = seriesRepo.FindByID(ctx, "series")
	require.NoError(t, err)
	require.Zero(t, series.BookCount)
	require.True(t, series.UpdatedAt.After(baseline))
	changedAt := series.UpdatedAt
	require.NoError(t, seriesRepo.SyncBookCount(ctx, "series"))
	series, err = seriesRepo.FindByID(ctx, "series")
	require.NoError(t, err)
	require.True(t, series.UpdatedAt.Equal(changedAt))
}

type scanAccountingFixture struct {
	db       *dbinfra.DB
	scanner  service.ScannerService
	library  *model.Library
	books    repository.BookRepository
	series   repository.SeriesRepository
	metadata repository.BookMetadataRepository
	book     *model.Book
}

func newScanAccountingFixture(t *testing.T) *scanAccountingFixture {
	t.Helper()
	db := setupPostgresTestDB(t)
	truncateTables(t, db, dbinfra.TableScanSession, dbinfra.TableBookMetadata, dbinfra.TableMedia, dbinfra.TableBook, dbinfra.TableSeries, dbinfra.TableLibrary)
	root := t.TempDir()
	bookPath := filepath.Join(root, "Series", "b.cbz")
	mtime := time.Date(2020, time.January, 1, 0, 0, 0, 0, time.UTC)
	writeMetadataTestCBZ(t, bookPath, 1, "", mtime)
	libraries := NewLibraryRepository(db.DB)
	books := NewBookRepository(db)
	seriesRepo := NewSeriesRepository(db)
	metadata := NewBookMetadataRepository(db)
	enabled := false
	library := &model.Library{ID: "library", Name: "Library", Root: root, ImportLocalArtwork: &enabled}
	ctx := context.Background()
	require.NoError(t, libraries.Upsert(ctx, library))
	scanner := service.NewScannerService(libraries, NewScanSessionRepository(db), seriesRepo, books, NewSeriesMetadataRepository(db), metadata, NewMediaRepository(db), nil, nil, nil, nil)
	require.NoError(t, scanner.ScanLibrary(ctx, library.ID))
	book, err := books.FindByURL(ctx, bookPath)
	require.NoError(t, err)
	require.NotNil(t, book)
	book, err = books.FindByID(ctx, book.ID)
	require.NoError(t, err)
	return &scanAccountingFixture{db: db, scanner: scanner, library: library, books: books, series: seriesRepo, metadata: metadata, book: book}
}

func (f *scanAccountingFixture) scan(t *testing.T, scope string) {
	t.Helper()
	ctx := context.Background()
	if scope == "library" {
		require.NoError(t, f.scanner.ScanLibrary(ctx, f.library.ID))
	} else {
		require.NoError(t, f.scanner.ScanSeries(ctx, f.book.SeriesID))
	}
}

func TestScannerAccounting_UnchangedScanDoesNotEnterKoboIncrementalSync(t *testing.T) {
	for _, scope := range []string{"library", "series"} {
		t.Run(scope, func(t *testing.T) {
			f := newScanAccountingFixture(t)
			ctx := context.Background()
			baseline := time.Now().UTC().Add(-time.Hour).Truncate(time.Second)
			_, err := f.db.ExecContext(ctx, `UPDATE book SET updated_at=$1 WHERE id=$2`, baseline, f.book.ID)
			require.NoError(t, err)
			_, err = f.db.ExecContext(ctx, `UPDATE series SET updated_at=$1 WHERE id=$2`, baseline, f.book.SeriesID)
			require.NoError(t, err)
			before, err := f.metadata.FindByBookID(ctx, f.book.ID)
			require.NoError(t, err)
			lastSyncTime := baseline.Add(time.Minute)
			f.scan(t, scope)
			book, err := f.books.FindByID(ctx, f.book.ID)
			require.NoError(t, err)
			require.True(t, book.UpdatedAt.Equal(baseline))
			// Kobo SyncEntitlements filters by Book.UpdatedAt.After(lastSyncTime).
			require.False(t, book.UpdatedAt.After(lastSyncTime), "unchanged scan would enter Kobo incremental sync")
			require.NotNil(t, book.LastSeenScanID)
			require.NotEqual(t, *f.book.LastSeenScanID, *book.LastSeenScanID)
			series, err := f.series.FindByID(ctx, f.book.SeriesID)
			require.NoError(t, err)
			require.True(t, series.UpdatedAt.Equal(baseline))
			after, err := f.metadata.FindByBookID(ctx, f.book.ID)
			require.NoError(t, err)
			require.True(t, before.UpdatedAt.Equal(after.UpdatedAt))

			mtime := f.book.FileLastModified.Add(time.Minute)
			require.NoError(t, os.Chtimes(f.book.URL, mtime, mtime))
			f.scan(t, scope)
			book, err = f.books.FindByID(ctx, f.book.ID)
			require.NoError(t, err)
			require.True(t, book.UpdatedAt.After(lastSyncTime), "file changes must remain visible to incremental sync")
			_, err = f.db.ExecContext(ctx, `UPDATE book SET updated_at=$1 WHERE id=$2`, baseline, f.book.ID)
			require.NoError(t, err)
			writeMetadataTestCBZ(t, filepath.Join(filepath.Dir(f.book.URL), "a.cbz"), 1, "", mtime)
			f.scan(t, scope)
			book, err = f.books.FindByID(ctx, f.book.ID)
			require.NoError(t, err)
			require.Equal(t, float64(2), book.Number)
			require.True(t, book.UpdatedAt.After(lastSyncTime), "automatic numbering changes must advance content timestamp")
		})
	}
}

func TestScannerAccounting_PhysicalDeletionCannotBeRevivedByScan(t *testing.T) {
	for _, scope := range []string{"library", "series"} {
		for _, status := range []model.BookFileDeleteStatus{model.BookFileDeleteStatusPending, model.BookFileDeleteStatusFailed} {
			t.Run(scope+"/"+string(status), func(t *testing.T) {
				f := newScanAccountingFixture(t)
				ctx := context.Background()
				require.NoError(t, f.books.MarkFileDeletionRequested(ctx, f.book.ID, time.Now().UTC()))
				if status == model.BookFileDeleteStatusFailed {
					require.NoError(t, f.books.MarkFileDeletionFailed(ctx, f.book.ID, "remove failed"))
				}
				before, err := f.books.FindByID(ctx, f.book.ID)
				require.NoError(t, err)
				f.scan(t, scope)
				after, err := f.books.FindByID(ctx, f.book.ID)
				require.NoError(t, err)
				require.NotNil(t, after.DeletedDate)
				require.Equal(t, status, after.FileDeleteStatus)
				require.True(t, after.UpdatedAt.Equal(before.UpdatedAt))
				series, err := f.series.FindByID(ctx, f.book.SeriesID)
				require.NoError(t, err)
				require.Zero(t, series.BookCount)
			})
		}
	}
}

type deleteDuringNumberingRepository struct {
	repository.BookRepository
	bookID  string
	status  model.BookFileDeleteStatus
	deleted *model.Book
}

func (r *deleteDuringNumberingRepository) FindAllBySeriesID(ctx context.Context, seriesID string) ([]*model.Book, error) {
	books, err := r.BookRepository.FindAllBySeriesID(ctx, seriesID)
	if err != nil || r.deleted != nil {
		return books, err
	}
	if r.status == model.BookFileDeleteStatusNone {
		if err := r.BookRepository.SoftDeleteByIDs(ctx, []string{r.bookID}); err != nil {
			return nil, err
		}
	} else {
		if err := r.BookRepository.MarkFileDeletionRequested(ctx, r.bookID, time.Now().UTC()); err != nil {
			return nil, err
		}
		if r.status == model.BookFileDeleteStatusFailed {
			if err := r.BookRepository.MarkFileDeletionFailed(ctx, r.bookID, "remove failed"); err != nil {
				return nil, err
			}
		}
	}
	r.deleted, err = r.BookRepository.FindByID(ctx, r.bookID)
	return books, err
}

func TestScannerAccounting_NumberingCannotOverwriteConcurrentDeletion(t *testing.T) {
	for _, scope := range []string{"library", "series"} {
		for _, status := range []model.BookFileDeleteStatus{model.BookFileDeleteStatusNone, model.BookFileDeleteStatusPending, model.BookFileDeleteStatusFailed} {
			t.Run(scope+"/"+string(status), func(t *testing.T) {
				f := newScanAccountingFixture(t)
				ctx := context.Background()
				writeMetadataTestCBZ(t, filepath.Join(filepath.Dir(f.book.URL), "a.cbz"), 1, "", f.book.FileLastModified)
				decorator := &deleteDuringNumberingRepository{BookRepository: f.books, bookID: f.book.ID, status: status}
				f.scanner = service.NewScannerService(NewLibraryRepository(f.db.DB), NewScanSessionRepository(f.db), f.series, decorator, NewSeriesMetadataRepository(f.db), f.metadata, NewMediaRepository(f.db), nil, nil, nil, nil)
				f.scan(t, scope)
				require.NotNil(t, decorator.deleted, "deletion must happen after the active snapshot was returned")
				after, err := f.books.FindByID(ctx, f.book.ID)
				require.NoError(t, err)
				require.NotNil(t, after.DeletedDate)
				require.Equal(t, status, after.FileDeleteStatus)
				require.Equal(t, decorator.deleted.Number, after.Number, "stale snapshot must not renumber a deleted book")
				require.True(t, after.UpdatedAt.Equal(decorator.deleted.UpdatedAt), "stale numbering must not advance a deletion timestamp")
				if status != model.BookFileDeleteStatusNone {
					require.NoError(t, f.books.MarkFileDeletionCompleted(ctx, after.ID, time.Now().UTC()))
					completed, err := f.books.FindByID(ctx, after.ID)
					require.NoError(t, err)
					require.NotNil(t, completed.DeletedDate, "DELETE_BOOK completion must retain soft deletion")
				}
				series, err := f.series.FindByID(ctx, f.book.SeriesID)
				require.NoError(t, err)
				require.Equal(t, 1, series.BookCount, "count must use the current database active rows")
			})
		}
	}
}

func TestBookRepository_UpdateScanNumberingWritesOnlyDerivedFieldsAndSkipsUnchanged(t *testing.T) {
	f := newScanAccountingFixture(t)
	ctx := context.Background()
	before, err := f.books.FindByID(ctx, f.book.ID)
	require.NoError(t, err)
	baseline := time.Now().UTC().Add(-time.Hour).Truncate(time.Second)
	_, err = f.db.ExecContext(ctx, `UPDATE book SET updated_at=$1 WHERE id=$2`, baseline, before.ID)
	require.NoError(t, err)
	update := *before
	update.Name, update.Number = "Renumbered", 2
	update.LibraryID, update.SeriesID, update.URL = "unrelated", "unrelated", "/wrong/path.cbz"
	update.FileSize = -123
	update.FileHash = "wrong-hash"
	update.DeletedDate = &baseline
	update.FileDeleteStatus = model.BookFileDeleteStatusPending
	require.NoError(t, f.books.UpdateScanNumberingBatch(ctx, []*model.Book{&update, {ID: "unknown", Name: "must not insert", Number: 3}, nil}))
	after, err := f.books.FindByID(ctx, before.ID)
	require.NoError(t, err)
	require.Equal(t, "Renumbered", after.Name)
	require.Equal(t, float64(2), after.Number)
	require.Equal(t, before.LibraryID, after.LibraryID)
	require.Equal(t, before.SeriesID, after.SeriesID)
	require.Equal(t, before.URL, after.URL)
	require.Equal(t, before.FileSize, after.FileSize)
	require.Equal(t, before.FileHash, after.FileHash)
	require.Nil(t, after.DeletedDate)
	require.Equal(t, model.BookFileDeleteStatusNone, after.FileDeleteStatus)
	require.True(t, after.UpdatedAt.After(baseline))
	_, err = f.books.FindByID(ctx, "unknown")
	require.ErrorIs(t, err, model.ErrBookNotFound)
	require.NoError(t, f.books.UpdateScanNumberingBatch(ctx, []*model.Book{after}))
	unchanged, err := f.books.FindByID(ctx, after.ID)
	require.NoError(t, err)
	require.True(t, unchanged.UpdatedAt.Equal(after.UpdatedAt))
	for _, status := range []model.BookFileDeleteStatus{model.BookFileDeleteStatusPending, model.BookFileDeleteStatusFailed} {
		_, err = f.db.ExecContext(ctx, `UPDATE book SET file_delete_status=$1,deleted_date=NULL,updated_at=$2 WHERE id=$3`, status, baseline, after.ID)
		require.NoError(t, err)
		changed := *after
		changed.Name, changed.Number = "blocked", 99
		require.NoError(t, f.books.UpdateScanNumberingBatch(ctx, []*model.Book{&changed}))
		blocked, err := f.books.FindByID(ctx, after.ID)
		require.NoError(t, err)
		require.Equal(t, status, blocked.FileDeleteStatus)
		require.Equal(t, after.Name, blocked.Name)
		require.Equal(t, after.Number, blocked.Number)
		require.True(t, blocked.UpdatedAt.Equal(baseline), "in-flight deletion must block numbering even when deleted_date is NULL")
	}
}
