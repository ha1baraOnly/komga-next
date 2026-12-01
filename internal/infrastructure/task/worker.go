package task

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"runtime/debug"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
)

type TaskHandler interface {
	Handle(ctx context.Context, task *model.Task) error
}

type TaskHandlerFunc func(ctx context.Context, task *model.Task) error

func (f TaskHandlerFunc) Handle(ctx context.Context, task *model.Task) error { return f(ctx, task) }

type poolState uint8

const (
	poolStopped poolState = iota
	poolRunning
	poolDraining
)

type attempt struct {
	lease   model.TaskLease
	cancel  context.CancelFunc
	lost    bool
	unknown bool
}

// Pool owns execution slots instead of a buffered queue of already claimed tasks.
type Pool struct {
	mu                sync.Mutex
	state             poolState
	target            int
	reserved          int
	active            map[string]*attempt
	taskRepo          repository.TaskRepository
	handler           TaskHandler
	pollingInterval   time.Duration
	ownerID           string
	heartbeatInterval time.Duration
	staleTimeout      time.Duration
	recoveryInterval  time.Duration
	claimCancel       context.CancelFunc
	heartbeatCancel   context.CancelFunc
	fetchDone         chan struct{}
	heartbeatDone     chan struct{}
	recoveryDone      chan struct{}
	fetchWake         chan struct{}
	activeChanged     chan struct{}
	stopDone          chan struct{}
	stopStarted       bool
	stopErr           error
}

type PoolOption func(*Pool)

func WithHeartbeatInterval(interval time.Duration) PoolOption {
	return func(p *Pool) {
		if interval > 0 {
			p.heartbeatInterval = interval
		}
	}
}
func WithStaleTimeout(timeout time.Duration) PoolOption {
	return func(p *Pool) {
		if timeout > 0 {
			p.staleTimeout = timeout
		}
	}
}
func WithRecoveryInterval(interval time.Duration) PoolOption {
	return func(p *Pool) {
		if interval > 0 {
			p.recoveryInterval = interval
		}
	}
}

func generateOwnerID() string {
	hostname, _ := os.Hostname()
	return fmt.Sprintf("%s-%d-%s", hostname, time.Now().Unix(), uuid.New().String()[:8])
}

func NewPool(size int, pollingInterval time.Duration, taskRepo repository.TaskRepository, handler TaskHandler, opts ...PoolOption) *Pool {
	if size < 1 {
		size = 1
	}
	if pollingInterval <= 0 {
		pollingInterval = time.Second
	}
	p := &Pool{
		target: size, pollingInterval: pollingInterval, taskRepo: taskRepo, handler: handler,
		ownerID: generateOwnerID(), heartbeatInterval: 30 * time.Second,
		staleTimeout: 5 * time.Minute, recoveryInterval: time.Minute,
		active: make(map[string]*attempt), fetchWake: make(chan struct{}, 1),
		activeChanged: make(chan struct{}, 1), stopDone: make(chan struct{}),
	}
	for _, opt := range opts {
		opt(p)
	}
	return p
}

func (p *Pool) Start(ctx context.Context) {
	p.mu.Lock()
	if p.state != poolStopped || p.stopStarted {
		p.mu.Unlock()
		return
	}
	p.state = poolRunning
	claimCtx, claimCancel := context.WithCancel(ctx)
	heartbeatCtx, heartbeatCancel := context.WithCancel(context.Background())
	p.claimCancel, p.heartbeatCancel = claimCancel, heartbeatCancel
	p.fetchDone, p.heartbeatDone, p.recoveryDone = make(chan struct{}), make(chan struct{}), make(chan struct{})
	p.mu.Unlock()
	go p.fetchLoop(claimCtx)
	go p.heartbeatLoop(heartbeatCtx)
	go p.recoveryLoop(claimCtx)
}

func (p *Pool) fetchLoop(ctx context.Context) {
	defer close(p.fetchDone)
	ticker := time.NewTicker(p.pollingInterval)
	defer ticker.Stop()
	p.fetchOnce(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-p.fetchWake:
			p.fetchOnce(ctx)
		case <-ticker.C:
			p.fetchOnce(ctx)
		}
	}
}

func (p *Pool) fetchOnce(ctx context.Context) {
	p.mu.Lock()
	if p.state != poolRunning {
		p.mu.Unlock()
		return
	}
	free := p.target - len(p.active) - p.reserved
	if free <= 0 {
		p.mu.Unlock()
		return
	}
	p.reserved += free
	p.mu.Unlock()

	tasks, err := p.taskRepo.ClaimPending(ctx, p.ownerID, free)
	p.mu.Lock()
	p.reserved -= free
	if err != nil {
		p.mu.Unlock()
		if !errors.Is(err, context.Canceled) {
			log.Printf("Failed to claim pending tasks: %v", err)
		}
		return
	}
	var release []model.TaskLease
	for _, task := range tasks {
		lease := task.Lease()
		if p.state != poolRunning || len(p.active) >= p.target || lease.ID == "" || lease.OwnerID != p.ownerID || lease.Generation <= 0 {
			release = append(release, lease)
			continue
		}
		taskCtx, cancel := context.WithCancel(context.Background())
		a := &attempt{lease: lease, cancel: cancel}
		p.active[lease.ID] = a
		go p.runAttempt(taskCtx, task, a)
	}
	p.mu.Unlock()
	for _, lease := range release {
		p.release(lease)
	}
}

func (p *Pool) runAttempt(ctx context.Context, task *model.Task, a *attempt) {
	p.mu.Lock()
	// This check is the dispatch point: BeginDrain winning the lock rejects this attempt.
	started := p.state == poolRunning
	p.mu.Unlock()
	if !started {
		p.release(a.lease)
		p.finishAttempt(a)
		return
	}

	err := p.callHandler(ctx, task)
	p.mu.Lock()
	lost := a.lost
	p.mu.Unlock()
	if !lost {
		if ctx.Err() != nil {
			p.release(a.lease)
		} else {
			status, message := model.TaskStatusCompleted, ""
			if err != nil {
				status, message = model.TaskStatusFailed, err.Error()
			}
			task.Status, task.Message = status, message
			writeCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			matched, writeErr := p.taskRepo.FinishLeased(writeCtx, a.lease, status, message)
			cancel()
			if writeErr != nil {
				log.Printf("Failed to finish task %s: %v", task.ID, writeErr)
			}
			if !matched && writeErr == nil {
				log.Printf("Task %s lost lease before finish", task.ID)
			}
		}
	}
	p.finishAttempt(a)
}

func (p *Pool) callHandler(ctx context.Context, task *model.Task) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("panic recovered: %v", recovered)
			log.Printf("Task %s panicked: %v\nStack: %s", task.ID, err, debug.Stack())
		}
	}()
	return p.handler.Handle(ctx, task)
}

func (p *Pool) finishAttempt(a *attempt) {
	a.cancel()
	p.mu.Lock()
	delete(p.active, a.lease.ID)
	p.mu.Unlock()
	select {
	case p.activeChanged <- struct{}{}:
	default:
	}
	p.wakeFetch()
}

func (p *Pool) wakeFetch() {
	select {
	case p.fetchWake <- struct{}{}:
	default:
	}
}

func (p *Pool) release(lease model.TaskLease) {
	if lease.ID == "" || lease.OwnerID == "" || lease.Generation <= 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	matched, err := p.taskRepo.ReleaseLeased(ctx, lease)
	if err != nil {
		log.Printf("Failed to release task %s: %v", lease.ID, err)
	}
	if !matched && err == nil {
		log.Printf("Task %s lease already lost on release", lease.ID)
	}
}

func (p *Pool) heartbeatLoop(ctx context.Context) {
	defer close(p.heartbeatDone)
	ticker := time.NewTicker(p.heartbeatInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			p.heartbeat(ctx)
		}
	}
}

func (p *Pool) heartbeat(ctx context.Context) {
	p.mu.Lock()
	leases := make([]model.TaskLease, 0, len(p.active))
	for _, a := range p.active {
		if !a.lost && !a.unknown {
			leases = append(leases, a.lease)
		}
	}
	p.mu.Unlock()
	if len(leases) == 0 {
		return
	}
	writeCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	matched, err := p.taskRepo.HeartbeatLeases(writeCtx, leases)
	cancel()
	if err != nil {
		log.Printf("Task heartbeat failed; cancelling %d attempts: %v", len(leases), err)
	}
	valid := make(map[model.TaskLease]struct{}, len(matched))
	for _, lease := range matched {
		valid[lease] = struct{}{}
	}
	p.mu.Lock()
	for _, lease := range leases {
		if _, ok := valid[lease]; ok && err == nil {
			continue
		}
		if a, ok := p.active[lease.ID]; ok && a.lease == lease {
			if err != nil {
				a.unknown = true
			} else {
				a.lost = true
			}
			a.cancel()
		}
	}
	p.mu.Unlock()
}

func (p *Pool) recoveryLoop(ctx context.Context) {
	defer close(p.recoveryDone)
	p.recover(ctx)
	ticker := time.NewTicker(p.recoveryInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			p.recover(ctx)
		}
	}
}

func (p *Pool) recover(ctx context.Context) {
	queryCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	recovered, err := p.taskRepo.RecoverStale(queryCtx, p.staleTimeout)
	if err != nil && !errors.Is(err, context.Canceled) {
		log.Printf("Failed to recover stale tasks: %v", err)
	}
	if recovered > 0 {
		log.Printf("Recovered %d stale tasks", recovered)
	}
}

// BeginDrain synchronously closes the claim and dispatch gate.
func (p *Pool) BeginDrain() {
	p.mu.Lock()
	if p.state == poolRunning {
		p.state = poolDraining
		p.claimCancel()
	}
	p.mu.Unlock()
}

// Stop waits for natural completion, then cancels remaining attempts before the deadline.
// An uncooperative handler keeps its RUNNING lease until stale recovery.
func (p *Pool) Stop(ctx context.Context) error {
	p.BeginDrain()
	p.mu.Lock()
	if p.stopStarted {
		done := p.stopDone
		p.mu.Unlock()
		select {
		case <-done:
			return p.stopErr
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	p.stopStarted = true
	if p.state == poolStopped {
		close(p.stopDone)
		p.mu.Unlock()
		return nil
	}
	fetchDone, recoveryDone, heartbeatDone := p.fetchDone, p.recoveryDone, p.heartbeatDone
	p.mu.Unlock()

	stopErr := errors.Join(waitLoop(ctx, fetchDone), waitLoop(ctx, recoveryDone))
	deadline, drainUntil := drainDeadlines(ctx)
	p.waitActiveUntil(ctx, drainUntil)
	if p.RunningCount() > 0 {
		p.cancelActive()
		p.waitActiveUntil(ctx, deadline)
	}
	if count := p.RunningCount(); count > 0 {
		stopErr = fmt.Errorf("task pool drain timed out with %d active attempts", count)
	}
	p.heartbeatCancel()
	stopErr = errors.Join(stopErr, waitLoop(ctx, heartbeatDone))
	p.mu.Lock()
	p.stopErr = stopErr
	close(p.stopDone)
	p.mu.Unlock()
	return stopErr
}

func waitLoop(ctx context.Context, done <-chan struct{}) error {
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func drainDeadlines(ctx context.Context) (time.Time, time.Time) {
	deadline, ok := ctx.Deadline()
	if !ok {
		deadline = time.Now().Add(20 * time.Second)
	}
	reserve := 2 * time.Second
	if remaining := time.Until(deadline); remaining/3 < reserve {
		reserve = remaining / 3
	}
	if reserve < 0 {
		reserve = 0
	}
	return deadline, deadline.Add(-reserve)
}

func (p *Pool) waitActiveUntil(ctx context.Context, until time.Time) {
	for p.RunningCount() > 0 && time.Now().Before(until) {
		timer := time.NewTimer(time.Until(until))
		select {
		case <-p.activeChanged:
		case <-timer.C:
		case <-ctx.Done():
		}
		timer.Stop()
		if ctx.Err() != nil {
			return
		}
	}
}

func (p *Pool) cancelActive() {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, a := range p.active {
		a.cancel()
	}
}

// Submit cannot put an unclaimed task directly into an execution slot.
func (p *Pool) Submit(_ *model.Task) bool { return false }

func (p *Pool) GetStatus(ctx context.Context) (map[model.TaskStatus]int64, error) {
	return p.taskRepo.CountByStatus(ctx)
}
func (p *Pool) PendingCount() int { return 0 }
func (p *Pool) RunningCount() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.active)
}
func (p *Pool) OwnerID() string { return p.ownerID }
func (p *Pool) Resize(_ context.Context, size int) {
	if size <= 0 {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.state == poolDraining || p.stopStarted {
		return
	}
	increased := size > p.target
	p.target = size
	if increased && p.state == poolRunning {
		p.wakeFetch()
	}
}
