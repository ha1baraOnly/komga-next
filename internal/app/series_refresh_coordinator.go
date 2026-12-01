package app

import (
	"context"
	"log"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
)

// seriesRefreshCoordinator repairs missing execution tasks from durable intents.
// Each pass is bounded; another pass continues on the next tick.
type seriesRefreshCoordinator struct {
	intent repository.SeriesMetadataRefreshIntentRepository
	wake   chan struct{}
	cancel context.CancelFunc
	done   chan struct{}
}

func newSeriesRefreshCoordinator(intent repository.SeriesMetadataRefreshIntentRepository) *seriesRefreshCoordinator {
	return &seriesRefreshCoordinator{intent: intent, wake: make(chan struct{}, 1)}
}

func (c *seriesRefreshCoordinator) Wake() {
	if c == nil {
		return
	}
	select {
	case c.wake <- struct{}{}:
	default:
	}
}

func (c *seriesRefreshCoordinator) Start() {
	if c == nil || c.done != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	c.cancel = cancel
	c.done = make(chan struct{})
	// Reconcile once before the task pool starts claiming. A transient DB failure
	// is retried by the periodic pass and leaves the intent untouched.
	c.reconcile(ctx)
	go c.loop(ctx)
}

func (c *seriesRefreshCoordinator) loop(ctx context.Context) {
	defer close(c.done)
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-c.wake:
		}
		c.reconcile(ctx)
	}
}

func (c *seriesRefreshCoordinator) reconcile(ctx context.Context) {
	if c.intent == nil {
		return
	}
	passCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if _, err := c.intent.EnsurePendingTasks(passCtx, 100); err != nil && passCtx.Err() == nil {
		log.Printf("Series metadata refresh reconciliation failed: %v", err)
	}
}

func (c *seriesRefreshCoordinator) Stop(ctx context.Context) error {
	if c == nil || c.done == nil {
		return nil
	}
	c.cancel()
	select {
	case <-c.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
