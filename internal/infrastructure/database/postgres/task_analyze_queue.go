package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
)

const analyzeTaskKeyPrefix = "analyze-book:"

func analyzeTaskKey(task *model.Task) string {
	if task.Type != model.TaskTypeAnalyzeBook || task.Status != model.TaskStatusPending || len(task.Data) != 1 {
		return ""
	}
	bookID, ok := task.Data["bookId"].(string)
	if !ok || bookID == "" || strings.TrimSpace(bookID) != bookID {
		return ""
	}
	key := analyzeTaskKeyPrefix + bookID
	if task.UniqueID != "" && task.UniqueID != key {
		return ""
	}
	return key
}

// Callers hold the same short queue lock as ClaimPending. Running analysis is
// deliberately excluded: a new file change needs one trailing pending attempt.
func findPendingAnalyzeTasks(ctx context.Context, tx *database.Tx, key string) ([]*model.Task, error) {
	var rows []struct {
		model.Task
		Data []byte `db:"data"`
	}
	if err := tx.SelectContext(ctx, &rows, `
		SELECT id, type, unique_id, priority, group_id, status, data, message,
			created_at, started_at, completed_at, owner_id, last_heartbeat, lease_generation
		FROM public.task
		WHERE type = $1 AND status = $2 AND unique_id = $3
		ORDER BY priority DESC, created_at, id FOR UPDATE
	`, model.TaskTypeAnalyzeBook, model.TaskStatusPending, key); err != nil {
		return nil, fmt.Errorf("find pending analysis tasks: %w", err)
	}
	var tasks []*model.Task
	for i := range rows {
		row := &rows[i]
		if json.Unmarshal(row.Data, &row.Task.Data) == nil && analyzeTaskKey(&row.Task) == key {
			tasks = append(tasks, &row.Task)
		}
	}
	return tasks, nil
}

func reusePendingAnalyzeTask(ctx context.Context, tx *database.Tx, task *model.Task) (bool, error) {
	key := analyzeTaskKey(task)
	if key == "" {
		return false, nil
	}
	task.UniqueID = key
	pending, err := findPendingAnalyzeTasks(ctx, tx, key)
	if err != nil || len(pending) == 0 {
		return false, err
	}
	existing := pending[0]
	priority, err := supersedePendingAnalyzeTasks(ctx, tx, pending[1:], existing.ID, max(existing.Priority, task.Priority))
	if err != nil {
		return false, err
	}
	if priority > existing.Priority {
		if _, err := tx.ExecContext(ctx, `UPDATE public.task SET priority = $1 WHERE id = $2`, priority, existing.ID); err != nil {
			return false, fmt.Errorf("raise pending analysis task priority: %w", err)
		}
		existing.Priority = priority
	}
	*task = *existing
	return true, nil
}

func supersedePendingAnalyzeTasks(
	ctx context.Context, tx *database.Tx, pending []*model.Task, retainedID string, priority int,
) (int, error) {
	for _, task := range pending {
		if _, err := tx.ExecContext(ctx, `
			UPDATE public.task SET status = $1, completed_at = now(),
				message = 'Superseded by pending analysis task ' || $2
			WHERE id = $3 AND status = $4
		`, model.TaskStatusCancelled, retainedID, task.ID, model.TaskStatusPending); err != nil {
			return 0, fmt.Errorf("consolidate pending analysis task: %w", err)
		}
		priority = max(priority, task.Priority)
	}
	return priority, nil
}

// A released attempt can already have a trailing pending request. Consolidate
// those pending requests only after locking and checking the exact running lease.
func (r *TaskRepositoryImpl) releaseAnalyzeTask(
	ctx context.Context, lease model.TaskLease, message string, staleTimeout time.Duration,
) (bool, error) {
	matched := false
	err := database.NewTxManager(r.db).WithTx(ctx, func(tx *database.Tx) error {
		if err := lockScanQueue(ctx, tx); err != nil {
			return err
		}
		var current struct {
			UniqueID string `db:"unique_id"`
			Priority int    `db:"priority"`
			Data     []byte `db:"data"`
		}
		err := tx.GetContext(ctx, &current, `
			SELECT unique_id, priority, data FROM public.task
			WHERE id = $1 AND owner_id = $2 AND lease_generation = $3
				AND status = $4 AND type = $5
				AND ($6 = 0 OR last_heartbeat < statement_timestamp() - ($6 * interval '1 microsecond')
					OR last_heartbeat IS NULL)
			FOR UPDATE
		`, lease.ID, lease.OwnerID, lease.Generation, model.TaskStatusRunning,
			model.TaskTypeAnalyzeBook, staleTimeout.Microseconds())
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("lock analysis task lease for release: %w", err)
		}
		candidate := &model.Task{Type: model.TaskTypeAnalyzeBook, Status: model.TaskStatusPending, UniqueID: current.UniqueID}
		if json.Unmarshal(current.Data, &candidate.Data) == nil {
			if key := analyzeTaskKey(candidate); key != "" {
				current.UniqueID = key
				pending, err := findPendingAnalyzeTasks(ctx, tx, key)
				if err != nil {
					return err
				}
				current.Priority, err = supersedePendingAnalyzeTasks(ctx, tx, pending, lease.ID, current.Priority)
				if err != nil {
					return err
				}
			}
		}
		result, err := tx.ExecContext(ctx, `
			UPDATE public.task SET status = $1, owner_id = '', started_at = NULL,
				completed_at = NULL, last_heartbeat = NULL, unique_id = $2, priority = $3,
				message = CASE WHEN $4 = '' THEN message ELSE $4 END
			WHERE id = $5 AND owner_id = $6 AND lease_generation = $7 AND status = $8
		`, model.TaskStatusPending, current.UniqueID, current.Priority, message,
			lease.ID, lease.OwnerID, lease.Generation, model.TaskStatusRunning)
		if err != nil {
			return fmt.Errorf("release analysis task: %w", err)
		}
		rows, err := result.RowsAffected()
		matched = rows == 1
		return err
	})
	if err != nil {
		return false, err
	}
	return matched, nil
}
