package observability

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

const (
	businessSnapshotTTL      = 60 * time.Second
	businessRefreshTimeout   = 10 * time.Second
	businessRefreshRetryWait = 30 * time.Second
)

var ErrBusinessMetricsUnavailable = errors.New("business metrics unavailable")

// BusinessSnapshot is a complete published generation of the six business values.
type BusinessSnapshot struct {
	SeriesCount      int64
	BooksCount       int64
	CollectionsCount int64
	ReadlistsCount   int64
	SidecarsCount    int64
	BooksFileSize    int64
	SampledAt        time.Time
	Age              time.Duration
	Available        bool
	Stale            bool
	Error            string
}

type businessRefreshFlight struct {
	done      chan struct{}
	cancel    context.CancelFunc
	waiters   int
	abandoned bool
}

type businessSnapshotState struct {
	mu             sync.Mutex
	current        BusinessSnapshot
	lastErr        error
	retryAt        time.Time
	flight         *businessRefreshFlight
	closed         bool
	ctx            context.Context
	cancel         context.CancelFunc
	now            func() time.Time
	refreshTimeout time.Duration
}

func newBusinessSnapshotState() businessSnapshotState {
	ctx, cancel := context.WithCancel(context.Background())
	return businessSnapshotState{
		ctx:            ctx,
		cancel:         cancel,
		now:            time.Now,
		refreshTimeout: businessRefreshTimeout,
	}
}

func (p *MetricsProvider) Snapshot(ctx context.Context) (BusinessSnapshot, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	for {
		p.business.mu.Lock()
		now := p.business.now()
		snapshot := p.business.statusLocked(now)
		if p.business.closed {
			p.business.mu.Unlock()
			return availableBusinessSnapshot(snapshot)
		}
		if snapshot.Available && !snapshot.Stale {
			p.business.mu.Unlock()
			return snapshot, nil
		}
		if now.Before(p.business.retryAt) {
			p.business.mu.Unlock()
			return availableBusinessSnapshot(snapshot)
		}
		flight := p.business.flight
		if flight == nil {
			refreshCtx, cancel := context.WithTimeout(p.business.ctx, p.business.refreshTimeout)
			flight = &businessRefreshFlight{done: make(chan struct{}), cancel: cancel}
			p.business.flight = flight
			go p.refreshBusinessSnapshot(refreshCtx, flight)
		}
		if flight.abandoned {
			p.business.mu.Unlock()
			select {
			case <-ctx.Done():
				return BusinessSnapshot{}, ctx.Err()
			case <-flight.done:
				continue
			}
		}
		flight.waiters++
		p.business.mu.Unlock()
		return p.waitForBusinessFlight(ctx, flight)
	}
}

func availableBusinessSnapshot(snapshot BusinessSnapshot) (BusinessSnapshot, error) {
	if snapshot.Available {
		return snapshot, nil
	}
	return snapshot, ErrBusinessMetricsUnavailable
}

func (p *MetricsProvider) waitForBusinessFlight(ctx context.Context, flight *businessRefreshFlight) (BusinessSnapshot, error) {
	select {
	case <-ctx.Done():
		p.business.mu.Lock()
		if p.business.flight == flight {
			flight.waiters--
			if flight.waiters == 0 {
				flight.abandoned = true
				flight.cancel()
			}
		}
		p.business.mu.Unlock()
		return BusinessSnapshot{}, ctx.Err()
	case <-flight.done:
		if err := ctx.Err(); err != nil {
			return BusinessSnapshot{}, err
		}
		p.business.mu.Lock()
		snapshot := p.business.statusLocked(p.business.now())
		p.business.mu.Unlock()
		return availableBusinessSnapshot(snapshot)
	}
}

func (s *businessSnapshotState) statusLocked(now time.Time) BusinessSnapshot {
	snapshot := s.current
	if snapshot.Available {
		snapshot.Age = now.Sub(snapshot.SampledAt)
		if snapshot.Age < 0 {
			snapshot.Age = 0
		}
	}
	snapshot.Stale = !snapshot.Available || snapshot.Age >= businessSnapshotTTL || s.lastErr != nil || s.closed
	if s.lastErr != nil {
		snapshot.Error = "refresh_failed"
	} else if s.closed {
		snapshot.Error = "shutdown"
	}
	return snapshot
}

func (p *MetricsProvider) refreshBusinessSnapshot(ctx context.Context, flight *businessRefreshFlight) {
	defer flight.cancel()
	result, err := p.collectBusinessSnapshot(ctx)
	if err == nil {
		err = ctx.Err()
	}
	p.business.mu.Lock()
	if !flight.abandoned && !p.business.closed {
		if err == nil {
			result.SampledAt = p.business.now()
			result.Available = true
			p.business.current = result
			p.business.lastErr = nil
			p.business.retryAt = time.Time{}
		} else {
			p.business.lastErr = err
			p.business.retryAt = p.business.now().Add(businessRefreshRetryWait)
			p.businessRefreshErrors.Add(context.Background(), 1)
		}
	}
	if p.business.flight == flight {
		p.business.flight = nil
	}
	close(flight.done)
	p.business.mu.Unlock()
}

func (p *MetricsProvider) collectBusinessSnapshot(ctx context.Context) (BusinessSnapshot, error) {
	var result BusinessSnapshot
	var err error
	if result.SeriesCount, err = p.seriesRepo.Count(ctx); err != nil {
		return BusinessSnapshot{}, fmt.Errorf("count series: %w", err)
	}
	if result.BooksCount, err = p.bookRepo.Count(ctx); err != nil {
		return BusinessSnapshot{}, fmt.Errorf("count books: %w", err)
	}
	if result.CollectionsCount, err = p.collectionRepo.Count(ctx); err != nil {
		return BusinessSnapshot{}, fmt.Errorf("count collections: %w", err)
	}
	if result.ReadlistsCount, err = p.readListRepo.Count(ctx); err != nil {
		return BusinessSnapshot{}, fmt.Errorf("count readlists: %w", err)
	}
	if result.SidecarsCount, err = p.sidecarRepo.Count(ctx); err != nil {
		return BusinessSnapshot{}, fmt.Errorf("count sidecars: %w", err)
	}
	if result.BooksFileSize, err = p.bookRepo.SumFileSize(ctx); err != nil {
		return BusinessSnapshot{}, fmt.Errorf("sum book file size: %w", err)
	}
	return result, nil
}

func (p *MetricsProvider) stopBusinessSnapshot(ctx context.Context) error {
	p.business.mu.Lock()
	p.business.closed = true
	p.business.cancel()
	flight := p.business.flight
	if flight != nil {
		flight.cancel()
	}
	p.business.mu.Unlock()
	if flight == nil {
		return nil
	}
	select {
	case <-flight.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
