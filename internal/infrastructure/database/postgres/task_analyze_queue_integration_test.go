package postgres

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
	"github.com/stretchr/testify/require"
)

func pendingAnalysis(bookID string, priority int) *model.Task {
	return &model.Task{
		Type: model.TaskTypeAnalyzeBook, Status: model.TaskStatusPending,
		Priority: priority, Data: model.JsonMap{"bookId": bookID},
	}
}

func TestTaskAnalyzeQueue_RepeatedBatchAndConcurrentEnqueue(t *testing.T) {
	env := setupPostgresTestEnv(t)
	truncateTables(t, env.DB, "task")
	ctx := context.Background()
	otherDB, err := database.NewDB(env.Cfg.DSN())
	require.NoError(t, err)
	t.Cleanup(func() { _ = otherDB.Close() })
	first, second := NewTaskRepository(env.DB), NewTaskRepository(otherDB)
	original := pendingAnalysis("book-a", 1)
	require.NoError(t, first.Create(ctx, original))

	const writers = 12
	start := make(chan struct{})
	errors := make([]error, writers)
	tasks := make([]*model.Task, writers)
	var wg sync.WaitGroup
	for i := range writers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			tasks[i] = pendingAnalysis("book-a", i+2)
			if i%2 == 0 {
				errors[i] = first.Create(ctx, tasks[i])
			} else {
				duplicate := pendingAnalysis("book-a", 1)
				errors[i] = second.CreateBatch(ctx, []*model.Task{tasks[i], duplicate, pendingAnalysis("book-b", 1)})
				if errors[i] == nil && duplicate.ID != tasks[i].ID {
					errors[i] = context.Canceled
				}
			}
		}()
	}
	close(start)
	wg.Wait()
	for i := range writers {
		require.NoError(t, errors[i], "writer %d", i)
		require.Equal(t, original.ID, tasks[i].ID)
	}
	pending, err := first.FindByStatus(ctx, model.TaskStatusPending)
	require.NoError(t, err)
	require.Len(t, pending, 2, "different books retain independent work")
	persisted, err := first.FindByID(ctx, original.ID)
	require.NoError(t, err)
	require.Equal(t, writers+1, persisted.Priority)
	require.Equal(t, "analyze-book:book-a", persisted.UniqueID)
}

func TestTaskAnalyzeQueue_SpecialAndInvalidRequestsStaySeparate(t *testing.T) {
	db := setupPostgresTestDB(t)
	truncateTables(t, db, "task")
	repo := NewTaskRepository(db)
	ctx := context.Background()
	cases := []struct {
		name string
		data model.JsonMap
		key  string
	}{
		{"missing", model.JsonMap{}, ""},
		{"library", model.JsonMap{"libraryId": "library-a"}, ""},
		{"empty", model.JsonMap{"bookId": ""}, ""},
		{"whitespace", model.JsonMap{"bookId": " \t"}, ""},
		{"number", model.JsonMap{"bookId": 123}, ""},
		{"extra semantics", model.JsonMap{"bookId": "book-a", "force": true}, ""},
		{"custom key", model.JsonMap{"bookId": "book-a"}, "special-analysis"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			first := &model.Task{Type: model.TaskTypeAnalyzeBook, Status: model.TaskStatusPending, Data: tc.data, UniqueID: tc.key}
			second := &model.Task{Type: model.TaskTypeAnalyzeBook, Status: model.TaskStatusPending, Data: tc.data, UniqueID: tc.key}
			require.NoError(t, repo.CreateBatch(ctx, []*model.Task{first, second}))
			require.NotEqual(t, first.ID, second.ID)
		})
	}
	standard := pendingAnalysis("book-a", 1)
	otherType := pendingAnalysis("book-a", 1)
	otherType.Type = model.TaskTypeHashBook
	require.NoError(t, repo.CreateBatch(ctx, []*model.Task{standard, otherType}))
	require.NotEqual(t, standard.ID, otherType.ID)
}

func TestTaskAnalyzeQueue_TrailingPendingSurvivesLifecycle(t *testing.T) {
	for _, outcome := range []string{"completed", "failed", "release", "recover"} {
		t.Run(outcome, func(t *testing.T) {
			db := setupPostgresTestDB(t)
			truncateTables(t, db, "task")
			repo := NewTaskRepository(db)
			ctx := context.Background()
			first := pendingAnalysis("book-a", 1)
			require.NoError(t, repo.Create(ctx, first))
			claimed, err := repo.ClaimPending(ctx, "owner-a", 1)
			require.NoError(t, err)
			require.Len(t, claimed, 1)
			lease := claimed[0].Lease()
			tail := pendingAnalysis("book-a", 10)
			duplicate := pendingAnalysis("book-a", 2)
			require.NoError(t, repo.CreateBatch(ctx, []*model.Task{tail, duplicate}))
			require.NotEqual(t, first.ID, tail.ID, "a running attempt cannot absorb a changed file's request")
			require.Equal(t, tail.ID, duplicate.ID)
			running, err := repo.FindByID(ctx, first.ID)
			require.NoError(t, err)
			require.Equal(t, lease, running.Lease())
			require.Equal(t, model.TaskStatusRunning, running.Status)

			switch outcome {
			case "completed", "failed":
				status := model.TaskStatusCompleted
				if outcome == "failed" {
					status = model.TaskStatusFailed
				}
				matched, finishErr := repo.FinishLeased(ctx, lease, status, "finished")
				require.NoError(t, finishErr)
				require.True(t, matched)
			case "release":
				matched, releaseErr := repo.ReleaseLeased(ctx, lease)
				require.NoError(t, releaseErr)
				require.True(t, matched)
			case "recover":
				_, err = db.ExecContext(ctx, `UPDATE task SET last_heartbeat = now() - interval '1 hour' WHERE id = $1`, first.ID)
				require.NoError(t, err)
				recovered, recoverErr := repo.RecoverStale(ctx, time.Minute)
				require.NoError(t, recoverErr)
				require.EqualValues(t, 1, recovered)
			}
			pending, err := repo.FindByStatus(ctx, model.TaskStatusPending)
			require.NoError(t, err)
			require.Len(t, pending, 1)
			require.Equal(t, 10, pending[0].Priority)
			next, err := repo.ClaimPending(ctx, "owner-b", 1)
			require.NoError(t, err)
			require.Len(t, next, 1)
			matched, err := repo.ReleaseLeased(ctx, lease)
			require.NoError(t, err)
			require.False(t, matched, "old leases cannot modify the remaining work")
			matched, err = repo.FinishLeased(ctx, next[0].Lease(), model.TaskStatusCompleted, "")
			require.NoError(t, err)
			require.True(t, matched)
			fresh := pendingAnalysis("book-a", 1)
			require.NoError(t, repo.Create(ctx, fresh))
			require.NotEqual(t, pending[0].ID, fresh.ID, "terminal history must not prevent future analysis")
		})
	}
}

func TestTaskAnalyzeQueue_CanonicalKeyCollisionPreservesVariants(t *testing.T) {
	for _, outcome := range []string{"release", "recover"} {
		t.Run(outcome, func(t *testing.T) {
			db := setupPostgresTestDB(t)
			truncateTables(t, db, "task")
			ctx := context.Background()
			repo := NewTaskRepository(db)
			variant := &model.Task{Type: model.TaskTypeAnalyzeBook, Status: model.TaskStatusPending,
				UniqueID: "analyze-book:book-a", Data: model.JsonMap{"bookId": "book-a", "force": true}}
			require.NoError(t, repo.Create(ctx, variant))
			_, err := db.ExecContext(ctx, `
				INSERT INTO task (id, type, unique_id, status, priority, data, created_at)
				VALUES ('malformed-canonical', 'ANALYZE_BOOK', 'analyze-book:book-a', 'PENDING', -1, $1, now())
			`, []byte("invalid JSON"))
			require.NoError(t, err)
			var variantsBefore []string
			require.NoError(t, db.SelectContext(ctx, &variantsBefore, `
				SELECT row_to_json(task)::text FROM task WHERE id IN ($1, 'malformed-canonical') ORDER BY id
			`, variant.ID))
			first := pendingAnalysis("book-a", 10)
			require.NoError(t, repo.Create(ctx, first))
			require.NotEqual(t, variant.ID, first.ID)
			claimed, err := repo.ClaimPending(ctx, "owner", 1)
			require.NoError(t, err)
			require.Len(t, claimed, 1)
			require.Equal(t, first.ID, claimed[0].ID)
			tail := pendingAnalysis("book-a", 20)
			require.NoError(t, repo.Create(ctx, tail))
			if outcome == "release" {
				matched, releaseErr := repo.ReleaseLeased(ctx, claimed[0].Lease())
				require.NoError(t, releaseErr)
				require.True(t, matched)
			} else {
				_, err = db.ExecContext(ctx, `UPDATE task SET last_heartbeat = now() - interval '1 hour' WHERE id = $1`, first.ID)
				require.NoError(t, err)
				recovered, recoverErr := repo.RecoverStale(ctx, time.Minute)
				require.NoError(t, recoverErr)
				require.EqualValues(t, 1, recovered)
			}
			var variantsAfter []string
			require.NoError(t, db.SelectContext(ctx, &variantsAfter, `
				SELECT row_to_json(task)::text FROM task WHERE id IN ($1, 'malformed-canonical') ORDER BY id
			`, variant.ID))
			require.Equal(t, variantsBefore, variantsAfter, "special and invalid payloads must remain byte-for-byte unchanged")
			cancelledTail, err := repo.FindByID(ctx, tail.ID)
			require.NoError(t, err)
			require.Equal(t, model.TaskStatusCancelled, cancelledTail.Status)
			current, err := repo.FindByID(ctx, first.ID)
			require.NoError(t, err)
			require.Equal(t, 20, current.Priority)
			require.Equal(t, model.TaskStatusPending, current.Status)
			require.Equal(t, claimed[0].LeaseGeneration, current.LeaseGeneration)
			require.Empty(t, current.OwnerID)
			require.Nil(t, current.LastHeartbeat)
			require.Nil(t, current.StartedAt)
		})
	}
}
