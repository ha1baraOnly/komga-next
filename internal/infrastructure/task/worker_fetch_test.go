package task

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/stretchr/testify/require"
)

func awaitClaim(t *testing.T, claims <-chan struct{}) {
	t.Helper()
	select {
	case <-claims:
	case <-time.After(time.Second):
		t.Fatal("claim did not start")
	}
}

func TestPoolFetchesOnStartWithoutWaitingForIdlePoll(t *testing.T) {
	repo := newLeaseRepoStub(&model.Task{ID: "startup"})
	started := make(chan string, 1)
	p := NewPool(1, time.Hour, repo, TaskHandlerFunc(func(_ context.Context, task *model.Task) error {
		started <- task.ID
		return nil
	}))
	t.Cleanup(func() { require.NoError(t, stopPool(t, p)) })
	p.Start(context.Background())

	require.Equal(t, "startup", awaitTask(t, started))
}

func TestPoolFetchesWhenAttemptFreesSlot(t *testing.T) {
	for _, test := range []struct {
		name          string
		handlerErr    error
		panicHandler  bool
		loseHeartbeat bool
		heartbeatErr  bool
		finished      model.TaskStatus
		releases      int
	}{
		{name: "completed", finished: model.TaskStatusCompleted},
		{name: "failed", handlerErr: errors.New("handler failed"), finished: model.TaskStatusFailed},
		{name: "panic", panicHandler: true, finished: model.TaskStatusFailed},
		{name: "lost lease", loseHeartbeat: true},
		{name: "heartbeat error", heartbeatErr: true, releases: 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			repo := newLeaseRepoStub(&model.Task{ID: "first"}, &model.Task{ID: "next"})
			repo.loseHeartbeat, repo.heartbeatErr = test.loseHeartbeat, test.heartbeatErr
			started := make(chan string, 2)
			finishFirst, finishNext := make(chan struct{}), make(chan struct{})
			p := NewPool(1, time.Hour, repo, TaskHandlerFunc(func(ctx context.Context, task *model.Task) error {
				started <- task.ID
				if task.ID == "next" {
					<-finishNext
					return nil
				}
				if test.loseHeartbeat || test.heartbeatErr {
					<-ctx.Done()
					return ctx.Err()
				}
				select {
				case <-finishFirst:
				case <-ctx.Done():
					return ctx.Err()
				}
				if test.panicHandler {
					panic("handler panicked")
				}
				return test.handlerErr
			}), WithHeartbeatInterval(time.Hour))
			t.Cleanup(func() {
				p.BeginDrain()
				close(finishNext)
				require.NoError(t, stopPool(t, p))
			})
			p.Start(context.Background())
			// Seed the first attempt so this regression isolates completion from startup.
			p.fetchOnce(context.Background())
			require.Equal(t, "first", awaitTask(t, started))
			if test.loseHeartbeat || test.heartbeatErr {
				p.heartbeat(context.Background())
			} else {
				close(finishFirst)
			}

			require.Equal(t, "next", awaitTask(t, started))
			require.Equal(t, 1, p.RunningCount())
			repo.mu.Lock()
			defer repo.mu.Unlock()
			require.Equal(t, 2, repo.claims)
			require.Equal(t, test.finished, repo.finished["first"])
			require.Equal(t, test.releases, repo.releases)
		})
	}
}

func TestPoolResizeIncreaseFetchesWithoutWaitingForIdlePoll(t *testing.T) {
	repo := newLeaseRepoStub(&model.Task{ID: "first"}, &model.Task{ID: "second"}, &model.Task{ID: "pending"})
	started, finish := make(chan string, 3), make(chan struct{})
	p := NewPool(1, time.Hour, repo, TaskHandlerFunc(func(_ context.Context, task *model.Task) error {
		started <- task.ID
		<-finish
		return nil
	}))
	t.Cleanup(func() {
		p.BeginDrain()
		close(finish)
		require.NoError(t, stopPool(t, p))
	})
	p.Start(context.Background())
	p.fetchOnce(context.Background())
	require.Equal(t, "first", awaitTask(t, started))

	p.Resize(context.Background(), 2)

	require.Equal(t, "second", awaitTask(t, started))
	require.Equal(t, 2, p.RunningCount())
	repo.mu.Lock()
	defer repo.mu.Unlock()
	require.Equal(t, 2, repo.claims)
	require.Len(t, repo.pending, 1)
}

func TestPoolIdleAndClaimErrorsDoNotBusyPoll(t *testing.T) {
	for _, claimErr := range []error{nil, errors.New("claim unavailable")} {
		t.Run(claimResultName(claimErr), func(t *testing.T) {
			repo := newLeaseRepoStub()
			repo.claimEntered, repo.claimErr = make(chan struct{}, 2), claimErr
			p := NewPool(1, time.Hour, repo, TaskHandlerFunc(func(context.Context, *model.Task) error {
				t.Error("empty queue dispatched a task")
				return nil
			}))
			t.Cleanup(func() { require.NoError(t, stopPool(t, p)) })
			p.Start(context.Background())
			awaitClaim(t, repo.claimEntered)

			select {
			case <-repo.claimEntered:
				t.Fatal("empty or failed claim retried before the idle poll")
			case <-time.After(50 * time.Millisecond):
			}
		})
	}
}

func TestPoolIdleAndClaimErrorsKeepPolling(t *testing.T) {
	for _, claimErr := range []error{nil, errors.New("claim unavailable")} {
		t.Run(claimResultName(claimErr), func(t *testing.T) {
			repo := newLeaseRepoStub()
			repo.claimEntered, repo.claimErr = make(chan struct{}, 2), claimErr
			p := NewPool(1, 20*time.Millisecond, repo, TaskHandlerFunc(func(context.Context, *model.Task) error { return nil }))
			t.Cleanup(func() { require.NoError(t, stopPool(t, p)) })
			p.Start(context.Background())

			awaitClaim(t, repo.claimEntered)
			awaitClaim(t, repo.claimEntered)
		})
	}
}

func claimResultName(err error) string {
	if err != nil {
		return "error"
	}
	return "empty"
}

func TestPoolQueuedFetchWakeupsCannotCrossDrainGate(t *testing.T) {
	repo := newLeaseRepoStub(&model.Task{ID: "first"}, &model.Task{ID: "second"}, &model.Task{ID: "pending"})
	repo.claimEntered, repo.claimGate = make(chan struct{}, 2), make(chan struct{})
	started := make(chan string, 3)
	p := NewPool(2, time.Hour, repo, TaskHandlerFunc(func(_ context.Context, task *model.Task) error {
		started <- task.ID
		return nil
	}))
	var openClaim sync.Once
	t.Cleanup(func() {
		p.BeginDrain()
		openClaim.Do(func() { close(repo.claimGate) })
		require.NoError(t, stopPool(t, p))
	})
	p.Start(context.Background())
	awaitClaim(t, repo.claimEntered)
	for i := 0; i < 20; i++ {
		p.Resize(context.Background(), 3)
		p.Resize(context.Background(), 2)
	}
	p.BeginDrain()
	openClaim.Do(func() { close(repo.claimGate) })

	require.NoError(t, stopPool(t, p))
	select {
	case id := <-started:
		t.Fatalf("task %s started after drain admission closed", id)
	default:
	}
	repo.mu.Lock()
	defer repo.mu.Unlock()
	require.Equal(t, 1, repo.claims)
	require.Equal(t, 2, repo.releases)
	require.Empty(t, repo.running)
	require.Len(t, repo.pending, 1)
}
