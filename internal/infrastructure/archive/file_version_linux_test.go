package archive

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestArchiveContentVersionSurvivesPoolExpiry(t *testing.T) {
	for _, ext := range []string{".zip", ".7z"} {
		t.Run(ext, func(t *testing.T) {
			path, _, data, _ := generationFiles(t, ext)
			pool := NewArchiverPool(time.Hour)
			defer pool.Close()
			current, release, err := pool.Get(context.Background(), path)
			require.NoError(t, err)
			version := current.(interface{ ContentVersion() string }).ContentVersion()
			requireEntryData(t, current, data) // atime changes must not change the tag.
			require.NoError(t, release())
			pool.expire(time.Now().Add(2 * time.Hour))
			reopened, release, err := pool.Get(context.Background(), path)
			require.NoError(t, err)
			defer release()
			require.NotSame(t, current, reopened)
			require.Equal(t, version, reopened.(interface{ ContentVersion() string }).ContentVersion())
		})
	}
}

func TestArchiveContentVersionDetectsInPlaceRewriteWithRestoredMtime(t *testing.T) {
	path := filepath.Join(t.TempDir(), "book.zip")
	writeGenerationZip(t, path, []byte("OLD"))
	pool := NewArchiverPool(time.Hour)
	defer pool.Close()
	current, release, err := pool.Get(context.Background(), path)
	require.NoError(t, err)
	version := current.(interface{ ContentVersion() string }).ContentVersion()
	require.NoError(t, release())
	before, err := os.Stat(path)
	require.NoError(t, err)

	// Allow a distinct filesystem timestamp tick; identical metadata is not a content hash.
	time.Sleep(10 * time.Millisecond)
	writeGenerationZip(t, path, []byte("NEW")) // same inode and length
	require.NoError(t, os.Chtimes(path, before.ModTime(), before.ModTime()))
	after, err := os.Stat(path)
	require.NoError(t, err)
	require.True(t, os.SameFile(before, after))
	require.Equal(t, before.Size(), after.Size())
	require.Equal(t, before.ModTime(), after.ModTime())
	require.False(t, sameFileVersion(before, after), "ctime must also retire a changed Linux generation")

	changed, release, err := pool.Get(context.Background(), path)
	require.NoError(t, err)
	defer release()
	require.NotEqual(t, version, changed.(interface{ ContentVersion() string }).ContentVersion())
	requireEntryData(t, changed, []byte("NEW"))
}
