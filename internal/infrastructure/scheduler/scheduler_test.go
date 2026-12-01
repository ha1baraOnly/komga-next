package scheduler

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

type stubLibraryRepository struct {
	findAllFn func(ctx context.Context) ([]*model.Library, error)
}

func (r *stubLibraryRepository) Upsert(ctx context.Context, library *model.Library) error { return nil }
func (r *stubLibraryRepository) Delete(ctx context.Context, id string) error              { return nil }
func (r *stubLibraryRepository) FindByID(ctx context.Context, id string) (*model.Library, error) {
	return nil, nil
}
func (r *stubLibraryRepository) FindByName(ctx context.Context, name string) (*model.Library, error) {
	return nil, nil
}
func (r *stubLibraryRepository) FindAll(ctx context.Context) ([]*model.Library, error) {
	if r.findAllFn != nil {
		return r.findAllFn(ctx)
	}
	return []*model.Library{}, nil
}
func (r *stubLibraryRepository) FindAllByIDs(ctx context.Context, ids []string) ([]*model.Library, error) {
	return []*model.Library{}, nil
}
func (r *stubLibraryRepository) ExistsByName(ctx context.Context, name string) (bool, error) {
	return false, nil
}
func (r *stubLibraryRepository) Count(ctx context.Context) (int64, error) { return 0, nil }
func (r *stubLibraryRepository) DeleteAll(ctx context.Context) error      { return nil }

type stubTaskRepository struct {
	mu           sync.Mutex
	createFn     func(ctx context.Context, task *model.Task) error
	createdTasks []*model.Task
}

func (r *stubTaskRepository) Create(ctx context.Context, task *model.Task) error {
	r.mu.Lock()
	r.createdTasks = append(r.createdTasks, task)
	r.mu.Unlock()
	if r.createFn != nil {
		return r.createFn(ctx, task)
	}
	return nil
}
func (r *stubTaskRepository) taskCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.createdTasks)
}
func (r *stubTaskRepository) CreateBatch(ctx context.Context, tasks []*model.Task) error { return nil }
func (r *stubTaskRepository) Update(ctx context.Context, task *model.Task) error         { return nil }
func (r *stubTaskRepository) Delete(ctx context.Context, id string) error                { return nil }
func (r *stubTaskRepository) FindByID(ctx context.Context, id string) (*model.Task, error) {
	return nil, nil
}
func (r *stubTaskRepository) FindPending(ctx context.Context, limit int) ([]*model.Task, error) {
	return nil, nil
}
func (r *stubTaskRepository) FindByStatus(ctx context.Context, status model.TaskStatus) ([]*model.Task, error) {
	return nil, nil
}
func (r *stubTaskRepository) FindByGroupID(ctx context.Context, groupID string) ([]*model.Task, error) {
	return nil, nil
}
func (r *stubTaskRepository) CountByStatus(ctx context.Context) (map[model.TaskStatus]int64, error) {
	return map[model.TaskStatus]int64{}, nil
}
func (r *stubTaskRepository) CountByType(ctx context.Context) (map[string]int64, error) {
	return map[string]int64{}, nil
}
func (r *stubTaskRepository) DeleteCompleted(ctx context.Context) (int64, error) {
	return 0, nil
}
func (r *stubTaskRepository) DeleteAllWithoutOwner(ctx context.Context) (int64, error) {
	return 0, nil
}
func (r *stubTaskRepository) ClaimPending(ctx context.Context, ownerID string, limit int) ([]*model.Task, error) {
	return nil, nil
}
func (r *stubTaskRepository) UpdateHeartbeatBatch(ctx context.Context, taskIDs []string) error {
	return nil
}
func (r *stubTaskRepository) RecoverStale(ctx context.Context, timeout time.Duration) (int64, error) {
	return 0, nil
}
func (r *stubTaskRepository) ReleaseByOwner(ctx context.Context, ownerID string) (int64, error) {
	return 0, nil
}
func (r *stubTaskRepository) HeartbeatLeases(context.Context, []model.TaskLease) ([]model.TaskLease, error) {
	return nil, nil
}
func (r *stubTaskRepository) FinishLeased(context.Context, model.TaskLease, model.TaskStatus, string) (bool, error) {
	return false, nil
}
func (r *stubTaskRepository) ReleaseLeased(context.Context, model.TaskLease) (bool, error) {
	return false, nil
}
func (r *stubTaskRepository) CancelPending(context.Context, string) (bool, error) { return false, nil }

type stubAuthActivityRepo struct {
	mu                sync.Mutex
	deleteOlderThanFn func(ctx context.Context, days int) (int64, error)
	calledWithDays    []int
}

func (r *stubAuthActivityRepo) Create(ctx context.Context, activity *model.AuthenticationActivity) error {
	return nil
}
func (r *stubAuthActivityRepo) FindByUserID(ctx context.Context, userID string, page, size int) ([]*model.AuthenticationActivity, int64, error) {
	return nil, 0, nil
}
func (r *stubAuthActivityRepo) FindLatestByUserID(ctx context.Context, userID string) (*model.AuthenticationActivity, error) {
	return nil, nil
}
func (r *stubAuthActivityRepo) FindAll(ctx context.Context, page, size int) ([]*model.AuthenticationActivity, int64, error) {
	return nil, 0, nil
}
func (r *stubAuthActivityRepo) FindRecent(ctx context.Context, limit int) ([]*model.AuthenticationActivity, error) {
	return nil, nil
}
func (r *stubAuthActivityRepo) DeleteOlderThan(ctx context.Context, days int) (int64, error) {
	r.mu.Lock()
	r.calledWithDays = append(r.calledWithDays, days)
	r.mu.Unlock()
	if r.deleteOlderThanFn != nil {
		return r.deleteOlderThanFn(ctx, days)
	}
	return 0, nil
}
func (r *stubAuthActivityRepo) callCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.calledWithDays)
}

func TestShouldScan(t *testing.T) {
	now := time.Now()

	tests := []struct {
		name     string
		interval model.ScanInterval
		lastScan time.Time
		expected bool
	}{
		{"disabled", model.ScanIntervalDisabled, now.Add(-365 * 24 * time.Hour), false},
		{"hourly should scan", model.ScanIntervalHourly, now.Add(-2 * time.Hour), true},
		{"hourly should not scan", model.ScanIntervalHourly, now.Add(-30 * time.Minute), false},
		{"every 6h should scan", model.ScanIntervalEvery6H, now.Add(-7 * time.Hour), true},
		{"every 12h should scan", model.ScanIntervalEvery12H, now.Add(-13 * time.Hour), true},
		{"daily should scan", model.ScanIntervalDaily, now.Add(-25 * time.Hour), true},
		{"weekly should scan", model.ScanIntervalWeekly, now.Add(-8 * 24 * time.Hour), true},
		{"unknown interval", model.ScanInterval("UNKNOWN"), now.Add(-100 * time.Hour), false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := shouldScan(tt.interval, tt.lastScan, now)
			if got != tt.expected {
				t.Fatalf("shouldScan(%s) = %v, want %v", tt.interval, got, tt.expected)
			}
		})
	}
}

func TestLibraryScanScheduler_CheckScanOnStartupAndScheduledScans(t *testing.T) {
	ctx := context.Background()
	trueVal := true
	daily := model.ScanIntervalDaily
	now := time.Now()

	libRepo := &stubLibraryRepository{
		findAllFn: func(ctx context.Context) ([]*model.Library, error) {
			return []*model.Library{
				{ID: "lib-startup", ScanOnStartup: &trueVal, UpdatedAt: now},
				{ID: "lib-due", ScanInterval: &daily, UpdatedAt: now.Add(-26 * time.Hour)},
				{ID: "lib-not-due", ScanInterval: &daily, UpdatedAt: now.Add(-2 * time.Hour)},
			}, nil
		},
	}
	taskRepo := &stubTaskRepository{}

	s := NewLibraryScanScheduler(libRepo, taskRepo)
	s.checkScanOnStartup(ctx)
	s.checkScheduledScans(ctx)

	if len(taskRepo.createdTasks) != 2 {
		t.Fatalf("created tasks = %d, want 2", len(taskRepo.createdTasks))
	}

	wantLibraryIDs := map[string]bool{"lib-startup": true, "lib-due": true}
	for _, task := range taskRepo.createdTasks {
		if task.Type != model.TaskTypeScanLibrary {
			t.Fatalf("task type = %s, want %s", task.Type, model.TaskTypeScanLibrary)
		}
		if task.Priority != model.TaskPriorityDefaultValue {
			t.Fatalf("task priority = %d, want %d", task.Priority, model.TaskPriorityDefaultValue)
		}
		libraryID, _ := task.Data["libraryId"].(string)
		if !wantLibraryIDs[libraryID] {
			t.Fatalf("unexpected scheduled library ID %q", libraryID)
		}
	}
}

func TestLibraryScanScheduler_StartStopIsIdempotent(t *testing.T) {
	trueVal := true
	libRepo := &stubLibraryRepository{findAllFn: func(ctx context.Context) ([]*model.Library, error) {
		return []*model.Library{{ID: "lib-1", ScanOnStartup: &trueVal}}, nil
	}}
	taskRepo := &stubTaskRepository{}
	s := NewLibraryScanScheduler(libRepo, taskRepo)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	s.Start(ctx)
	s.Start(ctx) // second call should be no-op
	waitForConditionScheduler(t, time.Second, func() bool { return taskRepo.taskCount() >= 1 })
	s.Stop()
	s.Stop() // second call should be safe
}

func TestAuthActivityCleanupScheduler_CleanupAndStartStop(t *testing.T) {
	repo := &stubAuthActivityRepo{deleteOlderThanFn: func(ctx context.Context, days int) (int64, error) {
		return 3, nil
	}}
	s := NewAuthActivityCleanupScheduler(repo, 30)

	// direct cleanup path
	s.cleanup(context.Background())
	if len(repo.calledWithDays) != 1 || repo.calledWithDays[0] != 30 {
		t.Fatalf("cleanup called with days %v, want [30]", repo.calledWithDays)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	s.Start(ctx)
	s.Start(ctx)
	waitForConditionScheduler(t, time.Second, func() bool { return repo.callCount() >= 2 })
	s.Stop()
	s.Stop()
}

func TestTrashCleanupScheduler_NewAndCleanup(t *testing.T) {
	libRepo := &stubLibraryRepository{findAllFn: func(ctx context.Context) ([]*model.Library, error) {
		return []*model.Library{{ID: "lib-1", Name: "One"}, {ID: "lib-2", Name: "Two"}}, nil
	}}
	createCalls := 0
	taskRepo := &stubTaskRepository{createFn: func(ctx context.Context, task *model.Task) error {
		createCalls++
		return nil
	}}

	s := NewTrashCleanupScheduler(libRepo, taskRepo, -1)
	if s.hour != 4 {
		t.Fatalf("invalid hour should default to 4, got %d", s.hour)
	}

	s.cleanup(context.Background())
	if createCalls != 2 {
		t.Fatalf("cleanup create calls = %d, want 2", createCalls)
	}
	for i, task := range taskRepo.createdTasks {
		if task.Type != model.TaskTypeEmptyTrash {
			t.Fatalf("task type = %s, want %s", task.Type, model.TaskTypeEmptyTrash)
		}
		if task.Priority != model.TaskPriorityLowValue {
			t.Fatalf("task priority = %d, want %d", task.Priority, model.TaskPriorityLowValue)
		}
		if task.Data["libraryId"] != []string{"lib-1", "lib-2"}[i] {
			t.Fatalf("task libraryId = %v, want library %d", task.Data["libraryId"], i+1)
		}
		if onlySoftDeleted, ok := task.Data["onlySoftDeleted"].(bool); !ok || !onlySoftDeleted {
			t.Fatalf("daily cleanup onlySoftDeleted = %#v, want true", task.Data["onlySoftDeleted"])
		}
	}
}

func TestTrashCleanupScheduler_StartStop(t *testing.T) {
	libRepo := &stubLibraryRepository{}
	taskRepo := &stubTaskRepository{}
	s := NewTrashCleanupScheduler(libRepo, taskRepo, 4)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	s.Start(ctx)
	s.Start(ctx)
	s.Stop()
	s.Stop()
}

func TestTrashCleanupScheduler_CancelledCleanupCreatesNoTasks(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	libRepo := &stubLibraryRepository{findAllFn: func(context.Context) ([]*model.Library, error) {
		cancel()
		return []*model.Library{{ID: "lib-1"}}, nil
	}}
	taskRepo := &stubTaskRepository{}
	s := NewTrashCleanupScheduler(libRepo, taskRepo, 4)
	s.cleanup(ctx)
	if got := taskRepo.taskCount(); got != 0 {
		t.Fatalf("tasks created after cancellation = %d, want 0", got)
	}
}

func waitForConditionScheduler(t *testing.T, timeout time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("condition not met within %v", timeout)
}
