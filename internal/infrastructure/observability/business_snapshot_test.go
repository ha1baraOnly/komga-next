package observability

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/stretchr/testify/require"
)

type businessSource struct {
	calls      [6]atomic.Int64
	generation atomic.Int64
	failAt     atomic.Int64
	blockMu    sync.Mutex
	block      <-chan struct{}
	started    chan struct{}
}

func (s *businessSource) read(ctx context.Context, index int) (int64, error) {
	s.calls[index].Add(1)
	if index == 0 {
		s.blockMu.Lock()
		block, started := s.block, s.started
		s.blockMu.Unlock()
		if block != nil {
			select {
			case started <- struct{}{}:
			default:
			}
			select {
			case <-block:
			case <-ctx.Done():
				return 0, ctx.Err()
			}
		}
	}
	if s.failAt.Load() == int64(index+1) {
		return 0, errors.New("synthetic database failure")
	}
	return s.generation.Load()*100 + int64(index+1), nil
}

func (s *businessSource) blockFirstQuery() (chan struct{}, <-chan struct{}) {
	block := make(chan struct{})
	started := make(chan struct{}, 1)
	s.blockMu.Lock()
	s.block, s.started = block, started
	s.blockMu.Unlock()
	return block, started
}

func (s *businessSource) clearBlock() {
	s.blockMu.Lock()
	s.block, s.started = nil, nil
	s.blockMu.Unlock()
}

type snapshotSeriesRepo struct {
	repository.SeriesRepository
	s *businessSource
}

func (r snapshotSeriesRepo) Count(ctx context.Context) (int64, error) { return r.s.read(ctx, 0) }

type snapshotBookRepo struct {
	repository.BookRepository
	s *businessSource
}

func (r snapshotBookRepo) Count(ctx context.Context) (int64, error)       { return r.s.read(ctx, 1) }
func (r snapshotBookRepo) SumFileSize(ctx context.Context) (int64, error) { return r.s.read(ctx, 5) }

type snapshotCollectionRepo struct {
	repository.CollectionRepository
	s *businessSource
}

func (r snapshotCollectionRepo) Count(ctx context.Context) (int64, error) {
	return r.s.read(ctx, 2)
}

type snapshotReadListRepo struct {
	repository.ReadListRepository
	s *businessSource
}

func (r snapshotReadListRepo) Count(ctx context.Context) (int64, error) {
	return r.s.read(ctx, 3)
}

type snapshotSidecarRepo struct {
	repository.SidecarRepository
	s *businessSource
}

func (r snapshotSidecarRepo) Count(ctx context.Context) (int64, error) {
	return r.s.read(ctx, 4)
}

func newSnapshotTestProvider(t *testing.T, source *businessSource) *MetricsProvider {
	t.Helper()
	provider, err := NewMetricsProvider(
		snapshotSeriesRepo{s: source}, snapshotBookRepo{s: source},
		snapshotCollectionRepo{s: source}, snapshotReadListRepo{s: source}, snapshotSidecarRepo{s: source},
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = provider.Shutdown(context.Background()) })
	return provider
}

func setSnapshotTestClock(provider *MetricsProvider, instant *atomic.Int64) {
	provider.business.now = func() time.Time { return time.Unix(0, instant.Load()) }
}

func requireBusinessCallCounts(t *testing.T, source *businessSource, want [6]int64) {
	t.Helper()
	for i := range source.calls {
		require.Equalf(t, want[i], source.calls[i].Load(), "query %d", i)
	}
}

func getBusinessActuatorMetric(t *testing.T, provider *MetricsProvider, name string) (int, ActuatorMetricDTO) {
	t.Helper()
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/actuator/metrics/"+name, nil)
	c.Params = gin.Params{{Key: "name", Value: name}}
	NewMetricsHandler(provider).GetMetric(c)
	var dto ActuatorMetricDTO
	if w.Code == http.StatusOK {
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &dto))
	}
	return w.Code, dto
}

func TestBusinessSnapshotConcurrentGatherAndActuatorShareGeneration(t *testing.T) {
	gin.SetMode(gin.TestMode)
	source := &businessSource{}
	source.generation.Store(1)
	provider := newSnapshotTestProvider(t, source)
	clock := &atomic.Int64{}
	clock.Store(time.Date(2026, 10, 2, 0, 0, 0, 0, time.UTC).UnixNano())
	setSnapshotTestClock(provider, clock)

	for generation := int64(1); generation <= 2; generation++ {
		if generation == 2 {
			clock.Add(int64(61 * time.Second))
			source.generation.Store(2)
		}
		block, started := source.blockFirstQuery()
		var wg sync.WaitGroup
		errorsOut := make(chan error, 9)
		for i := 0; i < 8; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, err := provider.Registry.Gather()
				errorsOut <- err
			}()
		}
		select {
		case <-started:
		case <-time.After(time.Second):
			t.Fatal("business query did not start")
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest(http.MethodGet, "/actuator/metrics/komga.books", nil)
			c.Params = gin.Params{{Key: "name", Value: "komga.books"}}
			NewMetricsHandler(provider).GetMetric(c)
			if w.Code != http.StatusOK {
				errorsOut <- fmt.Errorf("Actuator status = %d, want 200", w.Code)
				return
			}
			var metric ActuatorMetricDTO
			if err := json.Unmarshal(w.Body.Bytes(), &metric); err != nil {
				errorsOut <- err
				return
			}
			if len(metric.Measurements) != 1 || metric.Measurements[0].Value != float64(generation*100+2) {
				errorsOut <- fmt.Errorf("Actuator books value = %+v, want %d", metric.Measurements, generation*100+2)
				return
			}
			errorsOut <- nil
		}()
		require.Eventually(t, func() bool {
			provider.business.mu.Lock()
			defer provider.business.mu.Unlock()
			return provider.business.flight != nil && provider.business.flight.waiters >= 2
		}, time.Second, time.Millisecond)
		close(block)
		source.clearBlock()
		wg.Wait()
		close(errorsOut)
		for err := range errorsOut {
			require.NoError(t, err)
		}
		requireBusinessCallCounts(t, source, [6]int64{generation, generation, generation, generation, generation, generation})
		for _, name := range []string{"komga.series", "komga.books", "komga.collections", "komga.readlists", "komga.sidecars", "komga.books.filesize"} {
			status, metric := getBusinessActuatorMetric(t, provider, name)
			require.Equal(t, http.StatusOK, status)
			require.NotNil(t, metric.Snapshot)
			require.False(t, metric.Snapshot.Stale)
			require.True(t, metric.Snapshot.Available)
			require.NotEmpty(t, metric.Snapshot.SampledAt)
		}
		requireBusinessCallCounts(t, source, [6]int64{generation, generation, generation, generation, generation, generation})
	}
	otherSource := &businessSource{}
	otherSource.generation.Store(7)
	other := newSnapshotTestProvider(t, otherSource)
	_, err := other.Snapshot(context.Background())
	require.NoError(t, err)
	requireBusinessCallCounts(t, otherSource, [6]int64{1, 1, 1, 1, 1, 1})
}

func TestBusinessSnapshotCancelOneWaiterKeepsSharedRefresh(t *testing.T) {
	source := &businessSource{}
	source.generation.Store(1)
	provider := newSnapshotTestProvider(t, source)
	block, started := source.blockFirstQuery()
	released := false
	defer func() {
		if !released {
			close(block)
		}
	}()

	leader := make(chan error, 1)
	go func() { _, err := provider.Snapshot(context.Background()); leader <- err }()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("business query did not start")
	}
	waitCtx, cancel := context.WithCancel(context.Background())
	follower := make(chan error, 1)
	go func() { _, err := provider.Snapshot(waitCtx); follower <- err }()
	require.Eventually(t, func() bool {
		provider.business.mu.Lock()
		defer provider.business.mu.Unlock()
		return provider.business.flight != nil && provider.business.flight.waiters == 2
	}, time.Second, time.Millisecond)
	cancel()
	require.ErrorIs(t, <-follower, context.Canceled)
	provider.business.mu.Lock()
	flight := provider.business.flight
	waiters, abandoned := 0, false
	if flight != nil {
		waiters, abandoned = flight.waiters, flight.abandoned
	}
	provider.business.mu.Unlock()
	require.NotNil(t, flight)
	require.Equal(t, 1, waiters)
	require.False(t, abandoned)
	close(block)
	released = true
	require.NoError(t, <-leader)
	requireBusinessCallCounts(t, source, [6]int64{1, 1, 1, 1, 1, 1})
}

func TestBusinessSnapshotFailureKeepsOldValuesAndSuppressesRetry(t *testing.T) {
	source := &businessSource{}
	source.generation.Store(1)
	provider := newSnapshotTestProvider(t, source)
	clock := &atomic.Int64{}
	clock.Store(time.Date(2026, 10, 2, 0, 0, 0, 0, time.UTC).UnixNano())
	setSnapshotTestClock(provider, clock)
	initial, err := provider.Snapshot(context.Background())
	require.NoError(t, err)
	require.Equal(t, int64(101), initial.SeriesCount)

	clock.Add(int64(61 * time.Second))
	source.generation.Store(2)
	source.failAt.Store(4)
	stale, err := provider.Snapshot(context.Background())
	require.NoError(t, err)
	require.Equal(t, int64(101), stale.SeriesCount)
	require.Equal(t, int64(106), stale.BooksFileSize)
	require.True(t, stale.Stale)
	require.Equal(t, "refresh_failed", stale.Error)
	require.Equal(t, 61*time.Second, stale.Age)
	requireBusinessCallCounts(t, source, [6]int64{2, 2, 2, 2, 1, 1})
	for i := 0; i < 3; i++ {
		_, err = provider.Registry.Gather()
		require.NoError(t, err)
		status, metric := getBusinessActuatorMetric(t, provider, "komga.books")
		require.Equal(t, http.StatusOK, status)
		require.Equal(t, float64(102), metric.Measurements[0].Value)
		require.True(t, metric.Snapshot.Stale)
		require.Equal(t, "refresh_failed", metric.Snapshot.Error)
	}
	requireBusinessCallCounts(t, source, [6]int64{2, 2, 2, 2, 1, 1})
	clock.Add(int64(30 * time.Second))
	source.failAt.Store(0)
	source.generation.Store(3)
	refreshed, err := provider.Snapshot(context.Background())
	require.NoError(t, err)
	require.Equal(t, int64(301), refreshed.SeriesCount)
	require.False(t, refreshed.Stale)
	requireBusinessCallCounts(t, source, [6]int64{3, 3, 3, 3, 2, 2})
}

func TestBusinessSnapshotInitialFailureDoesNotPublishZero(t *testing.T) {
	source := &businessSource{}
	source.failAt.Store(2)
	provider := newSnapshotTestProvider(t, source)
	_, err := provider.Snapshot(context.Background())
	require.ErrorIs(t, err, ErrBusinessMetricsUnavailable)
	status, _ := getBusinessActuatorMetric(t, provider, "komga.books")
	require.Equal(t, http.StatusServiceUnavailable, status)
	families, err := provider.Registry.Gather()
	require.NoError(t, err)
	for _, family := range families {
		require.False(t, strings.HasPrefix(family.GetName(), "komga_books_count"))
		require.False(t, strings.HasPrefix(family.GetName(), "komga_series_count"))
	}
	requireBusinessCallCounts(t, source, [6]int64{1, 1, 0, 0, 0, 0})
}

func TestBusinessSnapshotCancellationTimeoutAndShutdown(t *testing.T) {
	source := &businessSource{}
	source.generation.Store(1)
	provider := newSnapshotTestProvider(t, source)
	block, started := source.blockFirstQuery()
	waitCtx, cancel := context.WithCancel(context.Background())
	result := make(chan error, 1)
	go func() { _, err := provider.Snapshot(waitCtx); result <- err }()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("business query did not start")
	}
	cancel()
	require.ErrorIs(t, <-result, context.Canceled)
	require.Eventually(t, func() bool {
		provider.business.mu.Lock()
		defer provider.business.mu.Unlock()
		return provider.business.flight == nil
	}, time.Second, time.Millisecond)
	close(block)
	source.clearBlock()
	provider.business.refreshTimeout = 20 * time.Millisecond
	block, started = source.blockFirstQuery()
	go func() { _, err := provider.Snapshot(context.Background()); result <- err }()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("timed business query did not start")
	}
	require.ErrorIs(t, <-result, ErrBusinessMetricsUnavailable)
	close(block)
	source.clearBlock()

	provider.business.mu.Lock()
	provider.business.retryAt = time.Time{}
	provider.business.mu.Unlock()
	block, started = source.blockFirstQuery()
	go func() { _, err := provider.Snapshot(context.Background()); result <- err }()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("shutdown business query did not start")
	}
	require.NoError(t, provider.Shutdown(context.Background()))
	require.ErrorIs(t, <-result, ErrBusinessMetricsUnavailable)
	close(block)
}
