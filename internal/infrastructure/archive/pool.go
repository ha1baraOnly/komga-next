package archive

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"
)

// ErrPoolClosed is returned for all borrows after shutdown starts.
var ErrPoolClosed = errors.New("archiver pool is closed")

const maxGenerationAttempts = 3

// ArchiverPool owns archive generations until their last borrower returns.
type ArchiverPool struct {
	mu      sync.RWMutex
	pool    map[string]*poolEntry
	entries map[*poolEntry]struct{}
	opening map[string]chan struct{}
	ttl     time.Duration
	open    func(string) (*archiveCandidate, error)

	closed           bool
	stopped          chan struct{}
	cleanupDone      chan struct{}
	shutdownOnce     sync.Once
	shutdownDone     chan struct{}
	shutdownComplete bool
	drained          chan struct{}
	drainComplete    bool
	firstCloseErr    error
	closeFailures    uint64
}

type poolEntry struct {
	*archiveCandidate
	idleSince time.Time
	refs      int
	retired   bool
	closing   bool
}

func NewArchiverPool(ttl time.Duration) *ArchiverPool {
	if ttl <= 0 {
		ttl = 30 * time.Second
	}
	p := &ArchiverPool{
		pool:         make(map[string]*poolEntry),
		entries:      make(map[*poolEntry]struct{}),
		opening:      make(map[string]chan struct{}),
		ttl:          ttl,
		open:         openArchiveCandidate,
		stopped:      make(chan struct{}),
		cleanupDone:  make(chan struct{}),
		shutdownDone: make(chan struct{}),
		drained:      make(chan struct{}),
	}
	go p.cleanup()
	return p
}

// Get returns an archiver and an idempotent return callback for this exact borrow.
// Close all entry streams before returning; never close a borrowed root archiver.
func (p *ArchiverPool) Get(ctx context.Context, path string) (Archiver, func() error, error) {
	if err := p.acquirePath(ctx, path); err != nil {
		return nil, nil, err
	}
	defer p.releasePath(path)

	info, err := os.Stat(path)
	if err != nil {
		return nil, nil, errors.Join(fmt.Errorf("stat archive: %w", err), p.retirePath(path))
	}
	p.mu.Lock()
	if err = p.borrowError(ctx); err != nil {
		p.mu.Unlock()
		return nil, nil, err
	}
	if entry := p.pool[path]; entry != nil && sameFileVersion(entry.version, info) {
		entry.refs++
		p.mu.Unlock()
		return entry.archiver, p.returnCallback(entry), nil
	}
	old := p.retireLocked(path)
	p.mu.Unlock()
	if err = p.closeEntry(old); err != nil {
		return nil, nil, err
	}
	return p.create(ctx, path)
}

// Each path has one metadata check/creator; different paths never wait on its I/O.
func (p *ArchiverPool) acquirePath(ctx context.Context, path string) error {
	for {
		p.mu.Lock()
		if err := p.borrowError(ctx); err != nil {
			p.mu.Unlock()
			return err
		}
		pending := p.opening[path]
		if pending == nil {
			p.opening[path] = make(chan struct{})
			p.mu.Unlock()
			return nil
		}
		p.mu.Unlock()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-p.stopped:
			return ErrPoolClosed
		case <-pending:
		}
	}
}

func (p *ArchiverPool) releasePath(path string) {
	p.mu.Lock()
	close(p.opening[path])
	delete(p.opening, path)
	p.checkDrainedLocked()
	p.mu.Unlock()
}

// Caller holds mu.
func (p *ArchiverPool) borrowError(ctx context.Context) error {
	if p.closed {
		return ErrPoolClosed
	}
	return ctx.Err()
}

func (p *ArchiverPool) create(ctx context.Context, path string) (Archiver, func() error, error) {
	for range maxGenerationAttempts {
		p.mu.RLock()
		stopErr := p.borrowError(ctx)
		p.mu.RUnlock()
		if stopErr != nil {
			return nil, nil, stopErr
		}
		candidate, err := p.open(path)
		if err == nil {
			err = validateCandidate(ctx, path, candidate)
		}
		p.mu.Lock()
		if stopErr := p.borrowError(ctx); stopErr != nil {
			err = errors.Join(stopErr, err)
		}
		if err == nil {
			entry := &poolEntry{archiveCandidate: candidate, refs: 1}
			p.pool[path] = entry
			p.entries[entry] = struct{}{}
			p.mu.Unlock()
			return entry.archiver, p.returnCallback(entry), nil
		}
		p.mu.Unlock()
		closeErr := p.closeCandidate(candidate)
		if closeErr != nil || !errors.Is(err, ErrArchiveChanged) || ctx.Err() != nil || errors.Is(err, ErrPoolClosed) {
			return nil, nil, errors.Join(err, closeErr)
		}
	}
	return nil, nil, fmt.Errorf("open archive after %d attempts: %w", maxGenerationAttempts, ErrArchiveChanged)
}

func validateCandidate(ctx context.Context, path string, candidate *archiveCandidate) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("stat archive before publishing: %w", err)
	}
	if !sameFileVersion(candidate.version, info) {
		return ErrArchiveChanged
	}
	return nil
}

func (p *ArchiverPool) returnCallback(entry *poolEntry) func() error {
	var once sync.Once
	var err error
	return func() error {
		once.Do(func() {
			p.mu.Lock()
			entry.refs--
			entry.idleSince = time.Now()
			closeNow := entry.retired && entry.refs == 0
			if closeNow {
				entry.closing = true
			}
			p.mu.Unlock()
			if closeNow {
				err = p.closeEntry(entry)
			}
		})
		return err
	}
}

func (p *ArchiverPool) retirePath(path string) error {
	p.mu.Lock()
	entry := p.retireLocked(path)
	p.mu.Unlock()
	return p.closeEntry(entry)
}

// Caller holds mu. The returned entry is exclusively owned by its closer.
func (p *ArchiverPool) retireLocked(path string) *poolEntry {
	entry := p.pool[path]
	delete(p.pool, path)
	if entry == nil {
		return nil
	}
	entry.retired = true
	if entry.refs != 0 || entry.closing {
		return nil
	}
	entry.closing = true
	return entry
}

func (p *ArchiverPool) closeEntry(entry *poolEntry) error {
	if entry == nil {
		return nil
	}
	err := p.closeCandidate(entry.archiveCandidate)
	p.mu.Lock()
	delete(p.entries, entry)
	p.checkDrainedLocked()
	p.mu.Unlock()
	return err
}

func (p *ArchiverPool) closeCandidate(candidate *archiveCandidate) error {
	if candidate == nil {
		return nil
	}
	err := candidate.Close()
	if err != nil {
		err = fmt.Errorf("close archive generation: %w", err)
		p.mu.Lock()
		// Keep bounded diagnostics, including failures from asynchronous TTL cleanup.
		if p.firstCloseErr == nil {
			p.firstCloseErr = err
		}
		p.closeFailures++
		p.mu.Unlock()
	}
	return err
}

func (p *ArchiverPool) cleanup() {
	defer close(p.cleanupDone)
	interval := max(p.ttl/2, 50*time.Millisecond)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-p.stopped:
			return
		case now := <-ticker.C:
			p.expire(now)
		}
	}
}

func (p *ArchiverPool) expire(now time.Time) {
	p.mu.Lock()
	var expired []*poolEntry
	for path, entry := range p.pool {
		if entry.refs == 0 && now.Sub(entry.idleSince) >= p.ttl {
			expired = append(expired, p.retireLocked(path))
		}
	}
	p.mu.Unlock()
	for _, entry := range expired {
		_ = p.closeEntry(entry) // Recorded for Close/Stop by closeCandidate.
	}
}

func (p *ArchiverPool) beginShutdown() {
	p.shutdownOnce.Do(func() {
		p.mu.Lock()
		p.closed = true
		close(p.stopped)
		var idle []*poolEntry
		for path := range p.pool {
			if entry := p.retireLocked(path); entry != nil {
				idle = append(idle, entry)
			}
		}
		p.mu.Unlock()
		go func() {
			for _, entry := range idle {
				_ = p.closeEntry(entry) // Close/Stop report the retained error.
			}
			<-p.cleanupDone
			p.mu.Lock()
			p.shutdownComplete = true
			close(p.shutdownDone)
			p.checkDrainedLocked()
			p.mu.Unlock()
		}()
	})
}

func (p *ArchiverPool) checkDrainedLocked() {
	if p.shutdownComplete && len(p.entries) == 0 && len(p.opening) == 0 && !p.drainComplete {
		p.drainComplete = true
		close(p.drained)
	}
}

func (p *ArchiverPool) closeError() error {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if p.firstCloseErr == nil {
		return nil
	}
	return fmt.Errorf("%d archive close failure(s); first: %w", p.closeFailures, p.firstCloseErr)
}

// Close stops new borrows and the cleanup loop. Active borrows close on return.
func (p *ArchiverPool) Close() error {
	p.beginShutdown()
	<-p.shutdownDone
	return p.closeError()
}

// Stop waits for borrowers, constructors and closers, without forcing active I/O closed.
// A timeout leaves the pool closed; late returns still release their generations.
func (p *ArchiverPool) Stop(ctx context.Context) error {
	p.beginShutdown()
	select {
	case <-p.drained:
		return p.closeError()
	case <-ctx.Done():
		return errors.Join(ctx.Err(), p.closeError())
	}
}
