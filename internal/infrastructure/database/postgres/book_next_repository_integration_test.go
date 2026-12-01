package postgres

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
)

func TestRandomNextRepository_IntegrationSampleHitFallbackAndEmpty(t *testing.T) {
	db := setupPostgresTestDB(t)
	seedNextBookIntegrationFixture(t, db)
	repo := &BookDtoRepository{db: db}
	ctx := context.Background()
	searchCtx := model.NewSearchContext("user-1", model.ContentRestrictions{}, []string{"lib-1"})
	candidate := repo.buildNextBookCandidateQuery(
		model.BookSearch{},
		searchCtx,
		nextBookCandidateOptions{
			libraryID:          "lib-1",
			excludeBookID:      "book-current",
			requireActiveReady: true,
			excludeCompleted:   true,
		},
	)

	assertEligible := func(t *testing.T, bookID string) {
		t.Helper()
		if bookID != "book-a" && bookID != "book-z" {
			t.Fatalf("selected ineligible book %q", bookID)
		}
	}

	t.Run("sample hit", func(t *testing.T) {
		book, err := repo.findRandomCandidateAndHydrate(
			ctx,
			candidate,
			"user-1",
			"TABLESAMPLE SYSTEM (100)",
			deriveNextBookRandomSeed("sample-hit"),
		)
		if err != nil {
			t.Fatalf("sample selection failed: %v", err)
		}
		if book == nil {
			t.Fatal("sample hit returned nil")
		}
		assertEligible(t, book.ID)
	})

	t.Run("sample miss uses stable fallback", func(t *testing.T) {
		book, err := repo.findRandomCandidateAndHydrate(
			ctx,
			candidate,
			"user-1",
			"TABLESAMPLE SYSTEM (0)",
			deriveNextBookRandomSeed("sample-miss"),
		)
		if err != nil {
			t.Fatalf("fallback selection failed: %v", err)
		}
		if book == nil {
			t.Fatal("fallback returned nil")
		}
		assertEligible(t, book.ID)
	})

	t.Run("selective sample miss uses stable fallback", func(t *testing.T) {
		selective := repo.buildNextBookCandidateQuery(
			model.BookSearch{BookCondition: &model.BookIdCondition{
				Operator: model.EqualityOp[string]{Operator: model.OpIs, Value: "book-z"},
			}},
			searchCtx,
			nextBookCandidateOptions{
				libraryID:          "lib-1",
				excludeBookID:      "book-current",
				requireActiveReady: true,
				excludeCompleted:   true,
			},
		)
		book, err := repo.findRandomCandidateAndHydrate(
			ctx,
			selective,
			"user-1",
			"TABLESAMPLE SYSTEM (0)",
			deriveNextBookRandomSeed("selective-fallback"),
		)
		if err != nil {
			t.Fatalf("selective fallback selection failed: %v", err)
		}
		if book == nil || book.ID != "book-z" {
			t.Fatalf("selective fallback got %+v, want book-z", book)
		}
	})

	t.Run("empty eligible set", func(t *testing.T) {
		empty := repo.buildNextBookCandidateQuery(
			model.BookSearch{BookCondition: &model.BookIdCondition{
				Operator: model.EqualityOp[string]{Operator: model.OpIs, Value: "book-completed"},
			}},
			searchCtx,
			nextBookCandidateOptions{
				libraryID:          "lib-1",
				excludeBookID:      "book-current",
				requireActiveReady: true,
				excludeCompleted:   true,
			},
		)
		book, err := repo.findRandomCandidateAndHydrate(
			ctx,
			empty,
			"user-1",
			"TABLESAMPLE SYSTEM (100)",
			deriveNextBookRandomSeed("empty"),
		)
		if err != nil {
			t.Fatalf("empty selection failed: %v", err)
		}
		if book != nil {
			t.Fatalf("empty eligible set returned %+v", book)
		}
	})
}

func TestFollowingBookRepository_IntegrationBehavior(t *testing.T) {
	db := setupPostgresTestDB(t)
	seedNextBookIntegrationFixture(t, db)
	repo := &BookDtoRepository{db: db}
	ctx := context.Background()
	searchCtx := model.NewSearchContext("user-1", model.ContentRestrictions{}, []string{"lib-1"})
	sorts := []model.Sort{{Property: "name", Direction: "ASC"}}
	search := model.BookSearch{BookCondition: &model.BookAllOf{Conditions: []model.BookCond{
		&model.DeletedCondition{Operator: model.BooleanOp{Operator: model.OpIsFalse}},
		&model.MediaStatusCondition{Operator: model.EqualityOp[model.MediaStatus]{Operator: model.OpIs, Value: model.MediaStatusReady}},
		&model.ReadStatusCondition{Operator: model.EqualityOp[model.ReadStatus]{Operator: model.OpIsNot, Value: model.ReadStatusRead}},
	}}}

	tests := []struct {
		name      string
		currentID string
		wantID    string
	}{
		{name: "middle returns following", currentID: "book-current", wantID: "book-z"},
		{name: "last returns none", currentID: "book-z", wantID: ""},
		{name: "absent returns first", currentID: "book-absent", wantID: "book-a"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			book, err := repo.FindFollowingBySearchOrNull(ctx, tt.currentID, search, searchCtx, sorts, false)
			if err != nil {
				t.Fatalf("following lookup failed: %v", err)
			}
			if tt.wantID == "" {
				if book != nil {
					t.Fatalf("got %q, want no following book", book.ID)
				}
				return
			}
			if book == nil || book.ID != tt.wantID {
				t.Fatalf("got %+v, want %q", book, tt.wantID)
			}
		})
	}

	if _, err := db.ExecContext(ctx, `UPDATE book SET name = 'Same' WHERE id IN ('book-a', 'book-current', 'book-z')`); err != nil {
		t.Fatalf("set equal sort values: %v", err)
	}
	book, err := repo.FindFollowingBySearchOrNull(ctx, "book-a", search, searchCtx, sorts, false)
	if err != nil {
		t.Fatalf("tie-break lookup failed: %v", err)
	}
	if book == nil || book.ID != "book-current" {
		t.Fatalf("stable ID tie-break got %+v, want book-current", book)
	}
}

func TestRandomNextRepository_IntegrationPublicRandomPathsExcludeCompleted(t *testing.T) {
	db := setupPostgresTestDB(t)
	seedNextBookIntegrationFixture(t, db)
	repo := &BookDtoRepository{db: db}
	ctx := context.Background()
	searchCtx := model.NewSearchContext("user-1", model.ContentRestrictions{}, []string{"lib-1", "lib-2"})

	assertEligible := func(t *testing.T, book *repository.BookDTO, allowed map[string]struct{}) {
		t.Helper()
		if book == nil {
			t.Fatal("random public path returned nil with eligible not-completed candidates")
		}
		if _, ok := allowed[book.ID]; !ok {
			t.Fatalf("selected ineligible book %q", book.ID)
		}
	}

	t.Run("current-library random returns only not-completed candidates", func(t *testing.T) {
		book, err := repo.FindRandomNextOrNull(ctx, "book-current", "user-1", model.BookSearch{}, searchCtx)
		if err != nil {
			t.Fatalf("current-library random failed: %v", err)
		}
		assertEligible(t, book, map[string]struct{}{"book-a": {}, "book-z": {}})
	})

	t.Run("all-random returns only not-completed candidates", func(t *testing.T) {
		book, err := repo.FindAllRandomNextOrNull(ctx, "book-current", model.BookSearch{}, searchCtx)
		if err != nil {
			t.Fatalf("all-random failed: %v", err)
		}
		assertEligible(t, book, map[string]struct{}{"book-a": {}, "book-z": {}, "book-other-library": {}})
	})

	if _, err := db.ExecContext(ctx, `
		INSERT INTO read_progress (book_id, user_id, page, completed, created_at, updated_at)
		VALUES
			('book-a', 'user-1', 1, true, NOW(), NOW()),
			('book-z', 'user-1', 1, true, NOW(), NOW()),
			('book-other-library', 'user-1', 1, true, NOW(), NOW())
		ON CONFLICT (book_id, user_id)
		DO UPDATE SET completed = EXCLUDED.completed, updated_at = NOW()
	`); err != nil {
		t.Fatalf("mark remaining candidates completed: %v", err)
	}

	t.Run("current-library random returns nil when all candidates are completed", func(t *testing.T) {
		book, err := repo.FindRandomNextOrNull(ctx, "book-current", "user-1", model.BookSearch{}, searchCtx)
		if err != nil {
			t.Fatalf("current-library all-completed random failed: %v", err)
		}
		if book != nil {
			t.Fatalf("all-completed current-library random returned %+v", book)
		}
	})

	t.Run("all-random does not silently fall back to completed books", func(t *testing.T) {
		book, err := repo.FindAllRandomNextOrNull(ctx, "book-current", model.BookSearch{}, searchCtx)
		if err != nil {
			t.Fatalf("all-random all-completed failed: %v", err)
		}
		if book != nil {
			t.Fatalf("all-completed all-random returned %+v", book)
		}
	})
}

func TestRandomNextRepository_IntegrationRapidSequentialPublicRequests(t *testing.T) {
	db := setupPostgresTestDB(t)
	seedNextBookIntegrationFixture(t, db)
	repo := &BookDtoRepository{db: db}
	ctx := context.Background()
	searchCtx := model.NewSearchContext("user-1", model.ContentRestrictions{}, []string{"lib-1", "lib-2"})
	allowed := map[string]struct{}{"book-a": {}, "book-z": {}, "book-other-library": {}}

	for i := 0; i < 20; i++ {
		book, err := repo.FindAllRandomNextOrNull(ctx, "book-current", model.BookSearch{}, searchCtx)
		if err != nil {
			t.Fatalf("rapid all-random request %d failed: %v", i, err)
		}
		if book == nil {
			t.Fatalf("rapid all-random request %d returned nil", i)
		}
		if _, ok := allowed[book.ID]; !ok {
			t.Fatalf("rapid all-random request %d selected ineligible book %q", i, book.ID)
		}
	}
}

func TestRandomNextRepository_ExplainPlansSyntheticRepresentative(t *testing.T) {
	if strings.TrimSpace(os.Getenv("KOMGA_RUN_RANDOM_NEXT_EXPLAIN")) != "1" {
		t.Skip("set KOMGA_RUN_RANDOM_NEXT_EXPLAIN=1 to record representative EXPLAIN plans")
	}

	db := setupPostgresTestDB(t)
	seedSyntheticNextBookExplainFixture(t, db, 20000)
	repo := &BookDtoRepository{db: db}
	ctx := context.Background()
	searchCtx := model.NewSearchContext("user-1", model.ContentRestrictions{}, []string{"lib-a", "lib-b"})

	currentCandidate := repo.buildNextBookCandidateQuery(
		model.BookSearch{},
		searchCtx,
		nextBookCandidateOptions{
			libraryID:          "lib-a",
			excludeBookID:      "book-000001",
			requireActiveReady: true,
			excludeCompleted:   true,
		},
	)
	allCandidate := repo.buildNextBookCandidateQuery(
		model.BookSearch{},
		searchCtx,
		nextBookCandidateOptions{
			excludeBookID:      "book-000001",
			requireActiveReady: true,
			excludeCompleted:   true,
		},
	)
	selectiveCandidate := repo.buildNextBookCandidateQuery(
		model.BookSearch{BookCondition: &model.BookIdCondition{
			Operator: model.EqualityOp[string]{Operator: model.OpIs, Value: "book-019998"},
		}},
		searchCtx,
		nextBookCandidateOptions{
			excludeBookID:      "book-000001",
			requireActiveReady: true,
			excludeCompleted:   true,
		},
	)
	seed := deriveNextBookRandomSeed("synthetic-explain")
	currentSampleQuery, currentSampleArgs := buildRandomSampleCandidateQuery(currentCandidate, "user-1", randomNextCurrentLibrarySample, seed)
	allSampleQuery, allSampleArgs := buildRandomSampleCandidateQuery(allCandidate, "user-1", randomNextAllLibrariesSample, seed)
	selectiveFallbackQuery, selectiveFallbackArgs := buildRandomFallbackCandidateQuery(selectiveCandidate, "user-1", seed)
	followingQuery, followingArgs := repo.buildFollowingBookCandidateQuery(
		allCandidate,
		"user-1",
		model.BookSearch{},
		[]model.Sort{{Property: "name", Direction: "ASC"}},
		"book-019990",
	)

	plans := []struct {
		name  string
		query string
		args  []interface{}
	}{
		{
			name:  "current-library random sample",
			query: currentSampleQuery,
			args:  currentSampleArgs,
		},
		{
			name:  "all-library random sample",
			query: allSampleQuery,
			args:  allSampleArgs,
		},
		{
			name:  "selective fallback",
			query: selectiveFallbackQuery,
			args:  selectiveFallbackArgs,
		},
		{
			name:  "following near end",
			query: followingQuery,
			args:  followingArgs,
		},
	}

	for _, plan := range plans {
		lines, err := explainAnalyze(ctx, db, plan.query, plan.args...)
		if err != nil {
			t.Fatalf("explain %s: %v", plan.name, err)
		}
		t.Logf("\n--- %s ---\n%s", plan.name, strings.Join(lines, "\n"))
	}
}

func seedSyntheticNextBookExplainFixture(t *testing.T, db *database.DB, bookCount int) {
	t.Helper()
	truncateTables(t, db, "book_random_cycle", "library", `"user"`)
	ctx := context.Background()

	statements := []string{
		`INSERT INTO "user" (id, email, password, created_at, updated_at)
		 VALUES ('user-1', 'reader@example.test', '', NOW(), NOW())`,
		`INSERT INTO library (id, name, root, created_at, updated_at)
		 VALUES ('lib-a', 'Library A', '/library-a', NOW(), NOW()),
		        ('lib-b', 'Library B', '/library-b', NOW(), NOW())`,
		`INSERT INTO series (id, library_id, name, url, deleted_date, one_shot, created_at, updated_at)
		 VALUES ('series-a', 'lib-a', 'Series A', '/library-a/series-a', NULL, false, NOW(), NOW()),
		        ('series-b', 'lib-b', 'Series B', '/library-b/series-b', NULL, false, NOW(), NOW())`,
		`INSERT INTO series_metadata (series_id, title, title_sort, created_at, updated_at)
		 VALUES ('series-a', 'Series A', 'Series A', NOW(), NOW()),
		        ('series-b', 'Series B', 'Series B', NOW(), NOW())`,
		fmt.Sprintf(`INSERT INTO book (
			id, series_id, library_id, name, url, number, file_size, file_hash, deleted_date, one_shot, created_at, updated_at
		)
		SELECT
			format('book-%%s', lpad(gs::text, 6, '0')),
			CASE WHEN gs <= %[1]d / 2 THEN 'series-a' ELSE 'series-b' END,
			CASE WHEN gs <= %[1]d / 2 THEN 'lib-a' ELSE 'lib-b' END,
			format('Book %%s', lpad(gs::text, 6, '0')),
			format('/library-%%s/series/book-%%s.cbz', CASE WHEN gs <= %[1]d / 2 THEN 'a' ELSE 'b' END, lpad(gs::text, 6, '0')),
			gs,
			1,
			'',
			NULL,
			false,
			NOW(),
			NOW()
		FROM generate_series(1, %[1]d) AS gs`, bookCount),
		`INSERT INTO book_metadata (book_id, title, number, number_sort, created_at, updated_at)
		 SELECT id, name, number::text, number, NOW(), NOW() FROM book`,
		`INSERT INTO media (book_id, status, media_type, page_count, created_at, updated_at)
		 SELECT id, 'READY', 'application/zip', 1, NOW(), NOW() FROM book`,
		`INSERT INTO read_progress (book_id, user_id, page, completed, created_at, updated_at)
		 SELECT id, 'user-1', 1, true, NOW(), NOW()
		 FROM book
		 WHERE number::int % 7 = 0`,
		`ANALYZE book`,
		`ANALYZE book_metadata`,
		`ANALYZE media`,
		`ANALYZE read_progress`,
		`ANALYZE series`,
		`ANALYZE series_metadata`,
	}
	for _, statement := range statements {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatalf("seed synthetic next-book explain fixture: %v\nSQL: %s", err, statement)
		}
	}
}

func explainAnalyze(ctx context.Context, db *database.DB, query string, args ...interface{}) ([]string, error) {
	rows, err := db.QueryxContext(ctx, "EXPLAIN (ANALYZE, BUFFERS, FORMAT TEXT) "+db.Rebind(query), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var lines []string
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			return nil, err
		}
		lines = append(lines, line)
	}
	return lines, rows.Err()
}

func seedNextBookIntegrationFixture(t *testing.T, db *database.DB) {
	t.Helper()
	truncateTables(t, db, "book_random_cycle", "library", `"user"`)
	ctx := context.Background()

	statements := []string{
		`INSERT INTO "user" (id, email, password, created_at, updated_at)
		 VALUES ('user-1', 'reader@example.test', '', NOW(), NOW())`,
		`INSERT INTO library (id, name, root, created_at, updated_at)
		 VALUES ('lib-1', 'Library 1', '/library-1', NOW(), NOW()),
		        ('lib-2', 'Library 2', '/library-2', NOW(), NOW())`,
		`INSERT INTO series (id, library_id, name, url, deleted_date, one_shot, created_at, updated_at)
		 VALUES ('series-1', 'lib-1', 'Series 1', '/library-1/series-1', NULL, false, NOW(), NOW()),
		        ('series-2', 'lib-2', 'Series 2', '/library-2/series-2', NULL, false, NOW(), NOW())`,
		`INSERT INTO series_metadata (series_id, title, title_sort, created_at, updated_at)
		 VALUES ('series-1', 'Series 1', 'Series 1', NOW(), NOW()),
		        ('series-2', 'Series 2', 'Series 2', NOW(), NOW())`,
		`INSERT INTO book (
			id, series_id, library_id, name, url, number, file_size, file_hash, deleted_date, one_shot, created_at, updated_at
		) VALUES
			('book-a', 'series-1', 'lib-1', 'Alpha', '/library-1/series-1/a.cbz', 1, 1, '', NULL, false, NOW(), NOW()),
			('book-completed', 'series-1', 'lib-1', 'Beta', '/library-1/series-1/completed.cbz', 2, 1, '', NULL, false, NOW(), NOW()),
			('book-not-ready', 'series-1', 'lib-1', 'Delta', '/library-1/series-1/not-ready.cbz', 3, 1, '', NULL, false, NOW(), NOW()),
			('book-deleted', 'series-1', 'lib-1', 'Gamma', '/library-1/series-1/deleted.cbz', 4, 1, '', NOW(), false, NOW(), NOW()),
			('book-current', 'series-1', 'lib-1', 'Middle', '/library-1/series-1/current.cbz', 5, 1, '', NULL, false, NOW(), NOW()),
			('book-z', 'series-1', 'lib-1', 'Zulu', '/library-1/series-1/z.cbz', 6, 1, '', NULL, false, NOW(), NOW()),
			('book-other-library', 'series-2', 'lib-2', 'Aardvark', '/library-2/series-2/other.cbz', 1, 1, '', NULL, false, NOW(), NOW())`,
		`INSERT INTO book_metadata (book_id, title, number, number_sort, created_at, updated_at)
		 SELECT id, name, number::text, number, NOW(), NOW() FROM book`,
		`INSERT INTO media (book_id, status, media_type, page_count, created_at, updated_at)
		 SELECT id, CASE WHEN id = 'book-not-ready' THEN 'ERROR' ELSE 'READY' END, 'application/zip', 1, NOW(), NOW()
		 FROM book`,
		`INSERT INTO read_progress (book_id, user_id, page, completed, created_at, updated_at)
		 VALUES ('book-completed', 'user-1', 1, true, NOW(), NOW())`,
	}

	for _, statement := range statements {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatalf("seed next-book fixture: %v\nSQL: %s", err, statement)
		}
	}
}
