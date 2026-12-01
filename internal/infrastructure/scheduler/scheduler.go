package scheduler

import (
	"context"
	"log"
	"sync"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
)

// LibraryScanScheduler 图书馆扫描调度器
type LibraryScanScheduler struct {
	libraryRepo repository.LibraryRepository
	taskRepo    repository.TaskRepository
	stopChan    chan struct{}
	wg          sync.WaitGroup
	running     bool
	mu          sync.Mutex
}

// NewLibraryScanScheduler 创建扫描调度器
func NewLibraryScanScheduler(
	libraryRepo repository.LibraryRepository,
	taskRepo repository.TaskRepository,
) *LibraryScanScheduler {
	return &LibraryScanScheduler{
		libraryRepo: libraryRepo,
		taskRepo:    taskRepo,
		stopChan:    make(chan struct{}),
	}
}

// Start 启动调度器
func (s *LibraryScanScheduler) Start(ctx context.Context) {
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return
	}
	s.running = true
	s.mu.Unlock()

	s.wg.Add(1)
	go s.run(ctx)
}

// Stop 停止调度器
func (s *LibraryScanScheduler) Stop() {
	s.mu.Lock()
	if !s.running {
		s.mu.Unlock()
		return
	}
	s.running = false
	s.mu.Unlock()

	close(s.stopChan)
	s.wg.Wait()
}

func (s *LibraryScanScheduler) run(ctx context.Context) {
	defer s.wg.Done()
	defer func() {
		if r := recover(); r != nil {
			log.Printf("LibraryScanScheduler panic recovered: %v", r)
		}
	}()

	// 每分钟检查一次
	ticker := time.NewTicker(1 * time.Minute)
	defer ticker.Stop()

	// 首次运行时检查启动时扫描
	s.checkScanOnStartup(ctx)

	for {
		select {
		case <-ticker.C:
			s.checkScheduledScans(ctx)
		case <-s.stopChan:
			return
		case <-ctx.Done():
			return
		}
	}
}

// checkScanOnStartup 检查启动时扫描
func (s *LibraryScanScheduler) checkScanOnStartup(ctx context.Context) {
	libraries, err := s.libraryRepo.FindAll(ctx)
	if err != nil {
		log.Printf("Failed to get libraries for startup scan: %v", err)
		return
	}

	for _, lib := range libraries {
		if lib.ScanOnStartup != nil && *lib.ScanOnStartup {
			s.scheduleScan(ctx, lib.ID)
		}
	}
}

// checkScheduledScans 检查定时扫描
func (s *LibraryScanScheduler) checkScheduledScans(ctx context.Context) {
	libraries, err := s.libraryRepo.FindAll(ctx)
	if err != nil {
		log.Printf("Failed to get libraries for scheduled scan: %v", err)
		return
	}

	now := time.Now()

	for _, lib := range libraries {
		if lib.ScanInterval != nil && shouldScan(*lib.ScanInterval, lib.UpdatedAt, now) {
			s.scheduleScan(ctx, lib.ID)
		}
	}
}

// scheduleScan 调度扫描任务
func (s *LibraryScanScheduler) scheduleScan(ctx context.Context, libraryID string) {
	task := &model.Task{
		Type:     model.TaskTypeScanLibrary,
		Priority: model.TaskPriorityDefaultValue,
		Status:   model.TaskStatusPending,
		Data: map[string]interface{}{
			"libraryId": libraryID,
		},
	}

	if err := s.taskRepo.Create(ctx, task); err != nil {
		log.Printf("Failed to create scan task for library %s: %v", libraryID, err)
	}
}

// shouldScan 判断是否应该扫描
func shouldScan(interval model.ScanInterval, lastScan, now time.Time) bool {
	var duration time.Duration

	switch interval {
	case model.ScanIntervalDisabled:
		return false
	case model.ScanIntervalHourly:
		duration = time.Hour
	case model.ScanIntervalEvery6H:
		duration = 6 * time.Hour
	case model.ScanIntervalEvery12H:
		duration = 12 * time.Hour
	case model.ScanIntervalDaily:
		duration = 24 * time.Hour
	case model.ScanIntervalWeekly:
		duration = 7 * 24 * time.Hour
	default:
		return false
	}

	return now.Sub(lastScan) >= duration
}

// AuthActivityCleanupScheduler 认证活动清理调度器
type AuthActivityCleanupScheduler struct {
	authActivityRepo repository.AuthenticationActivityRepository
	retentionDays    int
	stopChan         chan struct{}
	wg               sync.WaitGroup
	running          bool
	mu               sync.Mutex
}

// NewAuthActivityCleanupScheduler 创建清理调度器
func NewAuthActivityCleanupScheduler(
	authActivityRepo repository.AuthenticationActivityRepository,
	retentionDays int,
) *AuthActivityCleanupScheduler {
	return &AuthActivityCleanupScheduler{
		authActivityRepo: authActivityRepo,
		retentionDays:    retentionDays,
		stopChan:         make(chan struct{}),
	}
}

// Start 启动调度器
func (s *AuthActivityCleanupScheduler) Start(ctx context.Context) {
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return
	}
	s.running = true
	s.mu.Unlock()

	s.wg.Add(1)
	go s.run(ctx)
}

// Stop 停止调度器
func (s *AuthActivityCleanupScheduler) Stop() {
	s.mu.Lock()
	if !s.running {
		s.mu.Unlock()
		return
	}
	s.running = false
	s.mu.Unlock()

	close(s.stopChan)
	s.wg.Wait()
}

func (s *AuthActivityCleanupScheduler) run(ctx context.Context) {
	defer s.wg.Done()
	defer func() {
		if r := recover(); r != nil {
			log.Printf("AuthActivityCleanupScheduler panic recovered: %v", r)
		}
	}()

	// 每天运行一次
	ticker := time.NewTicker(24 * time.Hour)
	defer ticker.Stop()

	// 首次运行
	s.cleanup(ctx)

	for {
		select {
		case <-ticker.C:
			s.cleanup(ctx)
		case <-s.stopChan:
			return
		case <-ctx.Done():
			return
		}
	}
}

func (s *AuthActivityCleanupScheduler) cleanup(ctx context.Context) {
	deleted, err := s.authActivityRepo.DeleteOlderThan(ctx, s.retentionDays)
	if err != nil {
		log.Printf("Failed to cleanup auth activity: %v", err)
		return
	}

	if deleted > 0 {
		log.Printf("Cleaned up %d old authentication activities", deleted)
	}
}

// TrashCleanupScheduler 定时清理垃圾调度器
// 每天凌晨 4 点为所有图书馆创建清理垃圾任务
type TrashCleanupScheduler struct {
	libraryRepo repository.LibraryRepository
	taskRepo    repository.TaskRepository
	hour        int // 执行时间（小时，0-23）
	stopChan    chan struct{}
	wg          sync.WaitGroup
	running     bool
	mu          sync.Mutex
	cancel      context.CancelFunc
	done        chan struct{}
}

// NewTrashCleanupScheduler 创建清理垃圾调度器
// hour: 每天执行的小时（0-23），默认 4 表示凌晨 4 点
func NewTrashCleanupScheduler(
	libraryRepo repository.LibraryRepository,
	taskRepo repository.TaskRepository,
	hour int,
) *TrashCleanupScheduler {
	if hour < 0 || hour > 23 {
		hour = 4 // 默认凌晨 4 点
	}
	return &TrashCleanupScheduler{
		libraryRepo: libraryRepo,
		taskRepo:    taskRepo,
		hour:        hour,
		stopChan:    make(chan struct{}),
	}
}

// Start 启动调度器
func (s *TrashCleanupScheduler) Start(ctx context.Context) {
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return
	}
	if s.cancel != nil {
		s.mu.Unlock()
		return
	}
	s.running = true
	ctx, s.cancel = context.WithCancel(ctx)
	s.done = make(chan struct{})
	done := s.done
	s.mu.Unlock()

	s.wg.Add(1)
	go func() { defer close(done); s.run(ctx) }()
}

// BeginDrain stops new scheduling and cancels an in-progress cleanup.
func (s *TrashCleanupScheduler) BeginDrain() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.running {
		s.running = false
		close(s.stopChan)
		s.cancel()
	}
}

// Stop waits for the scheduler goroutine with the caller's deadline.
func (s *TrashCleanupScheduler) Stop(contexts ...context.Context) error {
	ctx := context.Background()
	if len(contexts) > 0 {
		ctx = contexts[0]
	}
	s.BeginDrain()
	s.mu.Lock()
	done := s.done
	s.mu.Unlock()
	if done == nil {
		return nil
	}
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *TrashCleanupScheduler) run(ctx context.Context) {
	defer s.wg.Done()
	defer func() {
		if r := recover(); r != nil {
			log.Printf("TrashCleanupScheduler panic recovered: %v", r)
		}
	}()

	// 计算距离下一次执行时间的间隔
	now := time.Now()
	next := time.Date(now.Year(), now.Month(), now.Day(), s.hour, 0, 0, 0, now.Location())
	if now.After(next) {
		// 如果今天的执行时间已过，则设置为明天
		next = next.Add(24 * time.Hour)
	}

	log.Printf("TrashCleanupScheduler: next cleanup scheduled at %s", next.Format("2006-01-02 15:04:05"))

	// 等待到第一次执行时间
	timer := time.NewTimer(time.Until(next))
	defer timer.Stop()

	for {
		select {
		case <-timer.C:
			s.cleanup(ctx)
			// 重置定时器为明天同一时间
			timer.Reset(24 * time.Hour)
		case <-s.stopChan:
			return
		case <-ctx.Done():
			return
		}
	}
}

func (s *TrashCleanupScheduler) cleanup(ctx context.Context) {
	log.Printf("TrashCleanupScheduler: starting scheduled cleanup")

	libraries, err := s.libraryRepo.FindAll(ctx)
	if err != nil {
		log.Printf("TrashCleanupScheduler: failed to get libraries: %v", err)
		return
	}

	for _, lib := range libraries {
		if ctx.Err() != nil {
			return
		}
		task := &model.Task{
			Type:     model.TaskTypeEmptyTrash,
			Priority: model.TaskPriorityLowValue,
			Status:   model.TaskStatusPending,
			Data: map[string]interface{}{
				"libraryId":       lib.ID,
				"onlySoftDeleted": true,
			},
		}

		if err := s.taskRepo.Create(ctx, task); err != nil {
			log.Printf("TrashCleanupScheduler: failed to create cleanup task for library %s: %v", lib.ID, err)
		} else {
			log.Printf("TrashCleanupScheduler: created cleanup task for library %s (%s)", lib.ID, lib.Name)
		}
	}
}
