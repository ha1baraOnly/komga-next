package cache

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/stretchr/testify/require"
)

func testTransientFile(t *testing.T, name string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	require.NoError(t, os.WriteFile(path, []byte("file contents"), 0o600))
	return path
}

func testTransientCache(t *testing.T, ttl time.Duration, maxEntries int, maxBytes int64) *TransientBookCache {
	t.Helper()
	c := NewTransientBookCacheWithLimits(ttl, maxEntries, maxBytes)
	t.Cleanup(func() { require.NoError(t, c.Stop(context.Background())) })
	return c
}

func testTransientCandidate(path string) *model.TransientBook {
	return &model.TransientBook{ID: "discard-me", Name: filepath.Base(path), URL: path, MediaType: "application/zip"}
}

func TestTransientBookCache_CanonicalGenerationAndAnalysis(t *testing.T) {
	path := testTransientFile(t, "book.cbz")
	c := testTransientCache(t, time.Hour, 10, 1<<20)
	books, release, err := c.AdmitBatch(t.Context(), []*model.TransientBook{
		testTransientCandidate(path), testTransientCandidate(path),
	})
	require.NoError(t, err)
	require.Len(t, books, 2)
	require.Equal(t, books[0].ID, books[1].ID)
	require.NotEqual(t, "discard-me", books[0].ID)
	require.Equal(t, 1, c.Count())
	release()
	release()

	oldLease, err := c.BorrowByID(t.Context(), books[0].ID)
	require.NoError(t, err)
	require.NotNil(t, oldLease)
	analyzed := oldLease.Book()
	analyzed.Pages = []model.MediaPage{{FileName: "page-1.jpg", MediaType: "image/jpeg"}}
	newLease, err := c.ReplaceIfCurrent(t.Context(), oldLease, analyzed)
	require.NoError(t, err)
	require.NotNil(t, newLease)
	oldLease.Release()
	defer newLease.Release()
	analyzed.Pages[0].FileName = "caller mutation"
	require.Equal(t, "page-1.jpg", newLease.Book().Pages[0].FileName)

	again, releaseAgain, err := c.AdmitBatch(t.Context(), []*model.TransientBook{testTransientCandidate(path)})
	require.NoError(t, err)
	require.Equal(t, books[0].ID, again[0].ID)
	require.Equal(t, "page-1.jpg", again[0].Pages[0].FileName)
	releaseAgain()

	info, err := os.Stat(path)
	require.NoError(t, err)
	replacement := path + ".replacement"
	require.NoError(t, os.WriteFile(replacement, []byte("file contents"), 0o600))
	require.NoError(t, os.Chtimes(replacement, info.ModTime(), info.ModTime()))
	require.NoError(t, os.Rename(replacement, path))
	require.ErrorIs(t, newLease.ValidateFile(t.Context()), repository.ErrTransientFileChanged)
	replaced, releaseReplaced, err := c.AdmitBatch(t.Context(), []*model.TransientBook{testTransientCandidate(path)})
	require.NoError(t, err)
	require.NotEqual(t, books[0].ID, replaced[0].ID)
	releaseReplaced()
	missing, err := c.BorrowByID(t.Context(), books[0].ID)
	require.NoError(t, err)
	require.Nil(t, missing)
	require.Greater(t, c.EstimatedBytes(), int64(0), "retired leased version still counts")
	newLease.Release()
}

func TestTransientBookCache_IdleTTLAndLRU(t *testing.T) {
	a, b, d := testTransientFile(t, "a.cbz"), testTransientFile(t, "b.cbz"), testTransientFile(t, "d.cbz")
	c := testTransientCache(t, time.Hour, 2, 1<<20)
	clock := time.Now()
	c.mu.Lock()
	c.now = func() time.Time { return clock }
	c.mu.Unlock()
	first, release, err := c.AdmitBatch(t.Context(), []*model.TransientBook{testTransientCandidate(a), testTransientCandidate(b)})
	require.NoError(t, err)
	release()
	clock = clock.Add(30 * time.Minute)
	lease, err := c.BorrowByID(t.Context(), first[0].ID)
	require.NoError(t, err)
	require.NotNil(t, lease)
	lease.Release()
	third, releaseThird, err := c.AdmitBatch(t.Context(), []*model.TransientBook{testTransientCandidate(d)})
	require.NoError(t, err)
	releaseThird()
	require.Len(t, third, 1)
	missing, err := c.BorrowByID(t.Context(), first[1].ID)
	require.NoError(t, err)
	require.Nil(t, missing, "least recently used unborrowed entry is evicted")
	clock = clock.Add(40 * time.Minute)
	stillLive, err := c.BorrowByID(t.Context(), first[0].ID)
	require.NoError(t, err)
	require.NotNil(t, stillLive, "borrow renewed idle TTL")
	stillLive.Release()
	clock = clock.Add(70 * time.Minute)
	require.Zero(t, c.Count())
}

func TestTransientBookCache_BatchCapacityIsAtomicAndPinnedBytesCount(t *testing.T) {
	a, b, d := testTransientFile(t, "a.cbz"), testTransientFile(t, "b.cbz"), testTransientFile(t, "d.cbz")
	c := testTransientCache(t, time.Hour, 2, 1<<20)
	first, release, err := c.AdmitBatch(t.Context(), []*model.TransientBook{testTransientCandidate(a)})
	require.NoError(t, err)
	release()
	bytesOne := c.EstimatedBytes()
	c.mu.Lock()
	c.maxBytes = bytesOne + 100
	c.mu.Unlock()
	_, releaseFailed, err := c.AdmitBatch(t.Context(), []*model.TransientBook{testTransientCandidate(b), testTransientCandidate(d)})
	require.ErrorIs(t, err, repository.ErrTransientCacheCapacity)
	require.Nil(t, releaseFailed)
	require.Equal(t, 1, c.Count(), "failed batch cannot evict the previous entry")
	lease, err := c.BorrowByID(t.Context(), first[0].ID)
	require.NoError(t, err)
	require.NotNil(t, lease)
	defer lease.Release()
	_, _, err = c.AdmitBatch(t.Context(), []*model.TransientBook{testTransientCandidate(b)})
	require.ErrorIs(t, err, repository.ErrTransientCacheCapacity, "leased old bytes remain in the budget")
	require.LessOrEqual(t, c.EstimatedBytes(), c.maxBytes)
}

func TestTransientBookCache_ReplaceCapacityFailureKeepsOldVersion(t *testing.T) {
	path := testTransientFile(t, "book.cbz")
	c := testTransientCache(t, time.Hour, 10, 1<<20)
	books, release, err := c.AdmitBatch(t.Context(), []*model.TransientBook{testTransientCandidate(path)})
	require.NoError(t, err)
	release()
	c.mu.Lock()
	c.maxBytes = c.retainedBytes + 100
	c.mu.Unlock()
	lease, err := c.BorrowByID(t.Context(), books[0].ID)
	require.NoError(t, err)
	defer lease.Release()
	analyzed := lease.Book()
	analyzed.Pages = make([]model.MediaPage, 100)
	_, err = c.ReplaceIfCurrent(t.Context(), lease, analyzed)
	require.ErrorIs(t, err, repository.ErrTransientCacheCapacity)
	current, err := c.BorrowByID(t.Context(), books[0].ID)
	require.NoError(t, err)
	require.NotNil(t, current)
	require.Empty(t, current.Book().Pages)
	current.Release()
}

func TestTransientBookCache_ClearRetainsOnlyBorrowedAndStopRejectsNewWork(t *testing.T) {
	path := testTransientFile(t, "book.cbz")
	c := testTransientCache(t, time.Hour, 10, 1<<20)
	books, release, err := c.AdmitBatch(t.Context(), []*model.TransientBook{testTransientCandidate(path)})
	require.NoError(t, err)
	release()
	lease, err := c.BorrowByID(t.Context(), books[0].ID)
	require.NoError(t, err)
	require.NoError(t, c.Clear(t.Context()))
	require.Zero(t, c.Count())
	require.Greater(t, c.EstimatedBytes(), int64(0))
	require.Equal(t, books[0].ID, lease.Book().ID)
	require.NoError(t, lease.ValidateFile(t.Context()))
	stopDone := make(chan error, 1)
	go func() { stopDone <- c.Stop(context.Background()) }()
	select {
	case err := <-stopDone:
		t.Fatalf("Stop returned before borrowed version was released: %v", err)
	case <-time.After(10 * time.Millisecond):
	}
	lease.Release()
	lease.Release()
	require.NoError(t, <-stopDone)
	require.Zero(t, c.EstimatedBytes())
	_, _, err = c.AdmitBatch(t.Context(), []*model.TransientBook{testTransientCandidate(path)})
	require.ErrorIs(t, err, repository.ErrTransientCacheStopped)
	_, err = c.BorrowByID(t.Context(), books[0].ID)
	require.ErrorIs(t, err, repository.ErrTransientCacheStopped)
}

func TestTransientBookCache_ConcurrentScansAndAnalyzeCAS(t *testing.T) {
	path := testTransientFile(t, "book.cbz")
	c := testTransientCache(t, time.Hour, 10, 1<<20)
	const workers = 16
	ids := make(chan string, workers)
	errs := make(chan error, workers)
	var wg sync.WaitGroup
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			books, release, err := c.AdmitBatch(context.Background(), []*model.TransientBook{testTransientCandidate(path)})
			if err != nil {
				errs <- err
				return
			}
			ids <- books[0].ID
			release()
		}()
	}
	wg.Wait()
	close(ids)
	close(errs)
	for err := range errs {
		require.NoError(t, err)
	}
	var canonical string
	for id := range ids {
		if canonical == "" {
			canonical = id
		}
		require.Equal(t, canonical, id)
	}
	require.Equal(t, 1, c.Count())
	first, err := c.BorrowByID(t.Context(), canonical)
	require.NoError(t, err)
	defer first.Release()
	second, err := c.BorrowByID(t.Context(), canonical)
	require.NoError(t, err)
	defer second.Release()
	analyzed := first.Book()
	analyzed.Pages = []model.MediaPage{{FileName: "one"}}
	newLease, err := c.ReplaceIfCurrent(t.Context(), first, analyzed)
	require.NoError(t, err)
	defer newLease.Release()
	_, err = c.ReplaceIfCurrent(t.Context(), second, analyzed)
	require.True(t, errors.Is(err, repository.ErrTransientLeaseStale))
	require.Equal(t, "one", newLease.Book().Pages[0].FileName)
}

func TestTransientBookCache_OldScanCannotReplaceNewGeneration(t *testing.T) {
	path := testTransientFile(t, "book.cbz")
	c := testTransientCache(t, time.Hour, 10, 1<<20)
	prepared := make(chan struct{})
	resume := make(chan struct{})
	defer func() {
		select {
		case <-resume:
		default:
			close(resume)
		}
	}()
	var blocked atomic.Bool
	c.beforeAdmitCommit = func() {
		if blocked.CompareAndSwap(false, true) {
			close(prepared)
			<-resume
		}
	}
	type result struct {
		book *model.TransientBook
		err  error
	}
	oldScan := make(chan result, 1)
	go func() {
		books, release, err := c.AdmitBatch(context.Background(), []*model.TransientBook{testTransientCandidate(path)})
		if err != nil {
			oldScan <- result{err: err}
			return
		}
		oldScan <- result{book: books[0]}
		release()
	}()
	<-prepared
	info, err := os.Stat(path)
	require.NoError(t, err)
	replacement := path + ".replacement"
	require.NoError(t, os.WriteFile(replacement, []byte("file contents"), 0o600))
	require.NoError(t, os.Chtimes(replacement, info.ModTime(), info.ModTime()))
	require.NoError(t, os.Rename(replacement, path))
	newBooks, releaseNew, err := c.AdmitBatch(t.Context(), []*model.TransientBook{testTransientCandidate(path)})
	require.NoError(t, err)
	defer releaseNew()
	close(resume)
	oldResult := <-oldScan
	require.NoError(t, oldResult.err)
	require.Equal(t, newBooks[0].ID, oldResult.book.ID, "paused old scan must retry and use the new generation")
	require.Equal(t, 1, c.Count())
	lease, err := c.BorrowByID(t.Context(), oldResult.book.ID)
	require.NoError(t, err)
	require.NotNil(t, lease)
	defer lease.Release()
	require.NoError(t, lease.ValidateFile(t.Context()))
}
