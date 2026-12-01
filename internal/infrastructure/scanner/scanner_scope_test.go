package scanner

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type countedScanEntry struct {
	fs.DirEntry
	infoCalls *int
	infoError error
}

func (e countedScanEntry) Info() (fs.FileInfo, error) {
	*e.infoCalls++
	if e.infoError != nil {
		return nil, e.infoError
	}
	return e.DirEntry.Info()
}

func countedReadDir(t *testing.T, calls map[string]int, infos map[string]*int) func(string) ([]fs.DirEntry, error) {
	t.Helper()
	return func(path string) ([]fs.DirEntry, error) {
		calls[path]++
		entries, err := os.ReadDir(path)
		if err != nil {
			return nil, err
		}
		result := make([]fs.DirEntry, len(entries))
		for i, entry := range entries {
			count := new(int)
			infos[filepath.Join(path, entry.Name())] = count
			result[i] = countedScanEntry{DirEntry: entry, infoCalls: count}
		}
		return result, nil
	}
}

func TestScanner_SnapshotsEnumerateOnceAndOnlyReadAcceptedBookInfo(t *testing.T) {
	root := t.TempDir()
	child := filepath.Join(root, "child")
	require.NoError(t, os.Mkdir(child, 0o755))
	for _, relative := range []string{"book.cbz", "cover.jpg", "notes.txt", "child/book.pdf"} {
		require.NoError(t, os.WriteFile(filepath.Join(root, relative), []byte("content"), 0o644))
	}
	calls, infos := make(map[string]int), make(map[string]*int)
	s := NewScanner()
	s.readDir = countedReadDir(t, calls, infos)
	result, err := s.ScanWithSnapshots(context.Background(), root)
	require.NoError(t, err)
	assert.Equal(t, map[string]int{root: 1, child: 1}, calls)
	assert.Len(t, result.Books, 2)
	assert.Len(t, result.Directories[root].Entries, 4)
	assert.Equal(t, 1, *infos[filepath.Join(root, "book.cbz")])
	assert.Equal(t, 1, *infos[filepath.Join(child, "book.pdf")])
	assert.Zero(t, *infos[filepath.Join(root, "cover.jpg")])
	assert.Zero(t, *infos[filepath.Join(root, "notes.txt")])
	assert.Zero(t, *infos[child])
}

func TestScanner_ScopeInfoReadDoesNotTouchNestedOrAdjacentBooks(t *testing.T) {
	for _, oneShot := range []bool{false, true} {
		t.Run(map[bool]string{false: "directory", true: "oneshot"}[oneShot], func(t *testing.T) {
			root := t.TempDir()
			dir := filepath.Join(root, "target")
			require.NoError(t, os.MkdirAll(filepath.Join(dir, "nested"), 0o755))
			for _, relative := range []string{"book.cbz", "neighbor.cbz", "book.png", "nested/child.cbz"} {
				require.NoError(t, os.WriteFile(filepath.Join(dir, relative), []byte("content"), 0o644))
			}
			calls, infos := make(map[string]int), make(map[string]*int)
			s := NewScanner()
			s.readDir = countedReadDir(t, calls, infos)
			target := dir
			if oneShot {
				target = filepath.Join(dir, "book.cbz")
			}
			result, err := s.ScanScope(context.Background(), root, target, oneShot)
			require.NoError(t, err)
			assert.Equal(t, map[string]int{dir: 1}, calls)
			if oneShot {
				require.Len(t, result.Books, 1)
				assert.Equal(t, target, result.Books[0].Path)
				assert.Zero(t, *infos[filepath.Join(dir, "neighbor.cbz")])
			} else {
				assert.Len(t, result.Books, 2)
			}
			assert.Zero(t, *infos[filepath.Join(dir, "book.png")])
			assert.Zero(t, *infos[filepath.Join(dir, "nested")])
		})
	}
}

func TestScanner_FileInfoFailurePropagatesForLibraryAndSeries(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, "book.cbz"), []byte("content"), 0o644))
	failure := errors.New("information unavailable")
	for _, scope := range []string{"library", "directory", "oneshot"} {
		t.Run(scope, func(t *testing.T) {
			s := NewScanner()
			s.readDir = func(path string) ([]fs.DirEntry, error) {
				entries, err := os.ReadDir(path)
				if err != nil {
					return nil, err
				}
				counter := 0
				return []fs.DirEntry{countedScanEntry{DirEntry: entries[0], infoCalls: &counter, infoError: failure}}, nil
			}
			var err error
			if scope == "library" {
				_, err = s.ScanWithSnapshots(context.Background(), root)
			} else {
				target := root
				if scope == "oneshot" {
					target = filepath.Join(root, "book.cbz")
				}
				_, err = s.ScanScope(context.Background(), root, target, scope == "oneshot")
			}
			require.ErrorIs(t, err, failure)
		})
	}
}

func TestScanner_CancelledScopeDoesNotEnumerate(t *testing.T) {
	s := NewScanner()
	s.readDir = func(string) ([]fs.DirEntry, error) { t.Fatal("cancelled scan read a directory"); return nil, nil }
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	root := t.TempDir()
	_, err := s.ScanScope(ctx, root, root, false)
	require.ErrorIs(t, err, context.Canceled)
}

func TestScanner_MissingOneshotNeedsReadableParent(t *testing.T) {
	root := t.TempDir()
	s := NewScanner()
	result, err := s.ScanScope(context.Background(), root, filepath.Join(root, "missing.cbz"), true)
	require.NoError(t, err)
	assert.Empty(t, result.Books)
	assert.Len(t, result.Directories, 1)
	_, err = s.ScanScope(context.Background(), root, filepath.Join(root, "missing-parent", "missing.cbz"), true)
	require.Error(t, err)
}
