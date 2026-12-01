package postgres

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"
)

var aggregationTestTables = []string{
	"book_metadata_aggregation",
	"book_metadata_aggregation_author",
	"book_metadata_aggregation_tag",
}

func TestBookMetadataAggregation_UpsertUnchangedSkipsDML_Integration(t *testing.T) {
	for _, scenario := range []string{"identical", "relation order", "nil and empty", "timestamp precision", "legacy inline values"} {
		t.Run(scenario, func(t *testing.T) {
			db, repo, initial := setupAggregationTest(t)
			if scenario == "nil and empty" {
				initial.Authors, initial.Tags, initial.ReleaseDate = nil, nil, nil
			}
			require.NoError(t, repo.Upsert(t.Context(), initial))
			input := copyAggregation(initial)
			input.CreatedAt = initial.CreatedAt.Add(time.Hour)
			input.UpdatedAt = initial.UpdatedAt.Add(time.Hour)
			switch scenario {
			case "relation order":
				input.Authors[0], input.Authors[1] = input.Authors[1], input.Authors[0]
				input.Tags[0], input.Tags[1] = input.Tags[1], input.Tags[0]
			case "nil and empty":
				input.Authors = model.Authors{}
				input.Tags = model.StringSlice{}
			case "timestamp precision":
				date := initial.ReleaseDate.In(time.FixedZone("UTC+8", 8*60*60)).Add(999 * time.Nanosecond)
				input.ReleaseDate = &date
			case "legacy inline values":
				_, err := db.ExecContext(t.Context(), `UPDATE book_metadata_aggregation SET authors = $1, tags = $1 WHERE series_id = $2`, []byte("obsolete inline content"), initial.SeriesID)
				require.NoError(t, err)
			}
			before := aggregationRowSnapshot(t, db, initial.SeriesID)
			inputBefore := copyAggregation(input)
			resetAggregationAudit(t, db)
			require.NoError(t, repo.Upsert(t.Context(), input))
			require.Zero(t, aggregationDMLCount(t, db), "equal content must execute no aggregation data DML")
			require.Equal(t, before, aggregationRowSnapshot(t, db, initial.SeriesID), "timestamps and row identities must remain unchanged")
			require.Equal(t, inputBefore.Authors, input.Authors, "comparison must not reorder caller authors")
			require.Equal(t, inputBefore.Tags, input.Tags, "comparison must not reorder caller tags")
		})
	}
}

func TestBookMetadataAggregation_UpsertContentChanges_Integration(t *testing.T) {
	cases := []struct {
		name   string
		change func(*model.BookMetadataAggregation)
	}{
		{"summary whitespace", func(a *model.BookMetadataAggregation) { a.Summary += " " }},
		{"summary number", func(a *model.BookMetadataAggregation) { a.SummaryNumber = "02" }},
		{"release microsecond", func(a *model.BookMetadataAggregation) {
			date := a.ReleaseDate.Add(time.Microsecond)
			a.ReleaseDate = &date
		}},
		{"release nil", func(a *model.BookMetadataAggregation) { a.ReleaseDate = nil }},
		{"author role", func(a *model.BookMetadataAggregation) { a.Authors[0].Role = "inker" }},
		{"author case", func(a *model.BookMetadataAggregation) { a.Authors[0].Name = "alex" }},
		{"author multiplicity", func(a *model.BookMetadataAggregation) { a.Authors[0] = a.Authors[1] }},
		{"tag case", func(a *model.BookMetadataAggregation) { a.Tags[0] = "fantasy" }},
		{"tag multiplicity", func(a *model.BookMetadataAggregation) { a.Tags[0] = a.Tags[1] }},
		{"clear relations", func(a *model.BookMetadataAggregation) { a.Authors, a.Tags = nil, nil }},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			db, repo, initial := setupAggregationTest(t)
			require.NoError(t, repo.Upsert(t.Context(), initial))
			stored, err := repo.FindBySeriesID(t.Context(), initial.SeriesID)
			require.NoError(t, err)
			input := copyAggregation(initial)
			tt.change(input)
			input.CreatedAt = initial.CreatedAt.Add(time.Hour)
			resetAggregationAudit(t, db)
			require.NoError(t, repo.Upsert(t.Context(), input))
			require.Positive(t, aggregationDMLCount(t, db))
			got := requireAggregationContent(t, repo, input)
			require.True(t, stored.CreatedAt.Equal(got.CreatedAt), "replacement must preserve created_at")
			require.True(t, got.UpdatedAt.After(stored.UpdatedAt))
			resetAggregationAudit(t, db)
			require.NoError(t, repo.Upsert(t.Context(), input))
			require.Zero(t, aggregationDMLCount(t, db), "the changed content must be stable on repetition")
		})
	}
}

func TestBookMetadataAggregation_UpsertRepairsLegacyNulls_Integration(t *testing.T) {
	for _, column := range []string{"summary", "summary_number", "author name", "author role", "tag"} {
		t.Run(column, func(t *testing.T) {
			db, repo, initial := setupAggregationTest(t)
			initial.Summary, initial.SummaryNumber = "", ""
			require.NoError(t, repo.Upsert(t.Context(), initial))
			queries := map[string]string{
				"summary":        `UPDATE book_metadata_aggregation SET summary = NULL WHERE series_id = $1`,
				"summary_number": `UPDATE book_metadata_aggregation SET summary_number = NULL WHERE series_id = $1`,
				"author name":    `UPDATE book_metadata_aggregation_author SET name = NULL WHERE series_id = $1`,
				"author role":    `UPDATE book_metadata_aggregation_author SET role = NULL WHERE series_id = $1`,
				"tag":            `UPDATE book_metadata_aggregation_tag SET tag = NULL WHERE series_id = $1`,
			}
			_, err := db.ExecContext(t.Context(), queries[column], initial.SeriesID)
			require.NoError(t, err)
			resetAggregationAudit(t, db)
			require.NoError(t, repo.Upsert(t.Context(), initial))
			require.Positive(t, aggregationDMLCount(t, db))
			requireAggregationContent(t, repo, initial)
		})
	}
}

func TestBookMetadataAggregation_ConcurrentFirstUpsertWritesOnce_Integration(t *testing.T) {
	db, repo, initial := setupAggregationTest(t)
	require.NoError(t, repo.Upsert(t.Context(), initial))
	firstWriteDML := aggregationDMLCount(t, db)
	truncateTables(t, db, aggregationTestTables...)
	resetAggregationAudit(t, db)
	blocker, pid := lockAggregationTestSeries(t, db, initial.SeriesID)
	results := make(chan error, 2)
	for range 2 {
		input := copyAggregation(initial)
		go func() { results <- repo.Upsert(t.Context(), input) }()
	}
	waitForAggregationBlockedTransactions(t, db, pid, 2)
	require.NoError(t, blocker.Commit())
	for range 2 {
		require.NoError(t, <-results)
	}
	require.Equal(t, firstWriteDML, aggregationDMLCount(t, db), "concurrent equal first writes must persist only one replacement")
	requireAggregationContent(t, repo, initial)
}

func TestBookMetadataAggregation_MutationsLockParent_Integration(t *testing.T) {
	for _, operation := range []string{"create", "update", "upsert", "delete", "batch delete"} {
		t.Run(operation, func(t *testing.T) {
			db, repo, initial := setupAggregationTest(t)
			if operation != "create" {
				require.NoError(t, repo.Upsert(t.Context(), initial))
			}
			blocker, pid := lockAggregationTestSeries(t, db, initial.SeriesID)
			results := make(chan error, 1)
			go func() {
				results <- runAggregationMutation(t.Context(), repo, operation, initial)
			}()
			waitForAggregationBlockedTransactions(t, db, pid, 1)
			require.NoError(t, blocker.Commit())
			require.NoError(t, <-results)
		})
	}
}

func TestBookMetadataAggregation_BatchDeleteLocksInSeriesOrder_Integration(t *testing.T) {
	db, repo, initial := setupAggregationTest(t)
	peer := copyAggregation(initial)
	peer.SeriesID += "/later"
	seedAggregationTestSeries(t, db, peer.SeriesID)
	require.NoError(t, repo.Upsert(t.Context(), initial))
	require.NoError(t, repo.Upsert(t.Context(), peer))
	blocker, pid := lockAggregationTestSeries(t, db, peer.SeriesID)
	ids := []string{peer.SeriesID, initial.SeriesID, peer.SeriesID}
	idsBefore := slices.Clone(ids)
	deletion := make(chan error, 1)
	go func() { deletion <- repo.DeleteBySeriesIDs(t.Context(), ids) }()
	waitForAggregationBlockedTransactions(t, db, pid, 1)
	update := make(chan error, 1)
	go func() { update <- repo.Upsert(t.Context(), copyAggregation(initial)) }()
	waitForAggregationBlockedTransactions(t, db, pid, 2)
	require.NoError(t, blocker.Commit())
	require.NoError(t, <-deletion)
	require.NoError(t, <-update)
	require.Equal(t, idsBefore, ids, "locking must not reorder caller IDs")
	requireAggregationContent(t, repo, initial)
	require.Empty(t, aggregationRowSnapshot(t, db, peer.SeriesID))
}

func TestBookMetadataAggregation_MissingParentAndCleanup_Integration(t *testing.T) {
	for _, operation := range []string{"create", "update", "upsert"} {
		t.Run(operation, func(t *testing.T) {
			db, repo, initial := setupAggregationTest(t)
			_, err := db.ExecContext(t.Context(), `DELETE FROM series WHERE id = $1`, initial.SeriesID)
			require.NoError(t, err)
			err = runAggregationMutation(t.Context(), repo, operation, initial)
			require.ErrorIs(t, err, model.ErrSeriesNotFound)
			require.Zero(t, aggregationDMLCount(t, db))
			require.Empty(t, aggregationRowSnapshot(t, db, initial.SeriesID))
		})
	}
	t.Run("update without aggregation does not create orphan relations", func(t *testing.T) {
		db, repo, initial := setupAggregationTest(t)
		require.NoError(t, repo.Update(t.Context(), initial))
		require.Empty(t, aggregationRowSnapshot(t, db, initial.SeriesID))
	})
	for _, operation := range []string{"delete", "batch delete"} {
		t.Run(operation+" without parent", func(t *testing.T) {
			db, repo, initial := setupAggregationTest(t)
			require.NoError(t, repo.Upsert(t.Context(), initial))
			_, err := db.ExecContext(t.Context(), `DELETE FROM series WHERE id = $1`, initial.SeriesID)
			require.NoError(t, err)
			require.NoError(t, runAggregationMutation(t.Context(), repo, operation, initial))
			require.Empty(t, aggregationRowSnapshot(t, db, initial.SeriesID))
			require.NoError(t, runAggregationMutation(t.Context(), repo, operation, initial))
		})
	}
}

func TestBookMetadataAggregation_UpsertRollbackPreservesRows_Integration(t *testing.T) {
	db, repo, initial := setupAggregationTest(t)
	require.NoError(t, repo.Upsert(t.Context(), initial))
	before := aggregationRowSnapshot(t, db, initial.SeriesID)
	_, err := db.ExecContext(t.Context(), `ALTER TABLE book_metadata_aggregation_tag ADD CONSTRAINT aggregation_test_tag CHECK (tag <> 'reject-write')`)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err := db.ExecContext(context.Background(), `ALTER TABLE book_metadata_aggregation_tag DROP CONSTRAINT aggregation_test_tag`)
		require.NoError(t, err)
	})
	changed := copyAggregation(initial)
	changed.Summary = "must roll back"
	changed.Tags = append(changed.Tags, "reject-write")
	resetAggregationAudit(t, db)
	err = repo.Upsert(t.Context(), changed)
	require.ErrorContains(t, err, "aggregation_test_tag")
	var unknown interface{ TransactionOutcomeUnknown() bool }
	require.NotErrorAs(t, err, &unknown)
	require.Equal(t, before, aggregationRowSnapshot(t, db, initial.SeriesID))
	require.Zero(t, aggregationDMLCount(t, db), "the audit and all data changes must roll back together")
}

func setupAggregationTest(t *testing.T) (*database.DB, *BookMetadataAggregationRepository, *model.BookMetadataAggregation) {
	t.Helper()
	db := setupPostgresTestDB(t)
	truncateTables(t, db, aggregationTestTables...)
	seriesID := t.Name()
	seedAggregationTestSeries(t, db, seriesID)
	installAggregationAudit(t, db)
	date := time.Date(2026, 10, 2, 4, 5, 6, 123456000, time.UTC)
	initial := &model.BookMetadataAggregation{
		SeriesID: seriesID, Summary: "Summary", SummaryNumber: "1", ReleaseDate: &date,
		Authors: model.Authors{{Name: "Alex", Role: "writer"}, {Name: "Alex", Role: "artist"}, {Name: "Alex", Role: "writer"}},
		Tags:    model.StringSlice{"Fantasy", "Drama", "Fantasy"},
	}
	return db, NewBookMetadataAggregationRepository(db).(*BookMetadataAggregationRepository), initial
}

func seedAggregationTestSeries(t *testing.T, db *database.DB, seriesID string) {
	t.Helper()
	_, err := db.ExecContext(t.Context(), `INSERT INTO series (id) VALUES ($1)`, seriesID)
	require.NoError(t, err)
	t.Cleanup(func() {
		for _, table := range aggregationTestTables {
			_, err := db.ExecContext(context.Background(), "DELETE FROM "+table+" WHERE series_id = $1", seriesID)
			require.NoError(t, err)
		}
		_, err := db.ExecContext(context.Background(), `DELETE FROM series WHERE id = $1`, seriesID)
		require.NoError(t, err)
	})
}

func copyAggregation(a *model.BookMetadataAggregation) *model.BookMetadataAggregation {
	copy := *a
	copy.Authors = slices.Clone(a.Authors)
	copy.Tags = slices.Clone(a.Tags)
	return &copy
}

func installAggregationAudit(t *testing.T, db *database.DB) {
	t.Helper()
	_, err := db.ExecContext(t.Context(), `
		CREATE TABLE aggregation_test_dml (table_name text, operation text);
		CREATE FUNCTION aggregation_test_record_dml() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			INSERT INTO aggregation_test_dml VALUES (TG_TABLE_NAME, TG_OP);
			RETURN NULL;
		END $$`)
	require.NoError(t, err)
	t.Cleanup(func() {
		for _, table := range aggregationTestTables {
			_, err := db.ExecContext(context.Background(), "DROP TRIGGER IF EXISTS aggregation_test_audit ON "+table)
			require.NoError(t, err)
		}
		_, err := db.ExecContext(context.Background(), `DROP FUNCTION aggregation_test_record_dml(); DROP TABLE aggregation_test_dml`)
		require.NoError(t, err)
	})
	for _, table := range aggregationTestTables {
		_, err := db.ExecContext(t.Context(), "CREATE TRIGGER aggregation_test_audit AFTER INSERT OR UPDATE OR DELETE ON "+table+" FOR EACH STATEMENT EXECUTE FUNCTION aggregation_test_record_dml()")
		require.NoError(t, err)
	}
}

func resetAggregationAudit(t *testing.T, db *database.DB) {
	t.Helper()
	_, err := db.ExecContext(t.Context(), `TRUNCATE aggregation_test_dml`)
	require.NoError(t, err)
}

func aggregationDMLCount(t *testing.T, db *database.DB) int {
	t.Helper()
	var count int
	require.NoError(t, db.GetContext(t.Context(), &count, `SELECT count(*) FROM aggregation_test_dml`))
	return count
}

func aggregationRowSnapshot(t *testing.T, db *database.DB, seriesID string) []string {
	t.Helper()
	var result []string
	for _, table := range aggregationTestTables {
		var rows []string
		err := db.SelectContext(t.Context(), &rows, "SELECT ctid::text || ':' || xmin::text || ':' || row_to_json(a)::text FROM "+table+" a WHERE series_id = $1 ORDER BY 1", seriesID)
		require.NoError(t, err)
		for _, row := range rows {
			result = append(result, table+":"+row)
		}
	}
	return result
}

func requireAggregationContent(t *testing.T, repo *BookMetadataAggregationRepository, want *model.BookMetadataAggregation) *model.BookMetadataAggregation {
	t.Helper()
	got, err := repo.FindBySeriesID(t.Context(), want.SeriesID)
	require.NoError(t, err)
	require.NotNil(t, got)
	require.Equal(t, want.Summary, got.Summary)
	require.Equal(t, want.SummaryNumber, got.SummaryNumber)
	require.ElementsMatch(t, want.Authors, got.Authors)
	require.ElementsMatch(t, want.Tags, got.Tags)
	if want.ReleaseDate == nil {
		require.Nil(t, got.ReleaseDate)
	} else {
		require.NotNil(t, got.ReleaseDate)
		require.True(t, want.ReleaseDate.Truncate(time.Microsecond).Equal(*got.ReleaseDate))
	}
	return got
}

func lockAggregationTestSeries(t *testing.T, db *database.DB, seriesID string) (*sqlx.Tx, int) {
	t.Helper()
	tx, err := db.BeginTxx(t.Context(), nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = tx.Rollback() })
	var locked string
	require.NoError(t, tx.GetContext(t.Context(), &locked, `SELECT id FROM series WHERE id = $1 FOR UPDATE`, seriesID))
	var pid int
	require.NoError(t, tx.GetContext(t.Context(), &pid, `SELECT pg_backend_pid()`))
	return tx, pid
}

func waitForAggregationBlockedTransactions(t *testing.T, db *database.DB, pid, count int) {
	t.Helper()
	require.Eventually(t, func() bool {
		var blocked int
		// A second waiter may wait on the first waiter's tuple lock instead of directly on the blocker.
		err := db.GetContext(t.Context(), &blocked, `WITH RECURSIVE blocked(pid) AS (
			SELECT pid FROM pg_stat_activity WHERE datname = current_database() AND $1 = ANY(pg_blocking_pids(pid))
			UNION
			SELECT a.pid FROM pg_stat_activity a JOIN blocked b ON b.pid = ANY(pg_blocking_pids(a.pid)) WHERE a.datname = current_database()
		) SELECT count(*) FROM blocked`, pid)
		return err == nil && blocked == count
	}, 3*time.Second, 10*time.Millisecond, "mutations must wait on the actual series row lock")
}

func runAggregationMutation(ctx context.Context, repo *BookMetadataAggregationRepository, operation string, value *model.BookMetadataAggregation) error {
	switch operation {
	case "create":
		return repo.Create(ctx, value)
	case "update":
		return repo.Update(ctx, value)
	case "upsert":
		return repo.Upsert(ctx, value)
	case "delete":
		return repo.Delete(ctx, value.SeriesID)
	case "batch delete":
		return repo.DeleteBySeriesIDs(ctx, []string{value.SeriesID})
	default:
		return fmt.Errorf("unknown aggregation mutation %q", operation)
	}
}
