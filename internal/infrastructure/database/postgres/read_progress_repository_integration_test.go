package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/stretchr/testify/require"
)

func TestReadProgressRepository_UpsertIfNewer(t *testing.T) {
	db := setupPostgresTestDB(t)
	ctx := context.Background()
	repo := NewReadProgressRepository(db.DB)
	now := time.Now().UTC().Truncate(time.Millisecond)
	require.NoError(t, repo.Delete(ctx, "book-stale-progress", "user-stale-progress"))
	_, err := db.ExecContext(ctx, `INSERT INTO library (id, name, created_at, updated_at)
		VALUES ('lib-stale-progress', 'Progress test', $1, $1)`, now)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `INSERT INTO series (id, library_id, name, created_at, updated_at)
		VALUES ('series-stale-progress', 'lib-stale-progress', 'Progress test', $1, $1)`, now)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `INSERT INTO book (id, series_id, library_id, name, created_at, updated_at)
		VALUES ('book-stale-progress', 'series-stale-progress', 'lib-stale-progress', 'Progress test', $1, $1)`, now)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `INSERT INTO "user" (id, email, created_at, updated_at)
		VALUES ('user-stale-progress', 'stale-progress@example.com', $1, $1)`, now)
	require.NoError(t, err)
	newer := &model.ReadProgress{
		BookID: "book-stale-progress", UserID: "user-stale-progress", Page: 20,
		Completed: true, ReadDate: now, CreatedAt: now, UpdatedAt: now,
		DeviceID: "new-device", DeviceName: "New device",
		Locator: &model.R2Locator{Href: "new.xhtml"},
	}
	t.Cleanup(func() { require.NoError(t, repo.Delete(ctx, newer.BookID, newer.UserID)) })

	applied, err := repo.UpsertIfNewer(ctx, newer)
	require.NoError(t, err)
	require.True(t, applied)
	older := *newer
	older.Page, older.Completed = 5, false
	older.ReadDate, older.UpdatedAt = now.Add(-time.Minute), now.Add(-time.Minute)
	older.DeviceID, older.DeviceName = "old-device", "Old device"
	older.Locator = &model.R2Locator{Href: "old.xhtml"}
	applied, err = repo.UpsertIfNewer(ctx, &older)
	require.NoError(t, err)
	require.False(t, applied)

	saved, err := repo.FindByBookIDAndUserID(ctx, newer.BookID, newer.UserID)
	require.NoError(t, err)
	require.Equal(t, newer.Page, saved.Page)
	require.Equal(t, newer.Completed, saved.Completed)
	require.Equal(t, newer.DeviceID, saved.DeviceID)
	require.Equal(t, newer.DeviceName, saved.DeviceName)
	require.Equal(t, newer.Locator, saved.Locator)
	require.True(t, newer.ReadDate.Equal(saved.ReadDate))
	require.True(t, newer.UpdatedAt.Equal(saved.UpdatedAt))
	require.True(t, newer.CreatedAt.Equal(saved.CreatedAt))

	t.Run("newer backward navigation", func(t *testing.T) {
		backward := *newer
		backward.Page, backward.Completed = 3, false
		backward.CreatedAt, backward.UpdatedAt = now.Add(time.Minute), now.Add(time.Minute)
		applied, err := repo.UpsertIfNewer(ctx, &backward)
		require.NoError(t, err)
		require.True(t, applied)
		saved, err := repo.FindByBookIDAndUserID(ctx, newer.BookID, newer.UserID)
		require.NoError(t, err)
		require.Equal(t, 3, saved.Page)
		require.False(t, saved.Completed)
		require.True(t, backward.UpdatedAt.Equal(saved.UpdatedAt))
		require.True(t, newer.CreatedAt.Equal(saved.CreatedAt))

		backward.Page = 2
		applied, err = repo.UpsertIfNewer(ctx, &backward)
		require.NoError(t, err)
		require.True(t, applied, "equal timestamps retain last-write behavior")
		saved, err = repo.FindByBookIDAndUserID(ctx, newer.BookID, newer.UserID)
		require.NoError(t, err)
		require.Equal(t, 2, saved.Page)
	})

	t.Run("legacy explicit update", func(t *testing.T) {
		require.NoError(t, repo.Upsert(ctx, &older))
		saved, err := repo.FindByBookIDAndUserID(ctx, newer.BookID, newer.UserID)
		require.NoError(t, err)
		require.Equal(t, older.Page, saved.Page)
	})

	t.Run("legacy null timestamp", func(t *testing.T) {
		_, err := db.ExecContext(ctx, `UPDATE read_progress SET updated_at = NULL WHERE book_id = $1 AND user_id = $2`, newer.BookID, newer.UserID)
		require.NoError(t, err)
		applied, err := repo.UpsertIfNewer(ctx, &older)
		require.NoError(t, err)
		require.True(t, applied)
	})

	t.Run("rechecks timestamp after concurrent writer commits", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		tx, err := db.BeginTxx(ctx, nil)
		require.NoError(t, err)
		defer tx.Rollback()
		committedTime := now.Add(2 * time.Minute)
		_, err = tx.ExecContext(ctx, `UPDATE read_progress SET page = 25, updated_at = $1 WHERE book_id = $2 AND user_id = $3`, committedTime, newer.BookID, newer.UserID)
		require.NoError(t, err)
		var blockerPID int
		require.NoError(t, tx.GetContext(ctx, &blockerPID, `SELECT pg_backend_pid()`))
		waiting := *newer
		waiting.Page, waiting.UpdatedAt = 8, now.Add(time.Minute)
		type writeResult struct {
			applied bool
			err     error
		}
		result := make(chan writeResult, 1)
		go func() {
			applied, err := repo.UpsertIfNewer(ctx, &waiting)
			result <- writeResult{applied, err}
		}()
		require.Eventually(t, func() bool {
			var blocked bool
			err := db.GetContext(ctx, &blocked, `SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE datname = current_database() AND $1 = ANY(pg_blocking_pids(pid)))`, blockerPID)
			return err == nil && blocked
		}, 3*time.Second, 10*time.Millisecond, "older write must wait for the row lock")
		require.NoError(t, tx.Commit())
		select {
		case outcome := <-result:
			require.NoError(t, outcome.err)
			require.False(t, outcome.applied)
		case <-ctx.Done():
			t.Fatal("timed out waiting for stale write")
		}
		saved, err := repo.FindByBookIDAndUserID(ctx, newer.BookID, newer.UserID)
		require.NoError(t, err)
		require.Equal(t, 25, saved.Page)
		require.True(t, committedTime.Equal(saved.UpdatedAt))
	})
}
