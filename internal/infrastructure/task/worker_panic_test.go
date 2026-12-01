package task

import (
	"context"
	"errors"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/stretchr/testify/require"
)

type leaseRepoStub struct {
	repository.TaskRepository
	mu             sync.Mutex
	pending        []*model.Task
	running        map[string]model.TaskLease
	finished       map[string]model.TaskStatus
	finishMessage  map[string]string
	claims         int
	releases       int
	claimEntered   chan struct{}
	claimGate      chan struct{}
	claimErr       error
	loseHeartbeat  bool
	heartbeatErr   bool
	heartbeatCalls int
}

func newLeaseRepoStub(tasks ...*model.Task) *leaseRepoStub {
	return &leaseRepoStub{pending: tasks, running: make(map[string]model.TaskLease), finished: make(map[string]model.TaskStatus), finishMessage: make(map[string]string)}
}

func (r *leaseRepoStub) ClaimPending(_ context.Context, owner string, limit int) ([]*model.Task, error) {
	if r.claimEntered != nil {
		select {
		case r.claimEntered <- struct{}{}:
		default:
		}
	}
	if r.claimGate != nil {
		<-r.claimGate
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.claims++
	if r.claimErr != nil {
		return nil, r.claimErr
	}
	sort.SliceStable(r.pending, func(i, j int) bool { return r.pending[i].Priority > r.pending[j].Priority })
	if limit > len(r.pending) {
		limit = len(r.pending)
	}
	claimed := append([]*model.Task(nil), r.pending[:limit]...)
	r.pending = r.pending[limit:]
	for _, task := range claimed {
		task.OwnerID, task.Status = owner, model.TaskStatusRunning
		task.LeaseGeneration++
		r.running[task.ID] = task.Lease()
	}
	return claimed, nil
}

func (r *leaseRepoStub) HeartbeatLeases(_ context.Context, leases []model.TaskLease) ([]model.TaskLease, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.heartbeatCalls++
	if r.heartbeatErr {
		return nil, errors.New("heartbeat unavailable")
	}
	if r.loseHeartbeat {
		return nil, nil
	}
	var matched []model.TaskLease
	for _, lease := range leases {
		if r.running[lease.ID] == lease {
			matched = append(matched, lease)
		}
	}
	return matched, nil
}

func (r *leaseRepoStub) FinishLeased(_ context.Context, lease model.TaskLease, status model.TaskStatus, message string) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.running[lease.ID] != lease {
		return false, nil
	}
	delete(r.running, lease.ID)
	r.finished[lease.ID], r.finishMessage[lease.ID] = status, message
	return true, nil
}

func (r *leaseRepoStub) ReleaseLeased(_ context.Context, lease model.TaskLease) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.running[lease.ID] != lease {
		return false, nil
	}
	delete(r.running, lease.ID)
	r.releases++
	return true, nil
}

func (r *leaseRepoStub) RecoverStale(context.Context, time.Duration) (int64, error) { return 0, nil }

func awaitTask(t *testing.T, ch <-chan string) string {
	t.Helper()
	select {
	case id := <-ch:
		return id
	case <-time.After(time.Second):
		t.Fatal("task did not start")
		return ""
	}
}

func stopPool(t *testing.T, p *Pool) error {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	return p.Stop(ctx)
}

func TestPoolClaimsOnlyFreeSlotsAndReordersFromDatabase(t *testing.T) {
	repo := newLeaseRepoStub(&model.Task{ID: "low", Priority: 1, Status: model.TaskStatusPending})
	started := make(chan string, 3)
	proceed := make(chan struct{}, 3)
	p := NewPool(1, 5*time.Millisecond, repo, TaskHandlerFunc(func(_ context.Context, task *model.Task) error {
		started <- task.ID
		<-proceed
		return nil
	}), WithHeartbeatInterval(10*time.Millisecond))
	p.Start(context.Background())
	require.Equal(t, "low", awaitTask(t, started))
	repo.mu.Lock()
	repo.pending = append(repo.pending, &model.Task{ID: "middle", Priority: 2}, &model.Task{ID: "high", Priority: 8})
	claims := repo.claims
	repo.mu.Unlock()
	time.Sleep(30 * time.Millisecond)
	repo.mu.Lock()
	require.Equal(t, claims, repo.claims)
	repo.mu.Unlock()
	proceed <- struct{}{}
	require.Equal(t, "high", awaitTask(t, started))
	proceed <- struct{}{}
	require.Equal(t, "middle", awaitTask(t, started))
	proceed <- struct{}{}
	require.NoError(t, stopPool(t, p))
	require.Equal(t, 0, p.PendingCount())
}

func TestPoolDrainReleasesOnlyAfterHandlerStops(t *testing.T) {
	repo := newLeaseRepoStub(&model.Task{ID: "cancel"})
	started := make(chan string, 1)
	p := NewPool(1, 5*time.Millisecond, repo, TaskHandlerFunc(func(ctx context.Context, task *model.Task) error {
		started <- task.ID
		<-ctx.Done()
		return ctx.Err()
	}))
	p.Start(context.Background())
	awaitTask(t, started)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Millisecond)
	defer cancel()
	require.NoError(t, p.Stop(ctx))
	repo.mu.Lock()
	require.Equal(t, 1, repo.releases)
	require.Empty(t, repo.running)
	repo.mu.Unlock()
}

func TestPoolDrainKeepsHeartbeatUntilShortHandlerFinishes(t *testing.T) {
	repo := newLeaseRepoStub(&model.Task{ID: "short"})
	started := make(chan string, 1)
	finish := make(chan struct{})
	p := NewPool(1, 5*time.Millisecond, repo, TaskHandlerFunc(func(_ context.Context, task *model.Task) error {
		started <- task.ID
		<-finish
		return nil
	}), WithHeartbeatInterval(5*time.Millisecond))
	p.Start(context.Background())
	awaitTask(t, started)
	stopResult := make(chan error, 1)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
		defer cancel()
		stopResult <- p.Stop(ctx)
	}()
	time.Sleep(20 * time.Millisecond)
	close(finish)
	require.NoError(t, <-stopResult)
	repo.mu.Lock()
	require.Greater(t, repo.heartbeatCalls, 0)
	require.Equal(t, model.TaskStatusCompleted, repo.finished["short"])
	require.Equal(t, 0, repo.releases)
	repo.mu.Unlock()
}

func TestPoolTimeoutKeepsUncooperativeAttemptLeased(t *testing.T) {
	repo := newLeaseRepoStub(&model.Task{ID: "slow"})
	started := make(chan string, 1)
	finish := make(chan struct{})
	p := NewPool(1, 5*time.Millisecond, repo, TaskHandlerFunc(func(_ context.Context, task *model.Task) error {
		started <- task.ID
		<-finish
		return nil
	}))
	p.Start(context.Background())
	awaitTask(t, started)
	ctx, cancel := context.WithTimeout(context.Background(), 70*time.Millisecond)
	defer cancel()
	require.Error(t, p.Stop(ctx))
	repo.mu.Lock()
	require.Equal(t, 0, repo.releases)
	require.Len(t, repo.running, 1)
	repo.mu.Unlock()
	close(finish)
}

func TestPoolLostLeaseCancelsHandlerWithoutWriting(t *testing.T) {
	repo := newLeaseRepoStub(&model.Task{ID: "lost"})
	repo.loseHeartbeat = true
	started := make(chan string, 1)
	stopped := make(chan struct{})
	p := NewPool(1, 5*time.Millisecond, repo, TaskHandlerFunc(func(ctx context.Context, task *model.Task) error {
		started <- task.ID
		<-ctx.Done()
		close(stopped)
		return ctx.Err()
	}), WithHeartbeatInterval(10*time.Millisecond))
	p.Start(context.Background())
	awaitTask(t, started)
	select {
	case <-stopped:
	case <-time.After(time.Second):
		t.Fatal("lost lease did not cancel handler")
	}
	require.NoError(t, stopPool(t, p))
	repo.mu.Lock()
	require.Equal(t, 0, repo.releases)
	require.Empty(t, repo.finished)
	repo.mu.Unlock()
}

func TestPoolHeartbeatErrorCancelsThenReleasesStoppedHandler(t *testing.T) {
	repo := newLeaseRepoStub(&model.Task{ID: "unknown"})
	repo.heartbeatErr = true
	started := make(chan string, 1)
	p := NewPool(1, 5*time.Millisecond, repo, TaskHandlerFunc(func(ctx context.Context, task *model.Task) error {
		started <- task.ID
		<-ctx.Done()
		return ctx.Err()
	}), WithHeartbeatInterval(10*time.Millisecond))
	p.Start(context.Background())
	awaitTask(t, started)
	deadline := time.After(time.Second)
	for {
		repo.mu.Lock()
		releases := repo.releases
		repo.mu.Unlock()
		if releases == 1 {
			break
		}
		select {
		case <-deadline:
			t.Fatal("stopped task was not released")
		case <-time.After(time.Millisecond):
		}
	}
	require.NoError(t, stopPool(t, p))
}

func TestPoolPanicFinishesFailedWithFencedAttempt(t *testing.T) {
	repo := newLeaseRepoStub(&model.Task{ID: "panic"})
	p := NewPool(1, 5*time.Millisecond, repo, TaskHandlerFunc(func(context.Context, *model.Task) error { panic("boom") }))
	p.Start(context.Background())
	deadline := time.After(time.Second)
	for {
		repo.mu.Lock()
		status, ok := repo.finished["panic"]
		message := repo.finishMessage["panic"]
		repo.mu.Unlock()
		if ok {
			require.Equal(t, model.TaskStatusFailed, status)
			require.Equal(t, "panic recovered: boom", message)
			break
		}
		select {
		case <-deadline:
			t.Fatal("panic task did not finish")
		case <-time.After(time.Millisecond):
		}
	}
	require.NoError(t, stopPool(t, p))
}

func TestPoolResizeAndStopDuringClaimReleaseUndeliveredLeases(t *testing.T) {
	repo := newLeaseRepoStub(&model.Task{ID: "one"}, &model.Task{ID: "two"})
	repo.claimEntered, repo.claimGate = make(chan struct{}, 1), make(chan struct{})
	started := make(chan string, 2)
	p := NewPool(2, 5*time.Millisecond, repo, TaskHandlerFunc(func(context.Context, *model.Task) error {
		started <- "started"
		return nil
	}))
	p.Start(context.Background())
	select {
	case <-repo.claimEntered:
	case <-time.After(time.Second):
		t.Fatal("claim not entered")
	}
	p.Resize(context.Background(), 1)
	p.BeginDrain()
	close(repo.claimGate)
	require.NoError(t, stopPool(t, p))
	select {
	case <-started:
		t.Fatal("task started after drain gate")
	default:
	}
	repo.mu.Lock()
	require.Equal(t, 2, repo.releases)
	require.Empty(t, repo.running)
	repo.mu.Unlock()
	p.Resize(context.Background(), 8)
	p.mu.Lock()
	require.Equal(t, 1, p.target)
	p.mu.Unlock()
}

func TestPoolShrinkDuringClaimDoesNotOverbookExecution(t *testing.T) {
	repo := newLeaseRepoStub(&model.Task{ID: "one"}, &model.Task{ID: "two"})
	repo.claimEntered, repo.claimGate = make(chan struct{}, 1), make(chan struct{})
	started := make(chan string, 2)
	finish := make(chan struct{})
	p := NewPool(2, 5*time.Millisecond, repo, TaskHandlerFunc(func(_ context.Context, task *model.Task) error {
		started <- task.ID
		<-finish
		return nil
	}))
	p.Start(context.Background())
	select {
	case <-repo.claimEntered:
	case <-time.After(time.Second):
		t.Fatal("claim not entered")
	}
	p.Resize(context.Background(), 1)
	close(repo.claimGate)
	awaitTask(t, started)
	deadline := time.After(time.Second)
	for {
		repo.mu.Lock()
		releases := repo.releases
		repo.mu.Unlock()
		if releases == 1 {
			break
		}
		select {
		case <-deadline:
			t.Fatal("retired reservation was not released")
		case <-time.After(time.Millisecond):
		}
	}
	require.Equal(t, 1, p.RunningCount())
	select {
	case <-started:
		t.Fatal("shrink executed a second attempt")
	default:
	}
	close(finish)
	require.NoError(t, stopPool(t, p))
}

func TestPoolSubmitRejectsUnleasedTask(t *testing.T) {
	p := NewPool(1, time.Second, newLeaseRepoStub(), TaskHandlerFunc(func(context.Context, *model.Task) error { return errors.New("should not run") }))
	require.False(t, p.Submit(&model.Task{ID: "unleased"}))
}
