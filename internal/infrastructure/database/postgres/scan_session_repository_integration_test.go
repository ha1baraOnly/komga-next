package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	dbinfra "github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
)

func TestScanSessionRepository_Integration(t *testing.T) {
	db := setupPostgresTestDB(t)
	truncateTables(t, db, dbinfra.TableScanSession, dbinfra.TableBook, dbinfra.TableSeries, dbinfra.TableLibrary)
	seedScanSessionLibrary(t, db, "lib-1")

	ctx := context.Background()
	repo := NewScanSessionRepository(db)
	session := &model.ScanSession{
		ID:        "scan-1",
		LibraryID: "lib-1",
		Root:      "/books",
		Status:    model.ScanSessionStatusRunning,
		Phase:     model.ScanSessionPhaseWalking,
		StartedAt: time.Now().UTC().Truncate(time.Second),
	}

	if err := repo.Create(ctx, session); err != nil {
		t.Fatalf("create scan session failed: %v", err)
	}

	session.Status = model.ScanSessionStatusCompleted
	session.Phase = model.ScanSessionPhaseCompleted
	session.Successful = true
	session.VisitedFiles = 3
	session.AcceptedBooks = 2
	session.CreatedBooks = 1
	session.UpdatedBooks = 1
	session.MissingBooks = 1
	session.SoftDeletedBooks = 1
	completedAt := time.Now().UTC().Truncate(time.Second)
	session.CompletedAt = &completedAt
	if err := repo.Update(ctx, session); err != nil {
		t.Fatalf("update scan session failed: %v", err)
	}

	found, err := repo.FindByID(ctx, "scan-1")
	if err != nil {
		t.Fatalf("find scan session failed: %v", err)
	}
	if found == nil || found.Status != model.ScanSessionStatusCompleted || !found.Successful {
		t.Fatalf("unexpected scan session: %+v", found)
	}
	if found.VisitedFiles != 3 || found.AcceptedBooks != 2 || found.SoftDeletedBooks != 1 {
		t.Fatalf("unexpected counters: %+v", found)
	}
}

func TestBookRepository_ScanLastSeenIntegration(t *testing.T) {
	db := setupPostgresTestDB(t)
	truncateTables(t, db, dbinfra.TableScanSession, dbinfra.TableBook, dbinfra.TableSeries, dbinfra.TableLibrary)
	seedScanSessionLibrary(t, db, "lib-1")
	seedScanSessionSeries(t, db, "series-1", "lib-1")

	ctx := context.Background()
	bookRepo := NewBookRepository(db)
	books := []*model.Book{
		{ID: "book-seen", LibraryID: "lib-1", SeriesID: "series-1", URL: "/books/seen.cbz", Name: "Seen"},
		{ID: "book-missing", LibraryID: "lib-1", SeriesID: "series-1", URL: "/books/missing.cbz", Name: "Missing"},
		{ID: "book-deleted", LibraryID: "lib-1", SeriesID: "series-1", URL: "/books/deleted.cbz", Name: "Deleted", DeletedDate: ptrTime(time.Now().UTC())},
	}
	for _, book := range books {
		if err := bookRepo.Upsert(ctx, book); err != nil {
			t.Fatalf("upsert book %s failed: %v", book.ID, err)
		}
	}

	if err := bookRepo.MarkSeenByScanID(ctx, []string{"book-seen"}, "scan-1"); err != nil {
		t.Fatalf("mark seen failed: %v", err)
	}

	missing, err := bookRepo.FindActiveByLibraryIDNotSeenInScan(ctx, "lib-1", "scan-1")
	if err != nil {
		t.Fatalf("find missing failed: %v", err)
	}
	if len(missing) != 1 || missing[0].ID != "book-missing" {
		t.Fatalf("expected only book-missing, got %+v", missing)
	}

	seen, err := bookRepo.FindByID(ctx, "book-seen")
	if err != nil {
		t.Fatalf("find seen book failed: %v", err)
	}
	if seen.LastSeenScanID == nil || *seen.LastSeenScanID != "scan-1" {
		t.Fatalf("expected last_seen_scan_id to be scan-1, got %+v", seen.LastSeenScanID)
	}
}

func TestBookRepository_FileDeletionStateIntegration(t *testing.T) {
	db := setupPostgresTestDB(t)
	truncateTables(t, db, dbinfra.TableBook, dbinfra.TableSeries, dbinfra.TableLibrary)
	seedScanSessionLibrary(t, db, "lib-1")
	seedScanSessionSeries(t, db, "series-1", "lib-1")

	ctx := context.Background()
	bookRepo := NewBookRepository(db)
	requestedAt := time.Now().UTC().Truncate(time.Second)
	completedAt := requestedAt.Add(time.Minute)
	scanDeletedAt := requestedAt.Add(-time.Hour)

	books := []*model.Book{
		{ID: "book-requested", LibraryID: "lib-1", SeriesID: "series-1", URL: "/books/requested.cbz", Name: "Requested"},
		{ID: "book-scan-deleted", LibraryID: "lib-1", SeriesID: "series-1", URL: "/books/scan-deleted.cbz", Name: "Scan Deleted", DeletedDate: &scanDeletedAt},
	}
	for _, book := range books {
		if err := bookRepo.Upsert(ctx, book); err != nil {
			t.Fatalf("upsert book %s failed: %v", book.ID, err)
		}
	}

	if err := bookRepo.MarkFileDeletionRequested(ctx, "book-requested", requestedAt); err != nil {
		t.Fatalf("mark file deletion requested failed: %v", err)
	}
	requested, err := bookRepo.FindByID(ctx, "book-requested")
	if err != nil {
		t.Fatalf("find requested book failed: %v", err)
	}
	if requested.DeletedDate == nil || requested.FileDeleteStatus != model.BookFileDeleteStatusPending || requested.FileDeleteRequestedAt == nil {
		t.Fatalf("unexpected requested state: %+v", requested)
	}

	if err := bookRepo.MarkFileDeletionFailed(ctx, "book-requested", "permission denied"); err != nil {
		t.Fatalf("mark file deletion failed failed: %v", err)
	}
	pendingIDs, err := bookRepo.FindIDsForPendingFileDeletion(ctx)
	if err != nil {
		t.Fatalf("find pending file deletions failed: %v", err)
	}
	if len(pendingIDs) != 1 || pendingIDs[0] != "book-requested" {
		t.Fatalf("expected only requested book to need deletion, got %+v", pendingIDs)
	}

	if err := bookRepo.MarkFileDeletionCompleted(ctx, "book-requested", completedAt); err != nil {
		t.Fatalf("mark file deletion completed failed: %v", err)
	}
	completed, err := bookRepo.FindByID(ctx, "book-requested")
	if err != nil {
		t.Fatalf("find completed book failed: %v", err)
	}
	if completed.FileDeleteStatus != model.BookFileDeleteStatusCompleted || completed.FileDeletedAt == nil || completed.FileDeleteError != "" {
		t.Fatalf("unexpected completed state: %+v", completed)
	}

	pendingIDs, err = bookRepo.FindIDsForPendingFileDeletion(ctx)
	if err != nil {
		t.Fatalf("find pending file deletions after completed failed: %v", err)
	}
	if len(pendingIDs) != 0 {
		t.Fatalf("expected no pending file deletions, got %+v", pendingIDs)
	}
}

func seedScanSessionLibrary(t *testing.T, db *dbinfra.DB, id string) {
	t.Helper()
	_, err := db.ExecContext(context.Background(), `
		INSERT INTO library (id, name, root, created_at, updated_at)
		VALUES ($1, $2, $3, NOW(), NOW())
	`, id, id, "/books")
	if err != nil {
		t.Fatalf("seed library failed: %v", err)
	}
}

func seedScanSessionSeries(t *testing.T, db *dbinfra.DB, id string, libraryID string) {
	t.Helper()
	_, err := db.ExecContext(context.Background(), `
		INSERT INTO series (id, library_id, name, url, created_at, updated_at)
		VALUES ($1, $2, $3, $4, NOW(), NOW())
	`, id, libraryID, id, "/books/series")
	if err != nil {
		t.Fatalf("seed series failed: %v", err)
	}
}

func ptrTime(value time.Time) *time.Time {
	return &value
}
