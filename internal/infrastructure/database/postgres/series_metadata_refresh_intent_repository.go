package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
)

const seriesRefreshTaskKeyPrefix = "series-metadata:"

// Hash the active keys once, avoiding one index probe per already-queued intent
// on each idle reconciliation. Exclude NULL explicitly to preserve NOT IN semantics.
const missingSeriesRefreshTasksQuery = `
	SELECT intent.series_id
	FROM public.series_metadata_refresh_intent AS intent
	WHERE intent.desired_generation > intent.applied_generation
		AND intent.next_attempt_at <= statement_timestamp()
		AND ($4 || intent.series_id) NOT IN (
			SELECT active.unique_id FROM public.task AS active
			WHERE active.type = $1 AND active.status IN ($2, $3)
				AND active.unique_id IS NOT NULL
		)
	ORDER BY intent.next_attempt_at, intent.series_id
	LIMIT $5 FOR UPDATE OF intent SKIP LOCKED
`

// Read source keys once instead of probing them for every healthy pending task.
// The ID projections exclude NULL explicitly to preserve NOT IN semantics.
const orphanPendingRefreshTasksQuery = `
	WITH orphaned AS (
		SELECT pending.id
		FROM public.task AS pending
		WHERE pending.type = $1 AND pending.status = $3
			AND left(pending.unique_id, char_length($2)) = $2
			AND char_length(pending.unique_id) > char_length($2)
			-- Match the producer's Go strings.TrimSpace, including Unicode whitespace.
			AND substring(pending.unique_id FROM char_length($2) + 1) = btrim(
				substring(pending.unique_id FROM char_length($2) + 1),
				E' \t\n\r\f' || chr(11) || U&'\0085\00a0\1680\2000\2001\2002\2003\2004\2005\2006\2007\2008\2009\200a\2028\2029\202f\205f\3000')
			AND substring(pending.unique_id FROM char_length($2) + 1) NOT IN (
				SELECT series.id FROM public.series AS series WHERE series.id IS NOT NULL
			)
			AND substring(pending.unique_id FROM char_length($2) + 1) NOT IN (
				SELECT intent.series_id FROM public.series_metadata_refresh_intent AS intent WHERE intent.series_id IS NOT NULL
			)
		ORDER BY pending.created_at, pending.id
		LIMIT $4 FOR UPDATE OF pending SKIP LOCKED
	)
	UPDATE public.task AS pending
	SET status = $5, completed_at = clock_timestamp(),
		message = 'Cancelled because series and refresh intent no longer exist'
	FROM orphaned
	WHERE pending.id = orphaned.id AND pending.status = $3
`

type SeriesMetadataRefreshIntentRepositoryImpl struct {
	db *database.DB
}

func NewSeriesMetadataRefreshIntentRepository(db *database.DB) repository.SeriesMetadataRefreshIntentRepository {
	return &SeriesMetadataRefreshIntentRepositoryImpl{db: db}
}

func (r *SeriesMetadataRefreshIntentRepositoryImpl) MarkDirty(ctx context.Context, seriesID string) (int64, error) {
	var generation sql.NullInt64
	if err := r.db.GetContext(ctx, &generation, `SELECT public.mark_series_metadata_refresh_dirty($1)`, seriesID); err != nil {
		return 0, fmt.Errorf("mark series %s for metadata refresh: %w", seriesID, err)
	}
	if !generation.Valid {
		return 0, model.ErrSeriesNotFound
	}
	return generation.Int64, nil
}

func (r *SeriesMetadataRefreshIntentRepositoryImpl) MarkLibraryDirty(ctx context.Context, libraryID string) (int64, error) {
	var marked sql.NullInt64
	err := r.db.GetContext(ctx, &marked, `
		SELECT CASE WHEN EXISTS (SELECT 1 FROM public.library WHERE id = $1)
			THEN public.mark_library_series_metadata_refresh_dirty($1) ELSE NULL END
	`, libraryID)
	if err != nil {
		return 0, fmt.Errorf("mark library %s series for metadata refresh: %w", libraryID, err)
	}
	if !marked.Valid {
		return 0, model.ErrLibraryNotFound
	}
	return marked.Int64, nil
}

func (r *SeriesMetadataRefreshIntentRepositoryImpl) MarkBookDirty(ctx context.Context, bookID string) (int64, error) {
	var generation sql.NullInt64
	err := r.db.GetContext(ctx, &generation, `
		SELECT public.mark_series_metadata_refresh_dirty(series_id)
		FROM public.book WHERE id = $1
	`, bookID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, model.ErrBookNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("mark book %s series for metadata refresh: %w", bookID, err)
	}
	if !generation.Valid {
		return 0, model.ErrSeriesNotFound
	}
	return generation.Int64, nil
}

func (r *SeriesMetadataRefreshIntentRepositoryImpl) FindBySeriesID(ctx context.Context, seriesID string) (*model.SeriesMetadataRefreshIntent, error) {
	var intent model.SeriesMetadataRefreshIntent
	err := r.db.GetContext(ctx, &intent, `
		SELECT series_id, desired_generation, applied_generation, retry_count,
			first_requested_at, requested_at, next_attempt_at, applied_at, last_error
		FROM public.series_metadata_refresh_intent WHERE series_id = $1
	`, seriesID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("find series %s refresh intent: %w", seriesID, err)
	}
	return &intent, nil
}

func (r *SeriesMetadataRefreshIntentRepositoryImpl) FindDue(ctx context.Context, limit int) ([]*model.SeriesMetadataRefreshIntent, error) {
	if limit <= 0 {
		return nil, nil
	}
	var intents []*model.SeriesMetadataRefreshIntent
	err := r.db.SelectContext(ctx, &intents, `
		SELECT series_id, desired_generation, applied_generation, retry_count,
			first_requested_at, requested_at, next_attempt_at, applied_at, last_error
		FROM public.series_metadata_refresh_intent
		WHERE desired_generation > applied_generation AND next_attempt_at <= statement_timestamp()
		ORDER BY next_attempt_at, series_id LIMIT $1
	`, limit)
	if err != nil {
		return nil, fmt.Errorf("find due series metadata refresh intents: %w", err)
	}
	return intents, nil
}

// EnsurePendingTasks reconciles bounded pages of orphaned, clean and missing tasks.
// Intent row locks and the partial unique index make concurrent creation idempotent.
func (r *SeriesMetadataRefreshIntentRepositoryImpl) EnsurePendingTasks(ctx context.Context, limit int) (int64, error) {
	if limit <= 0 {
		return 0, nil
	}
	var created int64
	err := database.NewTxManager(r.db).WithTx(ctx, func(tx *database.Tx) error {
		if err := cancelOrphanPendingRefreshTasks(ctx, tx, limit); err != nil {
			return err
		}
		if err := completeCleanPendingRefreshTasks(ctx, tx, limit); err != nil {
			return err
		}
		var seriesIDs []string
		if err := tx.SelectContext(ctx, &seriesIDs, missingSeriesRefreshTasksQuery, model.TaskTypeRefreshSeriesMetadata, model.TaskStatusPending,
			model.TaskStatusRunning, seriesRefreshTaskKeyPrefix, limit); err != nil {
			return fmt.Errorf("lock due series refresh intents: %w", err)
		}
		for _, seriesID := range seriesIDs {
			result, err := tx.ExecContext(ctx, `
				INSERT INTO public.task
					(id, type, unique_id, priority, status, data, message, created_at)
				VALUES ($1, $2, $3, $4, $5, $6, '', clock_timestamp())
				ON CONFLICT DO NOTHING
			`, uuid.NewString(), model.TaskTypeRefreshSeriesMetadata,
				seriesRefreshTaskKeyPrefix+seriesID, model.TaskPriorityLowValue,
				model.TaskStatusPending, model.JsonMap{"seriesId": seriesID})
			if err != nil {
				return fmt.Errorf("create managed series refresh task for %s: %w", seriesID, err)
			}
			rows, err := result.RowsAffected()
			if err != nil {
				return fmt.Errorf("count created series refresh task for %s: %w", seriesID, err)
			}
			created += rows
		}
		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("ensure pending series refresh tasks: %w", err)
	}
	return created, nil
}

func cancelOrphanPendingRefreshTasks(ctx context.Context, tx *database.Tx, limit int) error {
	_, err := tx.ExecContext(ctx, orphanPendingRefreshTasksQuery, model.TaskTypeRefreshSeriesMetadata, seriesRefreshTaskKeyPrefix,
		model.TaskStatusPending, limit, model.TaskStatusCancelled)
	if err != nil {
		return fmt.Errorf("cancel orphan pending series refresh tasks: %w", err)
	}
	return nil
}

func completeCleanPendingRefreshTasks(ctx context.Context, tx *database.Tx, limit int) error {
	var taskIDs []string
	if err := tx.SelectContext(ctx, &taskIDs, `
		SELECT pending.id
		FROM public.task AS pending
		JOIN public.series_metadata_refresh_intent AS intent
			ON intent.series_id = substring(pending.unique_id FROM char_length($2) + 1)
				AND pending.unique_id = $2 || intent.series_id
		WHERE pending.type = $1 AND pending.status = $3
			AND intent.desired_generation = intent.applied_generation
		ORDER BY pending.created_at, pending.id
		LIMIT $4 FOR UPDATE OF intent SKIP LOCKED
	`, model.TaskTypeRefreshSeriesMetadata, seriesRefreshTaskKeyPrefix,
		model.TaskStatusPending, limit); err != nil {
		return fmt.Errorf("lock clean pending series refresh tasks: %w", err)
	}
	for _, taskID := range taskIDs {
		if _, err := tx.ExecContext(ctx, `
			UPDATE public.task SET status = $1, completed_at = clock_timestamp(), message = ''
			WHERE id = $2 AND status = $3
		`, model.TaskStatusCompleted, taskID, model.TaskStatusPending); err != nil {
			return fmt.Errorf("complete clean pending series refresh task %s: %w", taskID, err)
		}
	}
	return nil
}

// LockCurrentInTx verifies the generation and exact lease before derived writes.
// Callers lock the series parent first, then call this method and AdvanceAppliedInTx
// in the same transaction as all aggregation, metadata and collection writes.
func (r *SeriesMetadataRefreshIntentRepositoryImpl) LockCurrentInTx(
	ctx context.Context, tx *database.Tx, seriesID string, generation int64, lease model.TaskLease,
) (bool, error) {
	var current struct {
		Desired int64 `db:"desired_generation"`
		Applied int64 `db:"applied_generation"`
	}
	err := tx.GetContext(ctx, &current, `
		SELECT desired_generation, applied_generation
		FROM public.series_metadata_refresh_intent
		WHERE series_id = $1 FOR UPDATE
	`, seriesID)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("lock series %s refresh intent: %w", seriesID, err)
	}
	if current.Desired != generation || current.Applied >= generation {
		return false, nil
	}
	var taskID string
	err = tx.GetContext(ctx, &taskID, `
		SELECT id FROM public.task
		WHERE id = $1 AND owner_id = $2 AND lease_generation = $3
			AND status = $4 AND type = $5 AND unique_id = $6
		FOR UPDATE
	`, lease.ID, lease.OwnerID, lease.Generation, model.TaskStatusRunning,
		model.TaskTypeRefreshSeriesMetadata, seriesRefreshTaskKeyPrefix+seriesID)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("lock series %s refresh task lease: %w", seriesID, err)
	}
	return true, nil
}

// AdvanceAppliedInTx must run in the same transaction as all derived writes.
func (r *SeriesMetadataRefreshIntentRepositoryImpl) AdvanceAppliedInTx(
	ctx context.Context, tx *database.Tx, seriesID string, generation int64,
) (bool, error) {
	result, err := tx.ExecContext(ctx, `
		UPDATE public.series_metadata_refresh_intent
		SET applied_generation = $2, applied_at = clock_timestamp(),
			retry_count = 0, last_error = ''
		WHERE series_id = $1 AND desired_generation = $2 AND applied_generation < $2
	`, seriesID, generation)
	if err != nil {
		return false, fmt.Errorf("advance series %s applied refresh generation: %w", seriesID, err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("count applied series %s refresh generation: %w", seriesID, err)
	}
	return rows == 1, nil
}
