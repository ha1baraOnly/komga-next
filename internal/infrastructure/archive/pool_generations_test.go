package archive

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func writeGenerationZip(t *testing.T, path string, data []byte) {
	t.Helper()
	f, err := os.Create(path)
	require.NoError(t, err)
	w := zip.NewWriter(f)
	entry, err := w.CreateHeader(&zip.FileHeader{Name: "000.jpg", Method: zip.Store})
	require.NoError(t, err)
	_, err = entry.Write(data)
	require.NoError(t, err)
	require.NoError(t, w.Close())
	require.NoError(t, f.Close())
}

func generationFiles(t *testing.T, ext string) (string, string, []byte, []byte) {
	t.Helper()
	path, next := filepath.Join(t.TempDir(), "book"+ext), filepath.Join(t.TempDir(), "next"+ext)
	oldData, newData := []byte("OLD"), []byte("NEW")
	if ext == ".zip" {
		writeGenerationZip(t, path, oldData)
		writeGenerationZip(t, next, newData)
	} else {
		oldData, newData = bytes.Repeat([]byte{0}, 8192), bytes.Repeat([]byte{16}, 8192)
		for dest, gen := range map[string]string{path: "old", next: "new"} {
			data, err := os.ReadFile(filepath.Join("testdata", "solid8-"+gen+".7z"))
			require.NoError(t, err)
			require.NoError(t, os.WriteFile(dest, data, 0o600))
		}
	}
	info, err := os.Stat(path)
	require.NoError(t, err)
	require.NoError(t, os.Chtimes(next, info.ModTime(), info.ModTime()))
	nextInfo, err := os.Stat(next)
	require.NoError(t, err)
	require.Equal(t, info.Size(), nextInfo.Size())
	require.True(t, info.ModTime().Equal(nextInfo.ModTime()))
	return path, next, oldData, newData
}

func requireEntryData(t *testing.T, a Archiver, want []byte) {
	t.Helper()
	r, err := a.GetEntryStream(context.Background(), "000.jpg")
	require.NoError(t, err)
	data, err := io.ReadAll(r)
	require.NoError(t, err)
	require.NoError(t, r.Close())
	require.Equal(t, want, data)
}

func candidateFile(t *testing.T, p *ArchiverPool, path string) *os.File {
	t.Helper()
	p.mu.RLock()
	defer p.mu.RUnlock()
	switch a := p.pool[path].archiver.(type) {
	case *ZipArchiver:
		return a.closer.(*os.File)
	case *SevenZipArchiver:
		return a.closer.(*os.File)
	default:
		t.Fatal("expected ZIP/7z generation")
		return nil
	}
}

func TestArchiverPoolGenerationReturns(t *testing.T) {
	for _, ext := range []string{".zip", ".7z"} {
		t.Run(ext, func(t *testing.T) {
			path, next, oldData, newData := generationFiles(t, ext)
			pool := NewArchiverPool(time.Hour)
			defer pool.Close()
			ctx := context.Background()
			old, returnOld1, err := pool.Get(ctx, path)
			require.NoError(t, err)
			defer returnOld1()
			old2, returnOld2, err := pool.Get(ctx, path)
			require.NoError(t, err)
			defer returnOld2()
			require.Same(t, old, old2)
			oldFile := candidateFile(t, pool, path)
			require.NoError(t, os.Rename(next, path))
			current, returnNew1, err := pool.Get(ctx, path)
			require.NoError(t, err)
			defer returnNew1()
			require.NotSame(t, old, current)
			newFile := candidateFile(t, pool, path)
			requireEntryData(t, old, oldData)
			requireEntryData(t, current, newData)

			require.NoError(t, returnOld1())
			require.NoError(t, returnOld1())
			_, err = oldFile.Stat()
			require.NoError(t, err, "second old lease must keep its fd alive")
			require.NoError(t, returnNew1())
			_, returnNew2, err := pool.Get(ctx, path)
			require.NoError(t, err)
			defer returnNew2()
			require.NoError(t, returnOld2())
			_, err = oldFile.Stat()
			require.ErrorIs(t, err, os.ErrClosed)
			pool.expire(time.Now().Add(2 * time.Hour))
			require.NoError(t, pool.Close())
			<-pool.cleanupDone
			requireEntryData(t, current, newData)
			_, err = newFile.Stat()
			require.NoError(t, err, "Close cannot close an active generation")
			require.NoError(t, returnNew2())
			_, err = newFile.Stat()
			require.ErrorIs(t, err, os.ErrClosed)
			require.NoError(t, pool.Stop(ctx))
			_, _, err = pool.Get(ctx, path)
			require.ErrorIs(t, err, ErrPoolClosed)
		})
	}
}

func TestArchiverPoolInPlaceChanges(t *testing.T) {
	for _, change := range []string{"mtime", "size"} {
		t.Run(change, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "book.zip")
			writeGenerationZip(t, path, []byte("OLD"))
			pool := NewArchiverPool(time.Hour)
			defer pool.Close()
			old, returnOld, err := pool.Get(context.Background(), path)
			require.NoError(t, err)
			defer returnOld()
			before, err := os.Stat(path)
			require.NoError(t, err)
			data, mtime := []byte("NEW"), before.ModTime().Add(time.Second)
			if change == "size" {
				data, mtime = []byte("LONGER NEW DATA"), before.ModTime()
			}
			writeGenerationZip(t, path, data)
			require.NoError(t, os.Chtimes(path, mtime, mtime))
			after, err := os.Stat(path)
			require.NoError(t, err)
			require.True(t, os.SameFile(before, after))
			current, returnNew, err := pool.Get(context.Background(), path)
			require.NoError(t, err)
			defer returnNew()
			require.NotSame(t, old, current)
			requireEntryData(t, current, data)
			// An in-place writer changes the old inode's bytes; no OLD snapshot is promised.
		})
	}
}

func TestArchiverPoolSevenZipInPlaceRewrite(t *testing.T) {
	for _, change := range []string{"mtime", "size"} {
		t.Run(change, func(t *testing.T) {
			path, next, _, newData := generationFiles(t, ".7z")
			pool := NewArchiverPool(time.Hour)
			defer pool.Close()
			old, returnOld, err := pool.Get(context.Background(), path)
			require.NoError(t, err)
			defer returnOld()
			before, err := os.Stat(path)
			require.NoError(t, err)
			data, err := os.ReadFile(next)
			require.NoError(t, err)
			mtime := before.ModTime().Add(time.Second)
			if change == "size" {
				data = append(data, 0)
				mtime = before.ModTime()
			}
			require.NoError(t, os.WriteFile(path, data, 0o600))
			require.NoError(t, os.Chtimes(path, mtime, mtime))
			after, err := os.Stat(path)
			require.NoError(t, err)
			require.True(t, os.SameFile(before, after))
			current, returnNew, err := pool.Get(context.Background(), path)
			require.NoError(t, err)
			defer returnNew()
			require.NotSame(t, old, current)
			requireEntryData(t, current, newData)
		})
	}
}

func TestArchiveParsingUsesOpenedDescriptor(t *testing.T) {
	for _, ext := range []string{".zip", ".7z"} {
		t.Run(ext, func(t *testing.T) {
			path, next, oldData, _ := generationFiles(t, ext)
			f, err := os.Open(path)
			require.NoError(t, err)
			defer f.Close()
			info, err := f.Stat()
			require.NoError(t, err)
			require.NoError(t, os.Rename(next, path))
			a, closer, err := archiverFromFile(path, f, info.Size())
			require.NoError(t, err)
			defer closer.Close()
			requireEntryData(t, a, oldData)
			current, err := os.Stat(path)
			require.NoError(t, err)
			require.False(t, sameFileVersion(info, current))
		})
	}
}

func TestArchiverCanceledIndexInitializationCanRetry(t *testing.T) {
	for _, ext := range []string{".zip", ".7z"} {
		t.Run(ext, func(t *testing.T) {
			path, _, _, _ := generationFiles(t, ext)
			a, err := NewArchiver(path)
			require.NoError(t, err)
			defer a.Close()
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			_, err = a.ListImages(ctx)
			require.ErrorIs(t, err, context.Canceled)
			pages, err := a.ListImages(context.Background())
			require.NoError(t, err)
			require.NotEmpty(t, pages)
			_, err = a.ListImages(ctx)
			require.ErrorIs(t, err, context.Canceled)
			_, err = a.GetEntryStream(ctx, "000.jpg")
			require.ErrorIs(t, err, context.Canceled)
		})
	}
}

func TestArchiverPoolInvalidReplacementNeverFallsBack(t *testing.T) {
	for _, change := range []string{"missing", "invalid", "stat-denied"} {
		t.Run(change, func(t *testing.T) {
			path, next, oldData, _ := generationFiles(t, ".zip")
			pool := NewArchiverPool(time.Hour)
			defer pool.Close()
			old, returnOld, err := pool.Get(context.Background(), path)
			require.NoError(t, err)
			defer returnOld()
			switch change {
			case "missing":
				require.NoError(t, os.Remove(path))
			case "invalid":
				require.NoError(t, os.WriteFile(next, []byte("broken ZIP"), 0o600))
				require.NoError(t, os.Rename(next, path))
			case "stat-denied":
				if os.Geteuid() == 0 {
					t.Skip("root bypasses directory permissions")
				}
				require.NoError(t, os.Chmod(filepath.Dir(path), 0o000))
				defer os.Chmod(filepath.Dir(path), 0o700)
			}
			a, release, err := pool.Get(context.Background(), path)
			require.Error(t, err)
			require.Nil(t, a)
			require.Nil(t, release)
			requireEntryData(t, old, oldData)
			require.NoError(t, returnOld())
		})
	}
}

func TestArchiverPoolTTLStartsAtLastReturn(t *testing.T) {
	path := filepath.Join(t.TempDir(), "book.zip")
	writeGenerationZip(t, path, []byte("OLD"))
	pool := NewArchiverPool(time.Hour)
	defer pool.Close()
	a, release, err := pool.Get(context.Background(), path)
	require.NoError(t, err)
	f := candidateFile(t, pool, path)
	pool.expire(time.Now().Add(2 * time.Hour))
	requireEntryData(t, a, []byte("OLD"))
	require.NoError(t, release())
	pool.expire(time.Now())
	_, err = f.Stat()
	require.NoError(t, err)
	pool.expire(time.Now().Add(2 * time.Hour))
	_, err = f.Stat()
	require.ErrorIs(t, err, os.ErrClosed)
}

func TestArchiverPoolStopDeadlineAndLateReturn(t *testing.T) {
	path := filepath.Join(t.TempDir(), "book.zip")
	writeGenerationZip(t, path, []byte("OLD"))
	pool := NewArchiverPool(time.Hour)
	a, release, err := pool.Get(context.Background(), path)
	require.NoError(t, err)
	defer release()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	require.ErrorIs(t, pool.Stop(ctx), context.DeadlineExceeded)
	requireEntryData(t, a, []byte("OLD"))
	require.NoError(t, release())
	require.NoError(t, release())
	require.NoError(t, pool.Stop(context.Background()))
	require.NoError(t, pool.Close())
}

type candidateCloseSpy struct {
	io.Closer
	calls   atomic.Int64
	err     error
	entered chan struct{}
	proceed chan struct{}
}

func (s *candidateCloseSpy) Close() error {
	s.calls.Add(1)
	if s.entered != nil {
		close(s.entered)
		<-s.proceed
	}
	return errors.Join(s.Closer.Close(), s.err)
}

func observeCandidateClose(c *archiveCandidate) *candidateCloseSpy {
	spy := &candidateCloseSpy{Closer: c.closer}
	c.closer = spy
	return spy
}

func TestArchiverPoolConcurrentInitialBorrow(t *testing.T) {
	path := filepath.Join(t.TempDir(), "book.zip")
	writeGenerationZip(t, path, []byte("OLD"))
	pool := NewArchiverPool(time.Hour)
	defer pool.Close()
	var opens atomic.Int64
	pool.open = func(path string) (*archiveCandidate, error) {
		opens.Add(1)
		return openArchiveCandidate(path)
	}
	var wg sync.WaitGroup
	for range 32 {
		wg.Go(func() {
			a, release, err := pool.Get(context.Background(), path)
			if !assert.NoError(t, err) {
				return
			}
			defer release()
			_, err = a.ListImages(context.Background())
			assert.NoError(t, err)
			data, err := a.GetEntryContent(context.Background(), "000.jpg")
			assert.NoError(t, err)
			assert.Equal(t, []byte("OLD"), data)
		})
	}
	wg.Wait()
	require.Equal(t, int64(1), opens.Load())
}
