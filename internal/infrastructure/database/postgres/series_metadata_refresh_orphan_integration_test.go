package postgres

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/stretchr/testify/require"
)

func TestSeriesRefreshIntent_DeletedSeriesPendingIsCancelled(t *testing.T) {
	db, intents := setupRefreshIntentFixture(t)
	ctx := context.Background()
	_, err := db.ExecContext(ctx, `UPDATE series_metadata_refresh_intent SET applied_generation = desired_generation`)
	require.NoError(t, err)
	tasks := NewTaskRepository(db)
	task := &model.Task{Type: model.TaskTypeRefreshSeriesMetadata, Status: model.TaskStatusPending,
		Data: model.JsonMap{"seriesId": "refresh-series-a"}}
	require.NoError(t, tasks.Create(ctx, task))
	counts, err := tasks.CountByType(ctx)
	require.NoError(t, err)
	require.EqualValues(t, 1, counts[string(model.TaskTypeRefreshSeriesMetadata)])
	_, err = db.ExecContext(ctx, `DELETE FROM series WHERE id = 'refresh-series-a'`)
	require.NoError(t, err)
	intent, err := intents.FindBySeriesID(ctx, "refresh-series-a")
	require.NoError(t, err)
	require.Nil(t, intent, "series deletion cascades to its durable intent")
	claimed, err := tasks.ClaimPending(ctx, "worker", 1)
	require.NoError(t, err)
	require.Empty(t, claimed, "an orphan is ineligible for execution")

	for range 3 {
		created, ensureErr := intents.EnsurePendingTasks(ctx, 10)
		require.NoError(t, ensureErr)
		require.Zero(t, created)
		counts, err = tasks.CountByType(ctx)
		require.NoError(t, err)
		require.Zero(t, counts[string(model.TaskTypeRefreshSeriesMetadata)])
	}
	cancelled, err := tasks.FindByID(ctx, task.ID)
	require.NoError(t, err)
	require.NotNil(t, cancelled, "retain the execution history")
	require.Equal(t, model.TaskStatusCancelled, cancelled.Status)
	require.Equal(t, task.UniqueID, cancelled.UniqueID)
	require.Equal(t, task.Data, cancelled.Data)
	require.Contains(t, cancelled.Message, "no longer exist")
	require.NotNil(t, cancelled.CompletedAt)
	var retained int
	require.NoError(t, db.GetContext(ctx, &retained, `SELECT count(*) FROM task`))
	require.Equal(t, 1, retained)
}

func TestSeriesRefreshIntent_OrphanCancellationIsBoundedAndSkipsLockedRows(t *testing.T) {
	db, intents := setupRefreshIntentFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, err := db.ExecContext(ctx, `UPDATE series_metadata_refresh_intent SET applied_generation = desired_generation`)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `
		INSERT INTO task (id, type, unique_id, status, data, created_at)
		VALUES ('orphan-locked', 'REFRESH_SERIES_METADATA', 'series-metadata:gone-locked', 'PENDING', $1, now() - interval '4 hours'),
		       ('orphan-z', 'REFRESH_SERIES_METADATA', 'series-metadata:gone-z', 'PENDING', $1, now() - interval '3 hours'),
		       ('orphan-a', 'REFRESH_SERIES_METADATA', 'series-metadata:gone-a', 'PENDING', $1, now() - interval '3 hours'),
		       ('orphan-b', 'REFRESH_SERIES_METADATA', 'series-metadata:gone-b', 'PENDING', $1, now() - interval '2 hours')
	`, model.JsonMap{})
	require.NoError(t, err)
	created, err := intents.EnsurePendingTasks(ctx, 0)
	require.NoError(t, err)
	require.Zero(t, created)
	var pending int
	require.NoError(t, db.GetContext(ctx, &pending, `SELECT count(*) FROM task WHERE status = 'PENDING'`))
	require.Equal(t, 4, pending)

	locked, err := db.BeginTxx(ctx, nil)
	require.NoError(t, err)
	defer locked.Rollback()
	var id string
	require.NoError(t, locked.GetContext(ctx, &id, `SELECT id FROM task WHERE id = 'orphan-locked' FOR UPDATE`))
	created, err = intents.EnsurePendingTasks(ctx, 1)
	require.NoError(t, err)
	require.Zero(t, created)
	var cancelled []string
	require.NoError(t, db.SelectContext(ctx, &cancelled, `SELECT id FROM task WHERE status = 'CANCELLED' ORDER BY id`))
	require.Equal(t, []string{"orphan-a"}, cancelled, "skip the oldest locked row and use ID to break creation-time ties")
	require.NoError(t, locked.Rollback())
	created, err = intents.EnsurePendingTasks(ctx, 1)
	require.NoError(t, err)
	require.Zero(t, created)
	require.NoError(t, db.SelectContext(ctx, &cancelled, `SELECT id FROM task WHERE status = 'CANCELLED' ORDER BY id`))
	require.Equal(t, []string{"orphan-a", "orphan-locked"}, cancelled, "creation time precedes ID ordering")
	created, err = intents.EnsurePendingTasks(ctx, 1)
	require.NoError(t, err)
	require.Zero(t, created)
	require.NoError(t, db.SelectContext(ctx, &cancelled, `SELECT id FROM task WHERE status = 'CANCELLED' ORDER BY id`))
	require.Equal(t, []string{"orphan-a", "orphan-locked", "orphan-z"}, cancelled)
	created, err = intents.EnsurePendingTasks(ctx, 1)
	require.NoError(t, err)
	require.Zero(t, created)
	require.NoError(t, db.GetContext(ctx, &pending, `SELECT count(*) FROM task WHERE status = 'PENDING'`))
	require.Zero(t, pending)
}

func TestSeriesRefreshIntent_OrphanCancellationPreservesOtherRowsAndHealthyRepair(t *testing.T) {
	db, intents := setupRefreshIntentFixture(t)
	ctx := context.Background()
	_, err := db.ExecContext(ctx, `
		INSERT INTO series (id, library_id, name)
		VALUES ('series-no-intent', 'refresh-library', 'Missing intent'),
		       ('series-needs-task', 'refresh-library', 'Missing task'),
		       ('series-running', 'refresh-library', 'Running')
	`)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `DELETE FROM series_metadata_refresh_intent WHERE series_id = 'series-no-intent'`)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `UPDATE series_metadata_refresh_intent SET applied_generation = desired_generation WHERE series_id = 'refresh-series-b'`)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `UPDATE series_metadata_refresh_intent SET next_attempt_at = now() - interval '1 second'`)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `
		INSERT INTO task (id, type, unique_id, status, data, created_at)
		VALUES ('healthy-dirty', 'REFRESH_SERIES_METADATA', 'series-metadata:refresh-series-a', 'PENDING', $1, now()),
		       ('healthy-clean', 'REFRESH_SERIES_METADATA', 'series-metadata:refresh-series-b', 'PENDING', $1, now()),
		       ('missing-intent', 'REFRESH_SERIES_METADATA', 'series-metadata:series-no-intent', 'PENDING', $1, now()),
		       ('other-type', 'HASH_BOOK', 'series-metadata:gone-other', 'PENDING', $1, now()),
		       ('unmanaged', 'REFRESH_SERIES_METADATA', 'legacy-refresh', 'PENDING', $1, now()),
		       ('empty-key', 'REFRESH_SERIES_METADATA', '', 'PENDING', $1, now()),
		       ('prefix-only', 'REFRESH_SERIES_METADATA', 'series-metadata:', 'PENDING', $1, now()),
		       ('padded-id', 'REFRESH_SERIES_METADATA', 'series-metadata: gone ', 'PENDING', $1, now()),
		       ('blank-id', 'REFRESH_SERIES_METADATA', 'series-metadata:' || chr(9), 'PENDING', $1, now()),
		       ('unicode-blank-id', 'REFRESH_SERIES_METADATA', 'series-metadata:' || U&'\00a0', 'PENDING', $1, now()),
		       ('unicode-padded-id', 'REFRESH_SERIES_METADATA', 'series-metadata:' || U&'\0085gone\0085', 'PENDING', $1, now()),
		       ('malformed-prefix', 'REFRESH_SERIES_METADATA', 'wrong-series-metadata:gone', 'PENDING', $1, now()),
		       ('terminal', 'REFRESH_SERIES_METADATA', 'series-metadata:gone-terminal', 'FAILED', $1, now()),
		       ('orphan', 'REFRESH_SERIES_METADATA', 'series-metadata:gone-orphan', 'PENDING', $1, now())
	`, model.JsonMap{})
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `
		INSERT INTO task (id, type, unique_id, status, data, created_at, started_at, owner_id, last_heartbeat, lease_generation)
		VALUES ('orphan-running', 'REFRESH_SERIES_METADATA', 'series-metadata:gone-running', 'RUNNING', $1, now(), now(), 'owner-a', now(), 7),
		       ('healthy-running', 'REFRESH_SERIES_METADATA', 'series-metadata:series-running', 'RUNNING', $1, now(), now(), 'owner-b', now(), 9)
	`, model.JsonMap{})
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `
		CREATE TABLE task_orphan_running_updates (task_id text);
		CREATE FUNCTION audit_orphan_running_updates() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			INSERT INTO task_orphan_running_updates VALUES (OLD.id);
			RETURN NEW;
		END;
		$$;
		CREATE TRIGGER task_orphan_running_audit AFTER UPDATE ON task
		FOR EACH ROW WHEN (OLD.status = 'RUNNING') EXECUTE FUNCTION audit_orphan_running_updates();
	`)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, cleanupErr := db.ExecContext(context.Background(), `
			DROP TRIGGER task_orphan_running_audit ON task;
			DROP FUNCTION audit_orphan_running_updates();
			DROP TABLE task_orphan_running_updates;
		`)
		require.NoError(t, cleanupErr)
	})
	const protectedRows = `
		SELECT row_to_json(task)::text FROM task
		WHERE id NOT IN ('orphan', 'healthy-clean')
			AND unique_id <> 'series-metadata:series-needs-task' ORDER BY id
	`
	var before []string
	require.NoError(t, db.SelectContext(ctx, &before, protectedRows))
	created, err := intents.EnsurePendingTasks(ctx, 20)
	require.NoError(t, err)
	require.EqualValues(t, 1, created, "healthy dirty intent still repairs its missing execution row")
	var after []string
	require.NoError(t, db.SelectContext(ctx, &after, protectedRows))
	require.Equal(t, before, after)
	var status model.TaskStatus
	require.NoError(t, db.GetContext(ctx, &status, `SELECT status FROM task WHERE id = 'orphan'`))
	require.Equal(t, model.TaskStatusCancelled, status)
	require.NoError(t, db.GetContext(ctx, &status, `SELECT status FROM task WHERE id = 'healthy-clean'`))
	require.Equal(t, model.TaskStatusCompleted, status)
	created, err = intents.EnsurePendingTasks(ctx, 20)
	require.NoError(t, err)
	require.Zero(t, created)
	var runningDML int
	require.NoError(t, db.GetContext(ctx, &runningDML, `SELECT count(*) FROM task_orphan_running_updates`))
	require.Zero(t, runningDML, "both healthy and orphan running attempts receive zero UPDATE statements")
}

type orphanRefreshExplainNode struct {
	Type     string                     `json:"Node Type"`
	Relation string                     `json:"Relation Name"`
	Index    string                     `json:"Index Name"`
	Subplan  string                     `json:"Subplan Name"`
	Loops    float64                    `json:"Actual Loops"`
	Rows     float64                    `json:"Actual Rows"`
	Plans    []orphanRefreshExplainNode `json:"Plans"`
}

func TestSeriesRefreshIntent_OrphanCancellationPreservesLargeHealthyQueue(t *testing.T) {
	db, _ := setupRefreshIntentFixture(t)
	ctx := context.Background()
	_, err := db.ExecContext(ctx, `
		INSERT INTO series (id, library_id, name)
		SELECT 'healthy-series-' || n, 'refresh-library', 'Healthy ' || n FROM generate_series(1, 5000) AS n
	`)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `
		INSERT INTO task (id, type, unique_id, status, data, created_at)
		SELECT 'healthy-task-' || n, 'REFRESH_SERIES_METADATA', 'series-metadata:healthy-series-' || n,
			'PENDING', convert_to('{}', 'UTF8'), now()
		FROM generate_series(1, 5000) AS n
	`)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `ANALYZE task, series, series_metadata_refresh_intent`)
	require.NoError(t, err)
	for _, mode := range []string{"force_custom_plan", "force_generic_plan"} {
		t.Run(mode, func(t *testing.T) {
			tx, err := db.BeginTxx(ctx, nil)
			require.NoError(t, err)
			defer tx.Rollback()
			_, err = tx.ExecContext(ctx, "SET LOCAL plan_cache_mode = "+mode)
			require.NoError(t, err)
			_, err = tx.ExecContext(ctx, "PREPARE orphan_reconcile(text, text, text, integer, text) AS "+orphanPendingRefreshTasksQuery)
			require.NoError(t, err)
			defer tx.ExecContext(ctx, "DEALLOCATE orphan_reconcile")
			var raw string
			require.NoError(t, tx.GetContext(ctx, &raw, `
				EXPLAIN (ANALYZE, BUFFERS, FORMAT JSON)
				EXECUTE orphan_reconcile('REFRESH_SERIES_METADATA', 'series-metadata:', 'PENDING', 100, 'CANCELLED')
			`))
			var plans []struct {
				Plan          orphanRefreshExplainNode `json:"Plan"`
				ExecutionTime float64                  `json:"Execution Time"`
			}
			require.NoError(t, json.Unmarshal([]byte(raw), &plans))
			require.Len(t, plans, 1)
			var visit func(orphanRefreshExplainNode)
			visit = func(node orphanRefreshExplainNode) {
				if node.Relation != "" || node.Subplan != "" {
					t.Logf("%s relation=%s index=%s subplan=%s loops=%.0f rows=%.0f", node.Type, node.Relation, node.Index, node.Subplan, node.Loops, node.Rows)
				}
				for _, child := range node.Plans {
					visit(child)
				}
			}
			visit(plans[0].Plan)
			t.Logf("execution_ms=%.3f", plans[0].ExecutionTime)
			var pending int
			require.NoError(t, tx.GetContext(ctx, &pending, `SELECT count(*) FROM task WHERE status = 'PENDING'`))
			require.Equal(t, 5000, pending)
		})
	}
}
