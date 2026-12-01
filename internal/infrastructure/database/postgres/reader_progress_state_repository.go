package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	dbinfra "github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
	"github.com/jmoiron/sqlx"
)

var _ repository.ReadProgressStateRepository = (*ReadProgressRepositoryImpl)(nil)
var _ repository.ReadProgressCompletionRepository = (*ReadProgressRepositoryImpl)(nil)

type progressStateRow struct {
	Revision    int64          `db:"revision"`
	OperationID sql.NullString `db:"last_operation_id"`
	PayloadHash sql.NullString `db:"last_operation_hash"`
	Base        sql.NullInt64  `db:"last_base_revision"`
	Modified    sql.NullTime   `db:"modified_at"`
}

func lockProgressState(ctx context.Context, tx *sqlx.Tx, bookID, userID string, allowMissing bool) (progressStateRow, error) {
	_, err := tx.ExecContext(ctx, `INSERT INTO read_progress_state (book_id, user_id)
		SELECT $1, $2 WHERE EXISTS (SELECT 1 FROM book WHERE id = $1)
		AND EXISTS (SELECT 1 FROM "user" WHERE id = $2)
		ON CONFLICT (book_id, user_id) DO NOTHING`, bookID, userID)
	if err != nil {
		return progressStateRow{}, fmt.Errorf("ensure progress state: %w", err)
	}
	var state progressStateRow
	err = tx.GetContext(ctx, &state, `SELECT revision, last_operation_id, last_operation_hash, last_base_revision, modified_at
		FROM read_progress_state WHERE book_id = $1 AND user_id = $2 FOR UPDATE`, bookID, userID)
	if err == sql.ErrNoRows && allowMissing {
		return state, sql.ErrNoRows
	}
	if err != nil {
		return state, fmt.Errorf("lock progress state: %w", err)
	}
	return state, nil
}

func (r *ReadProgressRepositoryImpl) withProgressState(ctx context.Context, bookID, userID string, allowMissing bool, fn func(*sqlx.Tx, progressStateRow) error) error {
	return dbinfra.NewTxManager(&dbinfra.DB{DB: r.database}).WithTx(ctx, func(tx *sqlx.Tx) error {
		state, err := lockProgressState(ctx, tx, bookID, userID, allowMissing)
		if err == sql.ErrNoRows && allowMissing {
			return nil
		}
		if err != nil {
			return err
		}
		return fn(tx, state)
	})
}

func advanceProgressState(ctx context.Context, tx *sqlx.Tx, bookID, userID string, modified time.Time, operationID, payloadHash string, baseRevision *int64) (int64, error) {
	var revision int64
	err := tx.GetContext(ctx, &revision, `UPDATE read_progress_state SET revision = revision + 1,
		last_operation_id = NULLIF($3, ''), last_operation_hash = NULLIF($4, ''), last_base_revision = $5,
		modified_at = $6 WHERE book_id = $1 AND user_id = $2 RETURNING revision`,
		bookID, userID, operationID, payloadHash, baseRevision, modified.UTC())
	return revision, err
}

func (r *ReadProgressRepositoryImpl) UpsertConditional(ctx context.Context, progress *model.ReadProgress, baseRevision int64, operationID, payloadHash string) (*model.ReadProgressWriteResult, error) {
	result := &model.ReadProgressWriteResult{}
	err := r.withProgressState(ctx, progress.BookID, progress.UserID, false, func(tx *sqlx.Tx, state progressStateRow) error {
		if operationID == "" || payloadHash == "" || baseRevision < 0 {
			return model.ErrProgressConflict
		}
		if state.OperationID.Valid && state.OperationID.String == operationID {
			if !state.Base.Valid || state.Base.Int64 != baseRevision || !state.PayloadHash.Valid || state.PayloadHash.String != payloadHash {
				return model.ErrProgressConflict
			}
			result.Revision = state.Revision
			return nil
		}
		if state.Revision != baseRevision {
			return model.ErrProgressConflict
		}
		if _, err := writeProgress(ctx, tx, progress, ""); err != nil {
			return err
		}
		var err error
		result.Revision, err = advanceProgressState(ctx, tx, progress.BookID, progress.UserID, progress.ReadDate, operationID, payloadHash, &baseRevision)
		result.Applied = err == nil
		return err
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (r *ReadProgressRepositoryImpl) UpsertProgressionIfNewer(ctx context.Context, progress *model.ReadProgress) (bool, error) {
	applied := false
	err := r.withProgressState(ctx, progress.BookID, progress.UserID, false, func(tx *sqlx.Tx, state progressStateRow) error {
		var exists bool
		if err := tx.GetContext(ctx, &exists, `SELECT EXISTS (SELECT 1 FROM read_progress WHERE book_id = $1 AND user_id = $2)`, progress.BookID, progress.UserID); err != nil {
			return err
		}
		if !exists && state.Revision > 0 && state.Modified.Valid && !progress.ReadDate.After(state.Modified.Time) {
			return nil
		}
		var err error
		applied, err = writeProgress(ctx, tx, progress, `read_progress.read_date IS NULL OR read_progress.read_date < EXCLUDED.read_date`)
		if err != nil || !applied {
			return err
		}
		_, err = advanceProgressState(ctx, tx, progress.BookID, progress.UserID, progress.ReadDate, "", "", nil)
		return err
	})
	return applied && err == nil, err
}

func (r *ReadProgressRepositoryImpl) Invalidate(ctx context.Context, bookID, userID string) error {
	return r.withProgressState(ctx, bookID, userID, true, func(tx *sqlx.Tx, _ progressStateRow) error {
		return invalidateProgressState(ctx, tx, bookID, userID)
	})
}

func (r *ReadProgressRepositoryImpl) UpsertCompleted(ctx context.Context, progress *model.ReadProgress) (bool, error) {
	applied := false
	err := r.withProgressState(ctx, progress.BookID, progress.UserID, false, func(tx *sqlx.Tx, _ progressStateRow) error {
		var completed bool
		if err := tx.GetContext(ctx, &completed, `SELECT EXISTS (SELECT 1 FROM read_progress
			WHERE book_id = $1 AND user_id = $2 AND completed = TRUE)`, progress.BookID, progress.UserID); err != nil {
			return err
		}
		if completed {
			return invalidateProgressState(ctx, tx, progress.BookID, progress.UserID)
		}
		completedProgress := *progress
		completedProgress.Completed = true
		if _, err := writeProgress(ctx, tx, &completedProgress, ""); err != nil {
			return err
		}
		_, err := advanceProgressState(ctx, tx, progress.BookID, progress.UserID, progress.ReadDate, "", "", nil)
		applied = err == nil
		return err
	})
	return applied && err == nil, err
}

func invalidateProgressState(ctx context.Context, tx *sqlx.Tx, bookID, userID string) error {
	_, err := tx.ExecContext(ctx, `UPDATE read_progress_state SET revision = revision + 1,
		last_operation_id = NULL, last_operation_hash = NULL, last_base_revision = NULL,
		modified_at = GREATEST(modified_at, CURRENT_TIMESTAMP) WHERE book_id = $1 AND user_id = $2`, bookID, userID)
	return err
}

func deleteProgressWithState(ctx context.Context, tx *sqlx.Tx, bookID, userID string) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM read_progress WHERE book_id = $1 AND user_id = $2`, bookID, userID); err != nil {
		return err
	}
	return invalidateProgressState(ctx, tx, bookID, userID)
}

// Physical cleanup retains barriers until the book/user deletion cascades them.
func (r *ReadProgressRepositoryImpl) deleteProgressKeys(ctx context.Context, predicate string, args ...interface{}) error {
	return dbinfra.NewTxManager(&dbinfra.DB{DB: r.database}).WithTx(ctx, func(tx *sqlx.Tx) error {
		var keys []struct {
			BookID string `db:"book_id"`
			UserID string `db:"user_id"`
		}
		query := `SELECT book_id, user_id FROM read_progress_state WHERE ` + predicate +
			` UNION SELECT book_id, user_id FROM read_progress WHERE ` + predicate +
			` AND book_id IS NOT NULL AND user_id IS NOT NULL ORDER BY book_id, user_id`
		if err := tx.SelectContext(ctx, &keys, query, args...); err != nil {
			return err
		}
		for _, key := range keys {
			if _, err := lockProgressState(ctx, tx, key.BookID, key.UserID, false); err != nil {
				return err
			}
			if err := deleteProgressWithState(ctx, tx, key.BookID, key.UserID); err != nil {
				return err
			}
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM read_progress WHERE `+predicate+` AND (book_id IS NULL OR user_id IS NULL)`, args...)
		return err
	})
}

func (r *ReadProgressRepositoryImpl) FindState(ctx context.Context, bookID, userID string) (*model.ReadProgressState, error) {
	var row struct {
		Revision   int64            `db:"revision"`
		BookID     sql.NullString   `db:"book_id"`
		UserID     sql.NullString   `db:"user_id"`
		Page       sql.NullInt64    `db:"page"`
		Completed  sql.NullBool     `db:"completed"`
		ReadDate   sql.NullTime     `db:"read_date"`
		DeviceID   sql.NullString   `db:"device_id"`
		DeviceName sql.NullString   `db:"device_name"`
		Locator    *model.R2Locator `db:"locator"`
		CreatedAt  sql.NullTime     `db:"created_at"`
		UpdatedAt  sql.NullTime     `db:"updated_at"`
	}
	err := r.database.GetContext(ctx, &row, `SELECT COALESCE(s.revision, 0) AS revision,
		p.book_id, p.user_id, p.page, p.completed, p.read_date, p.device_id, p.device_name,
		p.locator, p.created_at, p.updated_at FROM (VALUES ($1::text, $2::text)) k(book_id, user_id)
		LEFT JOIN read_progress_state s ON s.book_id = k.book_id AND s.user_id = k.user_id
		LEFT JOIN read_progress p ON p.book_id = k.book_id AND p.user_id = k.user_id`, bookID, userID)
	if err != nil {
		return nil, fmt.Errorf("load progress state: %w", err)
	}
	state := &model.ReadProgressState{Revision: row.Revision, Deleted: row.Revision > 0 && !row.BookID.Valid}
	if row.BookID.Valid {
		state.Progress = &model.ReadProgress{
			BookID: row.BookID.String, UserID: row.UserID.String, Page: int(row.Page.Int64), Completed: row.Completed.Bool,
			ReadDate: row.ReadDate.Time, DeviceID: row.DeviceID.String, DeviceName: row.DeviceName.String,
			Locator: row.Locator, CreatedAt: row.CreatedAt.Time, UpdatedAt: row.UpdatedAt.Time,
		}
	}
	return state, nil
}
