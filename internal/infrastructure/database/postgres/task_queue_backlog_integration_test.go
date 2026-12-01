package postgres

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
	"github.com/stretchr/testify/require"
)

type queueExplainNode struct {
	IndexName string             `json:"Index Name"`
	IndexCond string             `json:"Index Cond"`
	Loops     float64            `json:"Actual Loops"`
	Plans     []queueExplainNode `json:"Plans"`
}

func queueExplainIndexes(t *testing.T, tx *database.Tx, query string) map[string]queueExplainNode {
	t.Helper()
	var raw string
	require.NoError(t, tx.GetContext(context.Background(), &raw, "EXPLAIN (ANALYZE, BUFFERS, FORMAT JSON) "+query))
	var result []struct {
		Plan queueExplainNode `json:"Plan"`
	}
	require.NoError(t, json.Unmarshal([]byte(raw), &result))
	require.Len(t, result, 1)
	indexes := make(map[string]queueExplainNode)
	var visit func(queueExplainNode)
	visit = func(node queueExplainNode) {
		if node.IndexName != "" {
			if _, exists := indexes[node.IndexName]; !exists {
				indexes[node.IndexName] = node
			}
		}
		for _, child := range node.Plans {
			visit(child)
		}
	}
	visit(result[0].Plan)
	t.Logf("EXPLAIN indexes: %+v", indexes)
	return indexes
}

func TestTaskQueueBacklog_CustomAndGenericPlansUseQueueIndexes(t *testing.T) {
	db, _ := setupRefreshIntentFixture(t)
	ctx := context.Background()
	_, err := db.ExecContext(ctx, `
		INSERT INTO series (id, library_id, name)
		SELECT 'plan-series-' || n, 'refresh-library', 'Plan ' || n FROM generate_series(1, 2000) AS n
	`)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `
		UPDATE series_metadata_refresh_intent
		SET next_attempt_at = now() - interval '1 second' * (1 + abs(hashtext(series_id)::bigint) % 20000)
	`)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `
		INSERT INTO task (id, type, unique_id, status, priority, data, created_at)
		SELECT 'plan-task-' || n, 'REFRESH_SERIES_METADATA', 'series-metadata:plan-series-' || n,
			'PENDING', 10, convert_to(jsonb_build_object('seriesId', 'plan-series-' || n)::text, 'UTF8'), now()
		FROM generate_series(1, 1999) AS n
	`)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `
		INSERT INTO task (id, type, status, data, created_at)
		SELECT 'plan-history-' || n,
			(ARRAY['HASH_BOOK', 'REFRESH_BOOK_METADATA', 'SCAN_LIBRARY', 'SCAN_SERIES', 'DELETE_BOOK', 'DELETE_SERIES', 'CONVERT_BOOK', 'UPGRADE_INDEX'])[1 + n % 8],
			(ARRAY['COMPLETED', 'FAILED', 'CANCELLED'])[1 + n % 3], convert_to('{}', 'UTF8'), now()
		FROM generate_series(1, 20000) AS n
	`)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `ANALYZE task, series_metadata_refresh_intent`)
	require.NoError(t, err)

	for _, mode := range []string{"force_custom_plan", "force_generic_plan"} {
		t.Run(mode, func(t *testing.T) {
			tx, err := db.BeginTxx(ctx, nil)
			require.NoError(t, err)
			defer tx.Rollback()
			_, err = tx.ExecContext(ctx, "SET LOCAL plan_cache_mode = "+mode)
			require.NoError(t, err)
			_, err = tx.ExecContext(ctx, "PREPARE backlog_claim(text, integer, text, text, text, text, text) AS "+claimPendingQuery)
			require.NoError(t, err)
			defer tx.ExecContext(ctx, "DEALLOCATE backlog_claim")
			claim := queueExplainIndexes(t, tx, `EXECUTE backlog_claim('PENDING', 1, 'SCAN_LIBRARY', 'SCAN_SERIES', 'RUNNING', 'REFRESH_SERIES_METADATA', 'series-metadata:')`)
			require.Contains(t, claim, "idx_task_claim_order")
			require.Contains(t, claim, "series_metadata_refresh_intent_pkey")
			require.Greater(t, claim["series_metadata_refresh_intent_pkey"].Loops, float64(0), "exercise the intent lookup rather than skipping all refresh rows")
			require.Contains(t, strings.ToLower(claim["series_metadata_refresh_intent_pkey"].IndexCond), "substring")
			if mode == "force_generic_plan" {
				require.Contains(t, claim["idx_task_claim_order"].IndexCond, "$1")
			}
			_, err = tx.ExecContext(ctx, "PREPARE backlog_reconcile(text, text, text, text, integer) AS "+missingSeriesRefreshTasksQuery)
			require.NoError(t, err)
			defer tx.ExecContext(ctx, "DEALLOCATE backlog_reconcile")
			reconcile := queueExplainIndexes(t, tx, `EXECUTE backlog_reconcile('REFRESH_SERIES_METADATA', 'PENDING', 'RUNNING', 'series-metadata:', 100)`)
			require.Contains(t, reconcile, "series_refresh_due_idx")
			require.Contains(t, reconcile["series_refresh_due_idx"].IndexCond, "statement_timestamp()")
			if mode == "force_generic_plan" {
				require.Contains(t, reconcile, "idx_task_type_status_unique_id")
				require.Contains(t, reconcile["idx_task_type_status_unique_id"].IndexCond, "$1")
			} else {
				_, full := reconcile["idx_task_type_status_unique_id"]
				_, partial := reconcile["task_active_series_refresh_unique_id_idx"]
				require.True(t, full || partial, "custom plans may also use the existing refresh-only unique index")
			}
		})
	}
}

func TestTaskQueueBacklog_ReconcileIgnoresNullAndUnrelatedKeys(t *testing.T) {
	db, intents := setupRefreshIntentFixture(t)
	ctx := context.Background()
	forceSeriesRefreshDue(t, db, "refresh-series-a")
	forceSeriesRefreshDue(t, db, "refresh-series-b")
	// Verify NOT IN remains correct on a nullable legacy schema as well.
	_, err := db.ExecContext(ctx, `ALTER TABLE task ALTER COLUMN unique_id DROP NOT NULL`)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, cleanupErr := db.ExecContext(ctx, `DELETE FROM task WHERE unique_id IS NULL`)
		require.NoError(t, cleanupErr)
		_, cleanupErr = db.ExecContext(ctx, `ALTER TABLE task ALTER COLUMN unique_id SET NOT NULL`)
		require.NoError(t, cleanupErr)
	})
	_, err = db.ExecContext(ctx, `
		INSERT INTO task (id, type, unique_id, status, data, created_at)
		VALUES ('null-key', 'REFRESH_SERIES_METADATA', NULL, 'PENDING', $1, now()),
		       ('blank-key', 'REFRESH_SERIES_METADATA', '', 'PENDING', $1, now()),
		       ('wrong-type', 'HASH_BOOK', 'series-metadata:refresh-series-a', 'PENDING', $1, now()),
		       ('completed', 'REFRESH_SERIES_METADATA', 'series-metadata:refresh-series-a', 'COMPLETED', $1, now()),
		       ('failed', 'REFRESH_SERIES_METADATA', 'series-metadata:refresh-series-a', 'FAILED', $1, now()),
		       ('running', 'REFRESH_SERIES_METADATA', 'series-metadata:refresh-series-b', 'RUNNING', $2, now())
	`, model.JsonMap{"seriesId": "refresh-series-a"}, model.JsonMap{"seriesId": "refresh-series-b"})
	require.NoError(t, err)
	created, err := intents.EnsurePendingTasks(ctx, 10)
	require.NoError(t, err)
	require.EqualValues(t, 1, created)
	var count int
	require.NoError(t, db.GetContext(ctx, &count, `SELECT count(*) FROM task WHERE type = 'REFRESH_SERIES_METADATA' AND unique_id = 'series-metadata:refresh-series-a' AND status = 'PENDING'`))
	require.Equal(t, 1, count)
	created, err = intents.EnsurePendingTasks(ctx, 10)
	require.NoError(t, err)
	require.Zero(t, created)
}

func TestTaskQueueBacklog_ClaimOrderingAndManagedKeyValidation(t *testing.T) {
	db, intents := setupRefreshIntentFixture(t)
	ctx := context.Background()
	forceSeriesRefreshDue(t, db, "refresh-series-a")
	_, err := db.ExecContext(ctx, `UPDATE series_metadata_refresh_intent SET next_attempt_at = now() + interval '1 hour' WHERE series_id = 'refresh-series-b'`)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `
		INSERT INTO task (id, type, unique_id, status, priority, data, created_at)
		VALUES ('valid', 'REFRESH_SERIES_METADATA', 'series-metadata:refresh-series-a', 'PENDING', 1, $1, now()),
		       ('bad-prefix', 'REFRESH_SERIES_METADATA', 'invalid-prefix::refresh-series-a', 'PENDING', 20, $1, now()),
		       ('missing-series', 'REFRESH_SERIES_METADATA', 'series-metadata:unknown', 'PENDING', 20, $1, now()),
		       ('empty-key', 'REFRESH_SERIES_METADATA', '', 'PENDING', 20, $1, now()),
		       ('future', 'REFRESH_SERIES_METADATA', 'series-metadata:refresh-series-b', 'PENDING', 20, $2, now())
	`, model.JsonMap{"seriesId": "refresh-series-a"}, model.JsonMap{"seriesId": "refresh-series-b"})
	require.NoError(t, err)
	repo := NewTaskRepository(db)
	high := pendingAnalysis("high", 10)
	high.ID = "high"
	lowOld := pendingAnalysis("low-old", 1)
	lowOld.ID, lowOld.CreatedAt = "low-old", time.Now().Add(-time.Hour)
	require.NoError(t, repo.CreateBatch(ctx, []*model.Task{lowOld, high}))
	claimed, err := repo.ClaimPending(ctx, "claim-owner", 20)
	require.NoError(t, err)
	require.Len(t, claimed, 3)
	require.Equal(t, []string{"high", "low-old", "valid"}, []string{claimed[0].ID, claimed[1].ID, claimed[2].ID})
	pending, err := repo.FindByStatus(ctx, model.TaskStatusPending)
	require.NoError(t, err)
	require.Len(t, pending, 4)

	// A task can disappear during queue cleanup; the durable intent repairs it.
	_, err = db.ExecContext(ctx, `DELETE FROM task WHERE id = 'valid'`)
	require.NoError(t, err)
	generation := refreshGeneration(t, intents, "refresh-series-a")
	created, err := intents.EnsurePendingTasks(ctx, 10)
	require.NoError(t, err)
	require.EqualValues(t, 1, created)
	require.Equal(t, generation, refreshGeneration(t, intents, "refresh-series-a"))
	created, err = intents.EnsurePendingTasks(ctx, 10)
	require.NoError(t, err)
	require.Zero(t, created)
	_, err = db.ExecContext(ctx, `UPDATE series_metadata_refresh_intent SET applied_generation = desired_generation WHERE series_id = 'refresh-series-a'`)
	require.NoError(t, err)
	created, err = intents.EnsurePendingTasks(ctx, 10)
	require.NoError(t, err)
	require.Zero(t, created)
	var status string
	require.NoError(t, db.GetContext(ctx, &status, `SELECT status FROM task WHERE unique_id = 'series-metadata:refresh-series-a'`))
	require.Equal(t, "COMPLETED", status)
}
