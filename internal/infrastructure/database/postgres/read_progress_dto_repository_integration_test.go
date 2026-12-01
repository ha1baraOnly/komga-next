package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	dbinfra "github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
)

func TestReadProgressDtoRepository_Integration(t *testing.T) {
	db := setupPostgresTestDB(t)
	truncateTables(t, db,
		dbinfra.TableReadProgress,
		dbinfra.TableReadListBook,
		dbinfra.TableReadList,
		dbinfra.TableBookMetadata,
		dbinfra.TableBook,
		dbinfra.TableSeries,
		dbinfra.TableUser,
		dbinfra.TableLibrary,
	)

	ctx := context.Background()
	repo := NewReadProgressDtoRepository(db.DB)
	now := time.Now().UTC().Truncate(time.Second)
	olderReadDate := now.Add(-2 * time.Hour)
	newerReadDate := now.Add(-1 * time.Hour)

	if _, err := db.ExecContext(ctx, `
		INSERT INTO library (id, name, created_at, updated_at)
		VALUES ('lib-rp', 'Library RP', $1, $1)
	`, now); err != nil {
		t.Fatalf("insert library failed: %v", err)
	}

	if _, err := db.ExecContext(ctx, `
		INSERT INTO series (id, library_id, name, created_at, updated_at)
		VALUES ('series-rp', 'lib-rp', 'Series RP', $1, $1)
	`, now); err != nil {
		t.Fatalf("insert series failed: %v", err)
	}

	if _, err := db.ExecContext(ctx, `
		INSERT INTO "user" (id, email, created_at, updated_at)
		VALUES
			('user-rp', 'reader@example.com', $1, $1),
			('other-user', 'other@example.com', $1, $1)
	`, now); err != nil {
		t.Fatalf("insert users failed: %v", err)
	}

	if _, err := db.ExecContext(ctx, `
		INSERT INTO book (id, series_id, library_id, name, created_at, updated_at)
		VALUES
			('book-1', 'series-rp', 'lib-rp', 'Book One', $1, $1),
			('book-2', 'series-rp', 'lib-rp', 'Book Two', $1, $1),
			('book-3', 'series-rp', 'lib-rp', 'Book Three', $1, $1)
	`, now); err != nil {
		t.Fatalf("insert books failed: %v", err)
	}

	if _, err := db.ExecContext(ctx, `
		INSERT INTO book_metadata (book_id, number_sort, created_at, updated_at)
		VALUES
			('book-1', 1, $1, $1),
			('book-2', 2, $1, $1),
			('book-3', 3, $1, $1)
	`, now); err != nil {
		t.Fatalf("insert book metadata failed: %v", err)
	}

	if _, err := db.ExecContext(ctx, `
		INSERT INTO readlist (id, name, created_at, updated_at)
		VALUES ('rl-rp', 'ReadList RP', $1, $1)
	`, now); err != nil {
		t.Fatalf("insert readlist failed: %v", err)
	}

	if _, err := db.ExecContext(ctx, `
		INSERT INTO readlist_book (read_list_id, book_id, number)
		VALUES
			('rl-rp', 'book-1', 1),
			('rl-rp', 'book-2', 2),
			('rl-rp', 'book-3', 3)
	`); err != nil {
		t.Fatalf("insert readlist books failed: %v", err)
	}

	if _, err := db.ExecContext(ctx, `
		INSERT INTO read_progress (book_id, user_id, page, completed, read_date, created_at, updated_at)
		VALUES
			('book-1', 'user-rp', 10, true, $1, $1, $1),
			('book-2', 'user-rp', 5, false, $2, $2, $2),
			('book-1', 'other-user', 99, true, $2, $2, $2)
	`, olderReadDate, newerReadDate); err != nil {
		t.Fatalf("insert read progress failed: %v", err)
	}

	progressByBook, err := repo.FindByBookAndUser(ctx, "book-1", "user-rp")
	if err != nil {
		t.Fatalf("find by book and user failed: %v", err)
	}
	if progressByBook == nil || progressByBook.Page != 10 || !progressByBook.Completed {
		t.Fatalf("unexpected progress by book: %+v", progressByBook)
	}

	missingProgress, err := repo.FindByBookAndUser(ctx, "book-3", "user-rp")
	if err != nil {
		t.Fatalf("find missing progress by book failed: %v", err)
	}
	if missingProgress != nil {
		t.Fatalf("expected nil missing progress, got %+v", missingProgress)
	}

	seriesSummary, err := repo.FindBySeriesAndUser(ctx, "series-rp", "user-rp")
	if err != nil {
		t.Fatalf("find series progress failed: %v", err)
	}
	if seriesSummary.BooksCount != 3 || seriesSummary.BooksReadCount != 1 || seriesSummary.BooksInProgressCount != 1 || seriesSummary.BooksUnreadCount != 1 {
		t.Fatalf("unexpected series summary: %+v", seriesSummary)
	}

	firstPage, err := repo.FindAllByUser(ctx, "user-rp", model.Pageable{Page: 0, Size: 1})
	if err != nil {
		t.Fatalf("find all by user (paged) failed: %v", err)
	}
	if firstPage.TotalElements != 2 || firstPage.NumberOfElements != 1 || len(firstPage.Content) != 1 {
		t.Fatalf("unexpected paged result: %+v", firstPage)
	}
	if firstPage.Content[0].Page != 5 {
		t.Fatalf("expected latest progress first (page=5), got %+v", firstPage.Content[0])
	}

	allProgress, err := repo.FindAllByUser(ctx, "user-rp", model.Pageable{Page: 0, Size: 0})
	if err != nil {
		t.Fatalf("find all by user (unpaged) failed: %v", err)
	}
	if allProgress.TotalElements != 2 || allProgress.NumberOfElements != 2 || len(allProgress.Content) != 2 {
		t.Fatalf("unexpected unpaged result: %+v", allProgress)
	}

	progressV2, err := repo.FindProgressV2BySeries(ctx, "series-rp", "user-rp")
	if err != nil {
		t.Fatalf("find progress v2 by series failed: %v", err)
	}
	if progressV2.BooksCount != 3 || progressV2.BooksReadCount != 1 || progressV2.BooksInProgressCount != 1 || progressV2.BooksUnreadCount != 1 {
		t.Fatalf("unexpected v2 progress counts: %+v", progressV2)
	}
	if progressV2.LastReadContinuousNumberSort != 1 || progressV2.MaxNumberSort != 3 {
		t.Fatalf("unexpected v2 continuity values: %+v", progressV2)
	}

	readListProgress, err := repo.FindProgressByReadList(ctx, "rl-rp", "user-rp")
	if err != nil {
		t.Fatalf("find progress by readlist failed: %v", err)
	}
	if readListProgress.BooksCount != 3 || readListProgress.BooksReadCount != 1 || readListProgress.BooksInProgressCount != 1 || readListProgress.BooksUnreadCount != 1 {
		t.Fatalf("unexpected readlist progress counts: %+v", readListProgress)
	}
	if readListProgress.LastReadContinuousIndex != 1 {
		t.Fatalf("unexpected readlist continuity index: %+v", readListProgress)
	}
}
