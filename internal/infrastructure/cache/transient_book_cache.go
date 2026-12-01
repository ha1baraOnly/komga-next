package cache

import (
	"container/list"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/pkg/utils"
)

const (
	defaultTransientBookCount = 10_000
	defaultTransientBookBytes = 64 << 20
	transientIndexOverhead    = 256
)

// TransientBookCache owns immutable book versions. A retired version remains
// in the byte budget while a request still holds its exact lease.
type TransientBookCache struct {
	mu                sync.Mutex
	cache             map[string]*cacheEntry
	byPath            map[string]*cacheEntry
	lru               list.List
	expiration        time.Duration
	maxEntries        int
	maxBytes          int64
	retainedBytes     int64
	activeLeases      int
	epoch             uint64
	revision          uint64
	now               func() time.Time
	beforeAdmitCommit func()
	closed            bool
	stopOnce          sync.Once
	stopCh            chan struct{}
	doneCh            chan struct{}
	drainedCh         chan struct{}
}

type cacheEntry struct {
	book      *model.TransientBook
	path      string
	fileInfo  os.FileInfo
	size      int64
	expiresAt time.Time
	refs      int
	live      bool
	lruItem   *list.Element
}

type preparedTransientBook struct {
	book *model.TransientBook
	path string
	info os.FileInfo
}

type transientBookLease struct {
	cache    *TransientBookCache
	entry    *cacheEntry
	released atomic.Bool
}

// NewTransientBookCache uses a one-hour idle TTL and the default dual budget.
func NewTransientBookCache() *TransientBookCache {
	return NewTransientBookCacheWithExpiration(time.Hour)
}

func NewTransientBookCacheWithExpiration(expiration time.Duration) *TransientBookCache {
	return NewTransientBookCacheWithLimits(expiration, defaultTransientBookCount, defaultTransientBookBytes)
}

// NewTransientBookCacheWithLimits permits smaller deterministic test budgets.
func NewTransientBookCacheWithLimits(expiration time.Duration, maxEntries int, maxBytes int64) *TransientBookCache {
	c := &TransientBookCache{
		cache:      make(map[string]*cacheEntry),
		byPath:     make(map[string]*cacheEntry),
		expiration: expiration,
		maxEntries: maxEntries,
		maxBytes:   maxBytes,
		now:        time.Now,
		stopCh:     make(chan struct{}),
		doneCh:     make(chan struct{}),
		drainedCh:  make(chan struct{}),
	}
	go c.cleanupExpired()
	return c
}

// AdmitBatch atomically admits every distinct path in the scan. Candidate IDs
// are ignored; the returned copies contain the canonical IDs and analysis.
func (c *TransientBookCache) AdmitBatch(ctx context.Context, candidates []*model.TransientBook) ([]*model.TransientBook, func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil, nil, repository.ErrTransientCacheStopped
	}
	epoch := c.epoch
	c.mu.Unlock()
	var prepared []preparedTransientBook
	var entries map[string]*cacheEntry
	for attempt := 0; attempt < 8; attempt++ {
		var retry bool
		var err error
		prepared, entries, retry, err = c.tryAdmitBatch(ctx, candidates, epoch)
		if err != nil {
			return nil, nil, err
		}
		if retry {
			continue
		}
		break
	}
	if entries == nil {
		return nil, nil, repository.ErrTransientLeaseStale
	}

	books := make([]*model.TransientBook, len(prepared))
	for i, item := range prepared {
		books[i] = cloneTransientBook(entries[item.path].book)
	}
	var once sync.Once
	release := func() {
		once.Do(func() {
			c.mu.Lock()
			for _, entry := range entries {
				c.releaseLocked(entry)
			}
			c.mu.Unlock()
		})
	}
	return books, release, nil
}

func (c *TransientBookCache) tryAdmitBatch(ctx context.Context, candidates []*model.TransientBook, epoch uint64) ([]preparedTransientBook, map[string]*cacheEntry, bool, error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, false, err
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil, nil, false, repository.ErrTransientCacheStopped
	}
	if c.epoch != epoch {
		c.mu.Unlock()
		return nil, nil, false, repository.ErrTransientLeaseStale
	}
	revision := c.revision
	c.mu.Unlock()

	prepared, err := prepareTransientBooks(ctx, candidates)
	if err != nil {
		return nil, nil, false, err
	}
	if err := validatePreparedFiles(ctx, prepared); err != nil {
		return nil, nil, false, err
	}
	if c.beforeAdmitCommit != nil {
		c.beforeAdmitCommit()
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return nil, nil, false, repository.ErrTransientCacheStopped
	}
	if c.epoch != epoch {
		return nil, nil, false, repository.ErrTransientLeaseStale
	}
	if c.revision != revision {
		return nil, nil, true, nil
	}
	entries, err := c.admitLocked(prepared)
	return prepared, entries, false, err
}

func prepareTransientBooks(ctx context.Context, candidates []*model.TransientBook) ([]preparedTransientBook, error) {
	prepared := make([]preparedTransientBook, 0, len(candidates))
	for _, candidate := range candidates {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if candidate == nil {
			return nil, errors.New("nil transient book candidate")
		}
		path, err := filepath.Abs(filepath.Clean(candidate.URL))
		if err != nil {
			return nil, fmt.Errorf("normalize transient book path: %w", err)
		}
		info, err := os.Stat(path)
		if err != nil {
			return nil, fmt.Errorf("stat transient book %s: %w", path, err)
		}
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("transient book %s is not a regular file", path)
		}
		book := cloneTransientBook(candidate)
		book.ID = ""
		book.URL = path
		book.FileSize = info.Size()
		prepared = append(prepared, preparedTransientBook{book: book, path: path, info: info})
	}
	return prepared, nil
}

func validatePreparedFiles(ctx context.Context, prepared []preparedTransientBook) error {
	seen := make(map[string]os.FileInfo, len(prepared))
	for _, candidate := range prepared {
		if err := ctx.Err(); err != nil {
			return err
		}
		if previous, exists := seen[candidate.path]; exists {
			if !sameTransientFileVersion(previous, candidate.info) {
				return repository.ErrTransientFileChanged
			}
			continue
		}
		seen[candidate.path] = candidate.info
		info, err := os.Stat(candidate.path)
		if err != nil || !sameTransientFileVersion(candidate.info, info) {
			return repository.ErrTransientFileChanged
		}
	}
	return nil
}

func (c *TransientBookCache) admitLocked(prepared []preparedTransientBook) (map[string]*cacheEntry, error) {
	now := c.now()
	c.expireLocked(now)
	selected := make(map[string]*cacheEntry, len(prepared))
	replaced := make(map[*cacheEntry]struct{})
	newEntries := make(map[string]*cacheEntry)
	for _, candidate := range prepared {
		if _, exists := selected[candidate.path]; exists {
			continue
		}
		if existing := c.byPath[candidate.path]; existing != nil {
			if sameTransientFileVersion(existing.fileInfo, candidate.info) {
				selected[candidate.path] = existing
				continue
			}
			replaced[existing] = struct{}{}
		}
		book := candidate.book
		book.ID = utils.GenerateTSID().String()
		entry := &cacheEntry{book: book, path: candidate.path, fileInfo: candidate.info,
			size: estimateTransientBookBytes(book), expiresAt: now.Add(c.expiration), live: true}
		newEntries[candidate.path] = entry
		selected[candidate.path] = entry
	}
	count, bytes := c.projectedAdmission(newEntries, replaced)
	protected := make(map[*cacheEntry]struct{}, len(selected))
	for _, entry := range selected {
		protected[entry] = struct{}{}
	}
	victims, err := c.selectVictimsLocked(count, bytes, protected, replaced)
	if err != nil {
		return nil, err
	}
	for entry := range replaced {
		c.retireLocked(entry)
	}
	for _, entry := range victims {
		c.retireLocked(entry)
	}
	for _, entry := range newEntries {
		c.addLocked(entry)
	}
	for _, entry := range selected {
		entry.refs++
		c.activeLeases++
		c.touchLocked(entry, now)
	}
	return selected, nil
}

func (c *TransientBookCache) projectedAdmission(newEntries map[string]*cacheEntry, replaced map[*cacheEntry]struct{}) (int, int64) {
	count, bytes := len(c.cache)+len(newEntries), c.retainedBytes
	for _, entry := range newEntries {
		bytes += entry.size
	}
	for entry := range replaced {
		count--
		if entry.refs == 0 {
			bytes -= entry.size
		}
	}
	return count, bytes
}

func (c *TransientBookCache) selectVictimsLocked(count int, bytes int64, protected, alreadyRemoved map[*cacheEntry]struct{}) ([]*cacheEntry, error) {
	if count <= c.maxEntries && bytes <= c.maxBytes {
		return nil, nil
	}
	var victims []*cacheEntry
	for item := c.lru.Back(); item != nil && (count > c.maxEntries || bytes > c.maxBytes); item = item.Prev() {
		entry := item.Value.(*cacheEntry)
		if entry.refs > 0 {
			continue
		}
		if _, keep := protected[entry]; keep {
			continue
		}
		if _, removed := alreadyRemoved[entry]; removed {
			continue
		}
		victims = append(victims, entry)
		count--
		bytes -= entry.size
	}
	if count > c.maxEntries || bytes > c.maxBytes {
		return nil, repository.ErrTransientCacheCapacity
	}
	return victims, nil
}

// BorrowByID checks the current file generation before pinning an entry.
func (c *TransientBookCache) BorrowByID(ctx context.Context, id string) (repository.TransientBookLease, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil, repository.ErrTransientCacheStopped
	}
	entry := c.cache[id]
	if entry == nil {
		c.mu.Unlock()
		return nil, nil
	}
	path := entry.path
	c.mu.Unlock()

	info, statErr := os.Stat(path)
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return nil, repository.ErrTransientCacheStopped
	}
	if c.cache[id] != entry {
		return nil, nil
	}
	if !c.now().Before(entry.expiresAt) {
		c.retireLocked(entry)
		return nil, nil
	}
	if statErr != nil || !sameTransientFileVersion(entry.fileInfo, info) {
		c.retireLocked(entry)
		if statErr != nil && !errors.Is(statErr, os.ErrNotExist) {
			return nil, fmt.Errorf("stat transient book %s: %w", path, statErr)
		}
		return nil, nil
	}
	entry.refs++
	c.activeLeases++
	c.touchLocked(entry, c.now())
	return &transientBookLease{cache: c, entry: entry}, nil
}

func (l *transientBookLease) Book() *model.TransientBook {
	if l == nil || l.released.Load() {
		return nil
	}
	return cloneTransientBook(l.entry.book)
}

func (l *transientBookLease) ValidateFile(ctx context.Context) error {
	if l == nil || l.released.Load() {
		return repository.ErrTransientLeaseStale
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	info, err := os.Stat(l.entry.path)
	if err != nil || !sameTransientFileVersion(l.entry.fileInfo, info) {
		return repository.ErrTransientFileChanged
	}
	return nil
}

func (l *transientBookLease) Release() {
	if l == nil || !l.released.CompareAndSwap(false, true) {
		return
	}
	l.cache.mu.Lock()
	l.cache.releaseLocked(l.entry)
	l.cache.mu.Unlock()
}

// ReplaceIfCurrent uses the exact version held by the caller as its CAS key.
func (c *TransientBookCache) ReplaceIfCurrent(ctx context.Context, current repository.TransientBookLease, analyzed *model.TransientBook) (repository.TransientBookLease, error) {
	lease, ok := current.(*transientBookLease)
	if !ok || lease.cache != c || lease.released.Load() || analyzed == nil {
		return nil, repository.ErrTransientLeaseStale
	}
	if err := lease.ValidateFile(ctx); err != nil {
		return nil, err
	}
	book := cloneTransientBook(analyzed)
	book.ID = lease.entry.book.ID
	book.URL = lease.entry.path
	book.FileSize = lease.entry.fileInfo.Size()
	newEntry := &cacheEntry{book: book, path: lease.entry.path, fileInfo: lease.entry.fileInfo,
		size: estimateTransientBookBytes(book), live: true}

	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return nil, repository.ErrTransientCacheStopped
	}
	c.expireLocked(c.now())
	old := lease.entry
	if lease.released.Load() || c.cache[book.ID] != old {
		return nil, repository.ErrTransientLeaseStale
	}
	projectedBytes := c.retainedBytes + newEntry.size
	if old.refs == 0 {
		projectedBytes -= old.size
	}
	victims, err := c.selectVictimsLocked(len(c.cache), projectedBytes, map[*cacheEntry]struct{}{old: {}}, nil)
	if err != nil {
		return nil, err
	}
	for _, victim := range victims {
		c.retireLocked(victim)
	}
	c.retireLocked(old)
	newEntry.expiresAt = c.now().Add(c.expiration)
	newEntry.refs = 1
	c.activeLeases++
	c.addLocked(newEntry)
	return &transientBookLease{cache: c, entry: newEntry}, nil
}

func (c *TransientBookCache) Delete(ctx context.Context, id string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return repository.ErrTransientCacheStopped
	}
	if entry := c.cache[id]; entry != nil {
		c.retireLocked(entry)
		c.epoch++
	}
	return nil
}

func (c *TransientBookCache) Clear(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return repository.ErrTransientCacheStopped
	}
	c.clearLocked()
	return nil
}

func (c *TransientBookCache) clearLocked() {
	for _, entry := range c.cache {
		c.retireLocked(entry)
	}
	c.epoch++
}

// Stop rejects new work, retires live IDs, and waits for the cleanup loop.
// Existing leases remain valid until their independent Release calls.
func (c *TransientBookCache) Stop(ctx context.Context) error {
	c.stopOnce.Do(func() {
		c.mu.Lock()
		c.closed = true
		c.clearLocked()
		close(c.stopCh)
		c.closeDrainedLocked()
		c.mu.Unlock()
	})
	select {
	case <-c.doneCh:
	case <-ctx.Done():
		return ctx.Err()
	}
	select {
	case <-c.drainedCh:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (c *TransientBookCache) cleanupExpired() {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()
	defer close(c.doneCh)
	for {
		select {
		case <-ticker.C:
			c.mu.Lock()
			c.expireLocked(c.now())
			c.mu.Unlock()
		case <-c.stopCh:
			return
		}
	}
}

func (c *TransientBookCache) expireLocked(now time.Time) {
	for _, entry := range c.cache {
		if !now.Before(entry.expiresAt) {
			c.retireLocked(entry)
		}
	}
}

func (c *TransientBookCache) addLocked(entry *cacheEntry) {
	entry.live = true
	c.cache[entry.book.ID] = entry
	c.byPath[entry.path] = entry
	entry.lruItem = c.lru.PushFront(entry)
	c.retainedBytes += entry.size
	c.revision++
}

func (c *TransientBookCache) retireLocked(entry *cacheEntry) {
	if !entry.live {
		return
	}
	entry.live = false
	c.revision++
	delete(c.cache, entry.book.ID)
	if c.byPath[entry.path] == entry {
		delete(c.byPath, entry.path)
	}
	c.lru.Remove(entry.lruItem)
	entry.lruItem = nil
	if entry.refs == 0 {
		c.retainedBytes -= entry.size
	}
}

func (c *TransientBookCache) releaseLocked(entry *cacheEntry) {
	entry.refs--
	c.activeLeases--
	if entry.refs == 0 && !entry.live {
		c.retainedBytes -= entry.size
	}
	c.closeDrainedLocked()
}

func (c *TransientBookCache) closeDrainedLocked() {
	if c.closed && c.activeLeases == 0 {
		select {
		case <-c.drainedCh:
		default:
			close(c.drainedCh)
		}
	}
}

func (c *TransientBookCache) touchLocked(entry *cacheEntry, now time.Time) {
	entry.expiresAt = now.Add(c.expiration)
	c.lru.MoveToFront(entry.lruItem)
}

func (c *TransientBookCache) Count() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.expireLocked(c.now())
	return len(c.cache)
}

// EstimatedBytes includes live entries and retired versions still on lease.
func (c *TransientBookCache) EstimatedBytes() int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.expireLocked(c.now())
	return c.retainedBytes
}

func sameTransientFileVersion(a, b os.FileInfo) bool {
	return a != nil && b != nil && os.SameFile(a, b) && a.Size() == b.Size() && a.ModTime().Equal(b.ModTime())
}

func cloneTransientBook(book *model.TransientBook) *model.TransientBook {
	if book == nil {
		return nil
	}
	clone := *book
	if book.Pages != nil {
		clone.Pages = make([]model.MediaPage, len(book.Pages))
		copy(clone.Pages, book.Pages)
	}
	if book.Metadata != nil {
		metadata := *book.Metadata
		if metadata.Authors != nil {
			metadata.Authors = append([]model.Author(nil), metadata.Authors...)
		}
		if metadata.Tags != nil {
			metadata.Tags = append([]string(nil), metadata.Tags...)
		}
		clone.Metadata = &metadata
	}
	return &clone
}

func estimateTransientBookBytes(book *model.TransientBook) int64 {
	size := int64(transientIndexOverhead + unsafe.Sizeof(model.TransientBook{}))
	size += int64(len(book.ID) + len(book.Name) + len(book.URL) + len(book.MediaType))
	size += int64(cap(book.Pages)) * int64(unsafe.Sizeof(model.MediaPage{}))
	for _, page := range book.Pages {
		size += int64(len(page.FileName) + len(page.MediaType) + len(page.FileHash))
	}
	if book.Metadata != nil {
		m := book.Metadata
		size += int64(unsafe.Sizeof(model.TransientMetadata{}))
		size += int64(len(m.Title) + len(m.Summary) + len(m.Number) + len(m.Publisher) + len(m.ReleaseDate) + len(m.ISBN))
		size += int64(cap(m.Authors))*int64(unsafe.Sizeof(model.Author{})) + int64(cap(m.Tags))*int64(unsafe.Sizeof(""))
		for _, author := range m.Authors {
			size += int64(len(author.Name) + len(author.Role))
		}
		for _, tag := range m.Tags {
			size += int64(len(tag))
		}
	}
	return size
}

var _ repository.TransientBookRepository = (*TransientBookCache)(nil)
