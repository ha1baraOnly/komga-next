package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
)

// Serialize queue mutations briefly; no connection is held while a scan runs.
const scanQueueLockID int64 = 0x4b4f4d474153434e

const insertTaskQuery = `
	INSERT INTO task (id, type, unique_id, priority, group_id, status, data, message, created_at, started_at, completed_at, owner_id, last_heartbeat)
	VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
`

type taskExecutor interface {
	ExecContext(context.Context, string, ...interface{}) (sql.Result, error)
}

func insertTask(ctx context.Context, executor taskExecutor, task *model.Task) error {
	_, err := executor.ExecContext(ctx, insertTaskQuery,
		task.ID, task.Type, task.UniqueID, task.Priority, task.GroupID, task.Status,
		task.Data, task.Message, task.CreatedAt, task.StartedAt, task.CompletedAt,
		task.OwnerID, task.LastHeartbeat,
	)
	return err
}

func lockScanQueue(ctx context.Context, tx *database.Tx) error {
	if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock($1)", scanQueueLockID); err != nil {
		return fmt.Errorf("lock scan task queue: %w", err)
	}
	return nil
}

func scanTaskLibraryID(task *model.Task) string {
	if task.Type != model.TaskTypeScanLibrary && task.Type != model.TaskTypeScanSeries {
		return ""
	}
	libraryID, _ := task.Data["libraryId"].(string)
	return strings.TrimSpace(libraryID)
}

func scanTaskKey(task *model.Task) string {
	libraryID := scanTaskLibraryID(task)
	if libraryID == "" || task.Status != model.TaskStatusPending {
		return ""
	}
	deep, _ := task.Data["deep"].(bool)
	forceAnalyze, _ := task.Data["forceAnalyze"].(bool)
	if task.Type == model.TaskTypeScanSeries {
		seriesID, _ := task.Data["seriesId"].(string)
		if strings.TrimSpace(seriesID) == "" {
			return ""
		}
		return fmt.Sprintf("%s_%s_%s_deep=%t_force=%t", task.Type, libraryID, seriesID, deep, forceAnalyze)
	}
	return fmt.Sprintf("%s_%s_deep=%t_force=%t", task.Type, libraryID, deep, forceAnalyze)
}

func reusePendingScanTask(ctx context.Context, tx *database.Tx, task *model.Task) (bool, error) {
	key := scanTaskKey(task)
	if key == "" {
		return false, nil
	}
	task.UniqueID = key
	var existing model.Task
	err := tx.GetContext(ctx, &existing, `
		SELECT id, type, unique_id, priority, group_id, status, data, message, created_at, started_at, completed_at, owner_id, last_heartbeat, lease_generation
		FROM task
		WHERE unique_id = $1 AND status IN ($2, $3)
		ORDER BY created_at, id
		LIMIT 1
	`, key, model.TaskStatusPending, model.TaskStatusRunning)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("find queued scan task: %w", err)
	}
	*task = existing
	return true, nil
}

func firstScanPerLibrary(tasks []*model.Task) []*model.Task {
	seen := make(map[string]struct{})
	selected := tasks[:0]
	for _, task := range tasks {
		libraryID := scanTaskLibraryID(task)
		if libraryID != "" {
			if _, ok := seen[libraryID]; ok {
				continue
			}
			seen[libraryID] = struct{}{}
		}
		selected = append(selected, task)
	}
	return selected
}
