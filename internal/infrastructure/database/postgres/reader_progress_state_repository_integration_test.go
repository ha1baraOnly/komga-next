package postgres

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	dbinfra "github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
	"github.com/stretchr/testify/require"
)

func seedReaderState(t *testing.T) (*dbinfra.DB, *ReadProgressRepositoryImpl) {
	t.Helper()
	db := setupPostgresTestDB(t)
	truncateTables(t, db, `"user"`, "library", "series", "book")
	ctx := context.Background()
	now := time.Now().UTC()
	_, err := db.ExecContext(ctx, `INSERT INTO library(id, name, created_at, updated_at) VALUES ('reader-library', 'Reader', $1, $1)`, now)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `INSERT INTO series(id, library_id, name, created_at, updated_at) VALUES ('reader-series', 'reader-library', 'Reader', $1, $1)`, now)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `INSERT INTO book(id, library_id, series_id, name, created_at, updated_at)
		VALUES ('reader-book', 'reader-library', 'reader-series', 'Reader', $1, $1),
		('reader-empty', 'reader-library', 'reader-series', 'Empty', $1, $1)`, now)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `INSERT INTO "user"(id, email, created_at, updated_at) VALUES ('reader-user', 'reader@example.com', $1, $1)`, now)
	require.NoError(t, err)
	return db, &ReadProgressRepositoryImpl{database: db.DB}
}

func readerStateProgress() *model.ReadProgress {
	now := time.Now().UTC().Truncate(time.Microsecond)
	return &model.ReadProgress{
		BookID: "reader-book", UserID: "reader-user", Page: 20, Completed: true,
		ReadDate: time.Date(2099, 1, 1, 0, 0, 0, 0, time.UTC), CreatedAt: now, UpdatedAt: now,
		DeviceID: "device-a", DeviceName: "Reader A",
		Locator: &model.R2Locator{Href: "OPS/chapter.xhtml", Title: "Chapter", Locations: &model.R2LocatorLocations{Fragments: model.StringSlice{"p20"}}},
	}
}

func TestReaderProgressState_CausalityAndTombstones(t *testing.T) {
	_, repo := seedReaderState(t)
	ctx := context.Background()
	p := readerStateProgress()
	state, err := repo.FindState(ctx, p.BookID, p.UserID)
	require.NoError(t, err)
	require.Equal(t, &model.ReadProgressState{}, state)

	result, err := repo.UpsertConditional(ctx, p, 0, "op-a", "hash-a")
	require.NoError(t, err)
	require.Equal(t, &model.ReadProgressWriteResult{Revision: 1, Applied: true}, result)
	saved, err := repo.FindState(ctx, p.BookID, p.UserID)
	require.NoError(t, err)
	retry := *p
	retry.CreatedAt, retry.UpdatedAt = p.CreatedAt.Add(time.Hour), p.UpdatedAt.Add(time.Hour)
	result, err = repo.UpsertConditional(ctx, &retry, 0, "op-a", "hash-a")
	require.NoError(t, err)
	require.Equal(t, &model.ReadProgressWriteResult{Revision: 1}, result)
	state, err = repo.FindState(ctx, p.BookID, p.UserID)
	require.NoError(t, err)
	require.Equal(t, saved, state, "a lost-response retry preserves the entire persisted row")
	_, err = repo.UpsertConditional(ctx, p, 0, "op-a", "changed-hash")
	require.ErrorIs(t, err, model.ErrProgressConflict)
	_, err = repo.UpsertConditional(ctx, p, 1, "op-a", "hash-a")
	require.ErrorIs(t, err, model.ErrProgressConflict)

	backward := *p
	backward.Page, backward.Completed = 3, false
	backward.ReadDate = time.Date(1900, 1, 1, 0, 0, 0, 0, time.UTC)
	result, err = repo.UpsertConditional(ctx, &backward, 1, "op-b", "hash-b")
	require.NoError(t, err)
	require.Equal(t, int64(2), result.Revision)
	state, err = repo.FindState(ctx, p.BookID, p.UserID)
	require.NoError(t, err)
	require.Equal(t, 3, state.Progress.Page)
	require.False(t, state.Progress.Completed)
	require.True(t, state.Progress.ReadDate.Equal(backward.ReadDate), "a skewed clock is metadata, not ordering")
	require.True(t, state.Progress.CreatedAt.Equal(p.CreatedAt))

	// A manual adjustment invalidates a reader's old receipt and base.
	require.NoError(t, repo.Upsert(ctx, p))
	_, err = repo.UpsertConditional(ctx, &backward, 1, "op-b", "hash-b")
	require.ErrorIs(t, err, model.ErrProgressConflict)
	require.NoError(t, repo.Delete(ctx, p.BookID, p.UserID))
	state, err = repo.FindState(ctx, p.BookID, p.UserID)
	require.NoError(t, err)
	require.Equal(t, int64(4), state.Revision)
	require.True(t, state.Deleted)
	require.Nil(t, state.Progress)
	_, err = repo.UpsertConditional(ctx, p, 0, "op-a", "hash-a")
	require.ErrorIs(t, err, model.ErrProgressConflict)
	result, err = repo.UpsertConditional(ctx, &backward, state.Revision, "op-new-reading", "hash-new")
	require.NoError(t, err)
	require.Equal(t, int64(5), result.Revision)

	// Deleting before the first event arrives must also retain a barrier.
	require.NoError(t, repo.Delete(ctx, "reader-empty", p.UserID))
	missing := *p
	missing.BookID = "reader-empty"
	_, err = repo.UpsertConditional(ctx, &missing, 0, "pending-first-event", "hash-first")
	require.ErrorIs(t, err, model.ErrProgressConflict)
	state, err = repo.FindState(ctx, missing.BookID, missing.UserID)
	require.NoError(t, err)
	require.Equal(t, int64(1), state.Revision)
	require.True(t, state.Deleted)
	visible, err := repo.FindByBookIDAndUserID(ctx, missing.BookID, missing.UserID)
	require.NoError(t, err)
	require.Nil(t, visible)
}

func TestReaderProgressState_FirstWriterRace(t *testing.T) {
	_, repo := seedReaderState(t)
	ctx := context.Background()
	start := make(chan struct{})
	results := make(chan error, 2)
	for i := 0; i < 2; i++ {
		go func(n int) {
			<-start
			p := readerStateProgress()
			p.Page = n + 1
			_, err := repo.UpsertConditional(ctx, p, 0, fmt.Sprintf("race-%d", n), fmt.Sprintf("hash-%d", n))
			results <- err
		}(i)
	}
	close(start)
	var applied, conflicted int
	for i := 0; i < 2; i++ {
		err := <-results
		if err == nil {
			applied++
		} else {
			require.ErrorIs(t, err, model.ErrProgressConflict)
			conflicted++
		}
	}
	require.Equal(t, 1, applied)
	require.Equal(t, 1, conflicted)
	state, err := repo.FindState(ctx, "reader-book", "reader-user")
	require.NoError(t, err)
	require.Equal(t, int64(1), state.Revision)
}

func TestReaderProgressState_CompletedCommandBarrier(t *testing.T) {
	_, repo := seedReaderState(t)
	ctx := context.Background()
	progress := readerStateProgress()
	require.NoError(t, repo.Upsert(ctx, progress))
	before, err := repo.FindState(ctx, progress.BookID, progress.UserID)
	require.NoError(t, err)
	command := *progress
	command.Page, command.ReadDate, command.DeviceID = 1, time.Now().UTC(), ""
	applied, err := repo.UpsertCompleted(ctx, &command)
	require.NoError(t, err)
	require.False(t, applied)
	after, err := repo.FindState(ctx, progress.BookID, progress.UserID)
	require.NoError(t, err)
	require.Equal(t, before.Revision+1, after.Revision)
	require.Equal(t, before.Progress, after.Progress, "a still-completed command retains its locator/device/times")
	_, err = repo.UpsertConditional(ctx, progress, before.Revision, "pre-command", "hash-pre-command")
	require.ErrorIs(t, err, model.ErrProgressConflict)

	command.BookID, command.Completed = "reader-empty", false
	applied, err = repo.UpsertCompleted(ctx, &command)
	require.NoError(t, err)
	require.True(t, applied)
	after, err = repo.FindState(ctx, command.BookID, command.UserID)
	require.NoError(t, err)
	require.True(t, after.Progress.Completed, "the completion repository enforces completion")
}

func TestReaderProgressState_CompletedCommandRechecksConcurrentChange(t *testing.T) {
	for _, change := range []string{"backward reading", "delete"} {
		t.Run(change, func(t *testing.T) {
			db, repo := seedReaderState(t)
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			progress := readerStateProgress()
			_, err := repo.UpsertConditional(ctx, progress, 0, "completed-reading", "hash-completed")
			require.NoError(t, err)
			tx, err := db.BeginTxx(ctx, nil)
			require.NoError(t, err)
			defer tx.Rollback()
			_, err = lockProgressState(ctx, tx, progress.BookID, progress.UserID, false)
			require.NoError(t, err)
			if change == "delete" {
				require.NoError(t, deleteProgressWithState(ctx, tx, progress.BookID, progress.UserID))
			} else {
				backward := *progress
				backward.Page, backward.Completed = 3, false
				_, err = writeProgress(ctx, tx, &backward, "")
				require.NoError(t, err)
				base := int64(1)
				_, err = advanceProgressState(ctx, tx, progress.BookID, progress.UserID, backward.ReadDate, "backward-reading", "hash-backward", &base)
				require.NoError(t, err)
			}
			var blockerPID int
			require.NoError(t, tx.GetContext(ctx, &blockerPID, `SELECT pg_backend_pid()`))
			result := make(chan struct {
				applied bool
				err     error
			}, 1)
			go func() {
				command := *progress
				command.Page = 1
				applied, err := repo.UpsertCompleted(ctx, &command)
				result <- struct {
					applied bool
					err     error
				}{applied, err}
			}()
			require.Eventually(t, func() bool {
				var blocked bool
				err := db.GetContext(ctx, &blocked, `SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE datname = current_database() AND $1 = ANY(pg_blocking_pids(pid)))`, blockerPID)
				return err == nil && blocked
			}, 3*time.Second, 10*time.Millisecond)
			require.NoError(t, tx.Commit())
			select {
			case command := <-result:
				require.NoError(t, command.err)
				require.True(t, command.applied, "completion must recheck after the other writer releases its state lock")
			case <-ctx.Done():
				t.Fatal("completion command did not resume")
			}
			state, err := repo.FindState(ctx, progress.BookID, progress.UserID)
			require.NoError(t, err)
			require.Equal(t, int64(3), state.Revision)
			require.True(t, state.Progress.Completed)
			require.Equal(t, 1, state.Progress.Page)
			_, err = repo.UpsertConditional(ctx, progress, 0, "completed-reading", "hash-completed")
			require.ErrorIs(t, err, model.ErrProgressConflict)
		})
	}
}

func TestReaderProgressState_RechecksAfterConcurrentDelete(t *testing.T) {
	db, repo := seedReaderState(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	p := readerStateProgress()
	_, err := repo.UpsertConditional(ctx, p, 0, "before-delete", "hash-before")
	require.NoError(t, err)
	tx, err := db.BeginTxx(ctx, nil)
	require.NoError(t, err)
	defer tx.Rollback()
	_, err = lockProgressState(ctx, tx, p.BookID, p.UserID, false)
	require.NoError(t, err)
	require.NoError(t, deleteProgressWithState(ctx, tx, p.BookID, p.UserID))
	var blockerPID int
	require.NoError(t, tx.GetContext(ctx, &blockerPID, `SELECT pg_backend_pid()`))
	result := make(chan error, 1)
	go func() {
		_, err := repo.UpsertConditional(ctx, p, 1, "late-event", "hash-late")
		result <- err
	}()
	require.Eventually(t, func() bool {
		var blocked bool
		err := db.GetContext(ctx, &blocked, `SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE datname = current_database() AND $1 = ANY(pg_blocking_pids(pid)))`, blockerPID)
		return err == nil && blocked
	}, 3*time.Second, 10*time.Millisecond)
	require.NoError(t, tx.Commit())
	select {
	case err := <-result:
		require.ErrorIs(t, err, model.ErrProgressConflict)
	case <-ctx.Done():
		t.Fatal("conditional writer did not resume")
	}
	state, err := repo.FindState(ctx, p.BookID, p.UserID)
	require.NoError(t, err)
	require.True(t, state.Deleted)
	require.Equal(t, int64(2), state.Revision)
}

func TestReaderProgressState_LegacyReadiumAndBarrier(t *testing.T) {
	_, repo := seedReaderState(t)
	ctx := context.Background()
	p := readerStateProgress()
	p.ReadDate = time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	p.UpdatedAt = time.Date(2099, 1, 1, 0, 0, 0, 0, time.UTC)
	applied, err := repo.UpsertProgressionIfNewer(ctx, p)
	require.NoError(t, err)
	require.True(t, applied)
	for _, offset := range []time.Duration{0, -time.Hour} {
		older := *p
		older.ReadDate = p.ReadDate.Add(offset)
		applied, err = repo.UpsertProgressionIfNewer(ctx, &older)
		require.NoError(t, err)
		require.False(t, applied)
	}
	newer := *p
	newer.ReadDate = p.ReadDate.Add(time.Hour)
	newer.Page, newer.Completed = 2, false
	newer.DeviceID = "device-b"
	applied, err = repo.UpsertProgressionIfNewer(ctx, &newer)
	require.NoError(t, err)
	require.True(t, applied, "ReadDate, not future audit UpdatedAt, decides legacy R2 ordering")
	before, err := repo.FindState(ctx, p.BookID, p.UserID)
	require.NoError(t, err)
	require.NoError(t, repo.Invalidate(ctx, p.BookID, p.UserID))
	after, err := repo.FindState(ctx, p.BookID, p.UserID)
	require.NoError(t, err)
	require.Equal(t, before.Revision+1, after.Revision)
	require.Equal(t, before.Progress, after.Progress, "a completed-skip barrier changes no progress payload")
	_, err = repo.UpsertConditional(ctx, p, before.Revision, "pre-command", "old-hash")
	require.ErrorIs(t, err, model.ErrProgressConflict)
	require.NoError(t, repo.Delete(ctx, p.BookID, p.UserID))
	applied, err = repo.UpsertProgressionIfNewer(ctx, &newer)
	require.NoError(t, err)
	require.False(t, applied, "legacy R2 cannot recreate progress with a pre-delete ReadDate")
}

func TestReaderProgressState_RollbackAndPhysicalCleanup(t *testing.T) {
	db, repo := seedReaderState(t)
	ctx := context.Background()
	p := readerStateProgress()
	_, err := repo.UpsertConditional(ctx, p, 0, "initial", "hash-initial")
	require.NoError(t, err)
	before, err := repo.FindState(ctx, p.BookID, p.UserID)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `CREATE FUNCTION reader_progress_reject() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'reader injected write failure'; END $$;
		CREATE TRIGGER reader_progress_reject BEFORE INSERT OR UPDATE ON read_progress FOR EACH ROW EXECUTE FUNCTION reader_progress_reject()`)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = db.ExecContext(ctx, `DROP TRIGGER IF EXISTS reader_progress_reject ON read_progress; DROP FUNCTION IF EXISTS reader_progress_reject()`)
	})
	p.Page = 4
	_, err = repo.UpsertConditional(ctx, p, 1, "failed", "hash-failed")
	require.Error(t, err)
	after, err := repo.FindState(ctx, p.BookID, p.UserID)
	require.NoError(t, err)
	require.Equal(t, before, after)
	first := *p
	first.BookID = "reader-empty"
	_, err = repo.UpsertConditional(ctx, &first, 0, "failed-first", "hash-first")
	require.Error(t, err)
	var count int
	require.NoError(t, db.GetContext(ctx, &count, `SELECT COUNT(*) FROM read_progress_state WHERE book_id = $1`, first.BookID))
	require.Zero(t, count, "a failed first write rolls back state creation as well as progress")
	_, err = db.ExecContext(ctx, `DROP TRIGGER reader_progress_reject ON read_progress; DROP FUNCTION reader_progress_reject()`)
	require.NoError(t, err)
	require.NoError(t, repo.DeleteByBookIDs(ctx, []string{p.BookID}))
	after, err = repo.FindState(ctx, p.BookID, p.UserID)
	require.NoError(t, err)
	require.True(t, after.Deleted)
	require.Equal(t, before.Revision+1, after.Revision)
	_, err = db.ExecContext(ctx, `DELETE FROM book WHERE id = $1`, p.BookID)
	require.NoError(t, err)
	require.NoError(t, db.GetContext(ctx, &count, `SELECT COUNT(*) FROM read_progress_state WHERE book_id = $1`, p.BookID))
	require.Zero(t, count)
	require.NoError(t, repo.Delete(ctx, "reader-empty", p.UserID))
	require.NoError(t, repo.DeleteByUserID(ctx, p.UserID))
	_, err = db.ExecContext(ctx, `DELETE FROM "user" WHERE id = $1`, p.UserID)
	require.NoError(t, err)
	require.NoError(t, db.GetContext(ctx, &count, `SELECT COUNT(*) FROM read_progress_state WHERE user_id = $1`, p.UserID))
	require.Zero(t, count)
}

func TestReaderProgressState_ConsistentSnapshot(t *testing.T) {
	_, repo := seedReaderState(t)
	ctx := context.Background()
	stop := make(chan struct{})
	checks := make(chan error, 1)
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			select {
			case <-stop:
				checks <- nil
				return
			default:
			}
			state, err := repo.FindState(ctx, "reader-book", "reader-user")
			if err == nil && state.Progress != nil && int64(state.Progress.Page) != state.Revision {
				err = errors.New("state revision and payload came from different commits")
			}
			if err != nil {
				checks <- err
				return
			}
		}
	}()
	for n := int64(0); n < 30; n++ {
		p := readerStateProgress()
		p.Page = int(n + 1)
		_, err := repo.UpsertConditional(ctx, p, n, "snapshot-"+strconv.FormatInt(n, 10), "hash-"+strconv.FormatInt(n, 10))
		require.NoError(t, err)
	}
	close(stop)
	wg.Wait()
	require.NoError(t, <-checks)
}

func TestReaderProgressState_ExistingProgressInitializesStateOnDemand(t *testing.T) {
	db, repo := seedReaderState(t)
	ctx := context.Background()
	p := readerStateProgress()
	// Rows imported by tools (for example the SQLite migrator) have no state row yet.
	_, err := db.ExecContext(ctx, `INSERT INTO read_progress(book_id, user_id, page, completed, read_date, device_id, device_name, locator)
		VALUES ($1, $2, $3, $4, NULL, $5, $6, $7)`, p.BookID, p.UserID, p.Page, p.Completed, p.DeviceID, p.DeviceName, p.Locator)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `INSERT INTO read_progress(book_id, user_id, page) VALUES (NULL, $1, 1)`, p.UserID)
	require.NoError(t, err)
	state, err := repo.FindState(ctx, p.BookID, p.UserID)
	require.NoError(t, err)
	require.Equal(t, int64(0), state.Revision)
	require.Equal(t, p.Page, state.Progress.Page)
	require.Equal(t, p.DeviceID, state.Progress.DeviceID)
	require.Equal(t, p.Locator, state.Progress.Locator)
	require.True(t, state.Progress.CreatedAt.IsZero())
	require.True(t, state.Progress.ReadDate.IsZero())
	var count int
	require.NoError(t, db.GetContext(ctx, &count, `SELECT COUNT(*) FROM read_progress_state`))
	require.Zero(t, count, "reads must not create state rows")
	result, err := repo.UpsertConditional(ctx, p, 0, "first-write", "hash-first")
	require.NoError(t, err)
	require.True(t, result.Applied)
	require.EqualValues(t, 1, result.Revision)
	_, err = repo.UpsertConditional(ctx, p, 0, "stale-write", "hash-stale")
	require.ErrorIs(t, err, model.ErrProgressConflict)
	state, err = repo.FindState(ctx, p.BookID, p.UserID)
	require.NoError(t, err)
	require.Equal(t, int64(1), state.Revision)
	require.NoError(t, repo.DeleteByUserID(ctx, p.UserID))
	_, err = db.ExecContext(ctx, `DELETE FROM "user" WHERE id = $1`, p.UserID)
	require.NoError(t, err, "physical cleanup also removes historical nullable-key rows")
}
