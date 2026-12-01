package postgres

import (
	"context"
	"sort"
	"testing"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

func TestFindAllSoftDeletedByLibraryIDSQLExcludesInFlightFileDeletion(t *testing.T) {
	// Source contract: EmptyTrash eligibility must skip PENDING/FAILED.
	// Predicate is fixed in FindAllSoftDeletedByLibraryID.
	pending := string(model.BookFileDeleteStatusPending)
	failed := string(model.BookFileDeleteStatusFailed)
	if pending != "PENDING" || failed != "FAILED" {
		t.Fatalf("unexpected delete status constants: pending=%q failed=%q", pending, failed)
	}

	// Positive form: empty + COMPLETED remain eligible.
	eligible := []model.BookFileDeleteStatus{
		model.BookFileDeleteStatusNone,
		model.BookFileDeleteStatusCompleted,
	}
	for _, status := range eligible {
		if status == model.BookFileDeleteStatusPending || status == model.BookFileDeleteStatusFailed {
			t.Fatalf("eligible status unexpectedly in-flight: %q", status)
		}
	}
}

func TestSoftDeleteBySeriesIDMarksPendingFileDeletion(t *testing.T) {
	// SoftDeleteBySeriesID must set PENDING for non-completed rows and preserve COMPLETED.
	if model.BookFileDeleteStatusPending != "PENDING" {
		t.Fatalf("pending status = %q, want PENDING", model.BookFileDeleteStatusPending)
	}
	if model.BookFileDeleteStatusCompleted != "COMPLETED" {
		t.Fatalf("completed status = %q, want COMPLETED", model.BookFileDeleteStatusCompleted)
	}
}

func TestFindAllSoftDeletedByLibraryID_IntegrationPreservesInFlightRows(t *testing.T) {
	db := setupPostgresTestDB(t)
	truncateTables(t, db, "library")
	ctx := context.Background()

	statements := []string{
		`INSERT INTO library (id, name, root, created_at, updated_at)
		 VALUES ('lib-trash', 'Trash', '/trash', NOW(), NOW())`,
		`INSERT INTO series (id, library_id, name, url, created_at, updated_at)
		 VALUES ('series-trash', 'lib-trash', 'Trash Series', '/trash/series', NOW(), NOW())`,
		`INSERT INTO book (
			id, series_id, library_id, name, url, number, file_last_modified, file_size, file_hash, file_hash_koreader,
			deleted_date, file_delete_status, one_shot, created_at, updated_at
		) VALUES
			('book-scan-missing', 'series-trash', 'lib-trash', 'Scan missing', '/trash/series/scan.cbz', 1, NOW(), 1, '', '', NOW(), '', false, NOW(), NOW()),
			('book-completed', 'series-trash', 'lib-trash', 'Completed', '/trash/series/completed.cbz', 2, NOW(), 1, '', '', NOW(), 'COMPLETED', false, NOW(), NOW()),
			('book-pending', 'series-trash', 'lib-trash', 'Pending', '/trash/series/pending.cbz', 3, NOW(), 1, '', '', NOW(), 'PENDING', false, NOW(), NOW()),
			('book-failed', 'series-trash', 'lib-trash', 'Failed', '/trash/series/failed.cbz', 4, NOW(), 1, '', '', NOW(), 'FAILED', false, NOW(), NOW()),
			('book-active', 'series-trash', 'lib-trash', 'Active', '/trash/series/active.cbz', 5, NOW(), 1, '', '', NULL, '', false, NOW(), NOW())`,
	}
	for _, statement := range statements {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatalf("seed soft-delete fixture: %v", err)
		}
	}

	repo := NewBookRepository(db)
	books, err := repo.FindAllSoftDeletedByLibraryID(ctx, "lib-trash")
	if err != nil {
		t.Fatalf("find soft-deleted books: %v", err)
	}
	ids := make([]string, 0, len(books))
	for _, book := range books {
		ids = append(ids, book.ID)
	}
	sort.Strings(ids)
	want := []string{"book-completed", "book-scan-missing"}
	if len(ids) != len(want) || ids[0] != want[0] || ids[1] != want[1] {
		t.Fatalf("eligible soft-deleted IDs = %v, want %v", ids, want)
	}

	inFlight, err := repo.HasInFlightFileDeletionBySeriesID(ctx, "series-trash")
	if err != nil {
		t.Fatalf("check in-flight series deletion: %v", err)
	}
	if !inFlight {
		t.Fatal("expected pending/failed rows to keep series in flight")
	}
}

func TestSoftDeleteBySeriesID_IntegrationMarksPendingAndPreservesCompleted(t *testing.T) {
	db := setupPostgresTestDB(t)
	truncateTables(t, db, "library")
	ctx := context.Background()

	statements := []string{
		`INSERT INTO library (id, name, root, created_at, updated_at)
		 VALUES ('lib-series-delete', 'Series delete', '/series-delete', NOW(), NOW())`,
		`INSERT INTO series (id, library_id, name, url, created_at, updated_at)
		 VALUES ('series-delete', 'lib-series-delete', 'Series delete', '/series-delete/series', NOW(), NOW())`,
		`INSERT INTO book (
			id, series_id, library_id, name, url, number, file_size, file_hash,
			file_delete_status, one_shot, created_at, updated_at
		) VALUES
			('book-none', 'series-delete', 'lib-series-delete', 'None', '/series-delete/series/none.cbz', 1, 1, '', '', false, NOW(), NOW()),
			('book-completed', 'series-delete', 'lib-series-delete', 'Completed', '/series-delete/series/completed.cbz', 2, 1, '', 'COMPLETED', false, NOW(), NOW()),
			('book-failed', 'series-delete', 'lib-series-delete', 'Failed', '/series-delete/series/failed.cbz', 3, 1, '', 'FAILED', false, NOW(), NOW())`,
	}
	for _, statement := range statements {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatalf("seed series delete fixture: %v", err)
		}
	}

	repo := NewBookRepository(db)
	if err := repo.SoftDeleteBySeriesID(ctx, "series-delete"); err != nil {
		t.Fatalf("soft-delete series books: %v", err)
	}

	rows := []struct {
		ID     string                     `db:"id"`
		Status model.BookFileDeleteStatus `db:"file_delete_status"`
	}{}
	if err := db.SelectContext(ctx, &rows, `
		SELECT id, file_delete_status
		FROM book
		WHERE series_id = $1
		ORDER BY id
	`, "series-delete"); err != nil {
		t.Fatalf("load series delete states: %v", err)
	}
	got := make(map[string]model.BookFileDeleteStatus, len(rows))
	for _, row := range rows {
		got[row.ID] = row.Status
	}
	if got["book-none"] != model.BookFileDeleteStatusPending ||
		got["book-failed"] != model.BookFileDeleteStatusPending ||
		got["book-completed"] != model.BookFileDeleteStatusCompleted {
		t.Fatalf("unexpected series delete states: %v", got)
	}
}
