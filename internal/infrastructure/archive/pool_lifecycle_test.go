package archive

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type borrowResult struct {
	archiver Archiver
	release  func() error
	err      error
}

func borrowAsync(pool *ArchiverPool, ctx context.Context, path string) <-chan borrowResult {
	result := make(chan borrowResult, 1)
	go func() {
		a, release, err := pool.Get(ctx, path)
		result <- borrowResult{a, release, err}
	}()
	return result
}

func receiveBorrow(t *testing.T, results <-chan borrowResult) borrowResult {
	t.Helper()
	select {
	case result := <-results:
		return result
	case <-time.After(3 * time.Second):
		t.Fatal("borrow did not finish")
		return borrowResult{}
	}
}

func TestArchiverPoolCancellationDuringCreation(t *testing.T) {
	path, unrelated, _, _ := generationFiles(t, ".zip")
	pool := NewArchiverPool(time.Hour)
	defer pool.Close()
	opened, proceed := make(chan *candidateCloseSpy, 1), make(chan struct{})
	pool.open = func(requested string) (*archiveCandidate, error) {
		candidate, err := openArchiveCandidate(requested)
		if requested == path {
			opened <- observeCandidateClose(candidate)
			<-proceed
		}
		return candidate, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	creator := borrowAsync(pool, ctx, path)
	spy := <-opened
	defer close(proceed)
	waitCtx, cancelWaiter := context.WithCancel(context.Background())
	waiter := borrowAsync(pool, waitCtx, path)
	cancelWaiter()
	require.ErrorIs(t, receiveBorrow(t, waiter).err, context.Canceled)
	other := receiveBorrow(t, borrowAsync(pool, context.Background(), unrelated))
	require.NoError(t, other.err, "a blocked path cannot hold the global mutex across I/O")
	require.NoError(t, other.release())
	cancel()
	proceed <- struct{}{}
	result := receiveBorrow(t, creator)
	require.ErrorIs(t, result.err, context.Canceled)
	require.Nil(t, result.archiver)
	require.Nil(t, result.release)
	require.Equal(t, int64(1), spy.calls.Load())
	pool.mu.RLock()
	assert.NotContains(t, pool.pool, path, "canceled creator must not publish an orphan")
	assert.Empty(t, pool.opening)
	pool.mu.RUnlock()
}

func TestArchiverPoolShutdownDuringCreation(t *testing.T) {
	path, _, _, _ := generationFiles(t, ".zip")
	pool := NewArchiverPool(time.Hour)
	opened, proceed := make(chan *candidateCloseSpy, 1), make(chan struct{})
	pool.open = func(path string) (*archiveCandidate, error) {
		candidate, err := openArchiveCandidate(path)
		opened <- observeCandidateClose(candidate)
		<-proceed
		return candidate, err
	}
	creator := borrowAsync(pool, context.Background(), path)
	spy := <-opened
	defer close(proceed)
	waiter := borrowAsync(pool, context.Background(), path)
	require.NoError(t, pool.Close())
	require.ErrorIs(t, receiveBorrow(t, waiter).err, ErrPoolClosed)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	require.ErrorIs(t, pool.Stop(ctx), context.DeadlineExceeded)
	require.Zero(t, spy.calls.Load(), "constructor still owns the candidate")
	proceed <- struct{}{}
	require.ErrorIs(t, receiveBorrow(t, creator).err, ErrPoolClosed)
	require.NoError(t, pool.Stop(context.Background()))
	require.Equal(t, int64(1), spy.calls.Load())
}

func TestArchiverPoolRejectsReplacedCandidate(t *testing.T) {
	for _, ext := range []string{".zip", ".7z"} {
		t.Run(ext, func(t *testing.T) {
			path, next, _, newData := generationFiles(t, ext)
			pool := NewArchiverPool(time.Hour)
			defer pool.Close()
			var candidates []*candidateCloseSpy
			pool.open = func(path string) (*archiveCandidate, error) {
				candidate, err := openArchiveCandidate(path)
				candidates = append(candidates, observeCandidateClose(candidate))
				if len(candidates) == 1 {
					err = errors.Join(err, os.Rename(next, path))
				}
				return candidate, err
			}
			a, release, err := pool.Get(context.Background(), path)
			require.NoError(t, err)
			require.Len(t, candidates, 2)
			require.Equal(t, int64(1), candidates[0].calls.Load())
			require.Zero(t, candidates[1].calls.Load())
			requireEntryData(t, a, newData)
			require.NoError(t, release())
			require.NoError(t, pool.Stop(context.Background()))
			require.Equal(t, int64(1), candidates[1].calls.Load())
		})
	}
}

func TestArchiverPoolChangingFileRetriesAreBounded(t *testing.T) {
	path, _, _, _ := generationFiles(t, ".zip")
	pool := NewArchiverPool(time.Hour)
	defer pool.Close()
	var candidates []*candidateCloseSpy
	pool.open = func(path string) (*archiveCandidate, error) {
		candidate, err := openArchiveCandidate(path)
		candidates = append(candidates, observeCandidateClose(candidate))
		mtime := candidate.version.ModTime().Add(time.Second)
		return candidate, errors.Join(err, os.Chtimes(path, mtime, mtime))
	}
	a, release, err := pool.Get(context.Background(), path)
	require.ErrorIs(t, err, ErrArchiveChanged)
	require.Nil(t, a)
	require.Nil(t, release)
	require.Len(t, candidates, maxGenerationAttempts)
	for _, spy := range candidates {
		require.Equal(t, int64(1), spy.calls.Load())
	}
	require.NoError(t, pool.Stop(context.Background()))
}

func TestArchiverPoolFailedCandidateClosesDescriptor(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad.zip")
	require.NoError(t, os.WriteFile(path, []byte("not a ZIP"), 0o600))
	pool := NewArchiverPool(time.Hour)
	defer pool.Close()
	var file *os.File
	var spy *candidateCloseSpy
	closeErr := errors.New("candidate close failed")
	pool.open = func(path string) (*archiveCandidate, error) {
		candidate, err := openArchiveCandidate(path)
		file = candidate.closer.(*os.File)
		spy = observeCandidateClose(candidate)
		spy.err = closeErr
		return candidate, err
	}
	a, release, err := pool.Get(context.Background(), path)
	require.ErrorIs(t, err, closeErr)
	require.Nil(t, a)
	require.Nil(t, release)
	require.Equal(t, int64(1), spy.calls.Load())
	_, err = file.Stat()
	require.ErrorIs(t, err, os.ErrClosed)
	require.ErrorIs(t, pool.Stop(context.Background()), closeErr)
}

func TestArchiverPoolCloseErrorsAreRetained(t *testing.T) {
	for _, cause := range []string{"TTL", "Close", "return"} {
		t.Run(cause, func(t *testing.T) {
			path, _, _, _ := generationFiles(t, ".zip")
			pool := NewArchiverPool(time.Hour)
			closeErr := errors.New("root close failed")
			var spy *candidateCloseSpy
			pool.open = func(path string) (*archiveCandidate, error) {
				candidate, err := openArchiveCandidate(path)
				spy = observeCandidateClose(candidate)
				spy.err = closeErr
				return candidate, err
			}
			_, release, err := pool.Get(context.Background(), path)
			require.NoError(t, err)
			if cause == "return" {
				require.NoError(t, pool.Close())
				require.ErrorIs(t, release(), closeErr)
				require.ErrorIs(t, release(), closeErr)
			} else {
				require.NoError(t, release())
				if cause == "TTL" {
					pool.expire(time.Now().Add(2 * time.Hour))
				}
			}
			require.ErrorIs(t, pool.Close(), closeErr)
			require.ErrorIs(t, pool.Stop(context.Background()), closeErr)
			require.Equal(t, int64(1), spy.calls.Load())
		})
	}
}

func TestArchiverPoolStopIncludesInFlightClose(t *testing.T) {
	path, _, _, _ := generationFiles(t, ".zip")
	pool := NewArchiverPool(time.Hour)
	entered, proceed := make(chan struct{}), make(chan struct{})
	pool.open = func(path string) (*archiveCandidate, error) {
		candidate, err := openArchiveCandidate(path)
		spy := observeCandidateClose(candidate)
		spy.entered, spy.proceed = entered, proceed
		return candidate, err
	}
	_, release, err := pool.Get(context.Background(), path)
	require.NoError(t, err)
	require.NoError(t, release())
	defer close(proceed)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	require.ErrorIs(t, pool.Stop(ctx), context.DeadlineExceeded)
	<-entered
	select {
	case <-pool.drained:
		t.Fatal("drain cannot finish before the physical Close completes")
	default:
	}
	proceed <- struct{}{}
	require.NoError(t, pool.Stop(context.Background()))
}

func TestArchiverPoolConcurrentShutdown(t *testing.T) {
	path, _, _, _ := generationFiles(t, ".zip")
	pool := NewArchiverPool(time.Hour)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for range 32 {
		wg.Go(func() {
			<-start
			a, release, err := pool.Get(context.Background(), path)
			if errors.Is(err, ErrPoolClosed) {
				return
			}
			if !assert.NoError(t, err) {
				return
			}
			data, err := a.GetEntryContent(context.Background(), "000.jpg")
			assert.NoError(t, err)
			assert.Equal(t, []byte("OLD"), data)
			assert.NoError(t, release())
			assert.NoError(t, release())
		})
	}
	wg.Go(func() { <-start; pool.expire(time.Now().Add(2 * time.Hour)) })
	wg.Go(func() { <-start; assert.NoError(t, pool.Close()) })
	close(start)
	wg.Wait()
	require.NoError(t, pool.Stop(context.Background()))
	pool.mu.RLock()
	defer pool.mu.RUnlock()
	require.Empty(t, pool.entries)
	require.Empty(t, pool.opening)
}

func TestArchiverPoolConcurrentReturnIsIdempotent(t *testing.T) {
	path, _, _, _ := generationFiles(t, ".zip")
	pool := NewArchiverPool(time.Hour)
	var spy *candidateCloseSpy
	pool.open = func(path string) (*archiveCandidate, error) {
		candidate, err := openArchiveCandidate(path)
		spy = observeCandidateClose(candidate)
		return candidate, err
	}
	_, returnOne, err := pool.Get(context.Background(), path)
	require.NoError(t, err)
	a, returnTwo, err := pool.Get(context.Background(), path)
	require.NoError(t, err)
	require.NoError(t, pool.Close())
	var wg sync.WaitGroup
	for range 32 {
		wg.Go(func() { assert.NoError(t, returnOne()) })
	}
	wg.Wait()
	require.Zero(t, spy.calls.Load())
	requireEntryData(t, a, []byte("OLD"))
	require.NoError(t, returnTwo())
	require.NoError(t, pool.Stop(context.Background()))
	require.Equal(t, int64(1), spy.calls.Load())
}
