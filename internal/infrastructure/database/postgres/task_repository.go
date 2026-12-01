package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
)

// TaskRepositoryImpl 任务仓库 SQLX 实现
type TaskRepositoryImpl struct {
	db *database.DB
}

// NewTaskRepository 创建任务仓库实例
func NewTaskRepository(db *database.DB) repository.TaskRepository {
	return &TaskRepositoryImpl{db: db}
}

func (r *TaskRepositoryImpl) Create(ctx context.Context, task *model.Task) error {
	// 如果没有提供 ID，则自动生成
	if task.ID == "" {
		task.ID = uuid.New().String()
	}
	// 如果没有设置创建时间，则使用当前时间
	if task.CreatedAt.IsZero() {
		task.CreatedAt = time.Now()
	}

	if task.Type == model.TaskTypeRefreshSeriesMetadata || task.Type == model.TaskTypeRefreshBookMetadata {
		return database.NewTxManager(r.db).WithTx(ctx, func(tx *database.Tx) error {
			if task.Type == model.TaskTypeRefreshSeriesMetadata {
				return markExplicitSeriesRefreshTask(ctx, tx, task)
			}
			if err := markTaskSeriesRefreshSource(ctx, tx, task); err != nil {
				return err
			}
			return insertTask(ctx, tx, task)
		})
	}
	if scanTaskKey(task) == "" && analyzeTaskKey(task) == "" {
		return insertTask(ctx, r.db, task)
	}
	return r.withTransaction(ctx, func(tx *database.Tx) error {
		if err := lockScanQueue(ctx, tx); err != nil {
			return err
		}
		reused, err := reusePendingScanTask(ctx, tx, task)
		if err != nil || reused {
			return err
		}
		reused, err = reusePendingAnalyzeTask(ctx, tx, task)
		if err != nil || reused {
			return err
		}
		return insertTask(ctx, tx, task)
	})
}

// CreateBatch 批量创建任务
func (r *TaskRepositoryImpl) CreateBatch(ctx context.Context, tasks []*model.Task) error {
	if len(tasks) == 0 {
		return nil
	}

	// 为所有任务生成 ID 和时间戳
	now := time.Now()
	for _, task := range tasks {
		if task.ID == "" {
			task.ID = uuid.New().String()
		}
		if task.CreatedAt.IsZero() {
			task.CreatedAt = now
		}
	}

	return r.withTransaction(ctx, func(tx *database.Tx) error {
		for _, task := range tasks {
			if scanTaskKey(task) != "" || analyzeTaskKey(task) != "" {
				if err := lockScanQueue(ctx, tx); err != nil {
					return err
				}
				break
			}
		}
		for _, task := range tasks {
			if err := createBatchTask(ctx, tx, task); err != nil {
				return err
			}
		}
		return nil
	})
}

func createBatchTask(ctx context.Context, tx *database.Tx, task *model.Task) error {
	if task.Type == model.TaskTypeRefreshSeriesMetadata {
		return markExplicitSeriesRefreshTask(ctx, tx, task)
	}
	if task.Type == model.TaskTypeRefreshBookMetadata {
		if err := markTaskSeriesRefreshSource(ctx, tx, task); err != nil {
			return err
		}
	}
	reused, err := reusePendingScanTask(ctx, tx, task)
	if err != nil || reused {
		return err
	}
	reused, err = reusePendingAnalyzeTask(ctx, tx, task)
	if err != nil || reused {
		return err
	}
	return insertTask(ctx, tx, task)
}

func (r *TaskRepositoryImpl) Update(ctx context.Context, task *model.Task) error {
	if task.Status == model.TaskStatusRunning {
		return errors.New("generic task update cannot start or modify a running attempt")
	}
	query := `
		UPDATE task SET
			status = $1, priority = $2, group_id = $3, data = $4, message = $5,
			completed_at = $6
		WHERE id = $7 AND status = $8
	`
	result, err := r.db.ExecContext(ctx, query,
		task.Status, task.Priority, task.GroupID, task.Data, task.Message,
		task.CompletedAt, task.ID, model.TaskStatusPending,
	)
	if err != nil {
		return fmt.Errorf("update pending task: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return errors.New("task is no longer pending")
	}
	return nil
}

func (r *TaskRepositoryImpl) Delete(ctx context.Context, id string) error {
	query := `DELETE FROM task WHERE id = $1 AND status <> $2`
	_, err := r.db.ExecContext(ctx, query, id, model.TaskStatusRunning)
	return err
}

func (r *TaskRepositoryImpl) FindByID(ctx context.Context, id string) (*model.Task, error) {
	query := `
		SELECT id, type, unique_id, priority, group_id, status, data, message, created_at, started_at, completed_at, owner_id, last_heartbeat, lease_generation
		FROM task WHERE id = $1
	`
	var task model.Task
	err := r.db.GetContext(ctx, &task, query, id)
	if err != nil {
		return nil, nil
	}
	return &task, nil
}

func (r *TaskRepositoryImpl) FindPending(ctx context.Context, limit int) ([]*model.Task, error) {
	query := `
		SELECT id, type, unique_id, priority, group_id, status, data, message, created_at, started_at, completed_at, owner_id, last_heartbeat, lease_generation
		FROM task
		WHERE status = $1
		ORDER BY priority DESC, created_at ASC
		LIMIT $2
	`
	var tasks []*model.Task
	err := r.db.SelectContext(ctx, &tasks, query, model.TaskStatusPending, limit)
	return tasks, err
}

func (r *TaskRepositoryImpl) FindByStatus(ctx context.Context, status model.TaskStatus) ([]*model.Task, error) {
	query := `
		SELECT id, type, unique_id, priority, group_id, status, data, message, created_at, started_at, completed_at, owner_id, last_heartbeat, lease_generation
		FROM task WHERE status = $1
	`
	var tasks []*model.Task
	err := r.db.SelectContext(ctx, &tasks, query, status)
	return tasks, err
}

func (r *TaskRepositoryImpl) FindByGroupID(ctx context.Context, groupID string) ([]*model.Task, error) {
	query := `
		SELECT id, type, unique_id, priority, group_id, status, data, message, created_at, started_at, completed_at, owner_id, last_heartbeat, lease_generation
		FROM task WHERE group_id = $1
	`
	var tasks []*model.Task
	err := r.db.SelectContext(ctx, &tasks, query, groupID)
	return tasks, err
}

func (r *TaskRepositoryImpl) CountByStatus(ctx context.Context) (map[model.TaskStatus]int64, error) {
	query := `
		SELECT status, COUNT(*) as count
		FROM task
		GROUP BY status
	`
	type StatusCount struct {
		Status model.TaskStatus `db:"status"`
		Count  int64            `db:"count"`
	}
	var counts []StatusCount
	err := r.db.SelectContext(ctx, &counts, query)
	if err != nil {
		return nil, err
	}
	result := make(map[model.TaskStatus]int64)
	for _, c := range counts {
		result[c.Status] = c.Count
	}
	return result, nil
}

func (r *TaskRepositoryImpl) CountByType(ctx context.Context) (map[string]int64, error) {
	query := `
		SELECT type, COUNT(*) as count
		FROM task
		WHERE status = $1
		GROUP BY type
	`
	type TypeCount struct {
		Type  string `db:"type"`
		Count int64  `db:"count"`
	}
	var counts []TypeCount
	err := r.db.SelectContext(ctx, &counts, query, model.TaskStatusPending)
	if err != nil {
		return nil, err
	}
	result := make(map[string]int64)
	for _, c := range counts {
		result[c.Type] = c.Count
	}
	return result, nil
}

func (r *TaskRepositoryImpl) DeleteCompleted(ctx context.Context) (int64, error) {
	query := `
		DELETE FROM task
		WHERE status IN ($1, $2, $3)
	`
	result, err := r.db.ExecContext(ctx, query,
		model.TaskStatusCompleted, model.TaskStatusFailed, model.TaskStatusCancelled,
	)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

func (r *TaskRepositoryImpl) DeleteAllWithoutOwner(ctx context.Context) (int64, error) {
	query := `DELETE FROM task WHERE status = $1`
	result, err := r.db.ExecContext(ctx, query, model.TaskStatusPending)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

// =============================================
// 横向扩展支持方法实现
// =============================================

// The primary key makes the scalar lookup unique and avoids rebuilding a hash
// of all refresh intents for every small claim batch.
const claimPendingQuery = `
	SELECT id, type, unique_id, priority, group_id, status, data, message, created_at, started_at, completed_at, owner_id, last_heartbeat, lease_generation
	FROM task AS pending
	WHERE status = $1
	AND (
		pending.type <> $6
		OR (
			SELECT 1 FROM series_metadata_refresh_intent AS intent
			WHERE intent.series_id = substring(pending.unique_id FROM char_length($7) + 1)
				AND pending.unique_id = $7 || intent.series_id
				AND intent.desired_generation > intent.applied_generation
				AND intent.next_attempt_at <= statement_timestamp()
		) IS NOT NULL
	)
	AND (
		pending.type NOT IN ($3, $4)
		OR NOT EXISTS (
			SELECT 1 FROM task AS running
			WHERE running.status = $5 AND running.type IN ($3, $4)
			AND convert_from(running.data, 'UTF8')::jsonb ->> 'libraryId'
				= convert_from(pending.data, 'UTF8')::jsonb ->> 'libraryId'
		)
	)
	ORDER BY priority DESC, created_at ASC
	LIMIT $2
	FOR UPDATE SKIP LOCKED
`

// ClaimPending 原子性地领取待处理任务
// 使用 FOR UPDATE SKIP LOCKED 确保多实例不会抢到同一个任务
func (r *TaskRepositoryImpl) ClaimPending(ctx context.Context, ownerID string, limit int) ([]*model.Task, error) {
	if limit <= 0 {
		return nil, nil
	}
	if strings.TrimSpace(ownerID) == "" {
		return nil, errors.New("claim owner is empty")
	}
	var tasks []*model.Task

	err := r.withTransaction(ctx, func(tx *database.Tx) error {
		if err := lockScanQueue(ctx, tx); err != nil {
			return err
		}
		if err := tx.SelectContext(ctx, &tasks, claimPendingQuery,
			model.TaskStatusPending, limit, model.TaskTypeScanLibrary, model.TaskTypeScanSeries,
			model.TaskStatusRunning, model.TaskTypeRefreshSeriesMetadata, seriesRefreshTaskKeyPrefix,
		); err != nil {
			return err
		}
		tasks = firstScanPerLibrary(tasks)

		if len(tasks) == 0 {
			return nil
		}

		// The selected rows are locked until commit; each transition creates a new token.
		for _, task := range tasks {
			var claimed struct {
				Generation int64     `db:"lease_generation"`
				StartedAt  time.Time `db:"started_at"`
			}
			if err := tx.GetContext(ctx, &claimed, `
				UPDATE task SET status = $1, owner_id = $2, started_at = NOW(),
					last_heartbeat = NOW(), completed_at = NULL, message = '',
					lease_generation = lease_generation + 1
				WHERE id = $3 AND status = $4
				RETURNING lease_generation, started_at
			`, model.TaskStatusRunning, ownerID, task.ID, model.TaskStatusPending); err != nil {
				return fmt.Errorf("claim task %s: %w", task.ID, err)
			}
			task.Status = model.TaskStatusRunning
			task.OwnerID = ownerID
			task.LeaseGeneration = claimed.Generation
			task.StartedAt = &claimed.StartedAt
			task.LastHeartbeat = &claimed.StartedAt
			task.CompletedAt = nil
			task.Message = ""
		}

		return nil
	})

	return tasks, err
}

func (r *TaskRepositoryImpl) HeartbeatLeases(ctx context.Context, leases []model.TaskLease) ([]model.TaskLease, error) {
	matched := make([]model.TaskLease, 0, len(leases))
	for _, lease := range leases {
		result, err := r.db.ExecContext(ctx, `
			UPDATE task SET last_heartbeat = NOW()
			WHERE id = $1 AND owner_id = $2 AND lease_generation = $3 AND status = $4
		`, lease.ID, lease.OwnerID, lease.Generation, model.TaskStatusRunning)
		if err != nil {
			return nil, fmt.Errorf("heartbeat task %s: %w", lease.ID, err)
		}
		rows, err := result.RowsAffected()
		if err != nil {
			return nil, err
		}
		if rows == 1 {
			matched = append(matched, lease)
		}
	}
	return matched, nil
}

func (r *TaskRepositoryImpl) FinishLeased(ctx context.Context, lease model.TaskLease, status model.TaskStatus, message string) (bool, error) {
	if status != model.TaskStatusCompleted && status != model.TaskStatusFailed {
		return false, errors.New("invalid terminal task status")
	}
	var task struct {
		Type     model.TaskType `db:"type"`
		UniqueID string         `db:"unique_id"`
		Data     model.JsonMap  `db:"data"`
	}
	err := r.db.GetContext(ctx, &task, `SELECT type, unique_id, data FROM task WHERE id = $1`, lease.ID)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("find task %s for fenced finish: %w", lease.ID, err)
	}
	if task.Type == model.TaskTypeRefreshSeriesMetadata {
		return r.finishManagedSeriesRefresh(ctx, lease, status, message, task.UniqueID, 0)
	}
	if status == model.TaskStatusCompleted && taskMarksSeriesOnSuccess(task.Type) {
		return r.finishLeasedAndMarkSeries(ctx, lease, message, task.Data)
	}
	result, err := r.db.ExecContext(ctx, `
		UPDATE task SET status = $1, message = $2, completed_at = NOW()
		WHERE id = $3 AND owner_id = $4 AND lease_generation = $5 AND status = $6
	`, status, message, lease.ID, lease.OwnerID, lease.Generation, model.TaskStatusRunning)
	if err != nil {
		return false, fmt.Errorf("finish task %s: %w", lease.ID, err)
	}
	rows, err := result.RowsAffected()
	return rows == 1, err
}

func (r *TaskRepositoryImpl) ReleaseLeased(ctx context.Context, lease model.TaskLease) (bool, error) {
	var task struct {
		Type     model.TaskType `db:"type"`
		UniqueID string         `db:"unique_id"`
	}
	err := r.db.GetContext(ctx, &task, `SELECT type, unique_id FROM task WHERE id = $1`, lease.ID)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("find task %s for fenced release: %w", lease.ID, err)
	}
	if task.Type == model.TaskTypeRefreshSeriesMetadata {
		return r.finishManagedSeriesRefresh(ctx, lease, model.TaskStatusCompleted, "", task.UniqueID, 0)
	}
	if task.Type == model.TaskTypeAnalyzeBook {
		return r.releaseAnalyzeTask(ctx, lease, "", 0)
	}
	result, err := r.db.ExecContext(ctx, `
		UPDATE task SET status = $1, owner_id = '', started_at = NULL,
			completed_at = NULL, last_heartbeat = NULL
		WHERE id = $2 AND owner_id = $3 AND lease_generation = $4 AND status = $5
	`, model.TaskStatusPending, lease.ID, lease.OwnerID, lease.Generation, model.TaskStatusRunning)
	if err != nil {
		return false, fmt.Errorf("release task %s: %w", lease.ID, err)
	}
	rows, err := result.RowsAffected()
	return rows == 1, err
}

func (r *TaskRepositoryImpl) CancelPending(ctx context.Context, id string) (bool, error) {
	result, err := r.db.ExecContext(ctx, `
		UPDATE task SET status = $1, completed_at = NOW()
		WHERE id = $2 AND status = $3
	`, model.TaskStatusCancelled, id, model.TaskStatusPending)
	if err != nil {
		return false, fmt.Errorf("cancel pending task %s: %w", id, err)
	}
	rows, err := result.RowsAffected()
	return rows == 1, err
}

// RecoverStale 回收超时的任务（心跳超时认为实例已崩溃）
func (r *TaskRepositoryImpl) RecoverStale(ctx context.Context, timeout time.Duration) (int64, error) {
	if timeout.Microseconds() <= 0 {
		return 0, errors.New("stale timeout must be at least one microsecond")
	}
	var managed []struct {
		ID              string         `db:"id"`
		OwnerID         string         `db:"owner_id"`
		LeaseGeneration int64          `db:"lease_generation"`
		UniqueID        string         `db:"unique_id"`
		Type            model.TaskType `db:"type"`
	}
	err := r.db.SelectContext(ctx, &managed, `
		SELECT id, owner_id, lease_generation, unique_id, type FROM task
		WHERE status = $1 AND type IN ($2, $4)
			AND (last_heartbeat < statement_timestamp() - ($3 * interval '1 microsecond')
				OR last_heartbeat IS NULL)
		ORDER BY unique_id, id
	`, model.TaskStatusRunning, model.TaskTypeRefreshSeriesMetadata, timeout.Microseconds(), model.TaskTypeAnalyzeBook)
	if err != nil {
		return 0, fmt.Errorf("find stale managed tasks: %w", err)
	}
	query := `
		UPDATE task SET
			status = $1, owner_id = '', started_at = NULL, completed_at = NULL, last_heartbeat = NULL,
			message = $2
		WHERE status = $3 AND type NOT IN ($5, $6)
			AND (last_heartbeat < NOW() - ($4 * INTERVAL '1 microsecond') OR last_heartbeat IS NULL)
	`
	result, err := r.db.ExecContext(ctx, query,
		model.TaskStatusPending,
		"Recovered from stale state (instance may have crashed)",
		model.TaskStatusRunning,
		timeout.Microseconds(),
		model.TaskTypeRefreshSeriesMetadata,
		model.TaskTypeAnalyzeBook,
	)
	if err != nil {
		return 0, err
	}
	recovered, err := result.RowsAffected()
	if err != nil {
		return 0, err
	}
	for _, task := range managed {
		lease := model.TaskLease{ID: task.ID, OwnerID: task.OwnerID, Generation: task.LeaseGeneration}
		var matched bool
		var finishErr error
		if task.Type == model.TaskTypeAnalyzeBook {
			matched, finishErr = r.releaseAnalyzeTask(ctx, lease, "Recovered from stale state (instance may have crashed)", timeout)
		} else {
			matched, finishErr = r.finishManagedSeriesRefresh(ctx, lease, model.TaskStatusCompleted,
				"Recovered from stale state (instance may have crashed)", task.UniqueID, timeout)
		}
		if finishErr != nil {
			return recovered, fmt.Errorf("recover stale managed task %s: %w", task.ID, finishErr)
		}
		if matched {
			recovered++
		}
	}
	return recovered, nil
}

// withTransaction 执行事务
func (r *TaskRepositoryImpl) withTransaction(ctx context.Context, fn func(tx *database.Tx) error) error {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}
