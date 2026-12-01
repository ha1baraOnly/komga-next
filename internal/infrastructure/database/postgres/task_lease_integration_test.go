package postgres

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	dbinfra "github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
	taskruntime "github.com/ha1baraOnly/komga-next/internal/infrastructure/task"
	"github.com/stretchr/testify/require"
)

func TestTaskLease_TwoPoolsReclaimCancelsOldHandler(t *testing.T) {
	env := setupPostgresTestEnv(t)
	truncateTables(t, env.DB, dbinfra.TableTask)
	otherDB, err := dbinfra.NewDB(env.Cfg.DSN())
	require.NoError(t, err)
	t.Cleanup(func() { _ = otherDB.Close() })
	first := NewTaskRepository(env.DB)
	second := NewTaskRepository(otherDB)
	ctx := context.Background()
	task := &model.Task{ID: "two-pools", Type: model.TaskTypeAnalyzeBook, Status: model.TaskStatusPending, Data: model.JsonMap{"bookId": "b"}}
	require.NoError(t, first.Create(ctx, task))

	firstStarted := make(chan model.TaskLease, 1)
	firstCancelled := make(chan struct{}, 1)
	firstPool := taskruntime.NewPool(1, 5*time.Millisecond, first,
		taskruntime.TaskHandlerFunc(func(ctx context.Context, task *model.Task) error {
			firstStarted <- task.Lease()
			<-ctx.Done()
			firstCancelled <- struct{}{}
			return ctx.Err()
		}),
		taskruntime.WithHeartbeatInterval(500*time.Millisecond),
		taskruntime.WithRecoveryInterval(time.Hour),
	)
	secondStarted := make(chan model.TaskLease, 1)
	releaseSecond := make(chan struct{})
	var releaseOnce sync.Once
	secondPool := taskruntime.NewPool(1, 5*time.Millisecond, second,
		taskruntime.TaskHandlerFunc(func(ctx context.Context, task *model.Task) error {
			secondStarted <- task.Lease()
			select {
			case <-releaseSecond:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		}),
		taskruntime.WithHeartbeatInterval(10*time.Millisecond),
		taskruntime.WithRecoveryInterval(5*time.Millisecond),
		taskruntime.WithStaleTimeout(time.Minute),
	)
	firstPool.Start(ctx)
	t.Cleanup(func() {
		releaseOnce.Do(func() { close(releaseSecond) })
		stopCtx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = firstPool.Stop(stopCtx)
		_ = secondPool.Stop(stopCtx)
	})

	var oldLease model.TaskLease
	select {
	case oldLease = <-firstStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("first pool did not start task")
	}
	_, err = env.DB.ExecContext(ctx, `UPDATE task SET last_heartbeat = NOW() - INTERVAL '1 hour' WHERE id = $1`, task.ID)
	require.NoError(t, err)
	secondPool.Start(ctx)
	var newLease model.TaskLease
	select {
	case newLease = <-secondStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("second pool did not reclaim task")
	}
	require.Greater(t, newLease.Generation, oldLease.Generation)
	select {
	case <-firstCancelled:
	case <-time.After(2 * time.Second):
		t.Fatal("old handler did not receive lost-lease cancellation")
	}
	matched, err := first.HeartbeatLeases(ctx, []model.TaskLease{oldLease})
	require.NoError(t, err)
	require.Empty(t, matched)
	finished, err := first.FinishLeased(ctx, oldLease, model.TaskStatusFailed, "stale")
	require.NoError(t, err)
	require.False(t, finished)
	released, err := first.ReleaseLeased(ctx, oldLease)
	require.NoError(t, err)
	require.False(t, released)
	current, err := second.FindByID(ctx, task.ID)
	require.NoError(t, err)
	require.Equal(t, model.TaskStatusRunning, current.Status)
	require.Equal(t, newLease.OwnerID, current.OwnerID)
	require.Equal(t, newLease.Generation, current.LeaseGeneration)
	releaseOnce.Do(func() { close(releaseSecond) })
	require.Eventually(t, func() bool {
		current, findErr := second.FindByID(ctx, task.ID)
		return findErr == nil && current != nil && current.Status == model.TaskStatusCompleted
	}, time.Second, 10*time.Millisecond)
}

func TestTaskLease_IndependentPoolsFenceOldAttempt(t *testing.T) {
	env := setupPostgresTestEnv(t)
	truncateTables(t, env.DB, dbinfra.TableTask)
	otherDB, err := dbinfra.NewDB(env.Cfg.DSN())
	require.NoError(t, err)
	defer otherDB.Close()
	first := NewTaskRepository(env.DB)
	second := NewTaskRepository(otherDB)
	ctx := context.Background()
	task := &model.Task{ID: "lease-cross-pool", Type: model.TaskTypeAnalyzeBook, Priority: 4, Status: model.TaskStatusPending, Data: model.JsonMap{"bookId": "b"}}
	require.NoError(t, first.Create(ctx, task))
	claimed, err := first.ClaimPending(ctx, "owner-A", 1)
	require.NoError(t, err)
	require.Len(t, claimed, 1)
	old := claimed[0].Lease()
	require.EqualValues(t, 1, old.Generation)
	_, err = env.DB.ExecContext(ctx, `UPDATE task SET last_heartbeat = NOW() - INTERVAL '1 hour' WHERE id = $1`, task.ID)
	require.NoError(t, err)
	recovered, err := second.RecoverStale(ctx, 10*time.Minute)
	require.NoError(t, err)
	require.EqualValues(t, 1, recovered)
	newTasks, err := second.ClaimPending(ctx, "owner-B", 1)
	require.NoError(t, err)
	require.Len(t, newTasks, 1)
	newLease := newTasks[0].Lease()
	require.Greater(t, newLease.Generation, old.Generation)
	matched, err := first.HeartbeatLeases(ctx, []model.TaskLease{old})
	require.NoError(t, err)
	require.Empty(t, matched)
	finished, err := first.FinishLeased(ctx, old, model.TaskStatusFailed, "old")
	require.NoError(t, err)
	require.False(t, finished)
	released, err := first.ReleaseLeased(ctx, old)
	require.NoError(t, err)
	require.False(t, released)
	current, err := second.FindByID(ctx, task.ID)
	require.NoError(t, err)
	require.Equal(t, model.TaskStatusRunning, current.Status)
	require.Equal(t, newLease.OwnerID, current.OwnerID)
	require.Equal(t, newLease.Generation, current.LeaseGeneration)
	require.NotEqual(t, "old", current.Message)
	matched, err = second.HeartbeatLeases(ctx, []model.TaskLease{newLease})
	require.NoError(t, err)
	require.Equal(t, []model.TaskLease{newLease}, matched)
	released, err = second.ReleaseLeased(ctx, newLease)
	require.NoError(t, err)
	require.True(t, released)

	// Reuse the same owner to prove owner ID alone is insufficient.
	sameOwner, err := first.ClaimPending(ctx, "owner-A", 1)
	require.NoError(t, err)
	require.Len(t, sameOwner, 1)
	require.Greater(t, sameOwner[0].LeaseGeneration, newLease.Generation)
	matched, err = first.HeartbeatLeases(ctx, []model.TaskLease{old})
	require.NoError(t, err)
	require.Empty(t, matched)
	released, err = first.ReleaseLeased(ctx, old)
	require.NoError(t, err)
	require.False(t, released)
	finished, err = first.FinishLeased(ctx, old, model.TaskStatusCompleted, "stale")
	require.NoError(t, err)
	require.False(t, finished)
	finished, err = first.FinishLeased(ctx, sameOwner[0].Lease(), model.TaskStatusCompleted, "new")
	require.NoError(t, err)
	require.True(t, finished)
	current, err = first.FindByID(ctx, task.ID)
	require.NoError(t, err)
	require.Equal(t, "new", current.Message)
}

func TestTaskLease_CancelAndClaimHaveOneWinner(t *testing.T) {
	db := setupPostgresTestDB(t)
	truncateTables(t, db, dbinfra.TableTask)
	ctx := context.Background()
	repo := NewTaskRepository(db)
	task := &model.Task{ID: "cancel-race", Type: model.TaskTypeAnalyzeBook, Status: model.TaskStatusPending, Data: model.JsonMap{"bookId": "b"}}
	require.NoError(t, repo.Create(ctx, task))
	start := make(chan struct{})
	var wg sync.WaitGroup
	var claimed []*model.Task
	var claimErr, cancelErr error
	var cancelled bool
	wg.Add(2)
	go func() { defer wg.Done(); <-start; claimed, claimErr = repo.ClaimPending(ctx, "race-owner", 1) }()
	go func() { defer wg.Done(); <-start; cancelled, cancelErr = repo.CancelPending(ctx, task.ID) }()
	close(start)
	wg.Wait()
	require.NoError(t, claimErr)
	require.NoError(t, cancelErr)
	require.NotEqual(t, cancelled, len(claimed) == 1)
	current, err := repo.FindByID(ctx, task.ID)
	require.NoError(t, err)
	if cancelled {
		require.Equal(t, model.TaskStatusCancelled, current.Status)
	} else {
		require.Equal(t, model.TaskStatusRunning, current.Status)
	}
}

func TestTaskLease_ZeroLimitNeverTouchesDatabase(t *testing.T) {
	repo := &TaskRepositoryImpl{}
	tasks, err := repo.ClaimPending(context.Background(), "owner", 0)
	require.NoError(t, err)
	require.Empty(t, tasks)
}

func TestTaskLease_InvalidStaleTimeoutNeverTouchesDatabase(t *testing.T) {
	repo := &TaskRepositoryImpl{}
	for _, timeout := range []time.Duration{-time.Second, 0, time.Nanosecond} {
		count, err := repo.RecoverStale(context.Background(), timeout)
		require.Error(t, err)
		require.Zero(t, count)
	}
}
