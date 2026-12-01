package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
)

var errRefreshTaskLeaseLost = errors.New("series refresh task lease lost")

func taskDataString(data model.JsonMap, key string) string {
	value, _ := data[key].(string)
	return strings.TrimSpace(value)
}

func markExplicitSeriesRefreshTask(ctx context.Context, tx *database.Tx, task *model.Task) error {
	if seriesID := taskDataString(task.Data, "seriesId"); seriesID != "" {
		var generation sql.NullInt64
		if err := tx.GetContext(ctx, &generation, `SELECT public.mark_series_metadata_refresh_dirty($1)`, seriesID); err != nil {
			return fmt.Errorf("mark requested series %s refresh: %w", seriesID, err)
		}
		if !generation.Valid {
			return model.ErrSeriesNotFound
		}
		task.UniqueID = seriesRefreshTaskKeyPrefix + seriesID
		// Persist or reuse the execution row in this request transaction so a
		// caller never receives an ID that cannot be found. ClaimPending still
		// observes the intent's merge window before running it.
		_, err := tx.ExecContext(ctx, `
			INSERT INTO public.task
				(id, type, unique_id, priority, status, data, message, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, '', clock_timestamp())
			ON CONFLICT DO NOTHING
		`, task.ID, model.TaskTypeRefreshSeriesMetadata, task.UniqueID,
			task.Priority, model.TaskStatusPending, task.Data)
		if err != nil {
			return fmt.Errorf("create requested series %s refresh task: %w", seriesID, err)
		}
		if err := tx.GetContext(ctx, &task.ID, `
			SELECT id FROM public.task WHERE type=$1 AND unique_id=$2
				AND status IN ($3, $4)
		`, model.TaskTypeRefreshSeriesMetadata, task.UniqueID,
			model.TaskStatusPending, model.TaskStatusRunning); err != nil {
			return fmt.Errorf("load requested series %s refresh task: %w", seriesID, err)
		}
		return nil
	}
	if libraryID := taskDataString(task.Data, "libraryId"); libraryID != "" {
		var marked sql.NullInt64
		if err := tx.GetContext(ctx, &marked, `
			SELECT CASE WHEN EXISTS (SELECT 1 FROM public.library WHERE id = $1)
				THEN public.mark_library_series_metadata_refresh_dirty($1) ELSE NULL END
		`, libraryID); err != nil {
			return fmt.Errorf("mark requested library %s series refresh: %w", libraryID, err)
		}
		if !marked.Valid {
			return model.ErrLibraryNotFound
		}
		// The library request expands to per-series intents, not one task row.
		task.ID = ""
		return nil
	}
	return errors.New("series metadata refresh task needs seriesId or libraryId")
}

func markTaskSeriesRefreshSource(ctx context.Context, tx *database.Tx, task *model.Task) error {
	return markSeriesRefreshSource(ctx, tx, task.Data)
}

// Requests and successful source-discovery tasks use the same priority: book, series, library.
func markSeriesRefreshSource(ctx context.Context, tx *database.Tx, data model.JsonMap) error {
	if bookID := taskDataString(data, "bookId"); bookID != "" {
		_, err := tx.ExecContext(ctx, `
			SELECT public.mark_series_metadata_refresh_dirty(series_id)
			FROM public.book WHERE id = $1
		`, bookID)
		if err != nil {
			return fmt.Errorf("mark book %s series refresh: %w", bookID, err)
		}
		return nil
	}
	if seriesID := taskDataString(data, "seriesId"); seriesID != "" {
		_, err := tx.ExecContext(ctx, `SELECT public.mark_series_metadata_refresh_dirty($1)`, seriesID)
		if err != nil {
			return fmt.Errorf("mark series %s refresh: %w", seriesID, err)
		}
		return nil
	}
	if libraryID := taskDataString(data, "libraryId"); libraryID != "" {
		_, err := tx.ExecContext(ctx, `SELECT public.mark_library_series_metadata_refresh_dirty($1)`, libraryID)
		if err != nil {
			return fmt.Errorf("mark library %s series refresh: %w", libraryID, err)
		}
	}
	return nil
}

func taskMarksSeriesOnSuccess(taskType model.TaskType) bool {
	switch taskType {
	case model.TaskTypeRefreshBookMetadata, model.TaskTypeScanSeries, model.TaskTypeScanLibrary:
		return true
	default:
		return false
	}
}

func (r *TaskRepositoryImpl) finishLeasedAndMarkSeries(
	ctx context.Context, lease model.TaskLease, message string, data model.JsonMap,
) (bool, error) {
	err := database.NewTxManager(r.db).WithTx(ctx, func(tx *database.Tx) error {
		if err := markSeriesRefreshSource(ctx, tx, data); err != nil {
			return err
		}
		result, err := tx.ExecContext(ctx, `
			UPDATE public.task SET status = $1, message = $2, completed_at = clock_timestamp()
			WHERE id = $3 AND owner_id = $4 AND lease_generation = $5 AND status = $6
		`, model.TaskStatusCompleted, message, lease.ID, lease.OwnerID,
			lease.Generation, model.TaskStatusRunning)
		if err != nil {
			return fmt.Errorf("finish task %s after marking series refresh: %w", lease.ID, err)
		}
		rows, err := result.RowsAffected()
		if err != nil {
			return fmt.Errorf("count finished task %s: %w", lease.ID, err)
		}
		if rows != 1 {
			return errRefreshTaskLeaseLost
		}
		return nil
	})
	if err == errRefreshTaskLeaseLost {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("finish task %s and mark series refresh: %w", lease.ID, err)
	}
	return true, nil
}

func (r *TaskRepositoryImpl) finishManagedSeriesRefresh(
	ctx context.Context, lease model.TaskLease, status model.TaskStatus, message, uniqueID string,
	staleTimeout time.Duration,
) (bool, error) {
	if !strings.HasPrefix(uniqueID, seriesRefreshTaskKeyPrefix) || len(uniqueID) == len(seriesRefreshTaskKeyPrefix) {
		return false, fmt.Errorf("task %s has no managed series refresh key", lease.ID)
	}
	seriesID := strings.TrimPrefix(uniqueID, seriesRefreshTaskKeyPrefix)
	err := database.NewTxManager(r.db).WithTx(ctx, func(tx *database.Tx) error {
		var intent struct {
			Desired     int64     `db:"desired_generation"`
			Applied     int64     `db:"applied_generation"`
			RequestedAt time.Time `db:"requested_at"`
		}
		intentExists := true
		err := tx.GetContext(ctx, &intent, `
			SELECT desired_generation, applied_generation, requested_at
			FROM public.series_metadata_refresh_intent
			WHERE series_id = $1 FOR UPDATE
		`, seriesID)
		if errors.Is(err, sql.ErrNoRows) {
			intentExists = false
		} else if err != nil {
			return fmt.Errorf("lock series %s refresh intent for finish: %w", seriesID, err)
		}
		var task struct {
			ID        string    `db:"id"`
			StartedAt time.Time `db:"started_at"`
		}
		err = tx.GetContext(ctx, &task, `
			SELECT id, started_at FROM public.task
			WHERE id = $1 AND owner_id = $2 AND lease_generation = $3
				AND status = $4 AND type = $5 AND unique_id = $6
				AND ($7 = 0 OR last_heartbeat < statement_timestamp() - ($7 * interval '1 microsecond')
					OR last_heartbeat IS NULL)
			FOR UPDATE
		`, lease.ID, lease.OwnerID, lease.Generation, model.TaskStatusRunning,
			model.TaskTypeRefreshSeriesMetadata, uniqueID, staleTimeout.Microseconds())
		if errors.Is(err, sql.ErrNoRows) {
			return errRefreshTaskLeaseLost
		}
		if err != nil {
			return fmt.Errorf("lock series %s refresh lease for finish: %w", seriesID, err)
		}
		dirty := intentExists && intent.Desired > intent.Applied
		if dirty {
			if err := scheduleManagedRefreshRetry(ctx, tx, seriesID, status, message, task.StartedAt); err != nil {
				return err
			}
		}
		return updateManagedRefreshTaskStatus(ctx, tx, lease.ID, seriesID, dirty, message)
	})
	if err == errRefreshTaskLeaseLost {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("finish managed series %s refresh task: %w", seriesID, err)
	}
	return true, nil
}

func scheduleManagedRefreshRetry(
	ctx context.Context, tx *database.Tx, seriesID string, status model.TaskStatus,
	message string, startedAt time.Time,
) error {
	if status == model.TaskStatusFailed {
		_, err := tx.ExecContext(ctx, `
			UPDATE public.series_metadata_refresh_intent
			SET retry_count = retry_count + 1,
				last_error = left($2, 2048),
				next_attempt_at = CASE WHEN requested_at > $3 THEN next_attempt_at
					ELSE clock_timestamp() + interval '1 second' *
						LEAST(900, 5 * power(2, LEAST(retry_count, 8))) END
			WHERE series_id = $1
		`, seriesID, message, startedAt)
		if err != nil {
			return fmt.Errorf("record series %s refresh failure: %w", seriesID, err)
		}
		return nil
	}
	_, err := tx.ExecContext(ctx, `
		UPDATE public.series_metadata_refresh_intent
		SET next_attempt_at = GREATEST(next_attempt_at, clock_timestamp() + interval '2 seconds')
		WHERE series_id = $1
	`, seriesID)
	if err != nil {
		return fmt.Errorf("schedule trailing series %s refresh: %w", seriesID, err)
	}
	return nil
}

func updateManagedRefreshTaskStatus(
	ctx context.Context, tx *database.Tx, taskID, seriesID string, dirty bool, message string,
) error {
	var err error
	if dirty {
		_, err = tx.ExecContext(ctx, `
			UPDATE public.task SET status = $1, owner_id = '', started_at = NULL,
				last_heartbeat = NULL, completed_at = NULL, message = left($2, 2048)
			WHERE id = $3
		`, model.TaskStatusPending, message, taskID)
	} else {
		_, err = tx.ExecContext(ctx, `
			UPDATE public.task SET status = $1, completed_at = clock_timestamp(), message = ''
			WHERE id = $2
		`, model.TaskStatusCompleted, taskID)
	}
	if err != nil {
		return fmt.Errorf("finish managed series %s refresh task: %w", seriesID, err)
	}
	return nil
}
