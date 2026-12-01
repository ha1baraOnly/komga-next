package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	dbinfra "github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
)

func TestReadListRequestRepository_Integration(t *testing.T) {
	db := setupPostgresTestDB(t)
	truncateTables(t, db, dbinfra.TableReadListRequest)

	ctx := context.Background()
	repoAny := NewReadListRequestRepository(db)
	repo, ok := repoAny.(*ReadListRequestRepositoryImpl)
	if !ok {
		t.Fatalf("unexpected read list request repository type: %T", repoAny)
	}

	now := time.Now().UTC().Truncate(time.Second)
	request := &model.ReadListRequest{
		ID:         "req-1",
		Name:       "Initial Request",
		ReadListID: ptr("rl-1"),
		MatchCount: 1,
		ErrorCount: 0,
		CreatedAt:  now,
	}

	if err := repo.Create(ctx, request); err != nil {
		t.Fatalf("create request failed: %v", err)
	}

	found, err := repo.FindByID(ctx, "req-1")
	if err != nil {
		t.Fatalf("find by id failed: %v", err)
	}
	if found == nil || found.Name != "Initial Request" || found.ReadListID == nil || *found.ReadListID != "rl-1" {
		t.Fatalf("unexpected request after create: %+v", found)
	}

	request.Name = "Upserted Request"
	request.MatchCount = 2
	request.ErrorCount = 1
	if err := repo.Upsert(ctx, request); err != nil {
		t.Fatalf("upsert request failed: %v", err)
	}

	upserted, err := repo.FindByID(ctx, "req-1")
	if err != nil {
		t.Fatalf("find upserted request failed: %v", err)
	}
	if upserted.Name != "Upserted Request" || upserted.MatchCount != 2 || upserted.ErrorCount != 1 {
		t.Fatalf("unexpected request after upsert: %+v", upserted)
	}

	request.Name = "Updated Request"
	request.ReadListID = ptr("rl-2")
	request.MatchCount = 5
	request.ErrorCount = 3
	if err := repo.Update(ctx, request); err != nil {
		t.Fatalf("update request failed: %v", err)
	}

	updated, err := repo.FindByID(ctx, "req-1")
	if err != nil {
		t.Fatalf("find updated request failed: %v", err)
	}
	if updated.Name != "Updated Request" || updated.ReadListID == nil || *updated.ReadListID != "rl-2" || updated.MatchCount != 5 || updated.ErrorCount != 3 {
		t.Fatalf("unexpected request after update: %+v", updated)
	}

	if err := repo.Create(ctx, &model.ReadListRequest{
		ID:         "req-2",
		Name:       "Second Request",
		ReadListID: ptr("rl-2"),
		MatchCount: 10,
		ErrorCount: 0,
		CreatedAt:  now.Add(1 * time.Minute),
	}); err != nil {
		t.Fatalf("create second request failed: %v", err)
	}

	if err := repo.Create(ctx, &model.ReadListRequest{
		ID:         "req-3",
		Name:       "Third Request",
		ReadListID: ptr("rl-3"),
		MatchCount: 11,
		ErrorCount: 1,
		CreatedAt:  now.Add(2 * time.Minute),
	}); err != nil {
		t.Fatalf("create third request failed: %v", err)
	}

	page1, total, err := repo.FindAll(ctx, 1, 2)
	if err != nil {
		t.Fatalf("find all page 1 failed: %v", err)
	}
	if total != 3 || len(page1) != 2 {
		t.Fatalf("unexpected find all page 1 result: total=%d len=%d", total, len(page1))
	}
	if page1[0].ID != "req-3" || page1[1].ID != "req-2" {
		t.Fatalf("unexpected ordering for page 1: %+v", page1)
	}

	page2, totalPage2, err := repo.FindAll(ctx, 2, 2)
	if err != nil {
		t.Fatalf("find all page 2 failed: %v", err)
	}
	if totalPage2 != 3 || len(page2) != 1 || page2[0].ID != "req-1" {
		t.Fatalf("unexpected find all page 2 result: total=%d rows=%+v", totalPage2, page2)
	}

	byReadList, err := repo.FindByReadListID(ctx, "rl-2")
	if err != nil {
		t.Fatalf("find by readlist id failed: %v", err)
	}
	if len(byReadList) != 2 {
		t.Fatalf("unexpected requests for rl-2: %+v", byReadList)
	}

	if err := repo.DeleteByReadListID(ctx, "rl-2"); err != nil {
		t.Fatalf("delete by readlist id failed: %v", err)
	}

	afterReadListDelete, err := repo.FindByReadListID(ctx, "rl-2")
	if err != nil {
		t.Fatalf("find by readlist id after delete failed: %v", err)
	}
	if len(afterReadListDelete) != 0 {
		t.Fatalf("expected no requests after delete by readlist id, got %+v", afterReadListDelete)
	}

	if err := repo.Delete(ctx, "req-3"); err != nil {
		t.Fatalf("delete request failed: %v", err)
	}

	deleted, err := repo.FindByID(ctx, "req-3")
	if err != nil {
		t.Fatalf("find deleted request failed: %v", err)
	}
	if deleted != nil {
		t.Fatalf("expected deleted request to be nil, got %+v", deleted)
	}
}

func TestReadListRequestRepository_MatchBookRequests(t *testing.T) {
	db := setupPostgresTestDB(t)
	truncateTables(t, db, dbinfra.TableLibrary)

	ctx := context.Background()
	repoAny := NewReadListRequestRepository(db)
	repo, ok := repoAny.(*ReadListRequestRepositoryImpl)
	if !ok {
		t.Fatalf("unexpected read list request repository type: %T", repoAny)
	}

	now := time.Now().UTC().Truncate(time.Second)
	releaseDate := time.Date(2026, 6, 16, 0, 0, 0, 0, time.UTC)
	mustExec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, query, args...); err != nil {
			t.Fatalf("exec failed: %v", err)
		}
	}

	mustExec(`INSERT INTO library (id, name, root, created_at, updated_at) VALUES ($1, $2, $3, $4, $4)`, "lib-1", "Library", "/library", now)
	mustExec(`INSERT INTO series (id, library_id, name, url, book_count, created_at, updated_at) VALUES ($1, $2, $3, $4, $5, $6, $6)`, "series-1", "lib-1", "Alpha Folder", "/library/alpha", 1, now)
	mustExec(`INSERT INTO series_metadata (series_id, title, created_at, updated_at) VALUES ($1, $2, $3, $3)`, "series-1", "Alpha (2)", now)
	mustExec(`INSERT INTO book_metadata_aggregation (series_id, release_date, created_at, updated_at) VALUES ($1, $2, $3, $3)`, "series-1", releaseDate, now)
	mustExec(`INSERT INTO book (id, series_id, library_id, name, url, number, created_at, updated_at) VALUES ($1, $2, $3, $4, $5, $6, $7, $7)`, "book-1", "series-1", "lib-1", "alpha-001.cbz", "/library/alpha/001.cbz", 1, now)
	mustExec(`INSERT INTO book_metadata (book_id, title, number, number_sort, created_at, updated_at) VALUES ($1, $2, $3, $4, $5, $5)`, "book-1", "Issue One", "001", 1, now)

	results, err := repo.MatchBookRequests(ctx, []model.ReadListRequestBook{
		{Series: []string{"Alpha (2)", "Alpha (2)"}, Number: "1"},
		{Series: []string{"Missing"}, Number: "1"},
	})
	if err != nil {
		t.Fatalf("match book requests failed: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("unexpected result count: %d", len(results))
	}
	if len(results[0].Matches) != 1 {
		t.Fatalf("expected one series match, got %+v", results[0].Matches)
	}
	match := results[0].Matches[0]
	if match.Series.ID != "series-1" || match.Series.Title != "Alpha (2)" {
		t.Fatalf("unexpected series match: %+v", match.Series)
	}
	if match.Series.ReleaseDate == nil || !match.Series.ReleaseDate.Equal(releaseDate) {
		t.Fatalf("unexpected release date: %v", match.Series.ReleaseDate)
	}
	if len(match.Books) != 1 {
		t.Fatalf("expected duplicate aliases to dedupe book matches, got %+v", match.Books)
	}
	if match.Books[0].ID != "book-1" || match.Books[0].Number != "001" || match.Books[0].Title != "Issue One" {
		t.Fatalf("unexpected book match: %+v", match.Books[0])
	}
	if len(results[1].Matches) != 0 {
		t.Fatalf("expected no matches for missing series, got %+v", results[1].Matches)
	}
}
